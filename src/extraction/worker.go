package extraction

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"

	"github.com/mr-flannery/go-recipe-book/src/logging"
	"github.com/mr-flannery/go-recipe-book/src/mail"
	"github.com/mr-flannery/go-recipe-book/src/models"
	"github.com/mr-flannery/go-recipe-book/src/recipes"
	"github.com/mr-flannery/go-recipe-book/src/store"
)

var tracer = otel.Tracer("extraction")

const maxAutoRetries = 1

const (
	jobHeartbeatInterval  = 1 * time.Minute
	staleJobCheckInterval = 1 * time.Minute
)

const (
	// After the first attempt and this many retries, video jobs stop relying on
	// captions and audio, and send the video link to the LLM instead.
	videoSourceRetries = 5
	// Every video link attempt can cost several cents, so these are capped.
	maxVideoLinkAttempts = 3
	maxVideoAttempts     = 1 + videoSourceRetries + maxVideoLinkAttempts
)

// Transient failures (rate limits, upstream outages) usually clear within
// minutes, so retry quickly at first and back off to hourly.
var technicalRetryDelays = []time.Duration{
	1 * time.Minute,
	5 * time.Minute,
	15 * time.Minute,
	1 * time.Hour,
}

// Shorter than technicalRetryDelays, because video jobs have the video link to
// fall back on once these retries are used up.
var videoRetryDelays = []time.Duration{
	1 * time.Minute,
	2 * time.Minute,
	5 * time.Minute,
	10 * time.Minute,
	15 * time.Minute,
}

func technicalRetryDelay(jobType string, attempt int) time.Duration {
	delays := technicalRetryDelays
	if jobType == "video" {
		delays = videoRetryDelays
	}
	return delays[min(max(attempt-1, 0), len(delays)-1)]
}

const dailyRetryHourUTC = 4

func nextDailyRetry(now time.Time) time.Time {
	now = now.UTC()
	next := time.Date(now.Year(), now.Month(), now.Day(), dailyRetryHourUTC, 0, 0, 0, time.UTC)
	if !next.After(now) {
		next = next.AddDate(0, 0, 1)
	}
	return next
}

// TechnicalError wraps errors that are caused by transient infrastructure
// issues (e.g. model unavailable, API down). Jobs that fail with a
// TechnicalError are automatically rescheduled rather than permanently failed.
type TechnicalError struct {
	cause error
}

func (e *TechnicalError) Error() string { return e.cause.Error() }
func (e *TechnicalError) Unwrap() error { return e.cause }

func technicalErrorf(format string, args ...any) error {
	return &TechnicalError{cause: fmt.Errorf(format, args...)}
}

// Retrying these can't succeed, or would pay for another LLM answer about the
// same content. Everything else is retried daily.
var permanentErrors = []error{
	ErrInvalidYouTubeURL,
	ErrVideoNotFound,
	ErrInvalidURL,
	ErrBlockedAddress,
	ErrPageNotFound,
	ErrNotHTML,
	ErrContentTooLarge,
	ErrNoRecipe,
	ErrInvalidLLMResponse,
}

func isPermanentFailure(err error) bool {
	return slices.ContainsFunc(permanentErrors, func(permanent error) bool {
		return errors.Is(err, permanent)
	})
}

type WorkerConfig struct {
	Concurrency      int
	PollInterval     time.Duration
	OpenRouterAPIKey string
	YouTubeAPIKey    string
	BaseURL          string
}

type Worker struct {
	config      WorkerConfig
	jobStore    store.ExtractionJobStore
	recipeStore store.RecipeStore
	tagStore    store.TagStore
	authStore   store.AuthStore
	mailClient  mail.MailClient
	llmClient   *LLMClient
	stopCh      chan struct{}
	wg          sync.WaitGroup
}

func NewWorker(
	config WorkerConfig,
	jobStore store.ExtractionJobStore,
	recipeStore store.RecipeStore,
	tagStore store.TagStore,
	authStore store.AuthStore,
	mailClient mail.MailClient,
) *Worker {
	return &Worker{
		config:      config,
		jobStore:    jobStore,
		recipeStore: recipeStore,
		tagStore:    tagStore,
		authStore:   authStore,
		mailClient:  mailClient,
		llmClient:   NewLLMClient(config.OpenRouterAPIKey),
		stopCh:      make(chan struct{}),
	}
}

func (w *Worker) Start() {
	slog.Info("Starting extraction workers", "concurrency", w.config.Concurrency)

	for i := 0; i < w.config.Concurrency; i++ {
		w.wg.Add(1)
		go w.workerLoop(i)
	}

	w.wg.Add(1)
	go w.dailyRetryLoop()

	w.wg.Add(1)
	go w.staleJobLoop()
}

// Stop lets running jobs finish until ctx is done. Jobs that are still running
// then are picked up again by staleJobLoop, possibly in another process.
func (w *Worker) Stop(ctx context.Context) {
	slog.Info("Stopping extraction workers...")
	close(w.stopCh)

	stopped := make(chan struct{})
	go func() {
		w.wg.Wait()
		close(stopped)
	}()

	select {
	case <-stopped:
		slog.Info("Extraction workers stopped")
	case <-ctx.Done():
		slog.Warn("Extraction jobs still running at shutdown, they will be requeued")
	}
}

func (w *Worker) isStopping() bool {
	select {
	case <-w.stopCh:
		return true
	default:
		return false
	}
}

func (w *Worker) workerLoop(workerID int) {
	defer w.wg.Done()

	ticker := time.NewTicker(w.config.PollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-w.stopCh:
			return
		case <-ticker.C:
			// select picks randomly if both channels are ready.
			if w.isStopping() {
				return
			}
			w.processNextJob(workerID)
		}
	}
}

func (w *Worker) staleJobLoop() {
	defer w.wg.Done()

	ticker := time.NewTicker(staleJobCheckInterval)
	defer ticker.Stop()

	for {
		w.requeueStaleJobs()
		select {
		case <-w.stopCh:
			return
		case <-ticker.C:
		}
	}
}

func (w *Worker) requeueStaleJobs() {
	count, err := w.jobStore.RequeueStale(context.Background())
	if err != nil {
		slog.Error("Failed to requeue stale jobs", "error", err)
		return
	}
	if count > 0 {
		slog.Warn("Requeued extraction jobs that were interrupted", "count", count)
	}
}

// startHeartbeat keeps a running job from being considered stale until the
// returned function is called.
func (w *Worker) startHeartbeat(jobID int) (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())

	go func() {
		ticker := time.NewTicker(jobHeartbeatInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := w.jobStore.Heartbeat(ctx, jobID); err != nil && ctx.Err() == nil {
					slog.Error("Failed to update job heartbeat", "job_id", jobID, "error", err)
				}
			}
		}
	}()

	return cancel
}

func (w *Worker) dailyRetryLoop() {
	defer w.wg.Done()

	for {
		timer := time.NewTimer(time.Until(nextDailyRetry(time.Now())))
		select {
		case <-w.stopCh:
			timer.Stop()
			return
		case <-timer.C:
			w.requeueFailedJobs()
		}
	}
}

// Attempt counts are kept, so each requeued job usually gets a single attempt
// before it fails again.
func (w *Worker) requeueFailedJobs() {
	ctx, span := tracer.Start(context.Background(), "extraction.requeue_failed_jobs")
	defer span.End()

	count, err := w.jobStore.RequeueFailed(ctx)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		slog.Error("Failed to requeue failed jobs", "error", err)
		return
	}
	span.SetAttributes(attribute.Int("jobs.requeued", count))
	slog.Info("Requeued failed extraction jobs", "count", count)
}

func (w *Worker) processNextJob(workerID int) {
	ctx := context.Background()

	job, err := w.jobStore.ClaimPendingJob(ctx)
	if err != nil {
		slog.Error("Failed to claim job", "worker", workerID, "error", err)
		return
	}

	if job == nil {
		return
	}

	defer w.startHeartbeat(job.ID)()

	ctx, span := tracer.Start(ctx, "extraction.process_job")
	defer span.End()

	span.SetAttributes(
		attribute.Int("job.id", job.ID),
		attribute.String("job.type", job.JobType),
		attribute.Int("job.attempt", job.AttemptCount+1),
		attribute.Int("worker.id", workerID),
	)

	slog.Info("Processing extraction job",
		"worker", workerID,
		"job_id", job.ID,
		"job_type", job.JobType,
		"attempt", job.AttemptCount+1,
	)

	if err := w.jobStore.IncrementAttemptCount(ctx, job.ID); err != nil {
		slog.Error("Failed to increment attempt count", "job_id", job.ID, "error", err)
	}

	err = w.processJob(ctx, job)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		w.handleJobFailure(ctx, job, err)
		return
	}

	span.SetStatus(codes.Ok, "")
	slog.Info("Job completed successfully", "job_id", job.ID)
}

func (w *Worker) processJob(ctx context.Context, job *store.ExtractionJob) error {
	var content string
	var llmInput string
	var recipe *ExtractedRecipe
	var err error

	switch job.JobType {
	case "website":
		if job.InputURL == nil {
			return errors.New("website job missing input URL")
		}

		_, fetchSpan := tracer.Start(ctx, "extraction.fetch_website")
		var usedURL string
		content, usedURL, err = FetchWebsiteContent(*job.InputURL)
		fetchSpan.End()
		if err != nil {
			return fmt.Errorf("failed to fetch website: %w", err)
		}
		if usedURL != *job.InputURL {
			slog.Info("Used Wayback Machine archive for website extraction",
				"job_id", job.ID,
				"original_url", *job.InputURL,
				"archive_url", usedURL,
			)
			logging.AddMany(ctx, map[string]any{
				"extraction.wayback_fallback": true,
				"extraction.archive_url":      usedURL,
			})
		}

		llmCtx, llmSpan := tracer.Start(ctx, "extraction.llm_extract")
		llmSpan.SetAttributes(attribute.String("extraction.source", "website"))
		llmInput, recipe, err = w.llmClient.ExtractRecipeFromText(llmCtx, "website", content)
		llmSpan.End()

	case "video":
		if job.InputURL == nil {
			return errors.New("video job missing input URL")
		}

		llmInput, recipe, err = w.extractFromVideo(ctx, job)

	case "image":
		if len(job.InputData) == 0 {
			return errors.New("image job missing input data")
		}
		llmCtx, llmSpan := tracer.Start(ctx, "extraction.llm_extract")
		llmSpan.SetAttributes(attribute.String("extraction.source", "image"))
		llmInput, recipe, err = w.llmClient.ExtractRecipeFromImage(llmCtx, job.InputData, "")
		llmSpan.End()

	default:
		return fmt.Errorf("unknown job type: %s", job.JobType)
	}

	if err != nil {
		if llmInput != "" {
			_ = w.jobStore.UpdateLLMData(ctx, job.ID, llmInput, "")
		}
		return fmt.Errorf("LLM extraction failed: %w", err)
	}

	llmOutput := fmt.Sprintf(`{"title": %q, "description": %q, "confidence": %.2f}`,
		recipe.Title, recipe.Description, recipe.Confidence)
	if err := w.jobStore.UpdateLLMData(ctx, job.ID, llmInput, llmOutput); err != nil {
		slog.Error("Failed to update LLM data", "job_id", job.ID, "error", err)
	}

	recipeModel := models.Recipe{
		Title:          recipe.Title,
		Description:    recipe.Description,
		IngredientsMD:  recipe.IngredientsMD,
		InstructionsMD: recipe.InstructionsMD,
		AuthorID:       job.UserID,
	}

	if job.InputURL != nil {
		recipeModel.Source = *job.InputURL
	}

	if recipe.PrepTimeMinutes != nil {
		recipeModel.PrepTime = *recipe.PrepTimeMinutes
	}
	if recipe.CookTimeMinutes != nil {
		recipeModel.CookTime = *recipe.CookTimeMinutes
	}
	if recipe.CaloriesPerServing != nil {
		recipeModel.Calories = *recipe.CaloriesPerServing
	}

	saveCtx, saveSpan := tracer.Start(ctx, "extraction.save_recipe")
	recipeID, err := w.saveRecipe(saveCtx, recipeModel, recipe.SuggestedTags)
	saveSpan.End()
	if err != nil {
		return fmt.Errorf("failed to save recipe: %w", err)
	}

	logging.Add(ctx, "recipe.id", recipeID)
	logging.Add(ctx, "recipe.title", recipe.Title)
	logging.Add(ctx, "recipe.confidence", recipe.Confidence)

	if err := w.jobStore.SetRecipeID(ctx, job.ID, recipeID); err != nil {
		slog.Error("Failed to set recipe ID on job", "job_id", job.ID, "error", err)
	}

	if err := w.jobStore.MarkCompleted(ctx, job.ID); err != nil {
		slog.Error("Failed to mark job completed", "job_id", job.ID, "error", err)
	}

	w.sendSuccessNotification(ctx, job, recipe.Title, recipeID)

	return nil
}

// saveRecipe saves the recipe without tags if they can't be created. They are only
// suggestions, and failing the job would pay for another LLM answer.
func (w *Worker) saveRecipe(ctx context.Context, recipe models.Recipe, suggestedTags []string) (int, error) {
	tags, err := recipes.EnsureTags(ctx, w.tagStore, suggestedTags)
	if err != nil {
		slog.Error("Failed to create suggested tags, saving recipe without tags", "error", err)
	}
	return w.recipeStore.Save(ctx, recipe, tags)
}

func (w *Worker) handleJobFailure(ctx context.Context, job *store.ExtractionJob, jobErr error) {
	slog.Error("Job failed",
		"job_id", job.ID,
		"attempt", job.AttemptCount+1,
		"error", jobErr,
	)

	var techErr *TechnicalError
	videoAttemptsExhausted := job.JobType == "video" && job.AttemptCount+1 >= maxVideoAttempts
	if errors.As(jobErr, &techErr) && !videoAttemptsExhausted {
		delay := technicalRetryDelay(job.JobType, job.AttemptCount+1)
		retryAt := time.Now().Add(delay)
		slog.Info("Technical failure, scheduling retry",
			"job_id", job.ID,
			"retry_in", delay.String(),
			"retry_at", retryAt,
		)
		logging.AddMany(ctx, map[string]any{
			"extraction.retry_in": delay.String(),
			"extraction.retry_at": retryAt.UTC().Format(time.RFC3339),
		})
		if err := w.jobStore.ScheduleRetry(ctx, job.ID, retryAt, jobErr.Error()); err != nil {
			slog.Error("Failed to schedule retry", "job_id", job.ID, "error", err)
		}
		return
	}

	currentAttempt := job.AttemptCount + 1

	if currentAttempt <= maxAutoRetries {
		slog.Info("Scheduling automatic retry", "job_id", job.ID, "attempt", currentAttempt)
		if err := w.jobStore.ResetForRetry(ctx, job.ID); err != nil {
			slog.Error("Failed to reset job for retry", "job_id", job.ID, "error", err)
		}
		return
	}

	errMsg := jobErr.Error()
	permanent := isPermanentFailure(jobErr)
	logging.Add(ctx, "extraction.failed_permanently", permanent)
	if err := w.jobStore.MarkFailed(ctx, job.ID, errMsg, permanent); err != nil {
		slog.Error("Failed to mark job failed", "job_id", job.ID, "error", err)
	}

	if job.FailureNotifiedAt == nil {
		w.sendFailureNotification(ctx, job, errMsg)
	}
}

func (w *Worker) sendSuccessNotification(ctx context.Context, job *store.ExtractionJob, recipeTitle string, recipeID int) {
	user, err := w.authStore.GetUserByID(ctx, job.UserID)
	if err != nil {
		slog.Error("Failed to get user for notification", "user_id", job.UserID, "error", err)
		return
	}

	recipeURL := fmt.Sprintf("%s/recipes/%d", w.config.BaseURL, recipeID)
	if err := mail.SendExtractionSuccessNotification(ctx, w.mailClient, user.Email, user.Username, recipeTitle, recipeURL); err != nil {
		slog.Error("Failed to send success notification", "job_id", job.ID, "error", err)
	}
}

func (w *Worker) sendFailureNotification(ctx context.Context, job *store.ExtractionJob, errorMessage string) {
	user, err := w.authStore.GetUserByID(ctx, job.UserID)
	if err != nil {
		slog.Error("Failed to get user for notification", "user_id", job.UserID, "error", err)
		return
	}

	jobURL := fmt.Sprintf("%s/account/jobs/%d", w.config.BaseURL, job.ID)
	if err := mail.SendExtractionFailureNotification(ctx, w.mailClient, user.Email, user.Username, errorMessage, jobURL); err != nil {
		slog.Error("Failed to send failure notification", "job_id", job.ID, "error", err)
		return
	}
	if err := w.jobStore.MarkFailureNotified(ctx, job.ID); err != nil {
		slog.Error("Failed to mark failure as notified", "job_id", job.ID, "error", err)
	}
}

func (w *Worker) extractFromVideo(ctx context.Context, job *store.ExtractionJob) (string, *ExtractedRecipe, error) {
	videoID, err := ExtractVideoID(*job.InputURL)
	if err != nil {
		return "", nil, err
	}

	_, metaSpan := tracer.Start(ctx, "extraction.fetch_video_metadata")
	metadata, err := FetchVideoMetadata(videoID, w.config.YouTubeAPIKey)
	metaSpan.End()
	if errors.Is(err, ErrVideoNotFound) {
		return "", nil, err
	}
	if err != nil {
		slog.Warn("Failed to fetch video metadata", "job_id", job.ID, "error", err)
	}

	var videoContext string
	if metadata != nil {
		videoContext = w.buildVideoContext(ctx, metadata)
	}

	var llmInput string
	var recipe *ExtractedRecipe
	if job.AttemptCount > videoSourceRetries {
		slog.Info("Captions and audio kept failing, sending video link to LLM", "job_id", job.ID)
		llmCtx, llmSpan := tracer.Start(ctx, "extraction.llm_extract")
		llmSpan.SetAttributes(attribute.String("extraction.source", "video_link"))
		llmInput, recipe, err = w.llmClient.ExtractRecipeFromYouTubeURL(llmCtx, videoID, videoContext)
		llmSpan.End()
		if errors.Is(err, ErrNoRecipe) {
			return llmInput, nil, err
		}
	} else {
		llmInput, recipe, err = w.extractFromCaptionsOrAudio(ctx, job, videoContext)
	}

	// Other failures must stay retryable, or the job would never reach the
	// video link fallback.
	var techErr *TechnicalError
	if err != nil && !errors.As(err, &techErr) {
		err = &TechnicalError{cause: err}
	}
	return llmInput, recipe, err
}

func (w *Worker) extractFromCaptionsOrAudio(ctx context.Context, job *store.ExtractionJob, videoContext string) (string, *ExtractedRecipe, error) {
	_, transcriptSpan := tracer.Start(ctx, "extraction.fetch_transcript")
	transcript, err := FetchYouTubeTranscript(*job.InputURL, []string{"en", "de"})
	transcriptSpan.End()

	if errors.Is(err, ErrNoCaptions) {
		slog.Info("No captions available, falling back to audio extraction", "job_id", job.ID)

		audioCtx, audioSpan := tracer.Start(ctx, "extraction.audio_extract")
		defer audioSpan.End()
		llmInput, recipe, err := w.extractFromAudio(audioCtx, job, videoContext)
		if err != nil {
			return llmInput, nil, fmt.Errorf("audio extraction failed: %w", err)
		}
		return llmInput, recipe, nil
	}
	if err != nil {
		return "", nil, fmt.Errorf("failed to fetch transcript: %w", err)
	}

	content := transcript
	if videoContext != "" {
		content = videoContext + "\n\n---\n\nVideo transcript:\n" + transcript
	}
	llmCtx, llmSpan := tracer.Start(ctx, "extraction.llm_extract")
	defer llmSpan.End()
	llmSpan.SetAttributes(attribute.String("extraction.source", "transcript"))
	return w.llmClient.ExtractRecipeFromText(llmCtx, "transcript", content)
}

const videoContextGuidance = `The video description below is the primary source. If it contains a recipe, use its ingredients, quantities and steps, and prefer them where the sources disagree. Use what is said or shown in the video to add details the description lacks, such as techniques, timings, visual cues and tips. Ignore advertising and links.`

func (w *Worker) buildVideoContext(ctx context.Context, metadata *VideoMetadata) string {
	if metadata.Description == "" {
		return ""
	}

	parts := []string{videoContextGuidance}

	if metadata.Title != "" {
		parts = append(parts, "Video title: "+metadata.Title)
	}
	parts = append(parts, "Video description:\n"+metadata.Description)

	if len(metadata.RecipeLinks) > 0 {
		for _, link := range metadata.RecipeLinks {
			html, _, err := FetchWebsiteContent(link)
			if err != nil {
				slog.Warn("Failed to fetch recipe link", "url", link, "error", err)
				continue
			}
			parts = append(parts, fmt.Sprintf("Recipe from linked page (%s):\n%s", link, html))
		}
	}

	return strings.Join(parts, "\n\n---\n\n")
}

func (w *Worker) extractFromAudio(ctx context.Context, job *store.ExtractionJob, additionalContext string) (string, *ExtractedRecipe, error) {
	audioResult, err := DownloadYouTubeAudio(ctx, *job.InputURL)
	if err != nil {
		return "", nil, fmt.Errorf("failed to download audio: %w", err)
	}
	defer func() {
		if cleanupErr := audioResult.Cleanup(); cleanupErr != nil {
			slog.Warn("Failed to cleanup audio file", "job_id", job.ID, "error", cleanupErr)
		}
	}()

	audioData, err := os.ReadFile(audioResult.FilePath)
	if err != nil {
		return "", nil, technicalErrorf("failed to read audio file: %w", err)
	}

	return w.llmClient.ExtractRecipeFromAudio(ctx, audioData, additionalContext)
}
