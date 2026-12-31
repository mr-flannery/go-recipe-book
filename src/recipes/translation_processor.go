package recipes

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"

	"github.com/mr-flannery/go-recipe-book/src/domain"
)

var errIncompleteTranslation = errors.New("translation lacks some of the texts")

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

// TranslationResult tells what happened to a job.
type TranslationResult struct {
	// Job is still processing if the translation was discarded.
	Job TranslationJob
	// Tries are the answers of this attempt: the translation and maybe a correction.
	Tries []TranslationTry
	// Mistakes are those that are left.
	Mistakes TranslationMistakes
}

// Process runs a claimed job, stores the outcome and records the tries. The error says why the
// attempt failed.
func (p *TranslationProcessor) Process(ctx context.Context, claimed TranslationJob) (TranslationResult, error) {
	result, err := p.run(ctx, claimed)
	if err != nil {
		result.Job = claimed.afterFailedAttempt(err, p.now())
		_, updateErr := p.repo.UpdateClaimedTranslationJob(ctx, claimed, result.Job)
		err = errors.Join(err, updateErr)
	}
	if err != nil || result.Job.IsProcessing() {
		for i := range result.Tries {
			result.Tries[i].UsedParts = nil
		}
	}
	for _, try := range result.Tries {
		if recordErr := p.repo.InsertTranslationTry(ctx, try); recordErr != nil {
			slog.ErrorContext(ctx, "Failed to record translation try", "recipe_id", claimed.RecipeID, "error", recordErr)
		}
	}
	return result, err
}

func (p *TranslationProcessor) run(ctx context.Context, claimed TranslationJob) (TranslationResult, error) {
	result := TranslationResult{Job: claimed}
	recipe, err := p.repo.GetRecipe(ctx, claimed.RecipeID)
	if errors.Is(err, domain.ErrNotFound) {
		return result, nil
	}
	if err != nil {
		return result, fmt.Errorf("failed to load recipe: %w", err)
	}

	original := recipe.Texts()
	translated, source, err := p.translate(ctx, original, &result)
	if err != nil {
		return result, err
	}

	err = p.repo.Atomically(ctx, func(tx Repository) error {
		completed := claimed.afterSuccess(p.now())
		// If the original or the translation was edited meanwhile, this result is no longer wanted.
		isStillWanted, err := tx.UpdateClaimedTranslationJob(ctx, claimed, completed)
		if err != nil || !isStillWanted {
			return err
		}
		result.Job = completed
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
			Mistakes:          result.Mistakes,
			UpdatedAt:         completed.UpdatedAt,
		})
	})
	return result, err
}

// translate has mistakes corrected once. If some are left, or if the correction fails, it returns
// the best that there is.
func (p *TranslationProcessor) translate(ctx context.Context, original Texts, result *TranslationResult) (Texts, domain.Language, error) {
	ctx, cancel := context.WithTimeout(ctx, translationTimeout)
	defer cancel()

	request := TranslationRequest{Texts: original, Target: result.Job.Language}
	answer, err := p.try(ctx, request, result)
	if err != nil {
		return Texts{}, "", fmt.Errorf("failed to translate: %w", err)
	}
	first := &result.Tries[0]
	first.UsedParts = slices.Clone(TextParts)
	result.Mistakes = first.Mistakes
	if len(first.Mistakes) == 0 {
		return answer.Texts, answer.Source, nil
	}

	translated := answer.Texts
	request.Previous, request.Mistakes = &answer.Texts, first.Mistakes
	corrected, err := p.try(ctx, request, result)
	if err != nil {
		slog.WarnContext(ctx, "Failed to correct translation", "recipe_id", result.Job.RecipeID, "error", err)
	} else {
		first, correction := &result.Tries[0], &result.Tries[1]
		translated, result.Mistakes, correction.UsedParts = translated.correctedBy(corrected.Texts, first.Mistakes, correction.Mistakes)
		first.UsedParts = slices.DeleteFunc(first.UsedParts, correction.IsUsed)
	}
	if result.Mistakes.hasLostText() {
		return Texts{}, "", errIncompleteTranslation
	}
	return translated, answer.Source, nil
}

func (p *TranslationProcessor) try(ctx context.Context, request TranslationRequest, result *TranslationResult) (TranslationAnswer, error) {
	answer, err := p.translator.Translate(ctx, request)
	try := TranslationTry{
		RecipeID:     result.Job.RecipeID,
		Language:     result.Job.Language,
		RequestedAt:  result.Job.CreatedAt,
		Attempt:      result.Job.AttemptCount,
		IsCorrection: request.Previous != nil,
		Model:        answer.Model,
		Original:     request.Texts,
		CreatedAt:    p.now(),
	}
	if err != nil {
		try.ErrorMessage = storableError(err)
	} else {
		try.Translated = answer.Texts
		try.Mistakes = request.Texts.findMistakes(answer.Texts)
	}
	result.Tries = append(result.Tries, try)
	return answer, err
}
