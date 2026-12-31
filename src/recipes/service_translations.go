package recipes

import (
	"context"
	"slices"

	"github.com/mr-flannery/go-recipe-book/src/domain"
)

func (s *Service) getTranslationsAndJobs(ctx context.Context, recipeID int) ([]Translation, []TranslationJob, error) {
	translations, err := s.repo.GetTranslations(ctx, recipeID)
	if err != nil {
		return nil, nil, err
	}
	jobs, err := s.repo.GetTranslationJobs(ctx, recipeID)
	return translations, jobs, err
}

func (s *Service) GetTranslationState(ctx context.Context, recipeID int, language domain.Language) (TranslationState, error) {
	recipe, err := s.getRecipe(ctx, recipeID)
	if err != nil {
		return TranslationState{}, err
	}
	translations, jobs, err := s.getTranslationsAndJobs(ctx, recipeID)
	if err != nil {
		return TranslationState{}, err
	}
	return newTranslationState(recipe, translations, jobs, language), nil
}

// RequestTranslation lets every user have any recipe translated. It changes nothing if the
// translation is current, in progress or was edited by the author.
func (s *Service) RequestTranslation(ctx context.Context, actor domain.Actor, recipeID int, language domain.Language) (TranslationState, error) {
	if actor.IsAnonymous() {
		return TranslationState{}, domain.ErrForbidden
	}
	if !language.IsSupported() {
		return TranslationState{}, domain.Invalid("This language is not available.")
	}
	state, err := s.GetTranslationState(ctx, recipeID, language)
	if err != nil || !state.CanBeRequested() {
		return state, err
	}
	job := newTranslationJob(recipeID, language, actor.UserID, s.now())
	state.Job = &job
	return state, s.repo.SaveTranslationJob(ctx, job)
}

// GetTranslationForEditing returns the recipe with the texts of the translation. It returns
// domain.ErrNotFound if there is no translation into the language.
func (s *Service) GetTranslationForEditing(ctx context.Context, actor domain.Actor, recipeID int, language domain.Language) (Recipe, error) {
	recipe, err := s.getEditable(ctx, actor, recipeID)
	if err != nil {
		return Recipe{}, err
	}
	return s.withTranslation(ctx, recipe, language)
}

func (s *Service) withTranslation(ctx context.Context, recipe Recipe, language domain.Language) (Recipe, error) {
	translations, jobs, err := s.getTranslationsAndJobs(ctx, recipe.ID)
	if err != nil {
		return Recipe{}, err
	}
	state := newTranslationState(recipe, translations, jobs, language)
	if !state.IsAvailable() {
		return Recipe{}, domain.ErrNotFound
	}
	return recipe.withTexts(state.Translation.Texts), nil
}

// UpdateTranslation replaces the texts of an existing translation. From then on, only the author
// changes it. The rest of the draft is ignored, because it belongs to the original.
func (s *Service) UpdateTranslation(ctx context.Context, actor domain.Actor, recipeID int, language domain.Language, draft Draft) error {
	if _, err := s.GetTranslationForEditing(ctx, actor, recipeID, language); err != nil {
		return err
	}
	return s.updateTranslation(ctx, recipeID, language, draft, func(Repository) error { return nil })
}

// updateTranslation saves the draft only if alongside succeeds, which runs in the same transaction.
func (s *Service) updateTranslation(ctx context.Context, recipeID int, language domain.Language, draft Draft, alongside func(tx Repository) error) error {
	draft = draft.trimmed()
	if err := draft.validate(); err != nil {
		return err
	}
	original, err := s.getRecipe(ctx, recipeID)
	if err != nil {
		return err
	}
	return s.repo.Atomically(ctx, func(tx Repository) error {
		if err := alongside(tx); err != nil {
			return err
		}
		// Without its job, a running translation is discarded.
		if err := tx.DeleteUnfinishedTranslationJob(ctx, recipeID, language); err != nil {
			return err
		}
		return tx.SaveTranslation(ctx, Translation{
			RecipeID:          recipeID,
			Language:          language,
			Texts:             draft.ApplyTo(Recipe{}).Texts(),
			SourceFingerprint: original.Texts().Fingerprint(),
			IsEdited:          true,
			UpdatedAt:         s.now(),
		})
	})
}

// adaptTranslations requests new translations if the original texts have changed, and drops those
// into what is now the language of the original.
func (s *Service) adaptTranslations(ctx context.Context, tx Repository, recipe Recipe, textsChanged bool) error {
	translations, err := tx.GetTranslations(ctx, recipe.ID)
	if err != nil {
		return err
	}
	jobs, err := tx.GetTranslationJobs(ctx, recipe.ID)
	if err != nil {
		return err
	}
	for _, language := range domain.Languages {
		state := newTranslationState(recipe, translations, jobs, language)
		if state.IsOriginal() {
			if err := deleteTranslationAndJob(ctx, tx, recipe.ID, language); err != nil {
				return err
			}
			continue
		}
		isWanted := state.IsInProgress() || state.HasFailed() || state.IsAvailable() && !state.Translation.IsEdited
		if textsChanged && isWanted && !state.IsCurrent() {
			if err := tx.SaveTranslationJob(ctx, newTranslationJob(recipe.ID, language, 0, s.now())); err != nil {
				return err
			}
		}
	}
	return nil
}

func deleteTranslationAndJob(ctx context.Context, tx Repository, recipeID int, language domain.Language) error {
	if err := tx.DeleteTranslation(ctx, recipeID, language); err != nil {
		return err
	}
	return tx.DeleteUnfinishedTranslationJob(ctx, recipeID, language)
}

type TranslationJobPage struct {
	Jobs []TranslationJobListItem
	// Total counts the jobs on all pages.
	Total int
}

func (s *Service) ListTranslationJobs(ctx context.Context, actor domain.Actor, page, pageSize int) (TranslationJobPage, error) {
	if !actor.IsAdmin {
		return TranslationJobPage{}, domain.ErrForbidden
	}
	total, err := s.repo.CountTranslationJobs(ctx)
	if err != nil {
		return TranslationJobPage{}, err
	}
	jobs, err := s.repo.ListTranslationJobs(ctx, pageSize, (page-1)*pageSize)
	return TranslationJobPage{Jobs: jobs, Total: total}, err
}

const maxShownTranslationTries = 50

type TranslationHistory struct {
	Recipe Recipe
	// Translation is nil if none was saved.
	Translation *Translation
	// Tries are the latest ones, newest first.
	Tries []TranslationTry
}

// GetTranslationHistory shows admins how a translation came about.
func (s *Service) GetTranslationHistory(ctx context.Context, actor domain.Actor, recipeID int, language domain.Language) (TranslationHistory, error) {
	if !actor.IsAdmin {
		return TranslationHistory{}, domain.ErrForbidden
	}
	if !language.IsSupported() {
		return TranslationHistory{}, domain.ErrNotFound
	}
	recipe, err := s.getRecipe(ctx, recipeID)
	if err != nil {
		return TranslationHistory{}, err
	}
	translations, err := s.repo.GetTranslations(ctx, recipeID)
	if err != nil {
		return TranslationHistory{}, err
	}
	tries, err := s.repo.GetTranslationTries(ctx, recipeID, language, maxShownTranslationTries)
	return TranslationHistory{Recipe: recipe, Translation: findTranslation(translations, language), Tries: tries}, err
}

func findTranslation(translations []Translation, language domain.Language) *Translation {
	if i := slices.IndexFunc(translations, func(t Translation) bool { return t.Language == language }); i >= 0 {
		return &translations[i]
	}
	return nil
}

// GetEditedTranslationsByAuthor returns the translations of the author's recipes that are not
// purely automatic.
func (s *Service) GetEditedTranslationsByAuthor(ctx context.Context, authorID int) ([]Translation, error) {
	return s.repo.GetEditedTranslationsByAuthor(ctx, authorID)
}
