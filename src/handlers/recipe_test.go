package handlers

import (
	"bytes"
	"context"
	"errors"
	"maps"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/accounts"
	"github.com/mr-flannery/go-recipe-book/src/adapters/fakes"
	"github.com/mr-flannery/go-recipe-book/src/auth"
	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/recipes"
	"github.com/mr-flannery/go-recipe-book/src/templates"
	tmocks "github.com/mr-flannery/go-recipe-book/src/templates/mocks"
)

func TestListRecipesHandler_ReturnsRecipesWithTags(t *testing.T) {
	repo := &fakes.RecipeRepository{
		ListRecipesFunc: func(ctx context.Context, filter recipes.Filter) ([]recipes.RecipeListItem, error) {
			return []recipes.RecipeListItem{
				{ID: 1, Title: "Test Recipe 1", AuthorID: 1},
				{ID: 2, Title: "Test Recipe 2", AuthorID: 1},
			}, nil
		},
		CountRecipesFunc: func(ctx context.Context, filter recipes.Filter) (int, error) {
			return 2, nil
		},
		GetTagsFunc: func(ctx context.Context, recipeIDs ...int) (map[int][]recipes.Tag, error) {
			return map[int][]recipes.Tag{
				1: {{ID: 1, Name: "dinner"}},
				2: {{ID: 2, Name: "lunch"}},
			}, nil
		},
	}

	var capturedData any
	mockRenderer := &tmocks.MockRenderer{
		RenderPageFunc: func(w http.ResponseWriter, name string, data any) {
			capturedData = data
			w.WriteHeader(http.StatusOK)
		},
	}

	h := &Handler{
		Recipes:  newRecipeService(repo),
		Renderer: mockRenderer,
	}

	req := httptest.NewRequest(http.MethodGet, "/recipes", nil)
	userInfo := &auth.UserInfo{IsLoggedIn: false}
	req = req.WithContext(auth.ContextWithUserInfo(req.Context(), userInfo))
	rec := httptest.NewRecorder()

	h.ListRecipesHandler(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, rec.Code)
	}

	if capturedData == nil {
		t.Fatal("expected data to be captured by renderer")
	}
}

func TestListRecipesHandler_ReturnsErrorWhenStoreFails(t *testing.T) {
	repo := &fakes.RecipeRepository{
		ListRecipesFunc: func(ctx context.Context, filter recipes.Filter) ([]recipes.RecipeListItem, error) {
			return nil, errors.New("database error")
		},
	}

	mockRenderer := &tmocks.MockRenderer{
		RenderErrorFunc: func(w http.ResponseWriter, r *http.Request, statusCode int, message string) {
			w.WriteHeader(statusCode)
		},
	}

	h := &Handler{
		Recipes:  newRecipeService(repo),
		Renderer: mockRenderer,
	}

	req := httptest.NewRequest(http.MethodGet, "/recipes", nil)
	rec := httptest.NewRecorder()

	h.ListRecipesHandler(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("expected status %d, got %d", http.StatusInternalServerError, rec.Code)
	}
}

func TestViewRecipeHandler_ReturnsRecipeWhenFound(t *testing.T) {
	repo := &fakes.RecipeRepository{
		GetRecipeFunc: func(ctx context.Context, id int) (recipes.Recipe, error) {
			return recipes.Recipe{
				ID:             1,
				Title:          "Test Recipe",
				IngredientsMD:  "- flour",
				InstructionsMD: "Mix",
				AuthorID:       1,
			}, nil
		},
		GetTagsFunc: func(ctx context.Context, recipeIDs ...int) (map[int][]recipes.Tag, error) {
			return map[int][]recipes.Tag{1: {{ID: 1, Name: "dinner"}}}, nil
		},
		GetCommentsFunc: func(ctx context.Context, recipeID int) ([]recipes.Comment, error) {
			return []recipes.Comment{}, nil
		},
	}

	var capturedData any
	mockRenderer := &tmocks.MockRenderer{
		RenderPageFunc: func(w http.ResponseWriter, name string, data any) {
			capturedData = data
			w.WriteHeader(http.StatusOK)
		},
	}

	h := &Handler{
		Recipes:  newRecipeService(repo),
		Renderer: mockRenderer,
	}

	req := httptest.NewRequest(http.MethodGet, "/recipes/1", nil)
	req.SetPathValue("id", "1")
	userInfo := &auth.UserInfo{IsLoggedIn: false}
	req = req.WithContext(auth.ContextWithUserInfo(req.Context(), userInfo))
	rec := httptest.NewRecorder()

	h.ViewRecipeHandler(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, rec.Code)
	}

	if capturedData == nil {
		t.Fatal("expected data to be captured by renderer")
	}
}

func TestViewRecipeHandler_ReturnsNotFoundWhenRecipeDoesNotExist(t *testing.T) {
	repo := &fakes.RecipeRepository{
		GetRecipeFunc: func(ctx context.Context, id int) (recipes.Recipe, error) {
			return recipes.Recipe{}, domain.ErrNotFound
		},
	}

	mockRenderer := &tmocks.MockRenderer{
		RenderErrorFunc: func(w http.ResponseWriter, r *http.Request, statusCode int, message string) {
			w.WriteHeader(statusCode)
		},
	}

	h := &Handler{
		Recipes:  newRecipeService(repo),
		Renderer: mockRenderer,
	}

	req := httptest.NewRequest(http.MethodGet, "/recipes/999", nil)
	req.SetPathValue("id", "999")
	rec := httptest.NewRecorder()

	h.ViewRecipeHandler(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Errorf("expected status %d, got %d", http.StatusNotFound, rec.Code)
	}
}

func TestViewRecipeHandler_ReturnsBadRequestWhenIDMissing(t *testing.T) {
	mockRenderer := &tmocks.MockRenderer{
		RenderErrorFunc: func(w http.ResponseWriter, r *http.Request, statusCode int, message string) {
			w.WriteHeader(statusCode)
		},
	}

	h := &Handler{
		Renderer: mockRenderer,
	}

	req := httptest.NewRequest(http.MethodGet, "/recipes/", nil)
	rec := httptest.NewRecorder()

	h.ViewRecipeHandler(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected status %d, got %d", http.StatusBadRequest, rec.Code)
	}
}

func TestPostCreateRecipeHandler_RedirectsToLoginWhenNotAuthenticated(t *testing.T) {
	h := &Handler{Accounts: newAccountService(&fakes.AccountRepository{})}

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	writer.WriteField("title", "Test Recipe")
	writer.WriteField("ingredients", "- flour")
	writer.WriteField("instructions", "Mix")
	writer.Close()

	req := httptest.NewRequest(http.MethodPost, "/recipes/create", body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rec := httptest.NewRecorder()

	h.PostCreateRecipeHandler(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Errorf("expected status %d, got %d", http.StatusSeeOther, rec.Code)
	}

	location := rec.Header().Get("Location")
	if location != "/login" {
		t.Errorf("expected redirect to /login, got %s", location)
	}
}

func TestPostCreateRecipeHandler_CreatesRecipeWhenAuthenticated(t *testing.T) {
	var capturedRecipe recipes.Recipe
	var assignedTagIDs []int
	repo := &fakes.RecipeRepository{
		InsertRecipeFunc: func(ctx context.Context, recipe recipes.Recipe) (int, error) {
			capturedRecipe = recipe
			return 123, nil
		},
		GetOrCreateTagFunc: func(ctx context.Context, name string) (recipes.Tag, error) {
			return recipes.Tag{ID: len(name), Name: name}, nil
		},
		AssignTagFunc: func(ctx context.Context, recipeID, tagID int) error {
			assignedTagIDs = append(assignedTagIDs, tagID)
			return nil
		},
	}

	h := &Handler{
		Recipes: newRecipeService(repo),
	}

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	writer.WriteField("title", "Test Recipe")
	writer.WriteField("description", "A delicious test recipe")
	writer.WriteField("ingredients", "- flour\n- sugar")
	writer.WriteField("instructions", "Mix and bake")
	writer.WriteField("preptime", "10")
	writer.WriteField("cooktime", "20")
	writer.WriteField("calories", "300")
	writer.WriteField("source", "https://example.com/recipe")
	writer.WriteField("tags", "dinner,easy")
	writer.Close()

	req := httptest.NewRequest(http.MethodPost, "/recipes/create", body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req = withUser(req, 1, "testuser")
	rec := httptest.NewRecorder()

	h.PostCreateRecipeHandler(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Errorf("expected status %d, got %d", http.StatusSeeOther, rec.Code)
	}

	location := rec.Header().Get("Location")
	if location != "/recipes/123" {
		t.Errorf("expected redirect to /recipes/123, got %s", location)
	}

	if capturedRecipe.Title != "Test Recipe" {
		t.Errorf("expected title 'Test Recipe', got '%s'", capturedRecipe.Title)
	}

	if capturedRecipe.Description != "A delicious test recipe" {
		t.Errorf("expected description 'A delicious test recipe', got '%s'", capturedRecipe.Description)
	}

	if capturedRecipe.PrepTime != 10 {
		t.Errorf("expected prep time 10, got %d", capturedRecipe.PrepTime)
	}

	if capturedRecipe.Source != "https://example.com/recipe" {
		t.Errorf("expected source 'https://example.com/recipe', got '%s'", capturedRecipe.Source)
	}

	if capturedRecipe.AuthorID != 1 {
		t.Errorf("expected author ID 1, got %d", capturedRecipe.AuthorID)
	}

	if want := []int{len("dinner"), len("easy")}; !slices.Equal(assignedTagIDs, want) {
		t.Errorf("expected tags %v, got %v", want, assignedTagIDs)
	}
}

func TestPostCreateRecipeHandler_ReturnsBadRequestWhenFormInvalid(t *testing.T) {
	h := &Handler{Accounts: newAccountService(&fakes.AccountRepository{})}

	req := httptest.NewRequest(http.MethodPost, "/recipes/create", strings.NewReader("invalid"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()

	h.PostCreateRecipeHandler(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected status %d, got %d", http.StatusBadRequest, rec.Code)
	}
}

func TestPostCreateRecipeHandler_ReturnsBadRequestWhenPrepTimeInvalid(t *testing.T) {
	h := &Handler{Accounts: newAccountService(&fakes.AccountRepository{})}

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	writer.WriteField("title", "Test Recipe")
	writer.WriteField("ingredients", "- flour")
	writer.WriteField("instructions", "Mix")
	writer.WriteField("preptime", "invalid")
	writer.Close()

	req := httptest.NewRequest(http.MethodPost, "/recipes/create", body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req = withUser(req, 1, "testuser")
	rec := httptest.NewRecorder()

	h.PostCreateRecipeHandler(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected status %d, got %d", http.StatusBadRequest, rec.Code)
	}
}

func TestPostUpdateRecipeHandler_UpdatesRecipeWhenUserIsAuthor(t *testing.T) {
	var updatedRecipe recipes.Recipe
	repo := &fakes.RecipeRepository{
		GetRecipeFunc: func(ctx context.Context, id int) (recipes.Recipe, error) {
			return recipes.Recipe{ID: 1, AuthorID: 1, Title: "Original"}, nil
		},
		UpdateRecipeFunc: func(ctx context.Context, recipe recipes.Recipe) error {
			updatedRecipe = recipe
			return nil
		},
		SetImageFunc: func(ctx context.Context, recipeID int, image, thumbnail []byte, updatedAt time.Time) error {
			t.Error("expected the image to stay unchanged when none was uploaded")
			return nil
		},
	}

	h := &Handler{
		Recipes: newRecipeService(repo),
	}

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	writer.WriteField("title", "Updated Recipe")
	writer.WriteField("ingredients", "- updated flour")
	writer.WriteField("instructions", "Updated instructions")
	writer.WriteField("preptime", "15")
	writer.WriteField("cooktime", "25")
	writer.WriteField("calories", "350")
	writer.Close()

	req := httptest.NewRequest(http.MethodPost, "/recipes/1/update", body)
	req.SetPathValue("id", "1")
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req = withUser(req, 1, "testuser")
	rec := httptest.NewRecorder()

	h.PostUpdateRecipeHandler(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Errorf("expected status %d, got %d", http.StatusSeeOther, rec.Code)
	}

	location := rec.Header().Get("Location")
	if location != "/recipes/1" {
		t.Errorf("expected redirect to /recipes/1, got %s", location)
	}

	if updatedRecipe.Title != "Updated Recipe" {
		t.Errorf("expected title to be updated, got %q", updatedRecipe.Title)
	}
}

func TestPostUpdateRecipeHandler_ReturnsForbiddenWhenUserIsNotAuthor(t *testing.T) {
	repo := &fakes.RecipeRepository{
		GetRecipeFunc: func(ctx context.Context, id int) (recipes.Recipe, error) {
			return recipes.Recipe{ID: 1, AuthorID: 1, Title: "Original"}, nil
		},
	}

	h := &Handler{
		Recipes: newRecipeService(repo),
	}

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	writer.WriteField("title", "Hacked Recipe")
	writer.Close()

	req := httptest.NewRequest(http.MethodPost, "/recipes/1/update", body)
	req.SetPathValue("id", "1")
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req = withUser(req, 2, "otheruser")
	rec := httptest.NewRecorder()

	h.PostUpdateRecipeHandler(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("expected status %d, got %d", http.StatusForbidden, rec.Code)
	}
}

func TestDeleteRecipeHandler_DeletesRecipeWhenUserIsAuthor(t *testing.T) {
	deleteCalled := false
	repo := &fakes.RecipeRepository{
		GetRecipeFunc: func(ctx context.Context, id int) (recipes.Recipe, error) {
			return recipes.Recipe{ID: 1, AuthorID: 1}, nil
		},
		DeleteRecipeFunc: func(ctx context.Context, id int) error {
			deleteCalled = true
			return nil
		},
	}

	h := &Handler{
		Recipes: newRecipeService(repo),
	}

	req := httptest.NewRequest(http.MethodDelete, "/recipes/1/delete", nil)
	req.SetPathValue("id", "1")
	req = withUser(req, 1, "testuser")
	rec := httptest.NewRecorder()

	h.DeleteRecipeHandler(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, rec.Code)
	}

	if !deleteCalled {
		t.Error("expected delete to be called")
	}
}

func TestDeleteRecipeHandler_ReturnsForbiddenWhenUserIsNotAuthor(t *testing.T) {
	repo := &fakes.RecipeRepository{
		GetRecipeFunc: func(ctx context.Context, id int) (recipes.Recipe, error) {
			return recipes.Recipe{ID: 1, AuthorID: 1}, nil
		},
	}

	h := &Handler{
		Recipes: newRecipeService(repo),
	}

	req := httptest.NewRequest(http.MethodDelete, "/recipes/1/delete", nil)
	req.SetPathValue("id", "1")
	req = withUser(req, 2, "otheruser")
	rec := httptest.NewRecorder()

	h.DeleteRecipeHandler(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("expected status %d, got %d", http.StatusForbidden, rec.Code)
	}
}

func TestDeleteRecipeHandler_ReturnsUnauthorizedWhenNotLoggedIn(t *testing.T) {
	h := &Handler{Accounts: newAccountService(&fakes.AccountRepository{})}

	req := httptest.NewRequest(http.MethodDelete, "/recipes/1/delete", nil)
	req.SetPathValue("id", "1")
	rec := httptest.NewRecorder()

	h.DeleteRecipeHandler(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected status %d, got %d", http.StatusUnauthorized, rec.Code)
	}
}

func TestCommentHTMXHandler_AddsCommentWhenAuthenticated(t *testing.T) {
	var capturedComment recipes.Comment
	repo := &fakes.RecipeRepository{
		InsertCommentFunc: func(ctx context.Context, comment recipes.Comment) (recipes.Comment, error) {
			capturedComment = comment
			comment.ID = 1
			return comment, nil
		},
	}

	mockRenderer := &tmocks.MockRenderer{
		RenderFragmentFunc: func(w http.ResponseWriter, name string, data any) {
			w.WriteHeader(http.StatusOK)
		},
	}

	h := &Handler{
		Recipes:  newRecipeService(repo),
		Renderer: mockRenderer,
	}

	form := url.Values{}
	form.Set("comment", "Test comment")

	req := httptest.NewRequest(http.MethodPost, "/recipes/1/comment", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetPathValue("id", "1")
	req = withUser(req, 1, "testuser")
	rec := httptest.NewRecorder()

	h.CommentHTMXHandler(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, rec.Code)
	}

	if capturedComment.ContentMD != "Test comment" {
		t.Errorf("expected comment content 'Test comment', got '%s'", capturedComment.ContentMD)
	}

	if capturedComment.RecipeID != 1 {
		t.Errorf("expected recipe ID 1, got %d", capturedComment.RecipeID)
	}
}

func TestCommentHTMXHandler_ReturnsUnauthorizedWhenNotLoggedIn(t *testing.T) {
	h := &Handler{Accounts: newAccountService(&fakes.AccountRepository{})}

	form := url.Values{}
	form.Set("comment", "Test comment")

	req := httptest.NewRequest(http.MethodPost, "/recipes/1/comment", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetPathValue("id", "1")
	rec := httptest.NewRecorder()

	h.CommentHTMXHandler(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected status %d, got %d", http.StatusUnauthorized, rec.Code)
	}
}

func TestCommentHTMXHandler_ReturnsBadRequestWhenCommentEmpty(t *testing.T) {
	h := &Handler{Accounts: newAccountService(&fakes.AccountRepository{})}

	form := url.Values{}
	form.Set("comment", "")

	req := httptest.NewRequest(http.MethodPost, "/recipes/1/comment", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetPathValue("id", "1")
	req = withUser(req, 1, "testuser")
	rec := httptest.NewRecorder()

	h.CommentHTMXHandler(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected status %d, got %d", http.StatusBadRequest, rec.Code)
	}
}

func TestUpdateCommentHandler_UpdatesCommentWhenUserIsAuthor(t *testing.T) {
	repo := &fakes.RecipeRepository{
		GetCommentFunc: func(ctx context.Context, commentID int) (recipes.Comment, error) {
			return recipes.Comment{ID: commentID, AuthorID: 1, ContentMD: "Original"}, nil
		},
		UpdateCommentFunc: func(ctx context.Context, comment recipes.Comment) (recipes.Comment, error) {
			return comment, nil
		},
	}

	mockRenderer := &tmocks.MockRenderer{
		RenderFragmentFunc: func(w http.ResponseWriter, name string, data any) {
			w.WriteHeader(http.StatusOK)
		},
	}

	h := &Handler{
		Recipes:  newRecipeService(repo),
		Renderer: mockRenderer,
	}

	form := url.Values{}
	form.Set("comment", "Updated comment")

	req := httptest.NewRequest(http.MethodPut, "/comments/1", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetPathValue("id", "1")
	req = withUser(req, 1, "testuser")
	rec := httptest.NewRecorder()

	h.UpdateCommentHandler(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, rec.Code)
	}
}

func TestUpdateCommentHandler_ReturnsForbiddenWhenUserIsNotAuthor(t *testing.T) {
	repo := &fakes.RecipeRepository{
		GetCommentFunc: func(ctx context.Context, commentID int) (recipes.Comment, error) {
			return recipes.Comment{ID: commentID, AuthorID: 1, ContentMD: "Original"}, nil
		},
	}

	h := &Handler{
		Recipes: newRecipeService(repo),
	}

	form := url.Values{}
	form.Set("comment", "Hacked comment")

	req := httptest.NewRequest(http.MethodPut, "/comments/1", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetPathValue("id", "1")
	req = withUser(req, 2, "otheruser")
	rec := httptest.NewRecorder()

	h.UpdateCommentHandler(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("expected status %d, got %d", http.StatusForbidden, rec.Code)
	}
}

func TestDeleteCommentHandler_DeletesCommentWhenUserIsAuthor(t *testing.T) {
	deleteCalled := false
	repo := &fakes.RecipeRepository{
		GetCommentFunc: func(ctx context.Context, commentID int) (recipes.Comment, error) {
			return recipes.Comment{ID: commentID, AuthorID: 1}, nil
		},
		DeleteCommentFunc: func(ctx context.Context, commentID int) error {
			deleteCalled = true
			return nil
		},
	}

	h := &Handler{
		Recipes: newRecipeService(repo),
	}

	req := httptest.NewRequest(http.MethodDelete, "/comments/1", nil)
	req.SetPathValue("id", "1")
	req = withUser(req, 1, "testuser")
	rec := httptest.NewRecorder()

	h.DeleteCommentHandler(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, rec.Code)
	}

	if !deleteCalled {
		t.Error("expected delete to be called")
	}
}

func TestDeleteCommentHandler_ReturnsForbiddenWhenUserIsNotAuthor(t *testing.T) {
	repo := &fakes.RecipeRepository{
		GetCommentFunc: func(ctx context.Context, commentID int) (recipes.Comment, error) {
			return recipes.Comment{ID: commentID, AuthorID: 1}, nil
		},
	}

	h := &Handler{
		Recipes: newRecipeService(repo),
	}

	req := httptest.NewRequest(http.MethodDelete, "/comments/1", nil)
	req.SetPathValue("id", "1")
	req = withUser(req, 2, "otheruser")
	rec := httptest.NewRecorder()

	h.DeleteCommentHandler(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("expected status %d, got %d", http.StatusForbidden, rec.Code)
	}
}

func TestRandomRecipeHandler_RedirectsToRandomRecipe(t *testing.T) {
	repo := &fakes.RecipeRepository{
		GetRandomRecipeIDFunc: func(ctx context.Context) (int, error) {
			return 42, nil
		},
	}

	h := &Handler{
		Recipes: newRecipeService(repo),
	}

	req := httptest.NewRequest(http.MethodGet, "/recipes/random", nil)
	rec := httptest.NewRecorder()

	h.RandomRecipeHandler(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Errorf("expected status %d, got %d", http.StatusSeeOther, rec.Code)
	}

	location := rec.Header().Get("Location")
	if location != "/recipes/42" {
		t.Errorf("expected redirect to /recipes/42, got %s", location)
	}
}

func TestGetUpdateRecipeHandler_RendersPageWhenUserIsAuthor(t *testing.T) {
	repo := &fakes.RecipeRepository{
		GetRecipeFunc: func(ctx context.Context, id int) (recipes.Recipe, error) {
			return recipes.Recipe{ID: 1, AuthorID: 1, Title: "My Recipe"}, nil
		},
		GetTagsFunc: func(ctx context.Context, recipeIDs ...int) (map[int][]recipes.Tag, error) {
			return map[int][]recipes.Tag{1: {}}, nil
		},
	}

	var capturedData any
	mockRenderer := &tmocks.MockRenderer{
		RenderPageFunc: func(w http.ResponseWriter, name string, data any) {
			capturedData = data
			w.WriteHeader(http.StatusOK)
		},
	}

	h := &Handler{
		Recipes:  newRecipeService(repo),
		Renderer: mockRenderer,
	}

	req := httptest.NewRequest(http.MethodGet, "/recipes/1/update", nil)
	req.SetPathValue("id", "1")
	req = withUser(req, 1, "testuser")
	rec := httptest.NewRecorder()

	h.GetUpdateRecipeHandler(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, rec.Code)
	}

	if capturedData == nil {
		t.Fatal("expected data to be captured by renderer")
	}
}

func TestGetUpdateRecipeHandler_ReturnsForbiddenWhenUserIsNotAuthor(t *testing.T) {
	repo := &fakes.RecipeRepository{
		GetRecipeFunc: func(ctx context.Context, id int) (recipes.Recipe, error) {
			return recipes.Recipe{ID: 1, AuthorID: 1, Title: "Someone Else's Recipe"}, nil
		},
	}

	mockRenderer := &tmocks.MockRenderer{
		RenderErrorFunc: func(w http.ResponseWriter, r *http.Request, statusCode int, message string) {
			w.WriteHeader(statusCode)
		},
	}

	h := &Handler{
		Recipes:  newRecipeService(repo),
		Renderer: mockRenderer,
	}

	req := httptest.NewRequest(http.MethodGet, "/recipes/1/update", nil)
	req.SetPathValue("id", "1")
	req = withUser(req, 2, "otheruser")
	rec := httptest.NewRecorder()

	h.GetUpdateRecipeHandler(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("expected status %d, got %d", http.StatusForbidden, rec.Code)
	}
}

func TestRandomRecipeHandler_RedirectsToListWhenNoRecipes(t *testing.T) {
	repo := &fakes.RecipeRepository{
		GetRandomRecipeIDFunc: func(ctx context.Context) (int, error) {
			return 0, errors.New("no recipes")
		},
	}

	h := &Handler{
		Recipes: newRecipeService(repo),
	}

	req := httptest.NewRequest(http.MethodGet, "/recipes/random", nil)
	rec := httptest.NewRecorder()

	h.RandomRecipeHandler(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Errorf("expected status %d, got %d", http.StatusSeeOther, rec.Code)
	}

	location := rec.Header().Get("Location")
	if location != "/recipes" {
		t.Errorf("expected redirect to /recipes, got %s", location)
	}
}

func TestFilterRecipesHTMXHandler_FiltersRecipesBySearchQuery(t *testing.T) {
	var capturedFilter recipes.Filter
	repo := &fakes.RecipeRepository{
		ListRecipesFunc: func(ctx context.Context, filter recipes.Filter) ([]recipes.RecipeListItem, error) {
			capturedFilter = filter
			return []recipes.RecipeListItem{{ID: 1, Title: "Pasta"}}, nil
		},
		CountRecipesFunc: func(ctx context.Context, filter recipes.Filter) (int, error) {
			return 1, nil
		},
		GetTagsFunc: func(ctx context.Context, recipeIDs ...int) (map[int][]recipes.Tag, error) {
			return map[int][]recipes.Tag{}, nil
		},
	}

	mockRenderer := &tmocks.MockRenderer{
		RenderFragmentFunc: func(w http.ResponseWriter, name string, data any) {
			w.WriteHeader(http.StatusOK)
		},
	}

	h := &Handler{
		Recipes:  newRecipeService(repo),
		Renderer: mockRenderer,
	}

	form := url.Values{}
	form.Set("search", "pasta")

	req := httptest.NewRequest(http.MethodPost, "/recipes/filter", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()

	h.FilterRecipesHTMXHandler(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, rec.Code)
	}

	if capturedFilter.Search != "pasta" {
		t.Errorf("expected search 'pasta', got '%s'", capturedFilter.Search)
	}
}

func TestFilterRecipesHTMXHandler_FiltersRecipesByTags(t *testing.T) {
	var capturedFilter recipes.Filter
	repo := &fakes.RecipeRepository{
		ListRecipesFunc: func(ctx context.Context, filter recipes.Filter) ([]recipes.RecipeListItem, error) {
			capturedFilter = filter
			return []recipes.RecipeListItem{}, nil
		},
		CountRecipesFunc: func(ctx context.Context, filter recipes.Filter) (int, error) {
			return 0, nil
		},
		GetTagsFunc: func(ctx context.Context, recipeIDs ...int) (map[int][]recipes.Tag, error) {
			return map[int][]recipes.Tag{}, nil
		},
	}

	mockRenderer := &tmocks.MockRenderer{
		RenderFragmentFunc: func(w http.ResponseWriter, name string, data any) {
			w.WriteHeader(http.StatusOK)
		},
	}

	h := &Handler{
		Recipes:  newRecipeService(repo),
		Renderer: mockRenderer,
	}

	form := url.Values{}
	form.Set("tags", "dinner,easy,quick")

	req := httptest.NewRequest(http.MethodPost, "/recipes/filter", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()

	h.FilterRecipesHTMXHandler(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, rec.Code)
	}

	if len(capturedFilter.Tags) != 3 {
		t.Errorf("expected 3 tags, got %d", len(capturedFilter.Tags))
	}
}

func TestFilterRecipesHTMXHandler_FiltersRecipesByNumericValues(t *testing.T) {
	var capturedFilter recipes.Filter
	repo := &fakes.RecipeRepository{
		ListRecipesFunc: func(ctx context.Context, filter recipes.Filter) ([]recipes.RecipeListItem, error) {
			capturedFilter = filter
			return []recipes.RecipeListItem{}, nil
		},
		CountRecipesFunc: func(ctx context.Context, filter recipes.Filter) (int, error) {
			return 0, nil
		},
		GetTagsFunc: func(ctx context.Context, recipeIDs ...int) (map[int][]recipes.Tag, error) {
			return map[int][]recipes.Tag{}, nil
		},
	}

	mockRenderer := &tmocks.MockRenderer{
		RenderFragmentFunc: func(w http.ResponseWriter, name string, data any) {
			w.WriteHeader(http.StatusOK)
		},
	}

	h := &Handler{
		Recipes:  newRecipeService(repo),
		Renderer: mockRenderer,
	}

	form := url.Values{}
	form.Set("calories_value", "500")
	form.Set("calories_op", "lte")
	form.Set("prep_time_value", "30")
	form.Set("prep_time_op", "lte")

	req := httptest.NewRequest(http.MethodPost, "/recipes/filter", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()

	h.FilterRecipesHTMXHandler(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, rec.Code)
	}

	if capturedFilter.Calories.Value != 500 {
		t.Errorf("expected calories value 500, got %d", capturedFilter.Calories.Value)
	}

	if capturedFilter.Calories.Comparison != "lte" {
		t.Errorf("expected calories op 'lte', got '%s'", capturedFilter.Calories.Comparison)
	}

	if capturedFilter.PrepTime.Value != 30 {
		t.Errorf("expected prep time value 30, got %d", capturedFilter.PrepTime.Value)
	}
}

func TestFilterRecipesHTMXHandler_HandlesPagination(t *testing.T) {
	var capturedFilter recipes.Filter
	repo := &fakes.RecipeRepository{
		ListRecipesFunc: func(ctx context.Context, filter recipes.Filter) ([]recipes.RecipeListItem, error) {
			capturedFilter = filter
			return []recipes.RecipeListItem{}, nil
		},
		CountRecipesFunc: func(ctx context.Context, filter recipes.Filter) (int, error) {
			return 100, nil
		},
		GetTagsFunc: func(ctx context.Context, recipeIDs ...int) (map[int][]recipes.Tag, error) {
			return map[int][]recipes.Tag{}, nil
		},
	}

	mockRenderer := &tmocks.MockRenderer{
		RenderFragmentFunc: func(w http.ResponseWriter, name string, data any) {
			w.WriteHeader(http.StatusOK)
		},
	}

	h := &Handler{
		Recipes:  newRecipeService(repo),
		Renderer: mockRenderer,
	}

	form := url.Values{}
	form.Set("page", "2")

	req := httptest.NewRequest(http.MethodPost, "/recipes/filter", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()

	h.FilterRecipesHTMXHandler(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, rec.Code)
	}

	// page=2 means offset should be (2-1)*20 = 20
	if capturedFilter.Offset() != 20 {
		t.Errorf("expected offset 20, got %d", capturedFilter.Offset())
	}

	if capturedFilter.PageSize != accounts.DefaultPageSize {
		t.Errorf("expected limit %d, got %d", accounts.DefaultPageSize, capturedFilter.PageSize)
	}
}

func TestFilterRecipesHTMXHandler_SetsViewModeWhenValidParamProvided(t *testing.T) {
	tests := []struct {
		name          string
		viewModeParam string
		expectedMode  string
	}{
		{"grid mode", "grid", "grid"},
		{"list mode", "list", "list"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakes.RecipeRepository{
				ListRecipesFunc: func(ctx context.Context, filter recipes.Filter) ([]recipes.RecipeListItem, error) {
					return []recipes.RecipeListItem{}, nil
				},
				CountRecipesFunc: func(ctx context.Context, filter recipes.Filter) (int, error) {
					return 0, nil
				},
				GetTagsFunc: func(ctx context.Context, recipeIDs ...int) (map[int][]recipes.Tag, error) {
					return map[int][]recipes.Tag{}, nil
				},
			}

			var capturedViewMode string
			mockRenderer := &tmocks.MockRenderer{
				RenderFragmentFunc: func(w http.ResponseWriter, name string, data any) {
					if d, ok := data.(recipeListData); ok {
						capturedViewMode = d.ViewMode
					}
					w.WriteHeader(http.StatusOK)
				},
			}

			h := &Handler{
				Recipes:  newRecipeService(repo),
				Renderer: mockRenderer,
			}

			form := url.Values{}
			form.Set("view_mode", tt.viewModeParam)

			req := httptest.NewRequest(http.MethodPost, "/recipes/filter", strings.NewReader(form.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			rec := httptest.NewRecorder()

			h.FilterRecipesHTMXHandler(rec, req)

			if rec.Code != http.StatusOK {
				t.Errorf("expected status %d, got %d", http.StatusOK, rec.Code)
			}

			if capturedViewMode != tt.expectedMode {
				t.Errorf("expected view mode '%s', got '%s'", tt.expectedMode, capturedViewMode)
			}
		})
	}
}

func TestFilterRecipesHTMXHandler_UsesDefaultViewModeWhenInvalidParamProvided(t *testing.T) {
	tests := []struct {
		name          string
		viewModeParam string
	}{
		{"invalid value", "invalid"},
		{"empty value", ""},
		{"numeric value", "123"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakes.RecipeRepository{
				ListRecipesFunc: func(ctx context.Context, filter recipes.Filter) ([]recipes.RecipeListItem, error) {
					return []recipes.RecipeListItem{}, nil
				},
				CountRecipesFunc: func(ctx context.Context, filter recipes.Filter) (int, error) {
					return 0, nil
				},
				GetTagsFunc: func(ctx context.Context, recipeIDs ...int) (map[int][]recipes.Tag, error) {
					return map[int][]recipes.Tag{}, nil
				},
			}

			var capturedViewMode string
			mockRenderer := &tmocks.MockRenderer{
				RenderFragmentFunc: func(w http.ResponseWriter, name string, data any) {
					if d, ok := data.(recipeListData); ok {
						capturedViewMode = d.ViewMode
					}
					w.WriteHeader(http.StatusOK)
				},
			}

			h := &Handler{
				Recipes:  newRecipeService(repo),
				Renderer: mockRenderer,
			}

			form := url.Values{}
			if tt.viewModeParam != "" {
				form.Set("view_mode", tt.viewModeParam)
			}

			req := httptest.NewRequest(http.MethodPost, "/recipes/filter", strings.NewReader(form.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			rec := httptest.NewRecorder()

			h.FilterRecipesHTMXHandler(rec, req)

			if rec.Code != http.StatusOK {
				t.Errorf("expected status %d, got %d", http.StatusOK, rec.Code)
			}

			if capturedViewMode != accounts.DefaultViewMode {
				t.Errorf("expected default view mode '%s', got '%s'", accounts.DefaultViewMode, capturedViewMode)
			}
		})
	}
}

func TestFilterRecipesHTMXHandler_PersistsViewModeForLoggedInUser(t *testing.T) {
	repo := &fakes.RecipeRepository{
		ListRecipesFunc: func(ctx context.Context, filter recipes.Filter) ([]recipes.RecipeListItem, error) {
			return []recipes.RecipeListItem{}, nil
		},
		CountRecipesFunc: func(ctx context.Context, filter recipes.Filter) (int, error) {
			return 0, nil
		},
		GetTagsFunc: func(ctx context.Context, recipeIDs ...int) (map[int][]recipes.Tag, error) {
			return map[int][]recipes.Tag{}, nil
		},
		GetUserTagsFunc: func(ctx context.Context, userID int, recipeIDs ...int) (map[int][]recipes.UserTag, error) {
			return map[int][]recipes.UserTag{}, nil
		},
	}

	mockRenderer := &tmocks.MockRenderer{
		RenderFragmentFunc: func(w http.ResponseWriter, name string, data any) {
			w.WriteHeader(http.StatusOK)
		},
	}

	var savedUserID int
	var savedViewMode string
	accountRepo := &fakes.AccountRepository{
		GetPreferencesFunc: func(ctx context.Context, userID int) (accounts.Preferences, error) {
			return accounts.Preferences{PageSize: accounts.DefaultPageSize}, nil
		},
		SetViewModeFunc: func(ctx context.Context, userID int, viewMode string) error {
			savedUserID = userID
			savedViewMode = viewMode
			return nil
		},
	}

	h := &Handler{
		Recipes:  newRecipeService(repo),
		Renderer: mockRenderer,
		Accounts: newAccountService(accountRepo),
	}

	form := url.Values{}
	form.Set("view_mode", "list")

	req := httptest.NewRequest(http.MethodPost, "/recipes/filter", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req = withUser(req, 1, "testuser")
	rec := httptest.NewRecorder()

	h.FilterRecipesHTMXHandler(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, rec.Code)
	}

	if savedUserID != 1 {
		t.Errorf("expected SetViewMode called with user ID 1, got %d", savedUserID)
	}

	if savedViewMode != "list" {
		t.Errorf("expected SetViewMode called with 'list', got '%s'", savedViewMode)
	}
}

func TestFilterRecipesHTMXHandler_UsesStoredPreferenceWhenNoViewModeParam(t *testing.T) {
	repo := &fakes.RecipeRepository{
		ListRecipesFunc: func(ctx context.Context, filter recipes.Filter) ([]recipes.RecipeListItem, error) {
			return []recipes.RecipeListItem{}, nil
		},
		CountRecipesFunc: func(ctx context.Context, filter recipes.Filter) (int, error) {
			return 0, nil
		},
		GetTagsFunc: func(ctx context.Context, recipeIDs ...int) (map[int][]recipes.Tag, error) {
			return map[int][]recipes.Tag{}, nil
		},
		GetUserTagsFunc: func(ctx context.Context, userID int, recipeIDs ...int) (map[int][]recipes.UserTag, error) {
			return map[int][]recipes.UserTag{}, nil
		},
	}

	var capturedViewMode string
	mockRenderer := &tmocks.MockRenderer{
		RenderFragmentFunc: func(w http.ResponseWriter, name string, data any) {
			if d, ok := data.(recipeListData); ok {
				capturedViewMode = d.ViewMode
			}
			w.WriteHeader(http.StatusOK)
		},
	}

	h := &Handler{
		Recipes:  newRecipeService(repo),
		Renderer: mockRenderer,
	}

	form := url.Values{}
	// No view_mode param set

	req := httptest.NewRequest(http.MethodPost, "/recipes/filter", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	userInfo := &auth.UserInfo{IsLoggedIn: true, UserID: 1, ViewMode: accounts.ViewModeList}
	req = req.WithContext(auth.ContextWithUserInfo(req.Context(), userInfo))
	rec := httptest.NewRecorder()

	h.FilterRecipesHTMXHandler(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, rec.Code)
	}

	if capturedViewMode != "list" {
		t.Errorf("expected view mode 'list' from stored preference, got '%s'", capturedViewMode)
	}
}

func TestSetViewModeHandler_ReturnsOKWhenValidMode(t *testing.T) {
	tests := []struct {
		name     string
		viewMode string
	}{
		{"grid mode", "grid"},
		{"list mode", "list"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var savedViewMode string
			accountRepo := &fakes.AccountRepository{
				SetViewModeFunc: func(ctx context.Context, userID int, viewMode string) error {
					savedViewMode = viewMode
					return nil
				},
			}

			h := &Handler{
				Accounts: newAccountService(accountRepo),
			}

			form := url.Values{}
			form.Set("view_mode", tt.viewMode)

			req := httptest.NewRequest(http.MethodPost, "/api/preferences/view-mode", strings.NewReader(form.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req = withUser(req, 1, "testuser")
			rec := httptest.NewRecorder()

			h.SetViewModeHandler(rec, req)

			if rec.Code != http.StatusOK {
				t.Errorf("expected status %d, got %d", http.StatusOK, rec.Code)
			}

			if savedViewMode != tt.viewMode {
				t.Errorf("expected view mode '%s' to be saved, got '%s'", tt.viewMode, savedViewMode)
			}
		})
	}
}

func TestSetViewModeHandler_ReturnsBadRequestWhenInvalidMode(t *testing.T) {
	tests := []struct {
		name     string
		viewMode string
	}{
		{"invalid value", "invalid"},
		{"empty value", ""},
		{"numeric value", "123"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setViewModeCalled := false
			accountRepo := &fakes.AccountRepository{
				SetViewModeFunc: func(ctx context.Context, userID int, viewMode string) error {
					setViewModeCalled = true
					return nil
				},
			}

			h := &Handler{
				Accounts: newAccountService(accountRepo),
			}

			form := url.Values{}
			form.Set("view_mode", tt.viewMode)

			req := httptest.NewRequest(http.MethodPost, "/api/preferences/view-mode", strings.NewReader(form.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req = withUser(req, 1, "testuser")
			rec := httptest.NewRecorder()

			h.SetViewModeHandler(rec, req)

			if rec.Code != http.StatusBadRequest {
				t.Errorf("expected status %d, got %d", http.StatusBadRequest, rec.Code)
			}

			if setViewModeCalled {
				t.Error("SetViewMode should not be called for invalid view mode")
			}
		})
	}
}

func TestSetViewModeHandler_ReturnsUnauthorizedWhenNotLoggedIn(t *testing.T) {
	setViewModeCalled := false
	accountRepo := &fakes.AccountRepository{
		SetViewModeFunc: func(ctx context.Context, userID int, viewMode string) error {
			setViewModeCalled = true
			return nil
		},
	}

	h := &Handler{
		Accounts: newAccountService(accountRepo),
	}

	form := url.Values{}
	form.Set("view_mode", "list")

	req := httptest.NewRequest(http.MethodPost, "/api/preferences/view-mode", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()

	h.SetViewModeHandler(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected status %d, got %d", http.StatusUnauthorized, rec.Code)
	}

	if setViewModeCalled {
		t.Error("SetViewMode should not be called when user is not logged in")
	}
}

func postRecipeForm(t *testing.T, handle http.HandlerFunc, fields map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	for name, value := range fields {
		writer.WriteField(name, value)
	}
	writer.Close()

	req := httptest.NewRequest(http.MethodPost, "/recipes/1/update", body)
	req.SetPathValue("id", "1")
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rec := httptest.NewRecorder()
	handle(rec, withUser(req, 1, "testuser"))
	return rec
}

func TestPostRecipeForm_ShowsFormWithMessageAndEnteredValuesWhenInputIsInvalid(t *testing.T) {
	h := &Handler{
		Recipes: newRecipeService(&fakes.RecipeRepository{
			GetRecipeFunc: func(ctx context.Context, id int) (recipes.Recipe, error) {
				return recipes.Recipe{ID: 1, AuthorID: 1, Title: "Stored title", ImageUpdatedAt: &imageUpdatedAt}, nil
			},
			InsertRecipeFunc: func(ctx context.Context, recipe recipes.Recipe) (int, error) {
				t.Error("expected the recipe not to be created")
				return 0, nil
			},
			UpdateRecipeFunc: func(ctx context.Context, recipe recipes.Recipe) error {
				t.Error("expected the recipe not to be updated")
				return nil
			},
		}),
		Renderer: templates.NewRenderer(templates.Templates),
	}
	valid := map[string]string{
		"title": "Entered title", "description": "Entered description", "ingredients": "- entered flour",
		"instructions": "Entered instructions", "source": "Entered source", "tags": "entered,tags",
		"preptime": "15", "cooktime": "25", "calories": "350", "cropped_image_data": "data:image/png;base64,SGVsbG8=",
	}
	tests := []struct{ field, value, wantMessage string }{
		{"title", " ", "Title is required."},
		{"ingredients", "", "Ingredients are required."},
		{"instructions", " ", "Instructions are required."},
		{"preptime", "-5", "Prep time cannot be negative."},
		{"cooktime", "-5", "Cook time cannot be negative."},
		{"calories", "-5", "Calories cannot be negative."},
	}

	for page, handle := range map[string]http.HandlerFunc{"create": h.PostCreateRecipeHandler, "update": h.PostUpdateRecipeHandler} {
		for _, tt := range tests {
			t.Run(page+" with invalid "+tt.field, func(t *testing.T) {
				fields := maps.Clone(valid)
				fields[tt.field] = tt.value

				rec := postRecipeForm(t, handle, fields)

				if rec.Code != http.StatusBadRequest {
					t.Errorf("expected status %d, got %d", http.StatusBadRequest, rec.Code)
				}
				html := rec.Body.String()
				if !strings.Contains(html, `<div class="error">`+tt.wantMessage+`</div>`) {
					t.Errorf("expected the message %q", tt.wantMessage)
				}
				for name, value := range fields {
					if strings.TrimSpace(value) != "" && !strings.Contains(html, value) {
						t.Errorf("expected the entered %s %q to be kept", name, value)
					}
				}
			})
		}
	}
}

func TestListRecipesHandler_IgnoresUnknownComparison(t *testing.T) {
	var capturedFilter recipes.Filter
	h := &Handler{
		Recipes: newRecipeService(&fakes.RecipeRepository{
			ListRecipesFunc: func(ctx context.Context, filter recipes.Filter) ([]recipes.RecipeListItem, error) {
				capturedFilter = filter
				return nil, nil
			},
		}),
		Renderer: templates.NewRenderer(templates.Templates),
	}

	query := "calories_op=foo&calories_value=500&prep_time_op=lt&prep_time_value=30"
	rec := httptest.NewRecorder()
	h.ListRecipesHandler(rec, httptest.NewRequest(http.MethodGet, "/recipes?"+query, nil))
	if rec.Code != http.StatusOK || capturedFilter.Calories.IsSet() || !capturedFilter.PrepTime.IsSet() {
		t.Errorf("expected only the known comparison to be used, got status %d and %+v", rec.Code, capturedFilter)
	}

	req := httptest.NewRequest(http.MethodPost, "/recipes/filter", strings.NewReader(query))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec = httptest.NewRecorder()
	h.FilterRecipesHTMXHandler(rec, req)
	if rec.Code != http.StatusOK || capturedFilter.Calories.IsSet() || !capturedFilter.PrepTime.IsSet() {
		t.Errorf("expected only the known comparison to be used, got status %d and %+v", rec.Code, capturedFilter)
	}
	if got, want := rec.Header().Get("HX-Replace-Url"), "/recipes?prep_time_op=lt&prep_time_value=30"; got != want {
		t.Errorf("expected URL %q, got %q", want, got)
	}
}

func TestSetPageSizeHandler_OnlySavesAllowedPageSizes(t *testing.T) {
	tests := map[string]struct {
		wantStatus, wantSaved int
	}{
		"10":  {http.StatusOK, 10},
		"100": {http.StatusOK, 100},
		"9":   {http.StatusBadRequest, 0},
		"101": {http.StatusBadRequest, 0},
		"-20": {http.StatusBadRequest, 0},
		"abc": {http.StatusBadRequest, 0},
		"":    {http.StatusBadRequest, 0},
	}
	for value, tt := range tests {
		t.Run(value, func(t *testing.T) {
			saved := 0
			h := &Handler{Accounts: newAccountService(&fakes.AccountRepository{
				SetPageSizeFunc: func(ctx context.Context, userID, pageSize int) error {
					saved = pageSize
					return nil
				},
			})}
			form := url.Values{"page_size": {value}}
			req := httptest.NewRequest(http.MethodPost, "/api/preferences/page-size", strings.NewReader(form.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			rec := httptest.NewRecorder()

			h.SetPageSizeHandler(rec, withUser(req, 1, "testuser"))

			if rec.Code != tt.wantStatus || saved != tt.wantSaved {
				t.Errorf("expected status %d and page size %d, got %d and %d", tt.wantStatus, tt.wantSaved, rec.Code, saved)
			}
		})
	}
}

func TestUpdateCommentHandler_DoesNotNameAdminAsAuthorOfOrphanedComment(t *testing.T) {
	var got CommentTemplateData
	h := &Handler{
		Recipes: newRecipeService(&fakes.RecipeRepository{
			GetCommentFunc: func(_ context.Context, commentID int) (recipes.Comment, error) {
				return recipes.Comment{ID: commentID}, nil
			},
			UpdateCommentFunc: func(_ context.Context, comment recipes.Comment) (recipes.Comment, error) {
				return comment, nil
			},
		}),
		Renderer: &tmocks.MockRenderer{
			RenderFragmentFunc: func(_ http.ResponseWriter, _ string, data any) { got = data.(CommentTemplateData) },
		},
	}
	req := httptest.NewRequest(http.MethodPut, "/comments/1", strings.NewReader("comment=Updated"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetPathValue("id", "1")
	req = req.WithContext(auth.ContextWithUserInfo(req.Context(), &auth.UserInfo{IsLoggedIn: true, IsAdmin: true, UserID: 9, Username: "admin"}))

	h.UpdateCommentHandler(httptest.NewRecorder(), req)

	if got.Username != "Deleted user" || got.ContentMD != "Updated" {
		t.Errorf("expected the updated comment of a deleted user, got %+v", got)
	}
}

func TestPostUpdateRecipeHandler_RemovesImageWhenChecked(t *testing.T) {
	removed := 0
	h := &Handler{
		Recipes: newRecipeService(&fakes.RecipeRepository{
			GetRecipeFunc: func(ctx context.Context, id int) (recipes.Recipe, error) {
				return recipes.Recipe{ID: 1, AuthorID: 1, Title: "Stored title", ImageUpdatedAt: &imageUpdatedAt}, nil
			},
			DeleteImageFunc: func(ctx context.Context, recipeID int) error {
				removed = recipeID
				return nil
			},
		}),
		Renderer: templates.NewRenderer(templates.Templates),
	}
	fields := map[string]string{"title": "", "ingredients": "- flour", "instructions": "Bake", "remove_image": "1"}

	rec := postRecipeForm(t, h.PostUpdateRecipeHandler, fields)
	if rec.Code != http.StatusBadRequest || removed != 0 {
		t.Fatalf("expected the form to be rejected without removing the image, got status %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `name="remove_image" value="1" checked>`) {
		t.Error("expected the checkbox to stay checked")
	}

	fields["title"] = "Entered title"
	rec = postRecipeForm(t, h.PostUpdateRecipeHandler, fields)
	if rec.Code != http.StatusSeeOther || removed != 1 {
		t.Errorf("expected the image of recipe 1 to be removed, got status %d and recipe %d", rec.Code, removed)
	}
}

func TestViewRecipeHandler_ReturnsServerErrorWhenDatabaseFails(t *testing.T) {
	statusCode, message := 0, ""
	h := &Handler{
		Recipes: newRecipeService(&fakes.RecipeRepository{
			GetRecipeFunc: func(ctx context.Context, id int) (recipes.Recipe, error) {
				return recipes.Recipe{}, errors.New("connection lost")
			},
		}),
		Renderer: &tmocks.MockRenderer{RenderErrorFunc: func(_ http.ResponseWriter, _ *http.Request, code int, text string) {
			statusCode, message = code, text
		}},
	}
	req := httptest.NewRequest(http.MethodGet, "/recipes/1", nil)
	req.SetPathValue("id", "1")

	h.ViewRecipeHandler(httptest.NewRecorder(), req)

	if statusCode != http.StatusInternalServerError || message != auth.FailureMessage {
		t.Errorf("expected 500 with %q, got %d with %q", auth.FailureMessage, statusCode, message)
	}
}
