package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/extraction"
	"github.com/mr-flannery/go-recipe-book/src/recipes"
	"github.com/mr-flannery/go-recipe-book/src/testutil"
)

func createExtractionJob(t *testing.T, testDB *testutil.TestDatabase, userID int) int {
	t.Helper()
	jobID, err := newExtractionService(NewExtractionRepository(testDB.DB)).SubmitWebsite(context.Background(), domain.Actor{UserID: userID}, "https://example.com")
	if err != nil {
		t.Fatalf("failed to create job: %v", err)
	}
	return jobID
}

func TestRecipeRepository_InsertRecipe_ReturnsErrJobHasRecipeWhenJobAlreadyHasRecipe(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hash", false)
	jobID := createExtractionJob(t, testDB, userID)
	repo := NewRecipeRepository(testDB.DB)
	recipe := recipes.Recipe{Title: "Cake", AuthorID: userID, ExtractionJobID: &jobID}

	if _, err := repo.InsertRecipe(context.Background(), recipe); err != nil {
		t.Fatalf("failed to save recipe: %v", err)
	}
	if _, err := repo.InsertRecipe(context.Background(), recipe); !errors.Is(err, recipes.ErrJobHasRecipe) {
		t.Errorf("expected ErrJobHasRecipe, got %v", err)
	}
}

func TestRecipeRepository_GetRecipeByExtractionJob_ReturnsErrNotFoundWhenJobHasNoRecipe(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hash", false)
	jobID := createExtractionJob(t, testDB, userID)

	if _, err := NewRecipeRepository(testDB.DB).GetRecipeByExtractionJob(context.Background(), jobID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("expected domain.ErrNotFound, got %v", err)
	}
}

func TestRecipeRepository_UpdateRecipe_KeepsExtractionJob(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hash", false)
	jobID := createExtractionJob(t, testDB, userID)
	repo := NewRecipeRepository(testDB.DB)
	recipeID, err := repo.InsertRecipe(context.Background(), recipes.Recipe{Title: "Cake", AuthorID: userID, ExtractionJobID: &jobID})
	if err != nil {
		t.Fatalf("failed to save recipe: %v", err)
	}

	if err := repo.UpdateRecipe(context.Background(), recipes.Recipe{ID: recipeID, Title: "Pie"}); err != nil {
		t.Fatalf("failed to update recipe: %v", err)
	}

	recipe, err := repo.GetRecipeByExtractionJob(context.Background(), jobID)
	if err != nil {
		t.Fatalf("expected the recipe to stay linked, got: %v", err)
	}
	if recipe.Title != "Pie" {
		t.Errorf("expected the updated recipe, got %q", recipe.Title)
	}
}

func TestExtractionRepository_GetJob_ReturnsCompletedJobWhenRecipeWasDeleted(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hash", false)
	jobID := createExtractionJob(t, testDB, userID)
	repo := NewRecipeRepository(testDB.DB)
	jobs := NewExtractionRepository(testDB.DB)
	recipeID, err := repo.InsertRecipe(context.Background(), recipes.Recipe{Title: "Cake", AuthorID: userID, ExtractionJobID: &jobID})
	if err != nil {
		t.Fatalf("failed to save recipe: %v", err)
	}
	setJobStateForTest(t, jobs, jobID, extraction.JobState{Status: extraction.JobStatusCompleted, UpdatedAt: time.Now()})

	if err := repo.DeleteRecipe(context.Background(), recipeID); err != nil {
		t.Fatalf("failed to delete recipe: %v", err)
	}

	job := getJob(t, jobs, jobID)
	if job.Status != "completed" || job.RecipeID != nil {
		t.Errorf("expected a completed job without a recipe, got status %q and recipe %v", job.Status, job.RecipeID)
	}
}
