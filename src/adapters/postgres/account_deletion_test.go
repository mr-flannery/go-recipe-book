package postgres

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/accounts"
	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/recipes"
	"github.com/mr-flannery/go-recipe-book/src/testutil"
)

func TestAccountRepository_DeleteUser_DeletesWhatBelongsToUser(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	ctx := context.Background()
	authorID := testDB.SeedUser(t, "author", "author@example.com", "hash", false)
	recipeID := testDB.SeedRecipe(t, "Soup", "water", "boil", authorID)

	userID := testDB.SeedUser(t, "todelete", "todelete@example.com", "hash", false)
	testDB.SeedSession(t, "session", userID, time.Now().Add(time.Hour))
	testDB.SeedPasswordResetToken(t, userID, "token", time.Now().Add(time.Hour), nil)
	testDB.SeedUserTag(t, userID, recipeID, "favorite")
	for _, statement := range []string{
		"INSERT INTO user_preferences (user_id) VALUES ($1)",
		"INSERT INTO api_keys (user_id, name, key_hash, key_prefix) VALUES ($1, 'key', 'hash', 'rb_')",
		fmt.Sprintf(`INSERT INTO recipe_proposals (recipe_id, proposer_id, status, base, proposed, image_change, message, answer, created_at)
			VALUES (%d, $1, 'open', '{}', '{}', 'kept', '', '', now())`, recipeID),
		"INSERT INTO extraction_jobs (user_id, job_type, status) VALUES ($1, 'website', 'pending')",
	} {
		if _, err := testDB.DB.Exec(statement, userID); err != nil {
			t.Fatalf("failed to seed: %v", err)
		}
	}

	if err := NewAccountRepository(testDB.DB).DeleteUser(ctx, userID); err != nil {
		t.Fatalf("failed to delete user: %v", err)
	}

	for _, table := range []string{"sessions", "password_reset_tokens", "user_tags", "user_preferences", "api_keys", "extraction_jobs", "recipe_proposals"} {
		if count := countRows(t, testDB, "SELECT COUNT(*) FROM "+table); count != 0 {
			t.Errorf("expected nothing to remain in %s, got %d rows", table, count)
		}
	}
	if count := countRows(t, testDB, "SELECT COUNT(*) FROM users WHERE id = $1", userID); count != 0 {
		t.Error("expected user to be deleted")
	}
}

func TestAccountService_DeleteUser_OrphansRecipesAndComments(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	ctx := context.Background()
	adminID := testDB.SeedUser(t, "admin", "admin@example.com", "hash", true)
	otherID := testDB.SeedUser(t, "other", "other@example.com", "hash", false)
	userID := testDB.SeedUser(t, "todelete", "todelete@example.com", "hash", false)
	recipeID := testDB.SeedRecipe(t, "Soup", "water", "boil", userID)
	otherRecipeID := testDB.SeedRecipe(t, "Cake", "flour", "bake", otherID)
	testDB.SeedComment(t, recipeID, otherID, "Tasty")
	testDB.SeedComment(t, otherRecipeID, userID, "Too dry")

	admin := domain.Actor{UserID: adminID, IsAdmin: true}
	accountService := &accounts.Service{Repo: NewAccountRepository(testDB.DB), Now: time.Now}
	if _, err := accountService.DeleteUser(ctx, admin, userID); err != nil {
		t.Fatalf("failed to delete user: %v", err)
	}
	if count := countRows(t, testDB, "SELECT COUNT(*) FROM users WHERE id = $1", userID); count != 0 {
		t.Error("expected user to be deleted")
	}

	service := recipes.NewService(NewRecipeRepository(testDB.DB), nil, nil, time.Now)
	orphaned, err := service.View(ctx, admin, recipeID, domain.English)
	if err != nil {
		t.Fatalf("failed to view orphaned recipe: %v", err)
	}
	if orphaned.Recipe.AuthorID != 0 || len(orphaned.Comments) != 1 || orphaned.Comments[0].AuthorID != otherID {
		t.Errorf("expected only the recipe to lose its author, got %+v", orphaned)
	}
	kept, err := service.View(ctx, admin, otherRecipeID, domain.English)
	if err != nil {
		t.Fatalf("failed to view recipe with orphaned comment: %v", err)
	}
	if kept.Recipe.AuthorID != otherID || len(kept.Comments) != 1 || !kept.Comments[0].IsOrphaned() || kept.Comments[0].ContentMD != "Too dry" {
		t.Errorf("expected only the comment to lose its author, got %+v", kept)
	}

	list, err := service.List(ctx, admin, recipes.Filter{AuthorID: adminID})
	if err != nil {
		t.Fatalf("failed to list the admin's recipes: %v", err)
	}
	if list.Total != 1 || len(list.Recipes) != 1 || list.Recipes[0].ID != recipeID {
		t.Errorf("expected the orphaned recipe among the admin's own, got %+v", list)
	}
	if _, err := service.Delete(ctx, admin, recipeID); err != nil {
		t.Errorf("expected the admin to be able to delete the orphaned recipe, got %v", err)
	}
}

func TestRecipeService_Delete_DeletesOnlyCommentsOnTheRecipe(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	authorID := testDB.SeedUser(t, "author", "author@example.com", "hash", false)
	otherID := testDB.SeedUser(t, "other", "other@example.com", "hash", false)
	recipeID := testDB.SeedRecipe(t, "Soup", "water", "boil", authorID)
	keptRecipeID := testDB.SeedRecipe(t, "Cake", "flour", "bake", authorID)
	testDB.SeedComment(t, recipeID, authorID, "Tasty")
	testDB.SeedComment(t, recipeID, otherID, "Salty")
	testDB.SeedComment(t, keptRecipeID, otherID, "Sweet")
	service := recipes.NewService(NewRecipeRepository(testDB.DB), nil, nil, time.Now)

	if _, err := service.Delete(context.Background(), domain.Actor{UserID: authorID}, recipeID); err != nil {
		t.Fatalf("failed to delete recipe: %v", err)
	}
	if count := countRows(t, testDB, "SELECT COUNT(*) FROM recipes WHERE id = $1", recipeID); count != 0 {
		t.Error("expected the recipe to be deleted")
	}
	if count := countRows(t, testDB, "SELECT COUNT(*) FROM comments WHERE recipe_id = $1", keptRecipeID); count != 1 {
		t.Errorf("expected the comment on the other recipe to remain, got %d", count)
	}
	if count := countRows(t, testDB, "SELECT COUNT(*) FROM comments"); count != 1 {
		t.Errorf("expected the recipe's comments to be deleted, got %d in total", count)
	}
}
