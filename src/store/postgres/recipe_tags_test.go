package postgres

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/mr-flannery/go-recipe-book/src/models"
	"github.com/mr-flannery/go-recipe-book/src/testutil"
)

const missingTagID = -1

func assertRecipeTags(t *testing.T, testDB *testutil.TestDatabase, recipeID int, want ...string) {
	t.Helper()
	tags, err := NewTagStore(testDB.DB).GetByRecipeID(context.Background(), recipeID)
	if err != nil {
		t.Fatalf("failed to get tags: %v", err)
	}
	var got []string
	for _, tag := range tags {
		got = append(got, tag.Name)
	}
	if !slices.Equal(got, want) {
		t.Errorf("expected tags %v, got %v", want, got)
	}
}

func TestRecipeStore_Save_AssignsTags(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hash", false)
	tags := []models.Tag{{ID: testDB.SeedTag(t, "dessert")}, {ID: testDB.SeedTag(t, "quick")}}

	id, err := NewRecipeStore(testDB.DB).Save(context.Background(), models.Recipe{Title: "Cake", AuthorID: userID}, tags)
	if err != nil {
		t.Fatalf("failed to save recipe: %v", err)
	}

	assertRecipeTags(t, testDB, id, "dessert", "quick")
}

func TestRecipeStore_Save_SavesNothingWhenTagAssignmentFails(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hash", false)
	store := NewRecipeStore(testDB.DB)

	_, err := store.Save(context.Background(), models.Recipe{Title: "Cake", AuthorID: userID}, []models.Tag{{ID: missingTagID}})
	if err == nil {
		t.Fatal("expected an error for a tag that does not exist")
	}

	recipes, err := store.GetAll(context.Background())
	if err != nil {
		t.Fatalf("failed to get recipes: %v", err)
	}
	if len(recipes) != 0 {
		t.Errorf("expected no recipe to be saved, got %d", len(recipes))
	}
}

func TestRecipeStore_Update_ReplacesAllTags(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hash", false)
	recipeID := testDB.SeedRecipe(t, "Cake", "- flour", "Mix it", userID)
	testDB.SeedRecipeTag(t, recipeID, testDB.SeedTag(t, "old"))

	err := NewRecipeStore(testDB.DB).Update(context.Background(), models.Recipe{ID: recipeID, Title: "Cake"}, []models.Tag{{ID: testDB.SeedTag(t, "new")}})
	if err != nil {
		t.Fatalf("failed to update recipe: %v", err)
	}

	assertRecipeTags(t, testDB, recipeID, "new")
}

func TestRecipeStore_Update_ChangesNothingWhenTagAssignmentFails(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hash", false)
	recipeID := testDB.SeedRecipe(t, "Original", "- flour", "Mix it", userID)
	testDB.SeedRecipeTag(t, recipeID, testDB.SeedTag(t, "old"))
	store := NewRecipeStore(testDB.DB)

	err := store.Update(context.Background(), models.Recipe{ID: recipeID, Title: "Changed"}, []models.Tag{{ID: missingTagID}})
	if err == nil {
		t.Fatal("expected an error for a tag that does not exist")
	}

	recipe, err := store.GetByID(context.Background(), itoa(recipeID))
	if err != nil {
		t.Fatalf("failed to get recipe: %v", err)
	}
	if recipe.Title != "Original" {
		t.Errorf("expected the title to stay unchanged, got %q", recipe.Title)
	}
	assertRecipeTags(t, testDB, recipeID, "old")
}

func TestRecipeStore_Update_DoesNotMixTagsWhenUpdatedConcurrently(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hash", false)
	store := NewRecipeStore(testDB.DB)
	tagSets := make([][]models.Tag, 4)
	for i := range tagSets {
		for _, name := range []string{"x", "y"} {
			tagSets[i] = append(tagSets[i], models.Tag{ID: testDB.SeedTag(t, fmt.Sprintf("set-%d-%s", i, name))})
		}
	}

	for range 10 {
		recipeID := testDB.SeedRecipe(t, "Cake", "- flour", "Mix it", userID)
		testutil.RunConcurrently(len(tagSets), func(i int) {
			err := store.Update(context.Background(), models.Recipe{ID: recipeID, Title: fmt.Sprintf("set-%d", i)}, tagSets[i])
			if err != nil {
				t.Errorf("failed to update recipe: %v", err)
			}
		})

		recipe, err := store.GetByID(context.Background(), itoa(recipeID))
		if err != nil {
			t.Fatalf("failed to get recipe: %v", err)
		}
		assertRecipeTags(t, testDB, recipeID, recipe.Title+"-x", recipe.Title+"-y")
	}
}

func TestRecipeStore_AssignTag_AssignsTagOnceWhenRepeated(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hash", false)
	recipeID := testDB.SeedRecipe(t, "Cake", "- flour", "Mix it", userID)
	tagID := testDB.SeedTag(t, "dessert")
	store := NewRecipeStore(testDB.DB)

	for range 2 {
		if err := store.AssignTag(context.Background(), recipeID, tagID); err != nil {
			t.Fatalf("failed to assign tag: %v", err)
		}
	}

	assertRecipeTags(t, testDB, recipeID, "dessert")
}

func TestRecipeStore_UnassignTag_KeepsOtherTags(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hash", false)
	recipeID := testDB.SeedRecipe(t, "Cake", "- flour", "Mix it", userID)
	tagID := testDB.SeedTag(t, "dessert")
	testDB.SeedRecipeTag(t, recipeID, tagID)
	testDB.SeedRecipeTag(t, recipeID, testDB.SeedTag(t, "quick"))

	if err := NewRecipeStore(testDB.DB).UnassignTag(context.Background(), recipeID, tagID); err != nil {
		t.Fatalf("failed to unassign tag: %v", err)
	}

	assertRecipeTags(t, testDB, recipeID, "quick")
}
