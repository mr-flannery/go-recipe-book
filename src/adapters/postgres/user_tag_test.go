package postgres

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"testing"

	"github.com/mr-flannery/go-recipe-book/src/testutil"
)

func TestRecipeRepository_GetOrCreateUserTag_CreatesNewUserTag(t *testing.T) {

	testDB := testutil.GetTestDatabase(t)

	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hashedpassword", false)
	recipeID := testDB.SeedRecipe(t, "Test Recipe", "- flour", "Mix it", userID)
	repo := NewRecipeRepository(testDB.DB)

	tag, err := repo.GetOrCreateUserTag(context.Background(), userID, recipeID, "favorite")
	if err != nil {
		t.Fatalf("failed to create user tag: %v", err)
	}

	if tag.Name != "favorite" {
		t.Errorf("expected tag name 'favorite', got '%s'", tag.Name)
	}
	if tag.UserID != userID {
		t.Errorf("expected user ID %d, got %d", userID, tag.UserID)
	}
	if tag.RecipeID != recipeID {
		t.Errorf("expected recipe ID %d, got %d", recipeID, tag.RecipeID)
	}
}

func TestRecipeRepository_GetOrCreateUserTag_ReturnsExistingUserTag(t *testing.T) {

	testDB := testutil.GetTestDatabase(t)

	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hashedpassword", false)
	recipeID := testDB.SeedRecipe(t, "Test Recipe", "- flour", "Mix it", userID)
	existingTagID := testDB.SeedUserTag(t, userID, recipeID, "favorite")
	repo := NewRecipeRepository(testDB.DB)

	tag, err := repo.GetOrCreateUserTag(context.Background(), userID, recipeID, "favorite")
	if err != nil {
		t.Fatalf("failed to get existing user tag: %v", err)
	}

	if tag.ID != existingTagID {
		t.Errorf("expected existing tag ID %d, got %d", existingTagID, tag.ID)
	}
}

func TestRecipeRepository_GetOrCreateUserTag_ReturnsSameTagWhenCreatedConcurrently(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hashedpassword", false)
	recipeID := testDB.SeedRecipe(t, "Test Recipe", "- flour", "Mix it", userID)
	repo := NewRecipeRepository(testDB.DB)

	for round := range 5 {
		name := fmt.Sprintf("tag-%d", round)
		ids := make([]int, 8)
		var wg sync.WaitGroup
		for i := range ids {
			wg.Go(func() {
				tag, err := repo.GetOrCreateUserTag(context.Background(), userID, recipeID, name)
				if err != nil {
					t.Errorf("failed to get or create user tag: %v", err)
				}
				ids[i] = tag.ID
			})
		}
		wg.Wait()

		if len(slices.Compact(ids)) != 1 {
			t.Errorf("expected the same tag ID for all callers, got %v", ids)
		}
		tagsMap, err := repo.GetUserTags(context.Background(), userID, recipeID)
		tags := tagsMap[recipeID]
		if err != nil {
			t.Fatalf("failed to get user tags: %v", err)
		}
		if len(tags) != round+1 {
			t.Errorf("expected %d stored tags, got %d", round+1, len(tags))
		}
	}
}

func TestRecipeRepository_SearchUserTags_FindsMatchingTags(t *testing.T) {

	testDB := testutil.GetTestDatabase(t)

	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hashedpassword", false)
	recipeID := testDB.SeedRecipe(t, "Test Recipe", "- flour", "Mix it", userID)
	testDB.SeedUserTag(t, userID, recipeID, "favorite")
	testDB.SeedUserTag(t, userID, recipeID, "fast")
	testDB.SeedUserTag(t, userID, recipeID, "healthy")
	repo := NewRecipeRepository(testDB.DB)

	tags, err := repo.SearchUserTags(context.Background(), userID, "fa", 10)
	if err != nil {
		t.Fatalf("failed to search user tags: %v", err)
	}

	if len(tags) != 2 {
		t.Errorf("expected 2 matching tags (favorite, fast), got %d", len(tags))
	}
}

func TestRecipeRepository_SearchUserTags_ReturnsDistinctTags(t *testing.T) {

	testDB := testutil.GetTestDatabase(t)

	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hashedpassword", false)
	recipe1ID := testDB.SeedRecipe(t, "Recipe 1", "- flour", "Mix it", userID)
	recipe2ID := testDB.SeedRecipe(t, "Recipe 2", "- sugar", "Stir it", userID)
	testDB.SeedUserTag(t, userID, recipe1ID, "favorite")
	testDB.SeedUserTag(t, userID, recipe2ID, "favorite")
	repo := NewRecipeRepository(testDB.DB)

	tags, err := repo.SearchUserTags(context.Background(), userID, "fav", 10)
	if err != nil {
		t.Fatalf("failed to search user tags: %v", err)
	}

	if len(tags) != 1 {
		t.Errorf("expected 1 distinct tag, got %d", len(tags))
	}
}

func TestRecipeRepository_GetUserTags_ReturnsUserTagsForRecipe(t *testing.T) {

	testDB := testutil.GetTestDatabase(t)

	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hashedpassword", false)
	recipeID := testDB.SeedRecipe(t, "Test Recipe", "- flour", "Mix it", userID)
	testDB.SeedUserTag(t, userID, recipeID, "favorite")
	testDB.SeedUserTag(t, userID, recipeID, "to-try")
	repo := NewRecipeRepository(testDB.DB)

	tagsMap, err := repo.GetUserTags(context.Background(), userID, recipeID)
	tags := tagsMap[recipeID]
	if err != nil {
		t.Fatalf("failed to get user tags: %v", err)
	}

	if len(tags) != 2 {
		t.Errorf("expected 2 tags, got %d", len(tags))
	}
}

func TestRecipeRepository_GetUserTags_ReturnsOnlyUserOwnTags(t *testing.T) {

	testDB := testutil.GetTestDatabase(t)

	user1ID := testDB.SeedUser(t, "user1", "user1@example.com", "hashedpassword", false)
	user2ID := testDB.SeedUser(t, "user2", "user2@example.com", "hashedpassword", false)
	recipeID := testDB.SeedRecipe(t, "Test Recipe", "- flour", "Mix it", user1ID)
	testDB.SeedUserTag(t, user1ID, recipeID, "user1-tag")
	testDB.SeedUserTag(t, user2ID, recipeID, "user2-tag")
	repo := NewRecipeRepository(testDB.DB)

	tagsMap, err := repo.GetUserTags(context.Background(), user1ID, recipeID)
	tags := tagsMap[recipeID]
	if err != nil {
		t.Fatalf("failed to get user tags: %v", err)
	}

	if len(tags) != 1 {
		t.Errorf("expected 1 tag (only user1's), got %d", len(tags))
	}
	if tags[0].Name != "user1-tag" {
		t.Errorf("expected 'user1-tag', got '%s'", tags[0].Name)
	}
}

func TestRecipeRepository_GetUserTags_ReturnsTagsForMultipleRecipes(t *testing.T) {

	testDB := testutil.GetTestDatabase(t)

	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hashedpassword", false)
	recipe1ID := testDB.SeedRecipe(t, "Recipe 1", "- flour", "Mix it", userID)
	recipe2ID := testDB.SeedRecipe(t, "Recipe 2", "- sugar", "Stir it", userID)
	testDB.SeedUserTag(t, userID, recipe1ID, "favorite")
	testDB.SeedUserTag(t, userID, recipe2ID, "to-try")
	repo := NewRecipeRepository(testDB.DB)

	tagsMap, err := repo.GetUserTags(context.Background(), userID, recipe1ID, recipe2ID)
	if err != nil {
		t.Fatalf("failed to get user tags for recipes: %v", err)
	}

	if len(tagsMap[recipe1ID]) != 1 {
		t.Errorf("expected 1 tag for recipe 1, got %d", len(tagsMap[recipe1ID]))
	}
	if len(tagsMap[recipe2ID]) != 1 {
		t.Errorf("expected 1 tag for recipe 2, got %d", len(tagsMap[recipe2ID]))
	}
}

func TestRecipeRepository_GetUserTags_ReturnsEmptyMapForEmptyInput(t *testing.T) {

	testDB := testutil.GetTestDatabase(t)

	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hashedpassword", false)
	repo := NewRecipeRepository(testDB.DB)

	tagsMap, err := repo.GetUserTags(context.Background(), userID)
	if err != nil {
		t.Fatalf("failed to get user tags for empty recipes: %v", err)
	}

	if len(tagsMap) != 0 {
		t.Errorf("expected empty map, got %d entries", len(tagsMap))
	}
}

func TestRecipeRepository_DeleteUserTag_RemovesUserTag(t *testing.T) {

	testDB := testutil.GetTestDatabase(t)

	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hashedpassword", false)
	recipeID := testDB.SeedRecipe(t, "Test Recipe", "- flour", "Mix it", userID)
	tagID := testDB.SeedUserTag(t, userID, recipeID, "to-remove")
	repo := NewRecipeRepository(testDB.DB)

	err := repo.DeleteUserTag(context.Background(), userID, tagID)
	if err != nil {
		t.Fatalf("failed to remove user tag: %v", err)
	}

	tagsMap, _ := repo.GetUserTags(context.Background(), userID, recipeID)
	tags := tagsMap[recipeID]
	if len(tags) != 0 {
		t.Errorf("expected 0 tags after removal, got %d", len(tags))
	}
}

func TestRecipeRepository_DeleteUserTag_DoesNotRemoveOtherUserTags(t *testing.T) {

	testDB := testutil.GetTestDatabase(t)

	user1ID := testDB.SeedUser(t, "user1", "user1@example.com", "hashedpassword", false)
	user2ID := testDB.SeedUser(t, "user2", "user2@example.com", "hashedpassword", false)
	recipeID := testDB.SeedRecipe(t, "Test Recipe", "- flour", "Mix it", user1ID)
	tagID := testDB.SeedUserTag(t, user1ID, recipeID, "user1-tag")
	repo := NewRecipeRepository(testDB.DB)

	err := repo.DeleteUserTag(context.Background(), user2ID, tagID)
	if err != nil {
		t.Fatalf("failed to remove user tag: %v", err)
	}

	tagsMap, _ := repo.GetUserTags(context.Background(), user1ID, recipeID)
	tags := tagsMap[recipeID]
	if len(tags) != 1 {
		t.Errorf("expected user1's tag to still exist, got %d tags", len(tags))
	}
}
