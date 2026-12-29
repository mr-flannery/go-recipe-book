package recipes

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/mr-flannery/go-recipe-book/src/models"
	"github.com/mr-flannery/go-recipe-book/src/store"
)

// Create saves nothing if any of the tags can't be created. Tags are shared between
// recipes, so they are created separately and remain if saving the recipe fails.
func Create(ctx context.Context, recipeStore store.RecipeStore, tagStore store.TagStore, recipe models.Recipe, tagNames []string) (int, error) {
	tags, err := EnsureTags(ctx, tagStore, tagNames)
	if err != nil {
		return 0, err
	}
	return recipeStore.Save(ctx, recipe, tags)
}

// CreateFromExtraction creates the recipe that the job extracted. If the job already has a
// recipe, that one is returned instead. If the suggested tags can't be created, the recipe
// is saved without them, because repeating the job would pay for another LLM answer.
func CreateFromExtraction(ctx context.Context, recipeStore store.RecipeStore, tagStore store.TagStore, recipe models.Recipe, suggestedTags []string, jobID int) (models.Recipe, error) {
	tags, err := EnsureTags(ctx, tagStore, suggestedTags)
	if err != nil {
		slog.Error("Failed to create suggested tags, saving recipe without tags", "job_id", jobID, "error", err)
	}

	recipe.ExtractionJobID = &jobID
	recipe.ID, err = recipeStore.Save(ctx, recipe, tags)
	if errors.Is(err, store.ErrJobHasRecipe) {
		return recipeStore.GetByExtractionJobID(ctx, jobID)
	}
	return recipe, err
}

// Update replaces the recipe's tags. It treats failures like Create does.
func Update(ctx context.Context, recipeStore store.RecipeStore, tagStore store.TagStore, recipe models.Recipe, tagNames []string) error {
	tags, err := EnsureTags(ctx, tagStore, tagNames)
	if err != nil {
		return err
	}
	return recipeStore.Update(ctx, recipe, tags)
}

// EnsureTags returns the tags with the given names, creating missing ones. Blank names are skipped.
func EnsureTags(ctx context.Context, tagStore store.TagStore, names []string) ([]models.Tag, error) {
	var tags []models.Tag
	for _, name := range names {
		if strings.TrimSpace(name) == "" {
			continue
		}
		tag, err := tagStore.GetOrCreate(ctx, name)
		if err != nil {
			return nil, fmt.Errorf("failed to ensure tag %q exists: %w", name, err)
		}
		tags = append(tags, tag)
	}
	return tags, nil
}
