package postgres

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/mr-flannery/go-recipe-book/src/models"
	"github.com/mr-flannery/go-recipe-book/src/store"
	"github.com/mr-flannery/go-recipe-book/src/testutil"
)

func createExtractionJob(t *testing.T, testDB *testutil.TestDatabase, userID int) int {
	t.Helper()
	url := "https://example.com"
	jobID, err := NewExtractionJobStore(testDB.DB).Create(context.Background(), userID, "website", &url, nil)
	if err != nil {
		t.Fatalf("failed to create job: %v", err)
	}
	return jobID
}

func TestRecipeStore_Save_ReturnsErrJobHasRecipeWhenJobAlreadyHasRecipe(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hash", false)
	jobID := createExtractionJob(t, testDB, userID)
	recipeStore := NewRecipeStore(testDB.DB)
	recipe := models.Recipe{Title: "Cake", AuthorID: userID, ExtractionJobID: &jobID}

	if _, err := recipeStore.Save(context.Background(), recipe, nil); err != nil {
		t.Fatalf("failed to save recipe: %v", err)
	}
	if _, err := recipeStore.Save(context.Background(), recipe, nil); !errors.Is(err, store.ErrJobHasRecipe) {
		t.Errorf("expected ErrJobHasRecipe, got %v", err)
	}
}

func TestRecipeStore_GetByExtractionJobID_ReturnsErrNoRowsWhenJobHasNoRecipe(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hash", false)
	jobID := createExtractionJob(t, testDB, userID)

	if _, err := NewRecipeStore(testDB.DB).GetByExtractionJobID(context.Background(), jobID); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("expected sql.ErrNoRows, got %v", err)
	}
}

func TestRecipeStore_Update_KeepsExtractionJob(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hash", false)
	jobID := createExtractionJob(t, testDB, userID)
	recipeStore := NewRecipeStore(testDB.DB)
	recipeID, err := recipeStore.Save(context.Background(), models.Recipe{Title: "Cake", AuthorID: userID, ExtractionJobID: &jobID}, nil)
	if err != nil {
		t.Fatalf("failed to save recipe: %v", err)
	}

	if err := recipeStore.Update(context.Background(), models.Recipe{ID: recipeID, Title: "Pie"}, nil); err != nil {
		t.Fatalf("failed to update recipe: %v", err)
	}

	recipe, err := recipeStore.GetByExtractionJobID(context.Background(), jobID)
	if err != nil {
		t.Fatalf("expected the recipe to stay linked, got: %v", err)
	}
	if recipe.Title != "Pie" {
		t.Errorf("expected the updated recipe, got %q", recipe.Title)
	}
}

func TestExtractionJobStore_GetByID_ReturnsCompletedJobWhenRecipeWasDeleted(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hash", false)
	jobID := createExtractionJob(t, testDB, userID)
	recipeStore := NewRecipeStore(testDB.DB)
	jobStore := NewExtractionJobStore(testDB.DB)
	recipeID, err := recipeStore.Save(context.Background(), models.Recipe{Title: "Cake", AuthorID: userID, ExtractionJobID: &jobID}, nil)
	if err != nil {
		t.Fatalf("failed to save recipe: %v", err)
	}
	if err := jobStore.MarkCompleted(context.Background(), jobID); err != nil {
		t.Fatalf("failed to complete job: %v", err)
	}

	if err := recipeStore.Delete(context.Background(), itoa(recipeID)); err != nil {
		t.Fatalf("failed to delete recipe: %v", err)
	}

	job, err := jobStore.GetByID(context.Background(), jobID)
	if err != nil || job == nil {
		t.Fatalf("failed to load job: %v", err)
	}
	if job.Status != "completed" || job.RecipeID != nil {
		t.Errorf("expected a completed job without a recipe, got status %q and recipe %v", job.Status, job.RecipeID)
	}
}
