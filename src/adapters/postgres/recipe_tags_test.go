package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/adapters/fakes"
	"github.com/mr-flannery/go-recipe-book/src/adapters/imaging"
	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/recipes"
	"github.com/mr-flannery/go-recipe-book/src/testutil"
)

const missingTagID = -1

func assertRecipeTags(t *testing.T, testDB *testutil.TestDatabase, recipeID int, want ...string) {
	t.Helper()
	tags, err := NewRecipeRepository(testDB.DB).GetTags(context.Background(), recipeID)
	if err != nil {
		t.Fatalf("failed to get tags: %v", err)
	}
	var got []string
	for _, tag := range tags[recipeID] {
		got = append(got, tag.Name)
	}
	if !slices.Equal(got, want) {
		t.Errorf("expected tags %v, got %v", want, got)
	}
}

// failingTagRepository fails to assign tags within a transaction.
type failingTagRepository struct{ recipes.Repository }

func (r failingTagRepository) Atomically(ctx context.Context, run func(tx recipes.Repository) error) error {
	return r.Repository.Atomically(ctx, func(tx recipes.Repository) error { return run(failingTagRepository{tx}) })
}

func (r failingTagRepository) AssignTag(ctx context.Context, recipeID, _ int) error {
	return r.Repository.AssignTag(ctx, recipeID, missingTagID)
}

func newRecipeService(db *sql.DB) *recipes.Service {
	return recipes.NewService(NewRecipeRepository(db), imaging.NewProcessor(), &fakes.RecipeNotifier{}, time.Now)
}

func newFailingRecipeService(db *sql.DB) *recipes.Service {
	return recipes.NewService(failingTagRepository{NewRecipeRepository(db)}, imaging.NewProcessor(), &fakes.RecipeNotifier{}, time.Now)
}

func testDraft(title string, tagNames ...string) recipes.Draft {
	return recipes.Draft{Title: title, IngredientsMD: "- flour", InstructionsMD: "Mix it", TagNames: tagNames}
}

func TestRecipeService_Create_AssignsTags(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hash", false)

	id, err := newRecipeService(testDB.DB).Create(context.Background(), domain.Actor{UserID: userID}, testDraft("Cake", "dessert", "quick"))
	if err != nil {
		t.Fatalf("failed to create recipe: %v", err)
	}

	assertRecipeTags(t, testDB, id, "dessert", "quick")
}

func TestRecipeService_Create_SavesNothingWhenTagAssignmentFails(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hash", false)

	_, err := newFailingRecipeService(testDB.DB).Create(context.Background(), domain.Actor{UserID: userID}, testDraft("Cake", "dessert"))
	if err == nil {
		t.Fatal("expected an error for a tag that does not exist")
	}

	count, err := NewRecipeRepository(testDB.DB).CountRecipes(context.Background(), recipes.Filter{})
	if err != nil {
		t.Fatalf("failed to count recipes: %v", err)
	}
	if count != 0 {
		t.Errorf("expected no recipe to be saved, got %d", count)
	}
}

func TestRecipeService_Update_ReplacesAllTags(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hash", false)
	recipeID := testDB.SeedRecipe(t, "Cake", "- flour", "Mix it", userID)
	testDB.SeedRecipeTag(t, recipeID, testDB.SeedTag(t, "old"))

	err := newRecipeService(testDB.DB).Update(context.Background(), domain.Actor{UserID: userID}, recipeID, testDraft("Cake", "new"))
	if err != nil {
		t.Fatalf("failed to update recipe: %v", err)
	}

	assertRecipeTags(t, testDB, recipeID, "new")
}

func TestRecipeService_Update_ChangesNothingWhenTagAssignmentFails(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hash", false)
	recipeID := testDB.SeedRecipe(t, "Original", "- flour", "Mix it", userID)
	testDB.SeedRecipeTag(t, recipeID, testDB.SeedTag(t, "old"))

	err := newFailingRecipeService(testDB.DB).Update(context.Background(), domain.Actor{UserID: userID}, recipeID, testDraft("Changed", "new"))
	if err == nil {
		t.Fatal("expected an error for a tag that does not exist")
	}

	recipe, err := NewRecipeRepository(testDB.DB).GetRecipe(context.Background(), recipeID)
	if err != nil {
		t.Fatalf("failed to get recipe: %v", err)
	}
	if recipe.Title != "Original" {
		t.Errorf("expected the title to stay unchanged, got %q", recipe.Title)
	}
	assertRecipeTags(t, testDB, recipeID, "old")
}

func TestRecipeService_Update_DoesNotMixTagsWhenUpdatedConcurrently(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hash", false)
	service := newRecipeService(testDB.DB)

	for range 10 {
		recipeID := testDB.SeedRecipe(t, "Cake", "- flour", "Mix it", userID)
		testutil.RunConcurrently(4, func(i int) {
			title := fmt.Sprintf("set-%d", i)
			err := service.Update(context.Background(), domain.Actor{UserID: userID}, recipeID, testDraft(title, title+"-x", title+"-y"))
			if err != nil {
				t.Errorf("failed to update recipe: %v", err)
			}
		})

		recipe, err := NewRecipeRepository(testDB.DB).GetRecipe(context.Background(), recipeID)
		if err != nil {
			t.Fatalf("failed to get recipe: %v", err)
		}
		assertRecipeTags(t, testDB, recipeID, recipe.Title+"-x", recipe.Title+"-y")
	}
}

func TestRecipeRepository_AssignTag_AssignsTagOnceWhenRepeated(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hash", false)
	recipeID := testDB.SeedRecipe(t, "Cake", "- flour", "Mix it", userID)
	tagID := testDB.SeedTag(t, "dessert")
	repo := NewRecipeRepository(testDB.DB)

	for range 2 {
		if err := repo.AssignTag(context.Background(), recipeID, tagID); err != nil {
			t.Fatalf("failed to assign tag: %v", err)
		}
	}

	assertRecipeTags(t, testDB, recipeID, "dessert")
}

func TestRecipeRepository_UnassignTag_KeepsOtherTags(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hash", false)
	recipeID := testDB.SeedRecipe(t, "Cake", "- flour", "Mix it", userID)
	tagID := testDB.SeedTag(t, "dessert")
	testDB.SeedRecipeTag(t, recipeID, tagID)
	testDB.SeedRecipeTag(t, recipeID, testDB.SeedTag(t, "quick"))

	if err := NewRecipeRepository(testDB.DB).UnassignTag(context.Background(), recipeID, tagID); err != nil {
		t.Fatalf("failed to unassign tag: %v", err)
	}

	assertRecipeTags(t, testDB, recipeID, "quick")
}
