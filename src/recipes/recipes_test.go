package recipes

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/mr-flannery/go-recipe-book/src/models"
	"github.com/mr-flannery/go-recipe-book/src/store/mocks"
	"github.com/mr-flannery/go-recipe-book/src/store/postgres"
	"github.com/mr-flannery/go-recipe-book/src/testutil"
)

func TestCreate_DoesNotSaveRecipeWhenTagCreationFails(t *testing.T) {
	tagErr := errors.New("tag creation failed")
	tagStore := &mocks.MockTagStore{
		GetOrCreateFunc: func(ctx context.Context, name string) (models.Tag, error) {
			return models.Tag{}, tagErr
		},
	}
	recipeStore := &mocks.MockRecipeStore{
		SaveFunc: func(ctx context.Context, recipe models.Recipe, tags []models.Tag) (int, error) {
			t.Error("recipe should not be saved")
			return 0, nil
		},
	}

	_, err := Create(context.Background(), recipeStore, tagStore, models.Recipe{}, []string{"dessert"})
	if !errors.Is(err, tagErr) {
		t.Errorf("expected the tag error, got %v", err)
	}
}

func TestUpdate_DoesNotUpdateRecipeWhenTagCreationFails(t *testing.T) {
	tagErr := errors.New("tag creation failed")
	tagStore := &mocks.MockTagStore{
		GetOrCreateFunc: func(ctx context.Context, name string) (models.Tag, error) {
			return models.Tag{}, tagErr
		},
	}
	recipeStore := &mocks.MockRecipeStore{
		UpdateFunc: func(ctx context.Context, recipe models.Recipe, tags []models.Tag) error {
			t.Error("recipe should not be updated")
			return nil
		},
	}

	err := Update(context.Background(), recipeStore, tagStore, models.Recipe{}, []string{"dessert"})
	if !errors.Is(err, tagErr) {
		t.Errorf("expected the tag error, got %v", err)
	}
}

func TestEnsureTags_SkipsBlankNames(t *testing.T) {
	tagStore := &mocks.MockTagStore{
		GetOrCreateFunc: func(ctx context.Context, name string) (models.Tag, error) {
			return models.Tag{Name: name}, nil
		},
	}

	tags, err := EnsureTags(context.Background(), tagStore, []string{"valid", "", "   "})
	if err != nil {
		t.Fatalf("failed to ensure tags: %v", err)
	}
	if !slices.Equal(tags, []models.Tag{{Name: "valid"}}) {
		t.Errorf("expected only the valid tag, got %v", tags)
	}
}

func TestCreate_KeepsAllTagsWhenRecipesShareNewTags(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	recipeStore := postgres.NewRecipeStore(testDB.DB)
	tagStore := postgres.NewTagStore(testDB.DB)
	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hash", false)

	for round := range 5 {
		names := []string{fmt.Sprintf("a-%d", round), fmt.Sprintf("b-%d", round), fmt.Sprintf("c-%d", round)}
		reversed := slices.Clone(names)
		slices.Reverse(reversed)

		testutil.RunConcurrently(8, func(i int) {
			// Different orders would deadlock if tags were created while holding locks on other tags.
			order := names
			if i%2 == 1 {
				order = reversed
			}
			recipeID, err := Create(context.Background(), recipeStore, tagStore, models.Recipe{Title: "Cake", AuthorID: userID}, order)
			if err != nil {
				t.Errorf("failed to create recipe: %v", err)
				return
			}
			tags, err := tagStore.GetByRecipeID(context.Background(), recipeID)
			if err != nil {
				t.Errorf("failed to get tags: %v", err)
			}
			if len(tags) != len(names) {
				t.Errorf("expected %d tags, got %v", len(names), tags)
			}
		})
	}
}
