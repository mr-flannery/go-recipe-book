package recipes

import (
	"context"
	"errors"
	"fmt"

	"github.com/mr-flannery/go-recipe-book/src/domain"
)

// TranslationProcessor runs translation jobs. A worker decides when.
type TranslationProcessor struct {
	repo       Repository
	translator Translator
	now        domain.Clock
}

func NewTranslationProcessor(repo Repository, translator Translator, now domain.Clock) *TranslationProcessor {
	return &TranslationProcessor{repo: repo, translator: translator, now: now}
}

// ProcessNext runs the next job and stores the outcome. It returns domain.ErrNotFound without a
// job if none is due. Otherwise, the error says why the attempt failed.
func (p *TranslationProcessor) ProcessNext(ctx context.Context) (*TranslationJob, error) {
	now := p.now()
	job, err := p.repo.ClaimTranslationJob(ctx, now, now.Add(-staleTranslationThreshold))
	if err != nil {
		return nil, err
	}
	if err := p.run(ctx, job); err != nil {
		updateErr := p.repo.UpdateClaimedTranslationJob(ctx, job, job.afterFailedAttempt(p.now()))
		return &job, errors.Join(err, updateErr)
	}
	return &job, nil
}

func (p *TranslationProcessor) run(ctx context.Context, job TranslationJob) error {
	recipe, err := p.repo.GetRecipe(ctx, job.RecipeID)
	if errors.Is(err, domain.ErrNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("failed to load recipe: %w", err)
	}

	translateCtx, cancel := context.WithTimeout(ctx, translationTimeout)
	defer cancel()
	original := recipe.Texts()
	translated, source, err := p.translator.Translate(translateCtx, original, job.Language)
	if err != nil {
		return fmt.Errorf("failed to translate: %w", err)
	}
	if err := original.checkTranslation(translated); err != nil {
		return err
	}

	return p.repo.Atomically(ctx, func(tx Repository) error {
		// If the original or the translation was edited meanwhile, this result is no longer wanted.
		isStillWanted, err := tx.DeleteClaimedTranslationJob(ctx, job)
		if err != nil || !isStillWanted {
			return err
		}
		if recipe.Language == "" && source == job.Language {
			// The recipe was in this language all along, it just wasn't detected.
			if err := tx.SetRecipeLanguage(ctx, recipe.ID, source); err != nil {
				return err
			}
			return tx.DeleteTranslation(ctx, recipe.ID, source)
		}
		return tx.SaveTranslation(ctx, Translation{
			RecipeID:          recipe.ID,
			Language:          job.Language,
			Texts:             translated,
			SourceFingerprint: original.Fingerprint(),
			UpdatedAt:         p.now(),
		})
	})
}
