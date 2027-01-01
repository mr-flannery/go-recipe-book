package recipes

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"unicode/utf8"

	"github.com/mr-flannery/go-recipe-book/src/domain"
)

const (
	maxTagSearchResults        = 20
	maxRecipeSearchResults     = 10
	maxIngredientSearchResults = 10
	minIngredientSearchLength  = 2
)

// Service holds the use cases around recipes.
type Service struct {
	repo     Repository
	images   ImageProcessor
	notifier Notifier
	now      domain.Clock
}

func NewService(repo Repository, images ImageProcessor, notifier Notifier, now domain.Clock) *Service {
	return &Service{repo: repo, images: images, notifier: notifier, now: now}
}

// Create saves nothing if any of the tags can't be created. Tags are shared between
// recipes, so they are created separately and remain if saving the recipe fails.
func (s *Service) Create(ctx context.Context, actor domain.Actor, draft Draft) (int, error) {
	if actor.IsAnonymous() {
		return 0, domain.ErrForbidden
	}
	draft = draft.trimmed()
	if err := s.validateDraft(draft); err != nil {
		return 0, err
	}
	tags, err := s.ensureTags(ctx, draft.TagNames)
	if err != nil {
		return 0, err
	}
	return s.insert(ctx, draft.ApplyTo(Recipe{AuthorID: actor.UserID}), draft.Image, tags)
}

func (s *Service) validateDraft(draft Draft) error {
	if err := draft.validate(); err != nil {
		return err
	}
	if len(draft.Image) == 0 {
		return nil
	}
	if _, ok := s.images.DetectContentType(draft.Image); !ok {
		return domain.Invalid("the image must be a JPEG, PNG, GIF, WebP, BMP, AVIF or HEIC file")
	}
	return nil
}

// CreateFromExtraction creates the recipe that the job extracted. If the job already has a
// recipe, that one is returned instead. If the suggested tags can't be created, the recipe
// is saved without them, because repeating the job would pay for another LLM answer. For the
// same reason, negative numbers are dropped instead of rejected.
func (s *Service) CreateFromExtraction(ctx context.Context, jobID, authorID int, draft Draft) (Recipe, error) {
	draft = draft.trimmed().withoutNegativeNumbers()
	if err := draft.validateTitle(); err != nil {
		return Recipe{}, err
	}
	tags, err := s.ensureTags(ctx, draft.TagNames)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to create suggested tags, saving recipe without tags", "job_id", jobID, "error", err)
	}

	recipe := draft.ApplyTo(Recipe{AuthorID: authorID, ExtractionJobID: &jobID})
	recipe.ID, err = s.insert(ctx, recipe, draft.Image, tags)
	if errors.Is(err, ErrJobHasRecipe) {
		return s.repo.GetRecipeByExtractionJob(ctx, jobID)
	}
	return recipe, err
}

func (s *Service) insert(ctx context.Context, recipe Recipe, image []byte, tags []Tag) (int, error) {
	thumbnail, err := s.generateThumbnail(ctx, image)
	if err != nil {
		return 0, err
	}
	recipe.CreatedAt = s.now()
	recipe.UpdatedAt = recipe.CreatedAt

	err = s.repo.Atomically(ctx, func(tx Repository) error {
		if recipe.ID, err = tx.InsertRecipe(ctx, recipe); err != nil {
			return err
		}
		return addImageAndTags(ctx, tx, recipe, image, thumbnail, tags)
	})
	return recipe.ID, err
}

// addImageAndTags leaves the stored image alone if none is given.
func addImageAndTags(ctx context.Context, tx Repository, recipe Recipe, image, thumbnail []byte, tags []Tag) error {
	if len(image) > 0 {
		if err := tx.SetImage(ctx, recipe.ID, image, thumbnail, recipe.UpdatedAt); err != nil {
			return err
		}
	}
	for _, tag := range tags {
		if err := tx.AssignTag(ctx, recipe.ID, tag.ID); err != nil {
			return err
		}
	}
	return nil
}

// Update replaces the recipe's content and tags. It treats failures like Create does.
func (s *Service) Update(ctx context.Context, actor domain.Actor, recipeID int, draft Draft) error {
	recipe, err := s.getEditable(ctx, actor, recipeID)
	if err != nil {
		return err
	}
	return s.update(ctx, recipe, draft, func(Repository) error { return nil })
}

// update saves the draft only if alongside succeeds, which runs in the same transaction.
func (s *Service) update(ctx context.Context, recipe Recipe, draft Draft, alongside func(tx Repository) error) error {
	draft = draft.trimmed()
	if err := s.validateDraft(draft); err != nil {
		return err
	}
	tags, err := s.ensureTags(ctx, draft.TagNames)
	if err != nil {
		return err
	}
	thumbnail, err := s.generateThumbnail(ctx, draft.Image)
	if err != nil {
		return err
	}
	previousTexts := recipe.Texts()
	recipe = draft.ApplyTo(recipe)
	recipe.UpdatedAt = s.now()

	return s.repo.Atomically(ctx, func(tx Repository) error {
		if err := alongside(tx); err != nil {
			return err
		}
		// Updating the recipe first locks it. Otherwise, concurrent updates could mix their tags.
		if err := tx.UpdateRecipe(ctx, recipe); err != nil {
			return err
		}
		textsChanged := recipe.Texts().Fingerprint() != previousTexts.Fingerprint()
		if err := s.adaptTranslations(ctx, tx, recipe, textsChanged); err != nil {
			return err
		}
		if err := tx.UnassignAllTags(ctx, recipe.ID); err != nil {
			return err
		}
		if draft.RemoveImage {
			if err := tx.DeleteImage(ctx, recipe.ID); err != nil {
				return err
			}
		}
		return addImageAndTags(ctx, tx, recipe, draft.Image, thumbnail, tags)
	})
}

// Delete deletes the recipe with everyone's comments on it, and returns the recipe.
func (s *Service) Delete(ctx context.Context, actor domain.Actor, recipeID int) (Recipe, error) {
	recipe, err := s.getEditable(ctx, actor, recipeID)
	if err != nil {
		return recipe, err
	}
	return recipe, s.repo.Atomically(ctx, func(tx Repository) error {
		if err := tx.DeleteCommentsOnRecipe(ctx, recipeID); err != nil {
			return err
		}
		return tx.DeleteRecipe(ctx, recipeID)
	})
}

// GetForEditing returns the recipe with its tags if the actor may edit it.
func (s *Service) GetForEditing(ctx context.Context, actor domain.Actor, recipeID int) (Recipe, error) {
	recipe, err := s.getEditable(ctx, actor, recipeID)
	if err != nil {
		return Recipe{}, err
	}
	recipe.Tags = s.getTagsOrNone(ctx, recipeID)[recipeID]
	return recipe, nil
}

func (s *Service) getRecipe(ctx context.Context, recipeID int) (Recipe, error) {
	recipe, err := s.repo.GetRecipe(ctx, recipeID)
	if err != nil {
		return Recipe{}, &domain.LookupError{Err: err}
	}
	return recipe, nil
}

// getEditable returns the recipe along with ErrForbidden if it exists but the actor may not edit it.
func (s *Service) getEditable(ctx context.Context, actor domain.Actor, recipeID int) (Recipe, error) {
	recipe, err := s.getRecipe(ctx, recipeID)
	if err == nil && !recipe.CanBeEditedBy(actor) {
		err = domain.ErrForbidden
	}
	return recipe, err
}

// GetByExtractionJob returns domain.ErrNotFound if the job has no recipe.
func (s *Service) GetByExtractionJob(ctx context.Context, jobID int) (Recipe, error) {
	return s.repo.GetRecipeByExtractionJob(ctx, jobID)
}

type View struct {
	// Recipe has the texts of the translation if there is one.
	Recipe      Recipe
	Translation TranslationState
	Comments    []Comment
	// Proposals are the open ones that the actor may see.
	Proposals []ProposalListItem
	// OwnProposalID is the actor's open proposal for the shown original or translation, or 0.
	OwnProposalID int
}

// View returns the recipe with its tags, the actor's personal tags and the comments. It shows the
// original if the recipe is not available in the language, or if the language is not supported.
func (s *Service) View(ctx context.Context, actor domain.Actor, recipeID int, language domain.Language) (View, error) {
	var view View
	var recipeErr, commentsErr error
	var tags []Tag
	var userTags []UserTag
	var translations []Translation
	var jobs []TranslationJob
	var translationErr error

	var wg sync.WaitGroup
	wg.Go(func() { view.Recipe, recipeErr = s.getRecipe(ctx, recipeID) })
	wg.Go(func() { view.Comments, commentsErr = s.repo.GetComments(ctx, recipeID) })
	wg.Go(func() { translations, jobs, translationErr = s.getTranslationsAndJobs(ctx, recipeID) })
	wg.Go(func() { tags = s.getTagsOrNone(ctx, recipeID)[recipeID] })
	wg.Go(func() { userTags = s.getUserTagsOrNone(ctx, actor, recipeID)[recipeID] })
	wg.Wait()

	if recipeErr != nil {
		return View{}, recipeErr
	}
	if commentsErr != nil {
		return View{}, fmt.Errorf("failed to load comments: %w", commentsErr)
	}
	if translationErr != nil {
		slog.ErrorContext(ctx, "Failed to load translations, showing the original", "recipe_id", recipeID, "error", translationErr)
	}
	var proposalsErr error
	if view.Proposals, proposalsErr = s.listOpenProposals(ctx, actor, view.Recipe); proposalsErr != nil {
		slog.ErrorContext(ctx, "Failed to load proposals", "recipe_id", recipeID, "error", proposalsErr)
	}
	view.Translation = newTranslationState(view.Recipe, translations, jobs, language)
	var shownTranslation domain.Language
	if view.Translation.IsAvailable() {
		shownTranslation = view.Translation.Translation.Language
		view.Recipe = view.Recipe.withTexts(view.Translation.Translation.Texts)
	}
	view.OwnProposalID = openProposalOf(actor, view.Proposals, shownTranslation)
	view.Recipe.Tags = tags
	view.Recipe.UserTags = userTags
	return view, nil
}

type ListResult struct {
	Recipes []RecipeListItem
	// Total counts the matching recipes of all pages.
	Total int
}

// List returns the requested page of recipes with their tags and the actor's personal tags.
// The recipes are more important than the rest, so they are also returned without it.
func (s *Service) List(ctx context.Context, actor domain.Actor, filter Filter) (ListResult, error) {
	filter = filter.visibleTo(actor)
	items, err := s.repo.ListRecipes(ctx, filter)
	if err != nil {
		return ListResult{}, err
	}
	total, err := s.repo.CountRecipes(ctx, filter)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to count recipes", "error", err)
	}

	ids := make([]int, len(items))
	for i, item := range items {
		ids[i] = item.ID
	}
	tags := s.getTagsOrNone(ctx, ids...)
	userTags := s.getUserTagsOrNone(ctx, actor, ids...)
	for i, item := range items {
		items[i].Tags = tags[item.ID]
		items[i].UserTags = userTags[item.ID]
	}
	return ListResult{Recipes: items, Total: total}, nil
}

func (s *Service) RandomID(ctx context.Context) (int, error) {
	return s.repo.GetRandomRecipeID(ctx)
}

func (s *Service) SearchByTitle(ctx context.Context, query string) ([]RecipeSearchResult, error) {
	if query == "" {
		return nil, nil
	}
	return s.repo.SearchRecipesByTitle(ctx, query, maxRecipeSearchResults)
}

func (s *Service) SearchIngredients(ctx context.Context, query string) ([]string, error) {
	if utf8.RuneCountInString(query) < minIngredientSearchLength {
		return nil, nil
	}
	return s.repo.SearchIngredients(ctx, query, maxIngredientSearchResults)
}

// GetByAuthor returns the author's recipes with their tags, newest first.
func (s *Service) GetByAuthor(ctx context.Context, authorID int) ([]Recipe, error) {
	recipes, err := s.repo.GetRecipesByAuthor(ctx, authorID)
	if err != nil {
		return nil, err
	}
	ids := make([]int, len(recipes))
	for i, recipe := range recipes {
		ids[i] = recipe.ID
	}
	tags, err := s.repo.GetTags(ctx, ids...)
	if err != nil {
		return nil, err
	}
	for i, recipe := range recipes {
		recipes[i].Tags = tags[recipe.ID]
	}
	return recipes, nil
}
