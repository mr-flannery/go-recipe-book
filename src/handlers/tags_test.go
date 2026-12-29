package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/mr-flannery/go-recipe-book/src/adapters/fakes"
	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/recipes"
)

func TestSearchTagsHandler_SearchesTagsByQuery(t *testing.T) {
	t.Run("returns matching tags when query matches", func(t *testing.T) {
		repo := &fakes.RecipeRepository{
			SearchTagsFunc: func(ctx context.Context, query string, limit int) ([]recipes.Tag, error) {
				return []recipes.Tag{
					{ID: 1, Name: "breakfast"},
					{ID: 2, Name: "brunch"},
				}, nil
			},
		}

		h := &Handler{Recipes: newRecipeService(repo)}
		req := httptest.NewRequest(http.MethodGet, "/api/tags/search?q=br", nil)
		rec := httptest.NewRecorder()

		h.SearchTagsHandler(rec, req)

		if rec.Code != http.StatusOK {
			t.Errorf("expected status %d, got %d", http.StatusOK, rec.Code)
		}

		var response TagSearchResponse
		json.NewDecoder(rec.Body).Decode(&response)

		if len(response.Tags) != 2 {
			t.Errorf("expected 2 tags, got %d", len(response.Tags))
		}
		if response.Tags[0] != "breakfast" {
			t.Errorf("expected first tag 'breakfast', got '%s'", response.Tags[0])
		}
	})

	t.Run("returns empty list when no tags match query", func(t *testing.T) {
		repo := &fakes.RecipeRepository{
			SearchTagsFunc: func(ctx context.Context, query string, limit int) ([]recipes.Tag, error) {
				return []recipes.Tag{}, nil
			},
		}

		h := &Handler{Recipes: newRecipeService(repo)}
		req := httptest.NewRequest(http.MethodGet, "/api/tags/search?q=xyz", nil)
		rec := httptest.NewRecorder()

		h.SearchTagsHandler(rec, req)

		if rec.Code != http.StatusOK {
			t.Errorf("expected status %d, got %d", http.StatusOK, rec.Code)
		}

		var response TagSearchResponse
		json.NewDecoder(rec.Body).Decode(&response)

		if len(response.Tags) != 0 {
			t.Errorf("expected 0 tags, got %d", len(response.Tags))
		}
	})

	t.Run("returns error when store fails", func(t *testing.T) {
		repo := &fakes.RecipeRepository{
			SearchTagsFunc: func(ctx context.Context, query string, limit int) ([]recipes.Tag, error) {
				return nil, errors.New("database error")
			},
		}

		h := &Handler{Recipes: newRecipeService(repo)}
		req := httptest.NewRequest(http.MethodGet, "/api/tags/search?q=test", nil)
		rec := httptest.NewRecorder()

		h.SearchTagsHandler(rec, req)

		if rec.Code != http.StatusInternalServerError {
			t.Errorf("expected status %d, got %d", http.StatusInternalServerError, rec.Code)
		}

		var response TagResponse
		json.NewDecoder(rec.Body).Decode(&response)

		if response.Success {
			t.Error("expected success to be false")
		}
	})
}

func TestSearchUserTagsHandler_SearchesUserSpecificTags(t *testing.T) {
	t.Run("returns unauthorized when session is invalid", func(t *testing.T) {
		h := &Handler{}
		req := httptest.NewRequest(http.MethodGet, "/api/tags/user/search?q=test", nil)
		rec := httptest.NewRecorder()

		h.SearchUserTagsHandler(rec, req)

		if rec.Code != http.StatusUnauthorized {
			t.Errorf("expected status %d, got %d", http.StatusUnauthorized, rec.Code)
		}
	})

	t.Run("returns matching user tags when authenticated", func(t *testing.T) {
		repo := &fakes.RecipeRepository{
			SearchUserTagsFunc: func(ctx context.Context, userID int, query string, limit int) ([]string, error) {
				return []string{"favorite", "family"}, nil
			},
		}

		h := &Handler{Recipes: newRecipeService(repo)}
		req := httptest.NewRequest(http.MethodGet, "/api/tags/user/search?q=fa", nil)
		req = withUser(req, 1, "testuser")
		rec := httptest.NewRecorder()

		h.SearchUserTagsHandler(rec, req)

		if rec.Code != http.StatusOK {
			t.Errorf("expected status %d, got %d", http.StatusOK, rec.Code)
		}

		var response TagSearchResponse
		json.NewDecoder(rec.Body).Decode(&response)

		if len(response.Tags) != 2 {
			t.Errorf("expected 2 tags, got %d", len(response.Tags))
		}
	})
}

func TestAddTagToRecipeHandler_AddsTagToRecipe(t *testing.T) {
	t.Run("returns error when recipe ID is missing", func(t *testing.T) {
		h := &Handler{}
		req := httptest.NewRequest(http.MethodPost, "/recipes//tags", nil)
		req.SetPathValue("id", "")
		rec := httptest.NewRecorder()

		h.AddTagToRecipeHandler(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Errorf("expected status %d, got %d", http.StatusBadRequest, rec.Code)
		}
	})

	t.Run("returns error when recipe ID is invalid", func(t *testing.T) {
		h := &Handler{}
		req := httptest.NewRequest(http.MethodPost, "/recipes/abc/tags", nil)
		req.SetPathValue("id", "abc")
		rec := httptest.NewRecorder()

		h.AddTagToRecipeHandler(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Errorf("expected status %d, got %d", http.StatusBadRequest, rec.Code)
		}
	})

	t.Run("returns unauthorized when session is invalid", func(t *testing.T) {
		h := &Handler{}
		req := httptest.NewRequest(http.MethodPost, "/recipes/1/tags", nil)
		req.SetPathValue("id", "1")
		rec := httptest.NewRecorder()

		h.AddTagToRecipeHandler(rec, req)

		if rec.Code != http.StatusUnauthorized {
			t.Errorf("expected status %d, got %d", http.StatusUnauthorized, rec.Code)
		}
	})

	t.Run("returns not found when recipe does not exist", func(t *testing.T) {
		repo := &fakes.RecipeRepository{
			GetRecipeFunc: func(ctx context.Context, id int) (recipes.Recipe, error) {
				return recipes.Recipe{}, domain.ErrNotFound
			},
		}

		h := &Handler{Recipes: newRecipeService(repo)}
		req := httptest.NewRequest(http.MethodPost, "/recipes/999/tags", nil)
		req.SetPathValue("id", "999")
		req = withUser(req, 1, "testuser")
		rec := httptest.NewRecorder()

		h.AddTagToRecipeHandler(rec, req)

		if rec.Code != http.StatusNotFound {
			t.Errorf("expected status %d, got %d", http.StatusNotFound, rec.Code)
		}
	})

	t.Run("returns forbidden when user is not the recipe author", func(t *testing.T) {
		repo := &fakes.RecipeRepository{
			GetRecipeFunc: func(ctx context.Context, id int) (recipes.Recipe, error) {
				return recipes.Recipe{ID: 1, AuthorID: 1}, nil
			},
		}

		h := &Handler{Recipes: newRecipeService(repo)}
		req := httptest.NewRequest(http.MethodPost, "/recipes/1/tags", nil)
		req.SetPathValue("id", "1")
		req = withUser(req, 2, "testuser")
		rec := httptest.NewRecorder()

		h.AddTagToRecipeHandler(rec, req)

		if rec.Code != http.StatusForbidden {
			t.Errorf("expected status %d, got %d", http.StatusForbidden, rec.Code)
		}
	})

	t.Run("returns error when tag name is empty", func(t *testing.T) {
		repo := &fakes.RecipeRepository{
			GetRecipeFunc: func(ctx context.Context, id int) (recipes.Recipe, error) {
				return recipes.Recipe{ID: 1, AuthorID: 1}, nil
			},
		}

		h := &Handler{Recipes: newRecipeService(repo)}
		form := url.Values{}
		form.Add("tag", "")
		req := httptest.NewRequest(http.MethodPost, "/recipes/1/tags", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.SetPathValue("id", "1")
		req = withUser(req, 1, "testuser")
		rec := httptest.NewRecorder()

		h.AddTagToRecipeHandler(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Errorf("expected status %d, got %d", http.StatusBadRequest, rec.Code)
		}
	})

	t.Run("adds tag and returns success when all checks pass", func(t *testing.T) {
		repo := &fakes.RecipeRepository{
			GetRecipeFunc: func(ctx context.Context, id int) (recipes.Recipe, error) {
				return recipes.Recipe{ID: 1, AuthorID: 1}, nil
			},
			AssignTagFunc: func(ctx context.Context, recipeID, tagID int) error {
				return nil
			},
			GetOrCreateTagFunc: func(ctx context.Context, name string) (recipes.Tag, error) {
				return recipes.Tag{ID: 5, Name: name}, nil
			},
		}

		h := &Handler{
			Recipes: newRecipeService(repo),
		}
		form := url.Values{}
		form.Add("tag", "breakfast")
		req := httptest.NewRequest(http.MethodPost, "/recipes/1/tags", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.SetPathValue("id", "1")
		req = withUser(req, 1, "testuser")
		rec := httptest.NewRecorder()

		h.AddTagToRecipeHandler(rec, req)

		if rec.Code != http.StatusOK {
			t.Errorf("expected status %d, got %d", http.StatusOK, rec.Code)
		}

		var response TagResponse
		json.NewDecoder(rec.Body).Decode(&response)
		if !response.Success {
			t.Error("expected success to be true")
		}
	})
}

func TestRemoveTagFromRecipeHandler_RemovesTagFromRecipe(t *testing.T) {
	t.Run("returns error when IDs are missing", func(t *testing.T) {
		h := &Handler{}
		req := httptest.NewRequest(http.MethodDelete, "/recipes/1/tags/", nil)
		req.SetPathValue("id", "1")
		req.SetPathValue("tagId", "")
		rec := httptest.NewRecorder()

		h.RemoveTagFromRecipeHandler(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Errorf("expected status %d, got %d", http.StatusBadRequest, rec.Code)
		}
	})

	t.Run("removes tag and returns success when authorized", func(t *testing.T) {
		repo := &fakes.RecipeRepository{
			GetRecipeFunc: func(ctx context.Context, id int) (recipes.Recipe, error) {
				return recipes.Recipe{ID: 1, AuthorID: 1}, nil
			},
			UnassignTagFunc: func(ctx context.Context, recipeID, tagID int) error {
				return nil
			},
		}

		h := &Handler{
			Recipes: newRecipeService(repo),
		}
		req := httptest.NewRequest(http.MethodDelete, "/recipes/1/tags/5", nil)
		req.SetPathValue("id", "1")
		req.SetPathValue("tagId", "5")
		req = withUser(req, 1, "testuser")
		rec := httptest.NewRecorder()

		h.RemoveTagFromRecipeHandler(rec, req)

		if rec.Code != http.StatusOK {
			t.Errorf("expected status %d, got %d", http.StatusOK, rec.Code)
		}

		var response TagResponse
		json.NewDecoder(rec.Body).Decode(&response)
		if !response.Success {
			t.Error("expected success to be true")
		}
	})
}

func TestAddUserTagToRecipeHandler_AddsPersonalTagToRecipe(t *testing.T) {
	t.Run("adds user tag and returns success when authenticated", func(t *testing.T) {
		repo := &fakes.RecipeRepository{
			GetRecipeFunc: func(ctx context.Context, id int) (recipes.Recipe, error) {
				return recipes.Recipe{ID: 1, AuthorID: 2}, nil
			},
			GetOrCreateUserTagFunc: func(ctx context.Context, userID, recipeID int, name string) (recipes.UserTag, error) {
				return recipes.UserTag{ID: 10, UserID: userID, RecipeID: recipeID, Name: name}, nil
			},
		}

		h := &Handler{
			Recipes: newRecipeService(repo),
		}
		form := url.Values{}
		form.Add("tag", "must-try")
		req := httptest.NewRequest(http.MethodPost, "/recipes/1/user-tags", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.SetPathValue("id", "1")
		req = withUser(req, 1, "testuser")
		rec := httptest.NewRecorder()

		h.AddUserTagToRecipeHandler(rec, req)

		if rec.Code != http.StatusOK {
			t.Errorf("expected status %d, got %d", http.StatusOK, rec.Code)
		}
	})
}

func TestRemoveUserTagHandler_RemovesPersonalTagFromRecipe(t *testing.T) {
	t.Run("returns error when tag ID is missing", func(t *testing.T) {
		h := &Handler{}
		req := httptest.NewRequest(http.MethodDelete, "/user-tags/", nil)
		req.SetPathValue("tagId", "")
		rec := httptest.NewRecorder()

		h.RemoveUserTagHandler(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Errorf("expected status %d, got %d", http.StatusBadRequest, rec.Code)
		}
	})

	t.Run("removes user tag and returns success when authenticated", func(t *testing.T) {
		var removedUserID, removedTagID int
		repo := &fakes.RecipeRepository{
			DeleteUserTagFunc: func(ctx context.Context, userID, tagID int) error {
				removedUserID = userID
				removedTagID = tagID
				return nil
			},
		}

		h := &Handler{
			Recipes: newRecipeService(repo),
		}
		req := httptest.NewRequest(http.MethodDelete, "/user-tags/10", nil)
		req.SetPathValue("tagId", "10")
		req = withUser(req, 1, "testuser")
		rec := httptest.NewRecorder()

		h.RemoveUserTagHandler(rec, req)

		if rec.Code != http.StatusOK {
			t.Errorf("expected status %d, got %d", http.StatusOK, rec.Code)
		}

		if removedUserID != 1 {
			t.Errorf("expected user ID 1, got %d", removedUserID)
		}
		if removedTagID != 10 {
			t.Errorf("expected tag ID 10, got %d", removedTagID)
		}
	})
}
