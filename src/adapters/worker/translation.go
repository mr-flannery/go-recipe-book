package worker

import (
	"context"
	"errors"
	"log/slog"

	"github.com/mr-flannery/go-recipe-book/src/domain"
)

func (w *Worker) processNextTranslation() {
	job, err := w.translations.ProcessNext(context.Background())
	if errors.Is(err, domain.ErrNotFound) && job == nil {
		return
	}
	if job == nil {
		slog.Error("Failed to claim translation job", "error", err)
		return
	}
	log := slog.With("recipe_id", job.RecipeID, "language", job.Language, "attempt", job.AttemptCount)
	if err != nil {
		log.Error("Translation failed", "error", err)
		return
	}
	log.Info("Recipe translated")
}
