package postgres

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/mr-flannery/go-recipe-book/src/testutil"
)

func TestRecipeRepository_GetOrCreateTag_CreatesNewTag(t *testing.T) {

	testDB := testutil.GetTestDatabase(t)

	repo := NewRecipeRepository(testDB.DB)

	tag, err := repo.GetOrCreateTag(context.Background(), "dessert")
	if err != nil {
		t.Fatalf("failed to create tag: %v", err)
	}

	if tag.Name != "dessert" {
		t.Errorf("expected tag name 'dessert', got '%s'", tag.Name)
	}
	if tag.ID == 0 {
		t.Error("expected non-zero tag ID")
	}
}

func TestRecipeRepository_GetOrCreateTag_ReturnsExistingTag(t *testing.T) {

	testDB := testutil.GetTestDatabase(t)

	existingTagID := testDB.SeedTag(t, "dessert")
	repo := NewRecipeRepository(testDB.DB)

	tag, err := repo.GetOrCreateTag(context.Background(), "dessert")
	if err != nil {
		t.Fatalf("failed to get existing tag: %v", err)
	}

	if tag.ID != existingTagID {
		t.Errorf("expected existing tag ID %d, got %d", existingTagID, tag.ID)
	}
}

func TestRecipeRepository_SearchTags_FindsMatchingTags(t *testing.T) {

	testDB := testutil.GetTestDatabase(t)

	testDB.SeedTag(t, "dessert")
	testDB.SeedTag(t, "desert")
	testDB.SeedTag(t, "main course")
	repo := NewRecipeRepository(testDB.DB)

	tags, err := repo.SearchTags(context.Background(), "des", 10)
	if err != nil {
		t.Fatalf("failed to search tags: %v", err)
	}

	if len(tags) != 2 {
		t.Errorf("expected 2 matching tags, got %d", len(tags))
	}
}

func TestRecipeRepository_SearchTags_ReturnsEmptyForNoMatches(t *testing.T) {

	testDB := testutil.GetTestDatabase(t)

	testDB.SeedTag(t, "dessert")
	repo := NewRecipeRepository(testDB.DB)

	tags, err := repo.SearchTags(context.Background(), "xyz", 10)
	if err != nil {
		t.Fatalf("failed to search tags: %v", err)
	}

	if len(tags) != 0 {
		t.Errorf("expected 0 matching tags, got %d", len(tags))
	}
}

func TestRecipeRepository_GetTags_ReturnsTagsForRecipe(t *testing.T) {

	testDB := testutil.GetTestDatabase(t)

	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hashedpassword", false)
	recipeID := testDB.SeedRecipe(t, "Test Recipe", "- flour", "Mix it", userID)
	tagID1 := testDB.SeedTag(t, "dessert")
	tagID2 := testDB.SeedTag(t, "chocolate")
	testDB.SeedRecipeTag(t, recipeID, tagID1)
	testDB.SeedRecipeTag(t, recipeID, tagID2)
	repo := NewRecipeRepository(testDB.DB)

	tagsMap, err := repo.GetTags(context.Background(), recipeID)
	if err != nil {
		t.Fatalf("failed to get tags by recipe ID: %v", err)
	}

	if tags := tagsMap[recipeID]; len(tags) != 2 {
		t.Errorf("expected 2 tags, got %d", len(tags))
	}
}

func TestRecipeRepository_GetTags_ReturnsTagsForMultipleRecipes(t *testing.T) {

	testDB := testutil.GetTestDatabase(t)

	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hashedpassword", false)
	recipe1ID := testDB.SeedRecipe(t, "Recipe 1", "- flour", "Mix it", userID)
	recipe2ID := testDB.SeedRecipe(t, "Recipe 2", "- sugar", "Stir it", userID)
	tagID1 := testDB.SeedTag(t, "dessert")
	tagID2 := testDB.SeedTag(t, "main")
	testDB.SeedRecipeTag(t, recipe1ID, tagID1)
	testDB.SeedRecipeTag(t, recipe2ID, tagID2)
	repo := NewRecipeRepository(testDB.DB)

	tagsMap, err := repo.GetTags(context.Background(), recipe1ID, recipe2ID)
	if err != nil {
		t.Fatalf("failed to get tags for recipes: %v", err)
	}

	if len(tagsMap[recipe1ID]) != 1 {
		t.Errorf("expected 1 tag for recipe 1, got %d", len(tagsMap[recipe1ID]))
	}
	if len(tagsMap[recipe2ID]) != 1 {
		t.Errorf("expected 1 tag for recipe 2, got %d", len(tagsMap[recipe2ID]))
	}
}

func TestRecipeRepository_GetTags_ReturnsEmptyMapForEmptyInput(t *testing.T) {

	testDB := testutil.GetTestDatabase(t)

	repo := NewRecipeRepository(testDB.DB)

	tagsMap, err := repo.GetTags(context.Background())
	if err != nil {
		t.Fatalf("failed to get tags for empty recipes: %v", err)
	}

	if len(tagsMap) != 0 {
		t.Errorf("expected empty map, got %d entries", len(tagsMap))
	}
}

func TestRecipeRepository_GetOrCreateTag_ReturnsSameTagWhenCreatedConcurrently(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	repo := NewRecipeRepository(testDB.DB)

	for round := range 5 {
		name := fmt.Sprintf("tag-%d", round)
		ids := make([]int, 8)
		testutil.RunConcurrently(len(ids), func(i int) {
			tag, err := repo.GetOrCreateTag(context.Background(), name)
			if err != nil {
				t.Errorf("failed to get or create tag: %v", err)
			}
			ids[i] = tag.ID
		})
		if len(slices.Compact(ids)) != 1 {
			t.Errorf("expected the same tag ID for all callers, got %v", ids)
		}
	}
}
