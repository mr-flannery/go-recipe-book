package handlers

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/adapters/fakes"
	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/i18n"
	"github.com/mr-flannery/go-recipe-book/src/recipes"
	"github.com/mr-flannery/go-recipe-book/src/templates"
)

var englishRecipe = recipes.Recipe{ID: 7, AuthorID: 1, Title: "Cake", IngredientsMD: "- flour", InstructionsMD: "Bake the dough"}

func translatedRecipeRepo(isEdited bool) *fakes.RecipeRepository {
	return &fakes.RecipeRepository{
		GetRecipeFunc: func(context.Context, int) (recipes.Recipe, error) { return englishRecipe, nil },
		GetTranslationsFunc: func(context.Context, int) ([]recipes.Translation, error) {
			return []recipes.Translation{{
				RecipeID: 7, Language: domain.German, IsEdited: isEdited, SourceFingerprint: englishRecipe.Texts().Fingerprint(),
				Texts: recipes.Texts{Title: "Kuchen", IngredientsMD: "- Mehl", InstructionsMD: "Den Teig backen"},
			}}, nil
		},
	}
}

func untranslatedRecipeRepo() *fakes.RecipeRepository {
	return &fakes.RecipeRepository{GetRecipeFunc: func(context.Context, int) (recipes.Recipe, error) { return englishRecipe, nil }}
}

func translationHandler(repo *fakes.RecipeRepository) *Handler {
	return &Handler{Recipes: newRecipeService(repo), Renderer: templates.NewRenderer(templates.Templates)}
}

func translationRequest(method, target string, language domain.Language) *http.Request {
	req := httptest.NewRequest(method, target, nil)
	req.SetPathValue("id", "7")
	req.SetPathValue("language", "de")
	return req.WithContext(i18n.WithLanguage(req.Context(), language))
}

func expectBody(t *testing.T, rec *httptest.ResponseRecorder, contained, missing []string) {
	t.Helper()
	body := rec.Body.String()
	for _, text := range contained {
		if !strings.Contains(body, text) {
			t.Errorf("expected %q in %s", text, body)
		}
	}
	for _, text := range missing {
		if strings.Contains(body, text) {
			t.Errorf("unexpected %q in %s", text, body)
		}
	}
}

func TestViewRecipeHandler_ShowsRecipeInLanguageOfUserUnlessAnotherIsRequested(t *testing.T) {
	tests := map[string]struct {
		target             string
		siteLanguage       domain.Language
		contained, missing []string
	}{
		"site language":     {"/recipes/7", domain.German, []string{`<html lang="de">`, `<h1 lang="de">Kuchen</h1>`, "Automatisch übersetzt.", `/recipes/7/translations/de/update`}, []string{"Cake"}},
		"other language":    {"/recipes/7?lang=en", domain.German, []string{`<html lang="de">`, `<h1 lang="en">Cake</h1>`, `href="/recipes/7/update"`}, []string{"Kuchen", "Automatisch übersetzt."}},
		"other translation": {"/recipes/7?lang=de", domain.English, []string{`<html lang="en">`, `<h1 lang="de">Kuchen</h1>`, "Translated automatically."}, []string{"Cake"}},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			translationHandler(translatedRecipeRepo(false)).ViewRecipeHandler(rec, withUser(translationRequest("GET", tt.target, tt.siteLanguage), 1, "author"))
			expectBody(t, rec, tt.contained, tt.missing)
		})
	}
}

func TestViewRecipeHandler_OffersTranslationOnlyToUsersWhenThereIsNone(t *testing.T) {
	h := translationHandler(untranslatedRecipeRepo())
	button := `hx-post="/recipes/7/translations/de"`

	rec := httptest.NewRecorder()
	h.ViewRecipeHandler(rec, withUser(translationRequest("GET", "/recipes/7", domain.German), 2, "reader"))
	expectBody(t, rec, []string{"Dieses Rezept gibt es noch nicht auf Deutsch.", button, `<h1 lang="en">Cake</h1>`}, nil)

	rec = httptest.NewRecorder()
	h.ViewRecipeHandler(rec, translationRequest("GET", "/recipes/7", domain.German))
	expectBody(t, rec, []string{"Dieses Rezept gibt es noch nicht auf Deutsch.", "um es übersetzen zu lassen"}, []string{button})
}

func TestRequestTranslationHandler_StartsPolling(t *testing.T) {
	repo := untranslatedRecipeRepo()
	saved := 0
	repo.SaveTranslationJobFunc = func(context.Context, recipes.TranslationJob) error { saved++; return nil }
	h := translationHandler(repo)

	rec := httptest.NewRecorder()
	h.RequestTranslationHandler(rec, withUser(translationRequest("POST", "/recipes/7/translations/de", domain.English), 2, "reader"))
	expectBody(t, rec, []string{`hx-get="/recipes/7/translations/de"`, "The translation has been requested"}, []string{"hx-post"})
	if saved != 1 {
		t.Errorf("expected one job, got %d", saved)
	}

	rec = httptest.NewRecorder()
	h.RequestTranslationHandler(rec, translationRequest("POST", "/recipes/7/translations/de", domain.English))
	if rec.Code != http.StatusForbidden || saved != 1 {
		t.Errorf("expected visitors to be rejected, got %d and %d jobs", rec.Code, saved)
	}
}

func TestGetTranslationStatusHandler_StopsPollingWhenTranslationIsReady(t *testing.T) {
	rec := httptest.NewRecorder()
	translationHandler(translatedRecipeRepo(false)).GetTranslationStatusHandler(rec, translationRequest("GET", "/recipes/7/translations/de", domain.English))
	expectBody(t, rec, []string{`href="/recipes/7?lang=de"`, "The translation is ready."}, []string{"hx-get"})
}

func TestUpdateTranslationHandlers_EditOnlyTheTexts(t *testing.T) {
	repo := translatedRecipeRepo(false)
	var saved recipes.Translation
	repo.SaveTranslationFunc = func(_ context.Context, translation recipes.Translation) error { saved = translation; return nil }
	h := translationHandler(repo)

	rec := httptest.NewRecorder()
	h.GetUpdateTranslationHandler(rec, withUser(translationRequest("GET", "/", domain.English), 1, "author"))
	expectBody(t, rec, []string{`value="Kuchen"`, "Den Teig backen", `href="/recipes/7?lang=de"`}, []string{`name="preptime"`, `name="image"`, `name="source"`, "ImageCropper.init"})

	post := func(values url.Values) *httptest.ResponseRecorder {
		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		for name := range values {
			writer.WriteField(name, values.Get(name))
		}
		writer.Close()
		req := httptest.NewRequest("POST", "/", &body)
		req.Header.Set("Content-Type", writer.FormDataContentType())
		req.SetPathValue("id", "7")
		req.SetPathValue("language", "de")
		rec := httptest.NewRecorder()
		h.PostUpdateTranslationHandler(rec, withUser(req, 1, "author"))
		return rec
	}
	rec = post(url.Values{"title": {""}, "ingredients": {"- Mehl"}, "instructions": {"Backen"}})
	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", rec.Code)
	}
	expectBody(t, rec, []string{"Title is required.", "- Mehl"}, []string{`name="preptime"`})

	rec = post(url.Values{"title": {"Torte"}, "ingredients": {"- Mehl"}, "instructions": {"Backen"}})
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/recipes/7?lang=de" {
		t.Errorf("unexpected redirect: %d, %s", rec.Code, rec.Header().Get("Location"))
	}
	if saved.Title != "Torte" || !saved.IsEdited {
		t.Errorf("unexpected translation %+v", saved)
	}
}

func TestGetTranslationStatusHandler_TellsWhatTheJobIsWaitingFor(t *testing.T) {
	now := time.Now()
	later := now.Add(5 * time.Minute)
	for want, job := range map[string]recipes.TranslationJob{
		"will start in a moment":    {Status: recipes.TranslationJobPending, UpdatedAt: now},
		"longer than usual":         {Status: recipes.TranslationJobPending, UpdatedAt: now.Add(-time.Hour)},
		"tried again automatic":     {Status: recipes.TranslationJobPending, UpdatedAt: now, RetryAfter: &later},
		"It is being translated":    {Status: recipes.TranslationJobProcessing, UpdatedAt: now},
		"attempt to translate it f": {Status: recipes.TranslationJobFailed, UpdatedAt: now, ErrorMessage: "secret detail"},
	} {
		t.Run(want, func(t *testing.T) {
			repo := untranslatedRecipeRepo()
			job.Language = domain.German
			repo.GetTranslationJobsFunc = func(context.Context, int) ([]recipes.TranslationJob, error) {
				return []recipes.TranslationJob{job}, nil
			}
			rec := httptest.NewRecorder()
			translationHandler(repo).GetTranslationStatusHandler(rec, translationRequest("GET", "/recipes/7/translations/de", domain.English))
			expectBody(t, rec, []string{want}, []string{"secret detail"})
			if polls := strings.Contains(rec.Body.String(), "hx-trigger"); polls != job.IsUnfinished() {
				t.Errorf("polls: %v", polls)
			}
		})
	}
}

func TestGetAdminTranslationsHandler_ShowsJobsToAdmins(t *testing.T) {
	repo := untranslatedRecipeRepo()
	jobs := []recipes.TranslationJobListItem{
		{RecipeTitle: "Cake", Username: "anna", TranslationJob: recipes.TranslationJob{RecipeID: 7, Language: domain.German, Status: recipes.TranslationJobFailed, AttemptCount: 4, ErrorMessage: "status 402"}},
	}
	repo.ListTranslationJobsFunc = func(context.Context, int, int) ([]recipes.TranslationJobListItem, error) { return jobs, nil }
	h := translationHandler(repo)
	show := func() *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.GetAdminTranslationsHandler(rec, withAdmin(translationRequest("GET", "/admin/translations", domain.English)))
		return rec
	}
	expectBody(t, show(), []string{"Cake", "anna", "German", "status 402", `action="/admin/translations/7/de/retry"`, "OPENROUTER_API_KEY"}, []string{"hx-trigger"})

	h.RunsTranslations = true
	jobs[0].Status = recipes.TranslationJobProcessing
	expectBody(t, show(), []string{`hx-trigger="every 5s"`}, []string{"/retry", "OPENROUTER_API_KEY"})

	rec := httptest.NewRecorder()
	h.GetAdminTranslationsHandler(rec, withUser(translationRequest("GET", "/admin/translations", domain.English), 2, "reader"))
	expectBody(t, rec, nil, []string{"Cake"})
}

func TestTranslationPages_ShowMistakes(t *testing.T) {
	repo := untranslatedRecipeRepo()
	recipe, _ := repo.GetRecipe(context.Background(), 7)
	mistakes := recipes.TranslationMistakes{{Part: recipes.IngredientsPart, Line: 1, Original: "- 113g butter", Translated: "- Butter", Missing: []string{"113"}}}
	repo.GetTranslationsFunc = func(context.Context, int) ([]recipes.Translation, error) {
		return []recipes.Translation{{RecipeID: 7, Language: domain.German, SourceFingerprint: recipe.Texts().Fingerprint(), Mistakes: mistakes}}, nil
	}
	repo.GetTranslationTriesFunc = func(context.Context, int, domain.Language, int) ([]recipes.TranslationTry, error) {
		original := recipes.Texts{IngredientsMD: "- 113g butter"}
		return []recipes.TranslationTry{
			{IsCorrection: true, Model: "model", Original: original, Translated: recipes.Texts{IngredientsMD: "- 113g Butter"}, UsedParts: []recipes.TextPart{recipes.IngredientsPart}},
			{Model: "model", Original: original, Translated: recipes.Texts{IngredientsMD: "- Butter"}, Mistakes: mistakes},
		}, nil
	}
	h := translationHandler(repo)

	rec := httptest.NewRecorder()
	req := translationRequest("GET", "/recipes/7?lang=de", domain.English)
	h.ViewRecipeHandler(rec, req)
	expectBody(t, rec, []string{"The quantities may differ from the original.", "Ingredients, line 1:", "Missing: 113", "Original: - 113g butter"}, nil)

	rec = httptest.NewRecorder()
	h.GetAdminTranslationHandler(rec, withAdmin(translationRequest("GET", "/admin/translations/7/de", domain.English)))
	expectBody(t, rec, []string{"Correction", "No mistakes found", "Possible mistakes: 1", "<del class=\"muted\">- Butter</del>", "Missing: 113"}, nil)

	rec = httptest.NewRecorder()
	h.GetAdminTranslationHandler(rec, withUser(translationRequest("GET", "/admin/translations/7/de", domain.English), 2, "reader"))
	expectBody(t, rec, nil, []string{"113"})
}
