package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/recipes"
	"github.com/mr-flannery/go-recipe-book/src/testutil"
)

func seedTranslatedRecipe(t *testing.T) (*RecipeRepository, recipes.Translation) {
	t.Helper()
	testDB := testutil.GetTestDatabase(t)
	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hash", false)
	recipeID := testDB.SeedRecipe(t, "Potato soup", "- potatoes", "Boil the potatoes", userID)
	testDB.SeedRecipe(t, "Cake", "- flour", "Bake", userID)
	repo := NewRecipeRepository(testDB.DB)
	translation := recipes.Translation{
		RecipeID: recipeID, Language: domain.German, SourceFingerprint: "abc", UpdatedAt: time.Now().UTC().Truncate(time.Microsecond),
		Texts: recipes.Texts{Title: "Kartoffelsuppe", Description: "Lecker", IngredientsMD: "- Kartoffeln\n- Wasser", InstructionsMD: "Kartoffeln kochen"},
	}
	if err := repo.SaveTranslation(context.Background(), translation); err != nil {
		t.Fatalf("failed to save translation: %v", err)
	}
	return repo, translation
}

func TestRecipeRepository_SaveTranslation_ReplacesEarlierOne(t *testing.T) {
	repo, translation := seedTranslatedRecipe(t)
	ctx := context.Background()
	translation.Title, translation.IsEdited = "Suppe", true
	if err := repo.SaveTranslation(ctx, translation); err != nil {
		t.Fatal(err)
	}
	saved, err := repo.GetTranslations(ctx, translation.RecipeID)
	if err != nil || len(saved) != 1 {
		t.Fatalf("expected one translation, got %v, %v", saved, err)
	}
	saved[0].UpdatedAt = saved[0].UpdatedAt.UTC()
	if saved[0] != translation {
		t.Errorf("expected %+v, got %+v", translation, saved[0])
	}

	recipe, _ := repo.GetRecipe(ctx, translation.RecipeID)
	exported, err := repo.GetEditedTranslationsByAuthor(ctx, recipe.AuthorID)
	if err != nil || len(exported) != 1 {
		t.Errorf("expected the edited translation, got %v, %v", exported, err)
	}
}

func TestRecipeRepository_ListRecipes_UsesTranslationsOfLanguage(t *testing.T) {
	repo, translation := seedTranslatedRecipe(t)
	for language, want := range map[domain.Language]string{domain.German: "Kartoffelsuppe", domain.English: "Potato soup", "": "Potato soup"} {
		items, err := repo.ListRecipes(context.Background(), recipes.Filter{Language: language})
		if err != nil || len(items) != 2 {
			t.Fatalf("expected both recipes, got %v, %v", items, err)
		}
		for _, item := range items {
			if item.ID == translation.RecipeID && item.Title != want {
				t.Errorf("%q: expected %q, got %q", language, want, item.Title)
			}
			if item.ID == translation.RecipeID && language == domain.German && (item.Summary() != "Kartoffeln kochen" || item.IngredientCount() != 2) {
				t.Errorf("expected translated texts, got %+v", item)
			}
		}
	}
}

func TestRecipeRepository_Search_FindsOriginalAndTranslation(t *testing.T) {
	repo, translation := seedTranslatedRecipe(t)
	for _, search := range []string{"potato", "kartoffel", "wasser"} {
		filter := recipes.Filter{Search: search, Language: domain.English, PageSize: 10, Page: 1}
		items, err := repo.ListRecipes(context.Background(), filter)
		if err != nil || len(items) != 1 || items[0].ID != translation.RecipeID {
			t.Errorf("%s: expected the soup, got %v, %v", search, items, err)
		}
		if count, err := repo.CountRecipes(context.Background(), filter); err != nil || count != 1 {
			t.Errorf("%s: expected 1, got %d, %v", search, count, err)
		}
	}
}

func TestRecipeRepository_DeleteRecipe_DeletesTranslationsAndJobs(t *testing.T) {
	repo, translation := seedTranslatedRecipe(t)
	ctx := context.Background()
	if err := repo.SaveTranslationJob(ctx, recipes.TranslationJob{RecipeID: translation.RecipeID, Language: domain.German, Status: recipes.TranslationJobPending}); err != nil {
		t.Fatal(err)
	}
	if err := repo.DeleteRecipe(ctx, translation.RecipeID); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.ClaimTranslationJob(ctx, time.Now(), time.Now()); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("expected no job, got %v", err)
	}
}

func TestRecipeRepository_Language_IsStoredAndCanBeCleared(t *testing.T) {
	repo, translation := seedTranslatedRecipe(t)
	ctx := context.Background()
	recipe, err := repo.GetRecipe(ctx, translation.RecipeID)
	if err != nil || recipe.Language != "" {
		t.Fatalf("expected no language, got %q, %v", recipe.Language, err)
	}
	for _, language := range []domain.Language{recipes.OtherLanguage, ""} {
		recipe.Language = language
		if err := repo.UpdateRecipe(ctx, recipe); err != nil {
			t.Fatal(err)
		}
		if saved, _ := repo.GetRecipe(ctx, recipe.ID); saved.Language != language {
			t.Errorf("expected %q, got %q", language, saved.Language)
		}
	}
	if err := repo.SetRecipeLanguage(ctx, recipe.ID, domain.German); err != nil {
		t.Fatal(err)
	}
	if saved, _ := repo.GetRecipe(ctx, recipe.ID); saved.Language != domain.German {
		t.Errorf("expected German, got %q", saved.Language)
	}
}

func TestRecipeRepository_ClaimTranslationJob_ReturnsOnlyJobsThatAreDue(t *testing.T) {
	repo, translation := seedTranslatedRecipe(t)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Microsecond)
	staleBefore := now.Add(-time.Hour)
	before, after := now.Add(-time.Minute), now.Add(time.Minute)
	tests := map[string]struct {
		job   recipes.TranslationJob
		isDue bool
	}{
		"pending":           {recipes.TranslationJob{Status: recipes.TranslationJobPending, UpdatedAt: now}, true},
		"retry is due":      {recipes.TranslationJob{Status: recipes.TranslationJobPending, UpdatedAt: now, RetryAfter: &before}, true},
		"waiting for retry": {recipes.TranslationJob{Status: recipes.TranslationJobPending, UpdatedAt: now, RetryAfter: &after}, false},
		"processing":        {recipes.TranslationJob{Status: recipes.TranslationJobProcessing, UpdatedAt: before}, false},
		"interrupted":       {recipes.TranslationJob{Status: recipes.TranslationJobProcessing, UpdatedAt: staleBefore.Add(-time.Second)}, true},
		"failed":            {recipes.TranslationJob{Status: recipes.TranslationJobFailed, UpdatedAt: staleBefore.Add(-time.Second)}, false},
		"completed":         {recipes.TranslationJob{Status: recipes.TranslationJobCompleted, UpdatedAt: staleBefore.Add(-time.Second)}, false},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			tt.job.RecipeID, tt.job.Language, tt.job.AttemptCount = translation.RecipeID, domain.German, 1
			if err := repo.SaveTranslationJob(ctx, tt.job); err != nil {
				t.Fatal(err)
			}
			claimed, err := repo.ClaimTranslationJob(ctx, now, staleBefore)
			if !tt.isDue {
				if !errors.Is(err, domain.ErrNotFound) {
					t.Errorf("expected ErrNotFound, got %+v, %v", claimed, err)
				}
				return
			}
			if err != nil || claimed.Status != recipes.TranslationJobProcessing || claimed.AttemptCount != 2 || claimed.RetryAfter != nil {
				t.Errorf("unexpected claim %+v, %v", claimed, err)
			}
		})
	}
}

func TestRecipeRepository_ClaimedTranslationJob_IsOnlyChangedWhenItWasNotReplaced(t *testing.T) {
	repo, translation := seedTranslatedRecipe(t)
	ctx := context.Background()
	now := time.Now()
	job := recipes.TranslationJob{RecipeID: translation.RecipeID, Language: domain.German, Status: recipes.TranslationJobPending, UpdatedAt: now}
	claim := func() recipes.TranslationJob {
		t.Helper()
		if err := repo.SaveTranslationJob(ctx, job); err != nil {
			t.Fatal(err)
		}
		claimed, err := repo.ClaimTranslationJob(ctx, now, now)
		if err != nil {
			t.Fatal(err)
		}
		return claimed
	}

	replaced := claim()
	if err := repo.SaveTranslationJob(ctx, job); err != nil {
		t.Fatal(err)
	}
	failed := replaced
	failed.Status = recipes.TranslationJobFailed
	if updated, err := repo.UpdateClaimedTranslationJob(ctx, replaced, failed); err != nil || updated {
		t.Errorf("a replaced job should stay, got %v, %v", updated, err)
	}
	if jobs, _ := repo.GetTranslationJobs(ctx, job.RecipeID); len(jobs) != 1 || jobs[0].Status != recipes.TranslationJobPending {
		t.Errorf("expected the new job, got %+v", jobs)
	}

	claimed := claim()
	failed = claimed
	failed.Status, failed.ErrorMessage = recipes.TranslationJobFailed, "timeout"
	if updated, err := repo.UpdateClaimedTranslationJob(ctx, claimed, failed); err != nil || !updated {
		t.Fatalf("expected an update, got %v, %v", updated, err)
	}
	if jobs, _ := repo.GetTranslationJobs(ctx, job.RecipeID); len(jobs) != 1 || !jobs[0].IsFailed() || jobs[0].ErrorMessage != "timeout" {
		t.Errorf("expected a failed job, got %+v", jobs)
	}
}

func TestRecipeRepository_ListTranslationJobs_ReturnsLatestFirstWithRecipeAndUser(t *testing.T) {
	repo, translation := seedTranslatedRecipe(t)
	ctx := context.Background()
	recipe, err := repo.GetRecipe(ctx, translation.RecipeID)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for _, job := range []recipes.TranslationJob{
		{RecipeID: recipe.ID, Language: domain.German, Status: recipes.TranslationJobCompleted, RequestedBy: recipe.AuthorID, CreatedAt: now.Add(-time.Hour), UpdatedAt: now},
		{RecipeID: recipe.ID, Language: domain.English, Status: recipes.TranslationJobPending, CreatedAt: now, UpdatedAt: now},
	} {
		if err := repo.SaveTranslationJob(ctx, job); err != nil {
			t.Fatal(err)
		}
	}

	jobs, err := repo.ListTranslationJobs(ctx, 10, 0)
	if err != nil || len(jobs) != 2 {
		t.Fatalf("expected 2 jobs, got %+v, %v", jobs, err)
	}
	if jobs[0].Language != domain.English || jobs[0].Username != "" || jobs[1].Username != "testuser" || jobs[1].RecipeTitle != "Potato soup" {
		t.Errorf("unexpected jobs %+v", jobs)
	}
	if count, err := repo.CountTranslationJobs(ctx); err != nil || count != 2 {
		t.Errorf("expected 2, got %d, %v", count, err)
	}
	if rest, err := repo.ListTranslationJobs(ctx, 10, 1); err != nil || len(rest) != 1 || rest[0].Language != domain.German {
		t.Errorf("unexpected second page %+v, %v", rest, err)
	}

	for _, language := range domain.Languages {
		if err := repo.DeleteUnfinishedTranslationJob(ctx, recipe.ID, language); err != nil {
			t.Fatal(err)
		}
	}
	if rest, _ := repo.GetTranslationJobs(ctx, recipe.ID); len(rest) != 1 || rest[0].Status != recipes.TranslationJobCompleted {
		t.Errorf("expected only the completed job, got %+v", rest)
	}
}
