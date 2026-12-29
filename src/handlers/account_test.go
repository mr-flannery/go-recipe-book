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
	"time"

	"github.com/mr-flannery/go-recipe-book/src/accounts"
	"github.com/mr-flannery/go-recipe-book/src/adapters/fakes"
	"github.com/mr-flannery/go-recipe-book/src/auth"
	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/recipes"
	tmocks "github.com/mr-flannery/go-recipe-book/src/templates/mocks"
	"github.com/mr-flannery/go-recipe-book/src/utils"
)

func TestGetAccountSettingsHandler_RendersAccountSettingsPage(t *testing.T) {
	var capturedTemplate string
	var capturedData any
	mockRenderer := &tmocks.MockRenderer{
		RenderPageFunc: func(w http.ResponseWriter, name string, data any) {
			capturedTemplate = name
			capturedData = data
			w.WriteHeader(http.StatusOK)
		},
	}

	h := &Handler{
		Renderer: mockRenderer,
	}

	req := httptest.NewRequest(http.MethodGet, "/account", nil)
	userInfo := &auth.UserInfo{IsLoggedIn: true, UserID: 1, Username: "testuser"}
	req = req.WithContext(auth.ContextWithUserInfo(req.Context(), userInfo))
	rec := httptest.NewRecorder()

	h.GetAccountSettingsHandler(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, rec.Code)
	}

	if capturedTemplate != "account-settings.gohtml" {
		t.Errorf("expected template account-settings.gohtml, got %s", capturedTemplate)
	}

	data, ok := capturedData.(AccountSettingsData)
	if !ok {
		t.Fatal("expected capturedData to be AccountSettingsData")
	}

	if data.UserInfo == nil || data.UserInfo.Username != "testuser" {
		t.Error("expected UserInfo to be populated with testuser")
	}
}

func TestGetAccountAPIKeysHandler_IncludesSuccessMessage(t *testing.T) {
	var capturedData any
	mockRenderer := &tmocks.MockRenderer{
		RenderPageFunc: func(w http.ResponseWriter, name string, data any) {
			capturedData = data
			w.WriteHeader(http.StatusOK)
		},
	}

	accountRepo := &fakes.AccountRepository{
		ListAPIKeysFunc: func(ctx context.Context, userID int) ([]accounts.APIKey, error) {
			return []accounts.APIKey{}, nil
		},
	}

	h := &Handler{
		Renderer: mockRenderer,
		Accounts: newAccountService(accountRepo),
	}

	req := httptest.NewRequest(http.MethodGet, "/account/api-keys?success=API+key+deleted.", nil)
	userInfo := &auth.UserInfo{IsLoggedIn: true, UserID: 1, Username: "testuser"}
	req = req.WithContext(auth.ContextWithUserInfo(req.Context(), userInfo))
	rec := httptest.NewRecorder()

	h.GetAccountAPIKeysHandler(rec, req)

	data, ok := capturedData.(AccountSettingsData)
	if !ok {
		t.Fatal("expected capturedData to be AccountSettingsData")
	}

	if data.Success != "API key deleted." {
		t.Errorf("expected success message 'API key deleted.', got '%s'", data.Success)
	}
}

func TestGetAccountAPIKeysHandler_IncludesErrorMessage(t *testing.T) {
	var capturedData any
	mockRenderer := &tmocks.MockRenderer{
		RenderPageFunc: func(w http.ResponseWriter, name string, data any) {
			capturedData = data
			w.WriteHeader(http.StatusOK)
		},
	}

	accountRepo := &fakes.AccountRepository{
		ListAPIKeysFunc: func(ctx context.Context, userID int) ([]accounts.APIKey, error) {
			return []accounts.APIKey{}, nil
		},
	}

	h := &Handler{
		Renderer: mockRenderer,
		Accounts: newAccountService(accountRepo),
	}

	req := httptest.NewRequest(http.MethodGet, "/account/api-keys?error=Something+went+wrong", nil)
	userInfo := &auth.UserInfo{IsLoggedIn: true, UserID: 1, Username: "testuser"}
	req = req.WithContext(auth.ContextWithUserInfo(req.Context(), userInfo))
	rec := httptest.NewRecorder()

	h.GetAccountAPIKeysHandler(rec, req)

	data, ok := capturedData.(AccountSettingsData)
	if !ok {
		t.Fatal("expected capturedData to be AccountSettingsData")
	}

	if data.Error != "Something went wrong" {
		t.Errorf("expected error message 'Something went wrong', got '%s'", data.Error)
	}
}

func TestExportUserDataHandler_ReturnsUnauthorizedWhenNotLoggedIn(t *testing.T) {
	var capturedStatus int
	mockRenderer := &tmocks.MockRenderer{
		RenderErrorFunc: func(w http.ResponseWriter, r *http.Request, statusCode int, message string) {
			capturedStatus = statusCode
			w.WriteHeader(statusCode)
		},
	}

	h := &Handler{
		Renderer: mockRenderer,
	}

	req := httptest.NewRequest(http.MethodGet, "/account/export", nil)
	userInfo := &auth.UserInfo{IsLoggedIn: false}
	req = req.WithContext(auth.ContextWithUserInfo(req.Context(), userInfo))
	rec := httptest.NewRecorder()

	h.ExportUserDataHandler(rec, req)

	if capturedStatus != http.StatusUnauthorized {
		t.Errorf("expected status %d, got %d", http.StatusUnauthorized, capturedStatus)
	}
}

func TestExportUserDataHandler_ReturnsErrorWhenUserNotFound(t *testing.T) {
	accountRepo := &fakes.AccountRepository{
		GetUserFunc: func(ctx context.Context, userID int) (accounts.User, error) {
			return accounts.User{}, domain.ErrNotFound
		},
	}

	var capturedStatus int
	mockRenderer := &tmocks.MockRenderer{
		RenderErrorFunc: func(w http.ResponseWriter, r *http.Request, statusCode int, message string) {
			capturedStatus = statusCode
			w.WriteHeader(statusCode)
		},
	}

	h := &Handler{
		Accounts: newAccountService(accountRepo),
		Renderer: mockRenderer,
	}

	req := httptest.NewRequest(http.MethodGet, "/account/export", nil)
	userInfo := &auth.UserInfo{IsLoggedIn: true, UserID: 999, Username: "ghost"}
	req = req.WithContext(auth.ContextWithUserInfo(req.Context(), userInfo))
	rec := httptest.NewRecorder()

	h.ExportUserDataHandler(rec, req)

	if capturedStatus != http.StatusInternalServerError {
		t.Errorf("expected status %d, got %d", http.StatusInternalServerError, capturedStatus)
	}
}

func TestExportUserDataHandler_ExportsUserDataAsJSON(t *testing.T) {
	now := time.Now()
	lastLogin := now.Add(-24 * time.Hour)

	accountRepo := &fakes.AccountRepository{
		GetUserFunc: func(ctx context.Context, userID int) (accounts.User, error) {
			return accounts.User{
				ID:        1,
				IsActive:  true,
				Username:  "testuser",
				Email:     "test@example.com",
				IsAdmin:   false,
				CreatedAt: now.Add(-30 * 24 * time.Hour),
				LastLogin: &lastLogin,
			}, nil
		},
		GetPreferencesFunc: func(ctx context.Context, userID int) (accounts.Preferences, error) {
			return accounts.Preferences{
				UserID:   1,
				PageSize: 25,
			}, nil
		},
	}

	repo := &fakes.RecipeRepository{
		GetRecipesByAuthorFunc: func(ctx context.Context, authorID int) ([]recipes.Recipe, error) {
			return []recipes.Recipe{
				{
					ID:             1,
					Title:          "Test Recipe",
					Description:    "Quick and easy",
					Source:         "https://example.com/recipe",
					IngredientsMD:  "- ingredient 1",
					InstructionsMD: "1. Do stuff",
					PrepTime:       10,
					CookTime:       20,
					Calories:       300,
					CreatedAt:      now,
					UpdatedAt:      now,
				},
			}, nil
		},
		GetTagsFunc: func(ctx context.Context, recipeIDs ...int) (map[int][]recipes.Tag, error) {
			return map[int][]recipes.Tag{1: {{Name: "dinner"}}}, nil
		},
		GetCommentsByAuthorFunc: func(ctx context.Context, userID int) ([]recipes.Comment, error) {
			return []recipes.Comment{
				{
					ID:        1,
					RecipeID:  1,
					ContentMD: "Great recipe!",
					CreatedAt: now,
					UpdatedAt: now,
				},
			}, nil
		},
		GetAllUserTagsFunc: func(ctx context.Context, userID int) ([]recipes.UserTag, error) {
			return []recipes.UserTag{
				{
					ID:       1,
					RecipeID: 1,
					Name:     "favorite",
				},
			}, nil
		},
	}

	h := &Handler{
		Accounts: newAccountServiceWithRecipes(accountRepo, repo),
	}

	req := httptest.NewRequest(http.MethodGet, "/account/export", nil)
	userInfo := &auth.UserInfo{IsLoggedIn: true, UserID: 1, Username: "testuser"}
	req = req.WithContext(auth.ContextWithUserInfo(req.Context(), userInfo))
	rec := httptest.NewRecorder()

	h.ExportUserDataHandler(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, rec.Code)
	}

	contentType := rec.Header().Get("Content-Type")
	if contentType != "application/json" {
		t.Errorf("expected Content-Type application/json, got %s", contentType)
	}

	contentDisposition := rec.Header().Get("Content-Disposition")
	if !strings.HasPrefix(contentDisposition, "attachment; filename=\"recipe-book-data-") {
		t.Errorf("expected Content-Disposition with attachment filename, got %s", contentDisposition)
	}

	var export UserDataExport
	if err := json.Unmarshal(rec.Body.Bytes(), &export); err != nil {
		t.Fatalf("failed to parse JSON response: %v", err)
	}

	if export.Account.Username != "testuser" {
		t.Errorf("expected username testuser, got %s", export.Account.Username)
	}

	if export.Account.Email != "test@example.com" {
		t.Errorf("expected email test@example.com, got %s", export.Account.Email)
	}

	if export.Preferences.PageSize != 25 {
		t.Error("expected preferences with PageSize 25")
	}

	if len(export.Recipes) != 1 || export.Recipes[0].Title != "Test Recipe" {
		t.Error("expected one recipe with title 'Test Recipe'")
	}

	exported := export.Recipes[0]
	if exported.Description != "Quick and easy" || exported.Source != "https://example.com/recipe" {
		t.Errorf("expected description and source, got %+v", exported)
	}

	if len(exported.Tags) != 1 || exported.Tags[0] != "dinner" {
		t.Errorf("expected the tag 'dinner', got %v", exported.Tags)
	}

	if len(export.Comments) != 1 || export.Comments[0].Content != "Great recipe!" {
		t.Error("expected one comment with content 'Great recipe!'")
	}

	if len(export.UserTags) != 1 || export.UserTags[0].Name != "favorite" {
		t.Error("expected one user tag with name 'favorite'")
	}
}

func TestExportUserDataHandler_HandlesEmptyData(t *testing.T) {
	now := time.Now()

	accountRepo := &fakes.AccountRepository{
		GetUserFunc: func(ctx context.Context, userID int) (accounts.User, error) {
			return accounts.User{
				ID:        1,
				IsActive:  true,
				Username:  "newuser",
				Email:     "new@example.com",
				CreatedAt: now,
				LastLogin: nil,
			}, nil
		},
	}

	repo := &fakes.RecipeRepository{
		GetRecipesByAuthorFunc: func(ctx context.Context, authorID int) ([]recipes.Recipe, error) {
			return []recipes.Recipe{}, nil
		},
		GetCommentsByAuthorFunc: func(ctx context.Context, userID int) ([]recipes.Comment, error) {
			return []recipes.Comment{}, nil
		},
		GetAllUserTagsFunc: func(ctx context.Context, userID int) ([]recipes.UserTag, error) {
			return []recipes.UserTag{}, nil
		},
	}

	h := &Handler{
		Accounts: newAccountServiceWithRecipes(accountRepo, repo),
	}

	req := httptest.NewRequest(http.MethodGet, "/account/export", nil)
	userInfo := &auth.UserInfo{IsLoggedIn: true, UserID: 1, Username: "newuser"}
	req = req.WithContext(auth.ContextWithUserInfo(req.Context(), userInfo))
	rec := httptest.NewRecorder()

	h.ExportUserDataHandler(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, rec.Code)
	}

	var export UserDataExport
	if err := json.Unmarshal(rec.Body.Bytes(), &export); err != nil {
		t.Fatalf("failed to parse JSON response: %v", err)
	}

	if export.Preferences.PageSize != accounts.DefaultPageSize {
		t.Errorf("expected default preferences, got %+v", export.Preferences)
	}

	if export.Account.LastLogin != nil {
		t.Error("expected nil last_login")
	}

	if len(export.Recipes) != 0 {
		t.Error("expected empty recipes")
	}

	if len(export.Comments) != 0 {
		t.Error("expected empty comments")
	}

	if len(export.UserTags) != 0 {
		t.Error("expected empty user tags")
	}
}

func TestDeleteOwnAccountHandler_ReturnsUnauthorizedWhenNotLoggedIn(t *testing.T) {
	var capturedStatus int
	mockRenderer := &tmocks.MockRenderer{
		RenderErrorFunc: func(w http.ResponseWriter, r *http.Request, statusCode int, message string) {
			capturedStatus = statusCode
			w.WriteHeader(statusCode)
		},
	}

	h := &Handler{
		Renderer: mockRenderer,
	}

	req := httptest.NewRequest(http.MethodPost, "/account/delete", nil)
	userInfo := &auth.UserInfo{IsLoggedIn: false}
	req = req.WithContext(auth.ContextWithUserInfo(req.Context(), userInfo))
	rec := httptest.NewRecorder()

	h.DeleteOwnAccountHandler(rec, req)

	if capturedStatus != http.StatusUnauthorized {
		t.Errorf("expected status %d, got %d", http.StatusUnauthorized, capturedStatus)
	}
}

func TestDeleteOwnAccountHandler_RedirectsWhenAdminTriesToDelete(t *testing.T) {
	h := &Handler{Accounts: newAccountService(&fakes.AccountRepository{})}

	req := httptest.NewRequest(http.MethodPost, "/account/delete", nil)
	userInfo := &auth.UserInfo{IsLoggedIn: true, UserID: 1, Username: "admin", IsAdmin: true}
	req = req.WithContext(auth.ContextWithUserInfo(req.Context(), userInfo))
	rec := httptest.NewRecorder()

	h.DeleteOwnAccountHandler(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Errorf("expected status %d, got %d", http.StatusSeeOther, rec.Code)
	}

	location := rec.Header().Get("Location")
	if !strings.Contains(location, "/account") || !strings.Contains(location, "error=") {
		t.Errorf("expected redirect to /account with error, got %s", location)
	}

	if !strings.Contains(location, "Admin") {
		t.Error("expected error message to mention Admin accounts")
	}
}

func TestDeleteOwnAccountHandler_RedirectsWhenConfirmDeleteMissing(t *testing.T) {
	h := &Handler{Accounts: newAccountService(&fakes.AccountRepository{})}

	form := url.Values{}
	form.Set("password", "somepassword")

	req := httptest.NewRequest(http.MethodPost, "/account/delete", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	userInfo := &auth.UserInfo{IsLoggedIn: true, UserID: 1, Username: "testuser", IsAdmin: false}
	req = req.WithContext(auth.ContextWithUserInfo(req.Context(), userInfo))
	rec := httptest.NewRecorder()

	h.DeleteOwnAccountHandler(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Errorf("expected status %d, got %d", http.StatusSeeOther, rec.Code)
	}

	location := rec.Header().Get("Location")
	if !strings.Contains(location, "DELETE") {
		t.Errorf("expected error about typing DELETE, got %s", location)
	}
}

func TestDeleteOwnAccountHandler_RedirectsWhenConfirmDeleteWrong(t *testing.T) {
	h := &Handler{Accounts: newAccountService(&fakes.AccountRepository{})}

	form := url.Values{}
	form.Set("password", "somepassword")
	form.Set("confirm_delete", "delete")

	req := httptest.NewRequest(http.MethodPost, "/account/delete", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	userInfo := &auth.UserInfo{IsLoggedIn: true, UserID: 1, Username: "testuser", IsAdmin: false}
	req = req.WithContext(auth.ContextWithUserInfo(req.Context(), userInfo))
	rec := httptest.NewRecorder()

	h.DeleteOwnAccountHandler(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Errorf("expected status %d, got %d", http.StatusSeeOther, rec.Code)
	}

	location := rec.Header().Get("Location")
	if !strings.Contains(location, "DELETE") {
		t.Errorf("expected error about typing DELETE, got %s", location)
	}
}

func TestDeleteOwnAccountHandler_RedirectsWhenUserNotFound(t *testing.T) {
	accountRepo := &fakes.AccountRepository{
		GetUserFunc: func(ctx context.Context, userID int) (accounts.User, error) {
			return accounts.User{}, domain.ErrNotFound
		},
	}

	h := &Handler{
		Accounts:      newAccountService(accountRepo),
		SessionCookie: testCookie,
	}

	form := url.Values{}
	form.Set("password", "somepassword")
	form.Set("confirm_delete", "DELETE")

	req := httptest.NewRequest(http.MethodPost, "/account/delete", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	userInfo := &auth.UserInfo{IsLoggedIn: true, UserID: 999, Username: "ghost", IsAdmin: false}
	req = req.WithContext(auth.ContextWithUserInfo(req.Context(), userInfo))
	rec := httptest.NewRecorder()

	h.DeleteOwnAccountHandler(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Errorf("expected status %d, got %d", http.StatusSeeOther, rec.Code)
	}

	location := rec.Header().Get("Location")
	if !strings.Contains(location, "error=") {
		t.Errorf("expected error in redirect, got %s", location)
	}
}

func TestDeleteOwnAccountHandler_RedirectsWhenPasswordIncorrect(t *testing.T) {
	validPassword := "Correct#Pass1"
	hashedPassword, err := accounts.HashPassword(validPassword)
	if err != nil {
		t.Fatalf("failed to hash password: %v", err)
	}

	accountRepo := &fakes.AccountRepository{
		GetUserFunc: func(ctx context.Context, userID int) (accounts.User, error) {
			return accounts.User{
				ID:           1,
				IsActive:     true,
				Username:     "testuser",
				Email:        "test@example.com",
				PasswordHash: hashedPassword,
			}, nil
		},
	}

	h := &Handler{
		Accounts:      newAccountService(accountRepo),
		SessionCookie: testCookie,
	}

	form := url.Values{}
	form.Set("password", "WrongPassword123!")
	form.Set("confirm_delete", "DELETE")

	req := httptest.NewRequest(http.MethodPost, "/account/delete", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	userInfo := &auth.UserInfo{IsLoggedIn: true, UserID: 1, Username: "testuser", IsAdmin: false}
	req = req.WithContext(auth.ContextWithUserInfo(req.Context(), userInfo))
	rec := httptest.NewRecorder()

	h.DeleteOwnAccountHandler(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Errorf("expected status %d, got %d", http.StatusSeeOther, rec.Code)
	}

	location := rec.Header().Get("Location")
	if !strings.Contains(location, "password") {
		t.Errorf("expected error about password, got %s", location)
	}
}

func TestDeleteOwnAccountHandler_DeletesAccountSuccessfully(t *testing.T) {
	validPassword := "Correct#Pass1"
	hashedPassword, err := accounts.HashPassword(validPassword)
	if err != nil {
		t.Fatalf("failed to hash password: %v", err)
	}

	deleteCalled := false

	accountRepo := &fakes.AccountRepository{
		GetUserFunc: func(ctx context.Context, userID int) (accounts.User, error) {
			return accounts.User{
				ID:           1,
				IsActive:     true,
				Username:     "testuser",
				Email:        "test@example.com",
				PasswordHash: hashedPassword,
			}, nil
		},
		DeleteUserFunc: func(ctx context.Context, userID int) error {
			deleteCalled = true
			return nil
		},
	}

	h := &Handler{
		Accounts:      newAccountService(accountRepo),
		SessionCookie: testCookie,
	}

	form := url.Values{}
	form.Set("password", validPassword)
	form.Set("confirm_delete", "DELETE")

	req := httptest.NewRequest(http.MethodPost, "/account/delete", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	userInfo := &auth.UserInfo{IsLoggedIn: true, UserID: 1, Username: "testuser", IsAdmin: false}
	req = req.WithContext(auth.ContextWithUserInfo(req.Context(), userInfo))
	rec := httptest.NewRecorder()

	h.DeleteOwnAccountHandler(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Errorf("expected status %d, got %d", http.StatusSeeOther, rec.Code)
	}

	location := rec.Header().Get("Location")
	if !strings.HasPrefix(location, "/?account_deleted=true") {
		t.Errorf("expected redirect to /?account_deleted=true, got %s", location)
	}

	if !deleteCalled {
		t.Error("expected DeleteUser to be called")
	}

	cookies := rec.Result().Cookies()
	sessionCleared := false
	for _, c := range cookies {
		if c.Name == "session" && c.MaxAge < 0 {
			sessionCleared = true
		}
	}
	if !sessionCleared {
		t.Error("expected session cookie to be cleared")
	}
}

func TestDeleteOwnAccountHandler_RedirectsWhenDeleteFails(t *testing.T) {
	validPassword := "Correct#Pass1"
	hashedPassword, err := accounts.HashPassword(validPassword)
	if err != nil {
		t.Fatalf("failed to hash password: %v", err)
	}

	accountRepo := &fakes.AccountRepository{
		GetUserFunc: func(ctx context.Context, userID int) (accounts.User, error) {
			return accounts.User{
				ID:           1,
				IsActive:     true,
				Username:     "testuser",
				Email:        "test@example.com",
				PasswordHash: hashedPassword,
			}, nil
		},
		DeleteUserFunc: func(ctx context.Context, userID int) error {
			return errors.New("database error")
		},
	}

	h := &Handler{
		Accounts:      newAccountService(accountRepo),
		SessionCookie: testCookie,
	}

	form := url.Values{}
	form.Set("password", validPassword)
	form.Set("confirm_delete", "DELETE")

	req := httptest.NewRequest(http.MethodPost, "/account/delete", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	userInfo := &auth.UserInfo{IsLoggedIn: true, UserID: 1, Username: "testuser", IsAdmin: false}
	req = req.WithContext(auth.ContextWithUserInfo(req.Context(), userInfo))
	rec := httptest.NewRecorder()

	h.DeleteOwnAccountHandler(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Errorf("expected status %d, got %d", http.StatusSeeOther, rec.Code)
	}

	location := rec.Header().Get("Location")
	if !strings.Contains(location, "/account") || !strings.Contains(location, "error=") {
		t.Errorf("expected redirect to /account with error, got %s", location)
	}
}

func createAPIKey(t *testing.T, encryptionKey []byte) (*httptest.ResponseRecorder, *AccountSettingsData) {
	t.Helper()
	var rendered *AccountSettingsData
	h := &Handler{
		Renderer: &tmocks.MockRenderer{
			RenderPageFunc: func(w http.ResponseWriter, name string, data any) {
				settings := data.(AccountSettingsData)
				rendered = &settings
			},
		},
		Accounts: newAccountService(&fakes.AccountRepository{}),
	}
	if encryptionKey != nil {
		h.Accounts.Cipher = utils.NewCipher(encryptionKey)
	}

	req := httptest.NewRequest(http.MethodPost, "/account/api-keys", strings.NewReader("name=script"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	userInfo := &auth.UserInfo{IsLoggedIn: true, UserID: 1, Username: "testuser"}
	req = req.WithContext(auth.ContextWithUserInfo(req.Context(), userInfo))
	rec := httptest.NewRecorder()
	h.CreateAPIKeyHandler(rec, req)
	return rec, rendered
}

func TestCreateAPIKeyHandler_RedirectsWithoutKeyInURLWhenKeyIsEncrypted(t *testing.T) {
	rec, _ := createAPIKey(t, []byte("0123456789abcdef0123456789abcdef"))

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("expected status %d, got %d", http.StatusSeeOther, rec.Code)
	}
	location := rec.Header().Get("Location")
	if !strings.HasPrefix(location, "/account/api-keys?success=") || strings.Contains(location, "rb_") {
		t.Errorf("expected success redirect without the key, got %q", location)
	}
}

func TestCreateAPIKeyHandler_ShowsKeyOnceInResponseWhenEncryptionIsNotConfigured(t *testing.T) {
	rec, rendered := createAPIKey(t, nil)

	if location := rec.Header().Get("Location"); location != "" {
		t.Errorf("expected no redirect, got %q", location)
	}
	if rendered == nil || !strings.HasPrefix(rendered.NewKey, "rb_") {
		t.Fatalf("expected the new key in the page data, got %+v", rendered)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("expected Cache-Control no-store, got %q", got)
	}
}
