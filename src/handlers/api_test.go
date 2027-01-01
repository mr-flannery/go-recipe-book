package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/adapters/fakes"
	"github.com/mr-flannery/go-recipe-book/src/auth"
	"github.com/mr-flannery/go-recipe-book/src/recipes"
	"github.com/mr-flannery/go-recipe-book/src/templates"
)

const pngSignature = "\x89PNG\r\n\x1a\n"

func TestSendJSONError_SendsErrorResponseWithStatusCode(t *testing.T) {
	rec := httptest.NewRecorder()
	sendJSONError(rec, "test error message", http.StatusBadRequest)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected status %d, got %d", http.StatusBadRequest, rec.Code)
	}

	contentType := rec.Header().Get("Content-Type")
	if contentType != "application/json" {
		t.Errorf("expected Content-Type 'application/json', got '%s'", contentType)
	}

	var response APIErrorResponse
	if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if response.Success {
		t.Error("expected Success to be false")
	}
	if response.Error != "test error message" {
		t.Errorf("expected error 'test error message', got '%s'", response.Error)
	}
}

func TestSendJSON_SendsResponseWithStatusCode(t *testing.T) {
	rec := httptest.NewRecorder()
	sendJSON(rec, http.StatusCreated, APIRecipeResponse{Success: true, Message: "Recipe created", RecipeID: 42})

	if rec.Code != http.StatusCreated {
		t.Errorf("expected status %d, got %d", http.StatusCreated, rec.Code)
	}

	contentType := rec.Header().Get("Content-Type")
	if contentType != "application/json" {
		t.Errorf("expected Content-Type 'application/json', got '%s'", contentType)
	}

	var response APIRecipeResponse
	if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if !response.Success {
		t.Error("expected Success to be true")
	}
	if response.Message != "Recipe created" {
		t.Errorf("expected message 'Recipe created', got '%s'", response.Message)
	}
	if response.RecipeID != 42 {
		t.Errorf("expected RecipeID 42, got %d", response.RecipeID)
	}
}

func TestAPIHealthHandler_RespondsBasedOnHttpMethod(t *testing.T) {
	t.Run("returns success when method is GET", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
		rec := httptest.NewRecorder()

		APIHealthHandler(rec, req)

		if rec.Code != http.StatusOK {
			t.Errorf("expected status %d, got %d", http.StatusOK, rec.Code)
		}

		var response map[string]interface{}
		if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
			t.Fatalf("failed to decode response: %v", err)
		}

		if response["success"] != true {
			t.Error("expected success to be true")
		}
		if response["message"] != "API is healthy" {
			t.Errorf("expected message 'API is healthy', got '%v'", response["message"])
		}
	})

	t.Run("returns method not allowed when method is POST", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/health", nil)
		rec := httptest.NewRecorder()

		APIHealthHandler(rec, req)

		if rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("expected status %d, got %d", http.StatusMethodNotAllowed, rec.Code)
		}
	})
}

func TestAPISearchIngredientsHandler_ReturnsMatchingIngredients(t *testing.T) {
	t.Run("returns method not allowed when method is not GET", func(t *testing.T) {
		h := &Handler{}
		req := httptest.NewRequest(http.MethodPost, "/api/ingredients/search?line=250+g+flour", nil)
		rec := httptest.NewRecorder()

		h.APISearchIngredientsHandler(rec, req)

		if rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("expected status %d, got %d", http.StatusMethodNotAllowed, rec.Code)
		}
	})

	t.Run("returns no names when line is empty", func(t *testing.T) {
		h := &Handler{}
		req := httptest.NewRequest(http.MethodGet, "/api/ingredients/search", nil)
		rec := httptest.NewRecorder()

		h.APISearchIngredientsHandler(rec, req)

		if rec.Code != http.StatusOK {
			t.Errorf("expected status %d, got %d", http.StatusOK, rec.Code)
		}

		var results ingredientSuggestions
		json.NewDecoder(rec.Body).Decode(&results)
		if len(results.Names) != 0 {
			t.Errorf("expected no names, got %v", results.Names)
		}
	})

	t.Run("returns matching ingredients from store", func(t *testing.T) {
		repo := &fakes.RecipeRepository{
			SearchIngredientsFunc: func(ctx context.Context, query string, limit int) ([]string, error) {
				if query == "flou" {
					return []string{"flour", "all-purpose flour", "bread flour"}, nil
				}
				return []string{}, nil
			},
		}

		h := &Handler{
			Recipes: newRecipeService(repo),
		}

		req := httptest.NewRequest(http.MethodGet, "/api/ingredients/search?line=250+g+flou", nil)
		rec := httptest.NewRecorder()

		h.APISearchIngredientsHandler(rec, req)

		if rec.Code != http.StatusOK {
			t.Errorf("expected status %d, got %d", http.StatusOK, rec.Code)
		}

		var results ingredientSuggestions
		json.NewDecoder(rec.Body).Decode(&results)
		if len(results.Names) != 3 || results.TypedName != "flou" {
			t.Errorf("expected 3 names for flou, got %+v", results)
		}
	})

	t.Run("returns error when store fails", func(t *testing.T) {
		repo := &fakes.RecipeRepository{
			SearchIngredientsFunc: func(ctx context.Context, query string, limit int) ([]string, error) {
				return nil, errors.New("database error")
			},
		}

		h := &Handler{
			Recipes: newRecipeService(repo),
		}

		req := httptest.NewRequest(http.MethodGet, "/api/ingredients/search?line=test", nil)
		rec := httptest.NewRecorder()

		h.APISearchIngredientsHandler(rec, req)

		if rec.Code != http.StatusInternalServerError {
			t.Errorf("expected status %d, got %d", http.StatusInternalServerError, rec.Code)
		}
	})
}

func TestPreviewIngredientsHandler_RendersIngredientsLikeRecipePage(t *testing.T) {
	h := &Handler{Renderer: templates.NewRenderer(templates.Templates)}
	form := url.Values{"ingredients": {"Dough:\n250 g flour"}}
	req := httptest.NewRequest(http.MethodPost, "/ingredients/preview", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()

	h.PreviewIngredientsHandler(rec, req)

	for _, want := range []string{"<strong>Dough:</strong>", "<li><strong>250 g</strong> flour</li>"} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("expected preview to contain %q, got %q", want, rec.Body.String())
		}
	}
}

func TestPreviewInstructionsHandler_ShowsAmountsAndChoicesForUnclearIngredients(t *testing.T) {
	h := &Handler{Renderer: templates.NewRenderer(templates.Templates)}
	form := url.Values{"language": {"en"}, "ingredients": {"Dough:\n500 g flour\n2 eggs\nSauce:\n50 g flour"}, "instructions": {"1. Beat the eggs\n2. Add flour and {eggs|sugar}"}}
	req := httptest.NewRequest(http.MethodPost, "/instructions/preview", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()

	h.PreviewInstructionsHandler(rec, req)

	expectBody(t, rec, []string{
		`<li>Beat the eggs <span class="inline-amount">(2)</span></li>`,
		`data-line="2" data-start="7" data-end="12" data-text="flour"`,
		`data-reference="{flour|Dough}">500 g flour (Dough)</button>`,
		`data-reference="{flour|-}"`,
		"Line 2: {eggs|sugar} doesn&#39;t fit to exactly one ingredient.",
	}, nil)
}

func TestAPISearchRecipesHandler_ReturnsMatchingRecipes(t *testing.T) {
	t.Run("returns method not allowed when method is not GET", func(t *testing.T) {
		h := &Handler{}
		req := httptest.NewRequest(http.MethodPost, "/api/recipes/search?q=cake", nil)
		rec := httptest.NewRecorder()

		h.APISearchRecipesHandler(rec, req)

		if rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("expected status %d, got %d", http.StatusMethodNotAllowed, rec.Code)
		}
	})

	t.Run("returns empty array when query is empty", func(t *testing.T) {
		h := &Handler{}
		req := httptest.NewRequest(http.MethodGet, "/api/recipes/search", nil)
		rec := httptest.NewRecorder()

		h.APISearchRecipesHandler(rec, req)

		if rec.Code != http.StatusOK {
			t.Errorf("expected status %d, got %d", http.StatusOK, rec.Code)
		}

		var results []recipes.RecipeSearchResult
		json.NewDecoder(rec.Body).Decode(&results)
		if len(results) != 0 {
			t.Errorf("expected empty array, got %v", results)
		}
	})

	t.Run("returns matching recipes from store", func(t *testing.T) {
		repo := &fakes.RecipeRepository{
			SearchRecipesByTitleFunc: func(ctx context.Context, query string, limit int) ([]recipes.RecipeSearchResult, error) {
				if query == "cake" {
					return []recipes.RecipeSearchResult{
						{ID: 1, Title: "Chocolate Cake"},
						{ID: 2, Title: "Carrot Cake"},
					}, nil
				}
				return []recipes.RecipeSearchResult{}, nil
			},
		}

		h := &Handler{
			Recipes: newRecipeService(repo),
		}

		req := httptest.NewRequest(http.MethodGet, "/api/recipes/search?q=cake", nil)
		rec := httptest.NewRecorder()

		h.APISearchRecipesHandler(rec, req)

		if rec.Code != http.StatusOK {
			t.Errorf("expected status %d, got %d", http.StatusOK, rec.Code)
		}

		var results []recipes.RecipeSearchResult
		json.NewDecoder(rec.Body).Decode(&results)
		if len(results) != 2 {
			t.Errorf("expected 2 results, got %d", len(results))
		}
		if results[0].Title != "Chocolate Cake" {
			t.Errorf("expected first result 'Chocolate Cake', got '%s'", results[0].Title)
		}
	})

	t.Run("returns error when store fails", func(t *testing.T) {
		repo := &fakes.RecipeRepository{
			SearchRecipesByTitleFunc: func(ctx context.Context, query string, limit int) ([]recipes.RecipeSearchResult, error) {
				return nil, errors.New("database error")
			},
		}

		h := &Handler{
			Recipes: newRecipeService(repo),
		}

		req := httptest.NewRequest(http.MethodGet, "/api/recipes/search?q=test", nil)
		rec := httptest.NewRecorder()

		h.APISearchRecipesHandler(rec, req)

		if rec.Code != http.StatusInternalServerError {
			t.Errorf("expected status %d, got %d", http.StatusInternalServerError, rec.Code)
		}
	})
}

func TestAPICreateRecipeHandler_CreatesRecipeBasedOnInput(t *testing.T) {
	t.Run("returns method not allowed when method is not POST", func(t *testing.T) {
		h := &Handler{}
		req := httptest.NewRequest(http.MethodGet, "/api/recipe/upload", nil)
		rec := httptest.NewRecorder()

		h.APICreateRecipeHandler(rec, req)

		if rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("expected status %d, got %d", http.StatusMethodNotAllowed, rec.Code)
		}
	})

	t.Run("returns error when JSON is invalid", func(t *testing.T) {
		h := &Handler{}
		req := httptest.NewRequest(http.MethodPost, "/api/recipe/upload", bytes.NewBufferString("not json"))
		rec := httptest.NewRecorder()

		h.APICreateRecipeHandler(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Errorf("expected status %d, got %d", http.StatusBadRequest, rec.Code)
		}

		var response APIErrorResponse
		json.NewDecoder(rec.Body).Decode(&response)
		if response.Error != "Invalid JSON format" {
			t.Errorf("expected error 'Invalid JSON format', got '%s'", response.Error)
		}
	})

	t.Run("returns error when validation fails", func(t *testing.T) {
		h := &Handler{Recipes: newRecipeService(&fakes.RecipeRepository{})}
		body := `{"title": "", "ingredients_md": "test", "instructions_md": "test"}`
		req := httptest.NewRequest(http.MethodPost, "/api/recipe/upload", bytes.NewBufferString(body))
		req = withUser(req, 1, "apiuser")
		rec := httptest.NewRecorder()

		h.APICreateRecipeHandler(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Errorf("expected status %d, got %d", http.StatusBadRequest, rec.Code)
		}

		var response APIErrorResponse
		json.NewDecoder(rec.Body).Decode(&response)
		if response.Error != "title is required" {
			t.Errorf("expected error 'title is required', got '%s'", response.Error)
		}
	})

	t.Run("creates recipe and returns ID when input is valid", func(t *testing.T) {
		repo := &fakes.RecipeRepository{
			InsertRecipeFunc: func(ctx context.Context, recipe recipes.Recipe) (int, error) {
				return 123, nil
			},
		}

		h := &Handler{
			Recipes: newRecipeService(repo),
		}

		body := `{
			"title": "Test Recipe",
			"ingredients_md": "- 1 cup flour",
			"instructions_md": "Mix and bake",
			"prep_time": 10,
			"cook_time": 20,
			"calories": 300
		}`
		req := httptest.NewRequest(http.MethodPost, "/api/recipe/upload", bytes.NewBufferString(body))
		userInfo := &auth.UserInfo{IsLoggedIn: true, UserID: 1, Username: "apiuser"}
		req = req.WithContext(auth.ContextWithUserInfo(req.Context(), userInfo))
		rec := httptest.NewRecorder()

		h.APICreateRecipeHandler(rec, req)

		if rec.Code != http.StatusCreated {
			t.Errorf("expected status %d, got %d", http.StatusCreated, rec.Code)
		}

		var response APIRecipeResponse
		json.NewDecoder(rec.Body).Decode(&response)
		if !response.Success {
			t.Error("expected success to be true")
		}
		if response.RecipeID != 123 {
			t.Errorf("expected RecipeID 123, got %d", response.RecipeID)
		}
	})

	t.Run("decodes and stores base64 image when provided", func(t *testing.T) {
		var capturedImage []byte
		repo := &fakes.RecipeRepository{
			InsertRecipeFunc: func(ctx context.Context, recipe recipes.Recipe) (int, error) {
				return 124, nil
			},
			SetImageFunc: func(ctx context.Context, recipeID int, image, thumbnail []byte, updatedAt time.Time) error {
				capturedImage = image
				return nil
			},
		}

		h := &Handler{
			Recipes: newRecipeService(repo),
		}

		body := `{
			"title": "Test Recipe",
			"ingredients_md": "- 1 cup flour",
			"instructions_md": "Mix and bake",
			"image_base64": "iVBORw0KGgo="
		}`
		req := httptest.NewRequest(http.MethodPost, "/api/recipe/upload", bytes.NewBufferString(body))
		userInfo := &auth.UserInfo{IsLoggedIn: true, UserID: 1, Username: "apiuser"}
		req = req.WithContext(auth.ContextWithUserInfo(req.Context(), userInfo))
		rec := httptest.NewRecorder()

		h.APICreateRecipeHandler(rec, req)

		if rec.Code != http.StatusCreated {
			t.Errorf("expected status %d, got %d", http.StatusCreated, rec.Code)
		}

		if string(capturedImage) != pngSignature {
			t.Errorf("expected the decoded image, got %q", capturedImage)
		}
	})

	t.Run("strips data URI prefix before decoding image", func(t *testing.T) {
		var capturedImage []byte
		repo := &fakes.RecipeRepository{
			InsertRecipeFunc: func(ctx context.Context, recipe recipes.Recipe) (int, error) {
				return 125, nil
			},
			SetImageFunc: func(ctx context.Context, recipeID int, image, thumbnail []byte, updatedAt time.Time) error {
				capturedImage = image
				return nil
			},
		}

		h := &Handler{
			Recipes: newRecipeService(repo),
		}

		body := `{
			"title": "Test Recipe",
			"ingredients_md": "- 1 cup flour",
			"instructions_md": "Mix and bake",
			"image_base64": "data:image/png;base64,iVBORw0KGgo="
		}`
		req := httptest.NewRequest(http.MethodPost, "/api/recipe/upload", bytes.NewBufferString(body))
		userInfo := &auth.UserInfo{IsLoggedIn: true, UserID: 1, Username: "apiuser"}
		req = req.WithContext(auth.ContextWithUserInfo(req.Context(), userInfo))
		rec := httptest.NewRecorder()

		h.APICreateRecipeHandler(rec, req)

		if rec.Code != http.StatusCreated {
			t.Errorf("expected status %d, got %d", http.StatusCreated, rec.Code)
		}

		if string(capturedImage) != pngSignature {
			t.Errorf("expected the decoded image, got %q", capturedImage)
		}
	})

	t.Run("returns error when base64 image is invalid", func(t *testing.T) {
		h := &Handler{}

		body := `{
			"title": "Test Recipe",
			"ingredients_md": "- 1 cup flour",
			"instructions_md": "Mix and bake",
			"image_base64": "not-valid-base64!!!"
		}`
		req := httptest.NewRequest(http.MethodPost, "/api/recipe/upload", bytes.NewBufferString(body))
		userInfo := &auth.UserInfo{IsLoggedIn: true, UserID: 1, Username: "apiuser"}
		req = req.WithContext(auth.ContextWithUserInfo(req.Context(), userInfo))
		rec := httptest.NewRecorder()

		h.APICreateRecipeHandler(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Errorf("expected status %d, got %d", http.StatusBadRequest, rec.Code)
		}

		var response APIErrorResponse
		json.NewDecoder(rec.Body).Decode(&response)
		if response.Error != "Invalid base64 image data" {
			t.Errorf("expected error 'Invalid base64 image data', got '%s'", response.Error)
		}
	})

	t.Run("returns error when store fails to save recipe", func(t *testing.T) {
		repo := &fakes.RecipeRepository{
			InsertRecipeFunc: func(ctx context.Context, recipe recipes.Recipe) (int, error) {
				return 0, errors.New("database error")
			},
		}

		h := &Handler{
			Recipes: newRecipeService(repo),
		}

		body := `{
			"title": "Test Recipe",
			"ingredients_md": "- 1 cup flour",
			"instructions_md": "Mix and bake"
		}`
		req := httptest.NewRequest(http.MethodPost, "/api/recipe/upload", bytes.NewBufferString(body))
		userInfo := &auth.UserInfo{IsLoggedIn: true, UserID: 1, Username: "apiuser"}
		req = req.WithContext(auth.ContextWithUserInfo(req.Context(), userInfo))
		rec := httptest.NewRecorder()

		h.APICreateRecipeHandler(rec, req)

		if rec.Code != http.StatusInternalServerError {
			t.Errorf("expected status %d, got %d", http.StatusInternalServerError, rec.Code)
		}
	})

	t.Run("stores description and source fields when provided", func(t *testing.T) {
		var capturedRecipe recipes.Recipe
		repo := &fakes.RecipeRepository{
			InsertRecipeFunc: func(ctx context.Context, recipe recipes.Recipe) (int, error) {
				capturedRecipe = recipe
				return 126, nil
			},
		}

		h := &Handler{
			Recipes: newRecipeService(repo),
		}

		body := `{
			"title": "Test Recipe",
			"description": "A delicious test recipe with special ingredients",
			"ingredients_md": "- 1 cup flour",
			"instructions_md": "Mix and bake",
			"source": "https://example.com/original-recipe"
		}`
		req := httptest.NewRequest(http.MethodPost, "/api/recipe/upload", bytes.NewBufferString(body))
		userInfo := &auth.UserInfo{IsLoggedIn: true, UserID: 1, Username: "apiuser"}
		req = req.WithContext(auth.ContextWithUserInfo(req.Context(), userInfo))
		rec := httptest.NewRecorder()

		h.APICreateRecipeHandler(rec, req)

		if rec.Code != http.StatusCreated {
			t.Errorf("expected status %d, got %d", http.StatusCreated, rec.Code)
		}

		if capturedRecipe.Description != "A delicious test recipe with special ingredients" {
			t.Errorf("expected description 'A delicious test recipe with special ingredients', got '%s'", capturedRecipe.Description)
		}

		if capturedRecipe.Source != "https://example.com/original-recipe" {
			t.Errorf("expected source 'https://example.com/original-recipe', got '%s'", capturedRecipe.Source)
		}
	})
}
