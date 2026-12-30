package worker

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/domain"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
)

var translationTracer = otel.Tracer("translation")

func (w *Worker) processNextTranslation() {
	ctx := context.Background()
	job, err := w.translations.Claim(ctx)
	if errors.Is(err, domain.ErrNotFound) {
		return
	}
	if err != nil {
		slog.Error("Failed to claim translation job", "error", err)
		return
	}

	// Started after the claim, because polling would create a span every few seconds.
	ctx, span := translationTracer.Start(ctx, "translation.process_job")
	defer span.End()
	span.SetAttributes(
		attribute.Int("recipe.id", job.RecipeID),
		attribute.String("translation.language", string(job.Language)),
		attribute.Int("job.attempt", job.AttemptCount),
		attribute.Int64("job.age_ms", time.Since(job.CreatedAt).Milliseconds()),
		attribute.Bool("translation.is_automatic", job.RequestedBy == 0),
	)
	log := slog.With("recipe_id", job.RecipeID, "language", job.Language, "attempt", job.AttemptCount)
	log.InfoContext(ctx, "Translating recipe")

	finished, err := w.translations.Process(ctx, job)
	isDiscarded := finished.IsProcessing()
	span.SetAttributes(attribute.String("job.status", string(finished.Status)), attribute.Bool("translation.is_discarded", isDiscarded))
	if err != nil {
		if finished.RetryAfter != nil {
			span.SetAttributes(attribute.String("job.retry_at", finished.RetryAfter.UTC().Format(time.RFC3339)))
		}
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		log.ErrorContext(ctx, "Translation failed", "will_retry", !finished.IsFailed(), "error", err)
		return
	}
	span.SetStatus(codes.Ok, "")
	if isDiscarded {
		log.InfoContext(ctx, "Discarded translation, because the recipe has changed meanwhile")
		return
	}
	log.InfoContext(ctx, "Recipe translated")
}
