package postgres

import (
	"context"
	"testing"

	"github.com/mr-flannery/go-recipe-book/src/recipes"
	"github.com/mr-flannery/go-recipe-book/src/testutil"
)

func TestRecipeRepository_InsertComment_CreatesComment(t *testing.T) {

	testDB := testutil.GetTestDatabase(t)

	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hashedpassword", false)
	recipeID := testDB.SeedRecipe(t, "Test Recipe", "- flour", "Mix it", userID)
	repo := NewRecipeRepository(testDB.DB)

	comment := recipes.Comment{
		RecipeID:  recipeID,
		AuthorID:  userID,
		ContentMD: "This is a test comment",
	}

	saved, err := repo.InsertComment(context.Background(), comment)
	if err != nil {
		t.Fatalf("failed to save comment: %v", err)
	}
	if saved.ID == 0 || saved.ContentMD != comment.ContentMD || saved.AuthorID != userID || saved.RecipeID != recipeID {
		t.Errorf("expected the stored comment to be returned, got %+v", saved)
	}

	comments, _ := repo.GetComments(context.Background(), recipeID)
	if len(comments) != 1 {
		t.Errorf("expected 1 comment, got %d", len(comments))
	}
}

func TestRecipeRepository_GetComments_ReturnsCommentsForRecipe(t *testing.T) {

	testDB := testutil.GetTestDatabase(t)

	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hashedpassword", false)
	recipeID := testDB.SeedRecipe(t, "Test Recipe", "- flour", "Mix it", userID)
	testDB.SeedComment(t, recipeID, userID, "Comment 1")
	testDB.SeedComment(t, recipeID, userID, "Comment 2")
	repo := NewRecipeRepository(testDB.DB)

	comments, err := repo.GetComments(context.Background(), recipeID)
	if err != nil {
		t.Fatalf("failed to get comments: %v", err)
	}

	if len(comments) != 2 {
		t.Fatalf("expected 2 comments, got %d", len(comments))
	}

	if comments[0].AuthorUsername != "testuser" {
		t.Errorf("expected author 'testuser', got '%s'", comments[0].AuthorUsername)
	}
}

func TestRecipeRepository_GetComments_ReturnsEmptyForNoComments(t *testing.T) {

	testDB := testutil.GetTestDatabase(t)

	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hashedpassword", false)
	recipeID := testDB.SeedRecipe(t, "Test Recipe", "- flour", "Mix it", userID)
	repo := NewRecipeRepository(testDB.DB)

	comments, err := repo.GetComments(context.Background(), recipeID)
	if err != nil {
		t.Fatalf("failed to get comments: %v", err)
	}

	if len(comments) != 0 {
		t.Errorf("expected 0 comments, got %d", len(comments))
	}
}

func TestRecipeRepository_GetComment_ReturnsCommentWhenExists(t *testing.T) {

	testDB := testutil.GetTestDatabase(t)

	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hashedpassword", false)
	recipeID := testDB.SeedRecipe(t, "Test Recipe", "- flour", "Mix it", userID)
	commentID := testDB.SeedComment(t, recipeID, userID, "Test Comment")
	repo := NewRecipeRepository(testDB.DB)

	comment, err := repo.GetComment(context.Background(), commentID)
	if err != nil {
		t.Fatalf("failed to get comment by ID: %v", err)
	}

	if comment.ContentMD != "Test Comment" {
		t.Errorf("expected content 'Test Comment', got '%s'", comment.ContentMD)
	}
}

func TestRecipeRepository_GetComment_ReturnsErrorWhenNotFound(t *testing.T) {

	testDB := testutil.GetTestDatabase(t)

	repo := NewRecipeRepository(testDB.DB)

	_, err := repo.GetComment(context.Background(), 99999)
	if err == nil {
		t.Error("expected error for non-existent comment")
	}
}

func TestRecipeRepository_UpdateComment_ModifiesCommentContent(t *testing.T) {

	testDB := testutil.GetTestDatabase(t)

	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hashedpassword", false)
	recipeID := testDB.SeedRecipe(t, "Test Recipe", "- flour", "Mix it", userID)
	commentID := testDB.SeedComment(t, recipeID, userID, "Original content")
	repo := NewRecipeRepository(testDB.DB)

	_, err := repo.UpdateComment(context.Background(), recipes.Comment{ID: commentID, ContentMD: "Updated content"})
	if err != nil {
		t.Fatalf("failed to update comment: %v", err)
	}

	updated, _ := repo.GetComment(context.Background(), commentID)
	if updated.ContentMD != "Updated content" {
		t.Errorf("expected content 'Updated content', got '%s'", updated.ContentMD)
	}
}

func TestRecipeRepository_DeleteComment_RemovesComment(t *testing.T) {

	testDB := testutil.GetTestDatabase(t)

	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hashedpassword", false)
	recipeID := testDB.SeedRecipe(t, "Test Recipe", "- flour", "Mix it", userID)
	commentID := testDB.SeedComment(t, recipeID, userID, "To delete")
	repo := NewRecipeRepository(testDB.DB)

	err := repo.DeleteComment(context.Background(), commentID)
	if err != nil {
		t.Fatalf("failed to delete comment: %v", err)
	}

	_, err = repo.GetComment(context.Background(), commentID)
	if err == nil {
		t.Error("expected error after deleting comment")
	}
}
