package recipes

import (
	"context"
	"fmt"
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
