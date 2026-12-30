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

// Claim returns the next job, or domain.ErrNotFound if none is due.
func (p *TranslationProcessor) Claim(ctx context.Context) (TranslationJob, error) {
	now := p.now()
	return p.repo.ClaimTranslationJob(ctx, now, now.Add(-staleTranslationThreshold))
}

// Process runs a claimed job and stores the outcome. The error says why the attempt failed. The
// returned job is still processing if the result was discarded.
func (p *TranslationProcessor) Process(ctx context.Context, claimed TranslationJob) (TranslationJob, error) {
	finished, err := p.run(ctx, claimed)
	if err != nil {
		failed := claimed.afterFailedAttempt(err, p.now())
		_, updateErr := p.repo.UpdateClaimedTranslationJob(ctx, claimed, failed)
		return failed, errors.Join(err, updateErr)
	}
	return finished, nil
}

func (p *TranslationProcessor) run(ctx context.Context, claimed TranslationJob) (TranslationJob, error) {
	recipe, err := p.repo.GetRecipe(ctx, claimed.RecipeID)
	if errors.Is(err, domain.ErrNotFound) {
		return claimed, nil
	}
	if err != nil {
		return claimed, fmt.Errorf("failed to load recipe: %w", err)
	}

	translateCtx, cancel := context.WithTimeout(ctx, translationTimeout)
	defer cancel()
	original := recipe.Texts()
	translated, source, err := p.translator.Translate(translateCtx, original, claimed.Language)
	if err != nil {
		return claimed, fmt.Errorf("failed to translate: %w", err)
	}
	if err := original.checkTranslation(translated); err != nil {
		return claimed, err
	}

	finished := claimed
	err = p.repo.Atomically(ctx, func(tx Repository) error {
		completed := claimed.afterSuccess(p.now())
		// If the original or the translation was edited meanwhile, this result is no longer wanted.
		isStillWanted, err := tx.UpdateClaimedTranslationJob(ctx, claimed, completed)
		if err != nil || !isStillWanted {
			return err
		}
		finished = completed
		if recipe.Language == "" && source == claimed.Language {
			// The recipe was in this language all along, it just wasn't detected.
			if err := tx.SetRecipeLanguage(ctx, recipe.ID, source); err != nil {
				return err
			}
			return tx.DeleteTranslation(ctx, recipe.ID, source)
		}
		return tx.SaveTranslation(ctx, Translation{
			RecipeID:          recipe.ID,
			Language:          claimed.Language,
			Texts:             translated,
			SourceFingerprint: original.Fingerprint(),
			UpdatedAt:         completed.UpdatedAt,
		})
	})
	return finished, err
}
