package extraction

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"

	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/recipes"
)

var transcriptLanguages = []string{"en", "de"}

// Processor runs extraction jobs. A worker decides when.
type Processor struct {
	ProcessorDeps
}

type ProcessorDeps struct {
	Repo      Repository
	Recipes   *recipes.Service
	Extractor RecipeExtractor
	Websites  WebsiteFetcher
	Videos    VideoSource
	Users     UserFinder
	Notifier  Notifier
	Now       domain.Clock
}

func NewProcessor(deps ProcessorDeps) *Processor {
	return &Processor{ProcessorDeps: deps}
}

// Claim returns the job that should run next, or domain.ErrNotFound if there is none.
// The caller must keep it alive with Heartbeat until Process returns.
func (p *Processor) Claim(ctx context.Context) (Job, error) {
	return p.Repo.ClaimPendingJob(ctx, p.Now())
}

func (p *Processor) Heartbeat(ctx context.Context, jobID int) error {
	return p.Repo.Heartbeat(ctx, jobID, p.Now())
}

// RequeueStale picks up jobs that were interrupted, possibly in another process.
func (p *Processor) RequeueStale(ctx context.Context) (int, error) {
	now := p.Now()
	return p.Repo.RequeueStaleJobs(ctx, staleBefore(now), now)
}

// RequeueFailed keeps attempt counts, so each requeued job usually gets a single
// attempt before it fails again.
func (p *Processor) RequeueFailed(ctx context.Context) (int, error) {
	return p.Repo.RequeueFailedJobs(ctx, p.Now())
}

// Result describes an attempt to run a job.
type Result struct {
	// Recipe and Confidence are only set if this attempt has extracted a recipe.
	Recipe     *recipes.Recipe
	Confidence float64
	// ArchiveURL is set if an archived copy of the website was used.
	ArchiveURL string
	// Err is why the attempt failed. Failure is only set together with it.
	Err     error
	Failure FailureOutcome
}

// Process runs a claimed job and stores the outcome.
func (p *Processor) Process(ctx context.Context, job Job) Result {
	if err := p.Repo.IncrementAttemptCount(ctx, job.ID, p.Now()); err != nil {
		slog.Error("Failed to increment attempt count", "job_id", job.ID, "error", err)
	}

	var result Result
	if err := p.runSafely(ctx, job, &result); err != nil {
		result.Err = err
		result.Failure = p.handleFailure(ctx, job, err)
	}
	return result
}

// runSafely turns a panic into a failure of the job, because it would otherwise end the whole server.
func (p *Processor) runSafely(ctx context.Context, job Job, result *Result) (err error) {
	defer func() {
		if cause := recover(); cause != nil {
			slog.Error("Extraction job panicked", "job_id", job.ID, "panic", cause, "stack", string(debug.Stack()))
			err = errPanicked
		}
	}()
	return p.run(ctx, job, result)
}

func (p *Processor) run(ctx context.Context, job Job, result *Result) error {
	// An earlier run can have been interrupted after saving the recipe.
	existing, err := p.Recipes.GetByExtractionJob(ctx, job.ID)
	if err == nil {
		slog.Info("Job already has a recipe, completing it", "job_id", job.ID, "recipe_id", existing.ID)
		p.complete(ctx, job, existing)
		return nil
	}
	if !errors.Is(err, domain.ErrNotFound) {
		return fmt.Errorf("failed to check for an existing recipe: %w", err)
	}

	prompt, extracted, err := p.extract(ctx, job, result)
	if err != nil {
		if prompt != "" {
			_ = p.Repo.SetLLMData(ctx, job.ID, prompt, "", p.Now())
		}
		return err
	}
	if err := p.Repo.SetLLMData(ctx, job.ID, prompt, extracted.summary(), p.Now()); err != nil {
		slog.Error("Failed to update LLM data", "job_id", job.ID, "error", err)
	}

	saved, err := p.Recipes.CreateFromExtraction(ctx, job.ID, job.UserID, extracted.toDraft(job.InputURL))
	if err != nil {
		return fmt.Errorf("failed to save recipe: %w", err)
	}
	result.Recipe = &saved
	result.Confidence = extracted.Confidence

	p.complete(ctx, job, saved)
	return nil
}

func (p *Processor) extract(ctx context.Context, job Job, result *Result) (prompt string, recipe *ExtractedRecipe, err error) {
	switch job.JobType {
	case JobTypeWebsite:
		if job.InputURL == nil {
			return "", nil, errors.New("website job missing input URL")
		}
		page, err := p.Websites.Fetch(ctx, *job.InputURL)
		if err != nil {
			return "", nil, fmt.Errorf("failed to fetch website: %w", err)
		}
		if page.URL != *job.InputURL {
			slog.Info("Used an archived copy for website extraction",
				"job_id", job.ID,
				"original_url", *job.InputURL,
				"archive_url", page.URL,
			)
			result.ArchiveURL = page.URL
		}
		prompt, recipe, err = p.Extractor.FromWebsite(ctx, page.Content)
		return prompt, recipe, asExtractionError(err)

	case JobTypeVideo:
		if job.InputURL == nil {
			return "", nil, errors.New("video job missing input URL")
		}
		prompt, recipe, err = p.extractFromVideo(ctx, job)
		return prompt, recipe, asExtractionError(err)

	case JobTypeImage:
		if len(job.InputData) == 0 {
			return "", nil, errors.New("image job missing input data")
		}
		prompt, recipe, err = p.Extractor.FromImage(ctx, job.InputData)
		return prompt, recipe, asExtractionError(err)

	default:
		return "", nil, fmt.Errorf("unknown job type: %s", job.JobType)
	}
}

func asExtractionError(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("LLM extraction failed: %w", err)
}

func (p *Processor) extractFromVideo(ctx context.Context, job Job) (string, *ExtractedRecipe, error) {
	videoID, err := ParseVideoID(*job.InputURL)
	if err != nil {
		return "", nil, err
	}

	metadata, err := p.Videos.Metadata(ctx, videoID)
	if errors.Is(err, ErrVideoNotFound) {
		return "", nil, err
	}
	if err != nil {
		slog.Warn("Failed to fetch video metadata", "job_id", job.ID, "error", err)
	}
	about := VideoContext{VideoMetadata: metadata, LinkedPages: p.fetchLinkedRecipes(ctx, metadata)}

	var prompt string
	var recipe *ExtractedRecipe
	if job.AttemptCount > videoSourceRetries {
		slog.Info("Captions and audio kept failing, sending video link to LLM", "job_id", job.ID)
		prompt, recipe, err = p.Extractor.FromVideoLink(ctx, videoID, about)
		if errors.Is(err, ErrNoRecipe) {
			return prompt, nil, err
		}
	} else {
		prompt, recipe, err = p.extractFromCaptionsOrAudio(ctx, job, videoID, about)
	}

	// Other failures must stay retryable, or the job would never reach the
	// video link fallback.
	if err != nil && !IsTechnical(err) {
		err = &technicalError{cause: err}
	}
	return prompt, recipe, err
}

func (p *Processor) extractFromCaptionsOrAudio(ctx context.Context, job Job, videoID string, about VideoContext) (string, *ExtractedRecipe, error) {
	transcript, err := p.Videos.Transcript(ctx, videoID, transcriptLanguages)
	if errors.Is(err, ErrNoCaptions) {
		slog.Info("No captions available, falling back to audio extraction", "job_id", job.ID)
		audio, err := p.Videos.Audio(ctx, videoID)
		if err != nil {
			return "", nil, fmt.Errorf("audio extraction failed: %w", err)
		}
		prompt, recipe, err := p.Extractor.FromAudio(ctx, audio, about)
		if err != nil {
			return prompt, nil, fmt.Errorf("audio extraction failed: %w", err)
		}
		return prompt, recipe, nil
	}
	if err != nil {
		return "", nil, fmt.Errorf("failed to fetch transcript: %w", err)
	}
	return p.Extractor.FromTranscript(ctx, transcript, about)
}

func (p *Processor) fetchLinkedRecipes(ctx context.Context, metadata VideoMetadata) []WebPage {
	var pages []WebPage
	for _, link := range findRecipeLinks(metadata.Description) {
		page, err := p.Websites.Fetch(ctx, link)
		if err != nil {
			slog.Warn("Failed to fetch recipe link", "url", link, "error", err)
			continue
		}
		pages = append(pages, WebPage{URL: link, Content: page.Content})
	}
	return pages
}

func (p *Processor) complete(ctx context.Context, job Job, recipe recipes.Recipe) {
	if err := p.Repo.SetJobState(ctx, job.ID, job.completed(p.Now())); err != nil {
		slog.Error("Failed to mark job completed", "job_id", job.ID, "error", err)
	}

	user, err := p.Users.ActiveUser(ctx, job.UserID)
	if err != nil {
		slog.Error("Failed to get user for notification", "user_id", job.UserID, "error", err)
		return
	}
	if err := p.Notifier.ExtractionSucceeded(ctx, user, recipe.ID, recipe.Title); err != nil {
		slog.Error("Failed to send success notification", "job_id", job.ID, "error", err)
	}
}

func (p *Processor) handleFailure(ctx context.Context, job Job, jobErr error) FailureOutcome {
	outcome := decideFailure(job, jobErr, p.Now())
	slog.Error("Job failed",
		"job_id", job.ID,
		"attempt", job.AttemptCount+1,
		"error", jobErr,
		"new_status", outcome.State.Status,
		"retry_in", outcome.RetryIn.String(),
	)

	if err := p.Repo.SetJobState(ctx, job.ID, outcome.State); err != nil {
		slog.Error("Failed to store the state of a failed job", "job_id", job.ID, "error", err)
	}
	if outcome.ShouldNotify {
		p.notifyAboutFailure(ctx, job, jobErr)
	}
	return outcome
}

func (p *Processor) notifyAboutFailure(ctx context.Context, job Job, jobErr error) {
	user, err := p.Users.ActiveUser(ctx, job.UserID)
	if err != nil {
		slog.Error("Failed to get user for notification", "user_id", job.UserID, "error", err)
		return
	}
	if err := p.Notifier.ExtractionFailed(ctx, user, job.ID, jobErr.Error()); err != nil {
		slog.Error("Failed to send failure notification", "job_id", job.ID, "error", err)
		return
	}
	if err := p.Repo.SetFailureNotifiedAt(ctx, job.ID, p.Now()); err != nil {
		slog.Error("Failed to mark failure as notified", "job_id", job.ID, "error", err)
	}
}
