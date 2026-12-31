package worker

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/extraction"
	"github.com/mr-flannery/go-recipe-book/src/logging"
	"github.com/mr-flannery/go-recipe-book/src/recipes"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
)

var tracer = otel.Tracer("extraction")

const (
	jobHeartbeatInterval  = 1 * time.Minute
	staleJobCheckInterval = 1 * time.Minute

	// Someone is usually waiting for a translation in front of the recipe.
	translationPollInterval = 2 * time.Second
)

type Config struct {
	Concurrency  int
	PollInterval time.Duration
}

// Worker decides when and how many extraction and translation jobs run. The processors know what
// to do.
type Worker struct {
	config       Config
	processor    *extraction.Processor
	translations *recipes.TranslationProcessor
	stopCh       chan struct{}
	wg           sync.WaitGroup
}

func New(config Config, processor *extraction.Processor, translations *recipes.TranslationProcessor) *Worker {
	return &Worker{
		config:       config,
		processor:    processor,
		translations: translations,
		stopCh:       make(chan struct{}),
	}
}

func (w *Worker) Start() {
	slog.Info("Starting extraction workers", "concurrency", w.config.Concurrency)

	for i := 0; i < w.config.Concurrency; i++ {
		w.wg.Add(1)
		go w.pollLoop(w.config.PollInterval, func() { w.processNextJob(i) })
	}

	w.wg.Add(1)
	go w.pollLoop(translationPollInterval, w.processNextTranslation)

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

func (w *Worker) pollLoop(interval time.Duration, processNext func()) {
	defer w.wg.Done()

	ticker := time.NewTicker(interval)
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
			processNext()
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
	count, err := w.processor.RequeueStale(context.Background())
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
				if err := w.processor.Heartbeat(ctx, jobID); err != nil && ctx.Err() == nil {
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
		timer := time.NewTimer(time.Until(extraction.NextDailyRetry(time.Now())))
		select {
		case <-w.stopCh:
			timer.Stop()
			return
		case <-timer.C:
			w.requeueFailedJobs()
		}
	}
}

func (w *Worker) requeueFailedJobs() {
	ctx, span := tracer.Start(context.Background(), "extraction.requeue_failed_jobs")
	defer span.End()

	count, err := w.processor.RequeueFailed(ctx)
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

	job, err := w.processor.Claim(ctx)
	if errors.Is(err, domain.ErrNotFound) {
		return
	}
	if err != nil {
		slog.Error("Failed to claim job", "worker", workerID, "error", err)
		return
	}

	defer w.startHeartbeat(job.ID)()

	ctx, span := tracer.Start(ctx, "extraction.process_job")
	defer span.End()

	span.SetAttributes(
		attribute.Int("job.id", job.ID),
		attribute.String("job.type", string(job.JobType)),
		attribute.Int("job.attempt", job.AttemptCount+1),
		attribute.Int("worker.id", workerID),
	)

	slog.Info("Processing extraction job",
		"worker", workerID,
		"job_id", job.ID,
		"job_type", job.JobType,
		"attempt", job.AttemptCount+1,
	)

	result := w.processor.Process(ctx, job)
	addWideEventFields(ctx, result)
	if result.Err != nil {
		span.RecordError(result.Err)
		span.SetStatus(codes.Error, result.Err.Error())
		return
	}

	span.SetStatus(codes.Ok, "")
	slog.Info("Job completed successfully", "job_id", job.ID)
}

func addWideEventFields(ctx context.Context, result extraction.Result) {
	if result.ArchiveURL != "" {
		logging.AddMany(ctx, map[string]any{
			"extraction.wayback_fallback": true,
			"extraction.archive_url":      result.ArchiveURL,
		})
	}
	if result.Recipe != nil {
		logging.AddMany(ctx, map[string]any{
			"recipe.id":         result.Recipe.ID,
			"recipe.title":      result.Recipe.Title,
			"recipe.confidence": result.Confidence,
		})
	}

	failure := result.Failure
	if failure.State.IsFailed() {
		logging.Add(ctx, "extraction.failed_permanently", failure.State.FailedPermanently)
	}
	if failure.RetryIn > 0 {
		logging.AddMany(ctx, map[string]any{
			"extraction.retry_in": failure.RetryIn.String(),
			"extraction.retry_at": failure.State.RetryAfter.UTC().Format(time.RFC3339),
		})
	}
}
