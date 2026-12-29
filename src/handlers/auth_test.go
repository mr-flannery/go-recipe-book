package handlers

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/accounts"
	"github.com/mr-flannery/go-recipe-book/src/adapters/fakes"
	"github.com/mr-flannery/go-recipe-book/src/auth"
	"github.com/mr-flannery/go-recipe-book/src/domain"
	tmocks "github.com/mr-flannery/go-recipe-book/src/templates/mocks"
)

func TestGetLoginHandler_RendersLoginPage(t *testing.T) {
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

	req := httptest.NewRequest(http.MethodGet, "/login?redirect=/recipes/1", nil)
	userInfo := &auth.UserInfo{IsLoggedIn: false}
	req = req.WithContext(auth.ContextWithUserInfo(req.Context(), userInfo))
	rec := httptest.NewRecorder()

	h.GetLoginHandler(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, rec.Code)
	}

	if capturedTemplate != "login.gohtml" {
		t.Errorf("expected template login.gohtml, got %s", capturedTemplate)
	}

	loginData, ok := capturedData.(LoginData)
	if !ok {
		t.Fatal("expected capturedData to be LoginData")
	}

	if loginData.RedirectURL != "/recipes/1" {
		t.Errorf("expected redirect URL /recipes/1, got %s", loginData.RedirectURL)
	}
}

func TestPostLoginHandler_RedirectsToHomeOnSuccessfulLogin(t *testing.T) {
	validPassword := "Correct#Pass1"
	hashedPassword, err := accounts.HashPassword(validPassword)
	if err != nil {
		t.Fatalf("failed to hash password: %v", err)
	}
	accountRepo := &fakes.AccountRepository{
		GetUserByEmailFunc: func(ctx context.Context, email string) (accounts.User, error) {
			return accounts.User{
				ID:           1,
				IsActive:     true,
				Username:     "testuser",
				Email:        email,
				PasswordHash: hashedPassword,
			}, nil
		},
		InsertSessionFunc: func(ctx context.Context, session accounts.Session) error {
			return nil
		},
		SetLastLoginFunc: func(ctx context.Context, userID int, at time.Time) error {
			return nil
		},
	}

	mockRenderer := &tmocks.MockRenderer{
		RenderPageFunc: func(w http.ResponseWriter, name string, data any) {
			w.WriteHeader(http.StatusOK)
		},
	}

	h := &Handler{
		Accounts:      newAccountService(accountRepo),
		SessionCookie: testCookie,
		Renderer:      mockRenderer,
	}

	form := url.Values{}
	form.Set("email", "test@example.com")
	form.Set("password", validPassword)

	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	userInfo := &auth.UserInfo{IsLoggedIn: false}
	req = req.WithContext(auth.ContextWithUserInfo(req.Context(), userInfo))
	rec := httptest.NewRecorder()

	h.PostLoginHandler(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Errorf("expected status %d, got %d", http.StatusSeeOther, rec.Code)
	}

	location := rec.Header().Get("Location")
	if location != "/" {
		t.Errorf("expected redirect to /, got %s", location)
	}

	cookies := rec.Result().Cookies()
	foundSessionCookie := false
	for _, c := range cookies {
		if c.Name == "session" {
			foundSessionCookie = true
		}
	}
	if !foundSessionCookie {
		t.Error("expected session cookie to be set")
	}
}

func TestPostLoginHandler_RedirectsOnlyToLocalPathsAfterLogin(t *testing.T) {
	validPassword := "Correct#Pass1"
	hashedPassword, err := accounts.HashPassword(validPassword)
	if err != nil {
		t.Fatalf("failed to hash password: %v", err)
	}
	accountRepo := &fakes.AccountRepository{
		GetUserByEmailFunc: func(ctx context.Context, email string) (accounts.User, error) {
			return accounts.User{
				ID:           1,
				IsActive:     true,
				Username:     "testuser",
				Email:        email,
				PasswordHash: hashedPassword,
			}, nil
		},
		InsertSessionFunc: func(ctx context.Context, session accounts.Session) error {
			return nil
		},
		SetLastLoginFunc: func(ctx context.Context, userID int, at time.Time) error {
			return nil
		},
	}

	mockRenderer := &tmocks.MockRenderer{
		RenderPageFunc: func(w http.ResponseWriter, name string, data any) {
			w.WriteHeader(http.StatusOK)
		},
	}

	h := &Handler{
		Accounts:      newAccountService(accountRepo),
		SessionCookie: testCookie,
		Renderer:      mockRenderer,
	}

	tests := []struct {
		name     string
		redirect string
		want     string
	}{
		{"local path", "/recipes/42", "/recipes/42"},
		{"local path with query and fragment", "/recipes?q=a%26b&page=2#results", "/recipes?q=a%26b&page=2#results"},
		{"absolute URL", "https://evil.com/", "/"},
		{"protocol-relative URL", "//evil.com", "/"},
		{"backslash", `/\evil.com`, "/"},
		{"tab between slashes", "/\t/evil.com", "/"},
		{"dot segment before double slash", "/.//evil.com", "/"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			form := url.Values{}
			form.Set("email", "test@example.com")
			form.Set("password", validPassword)
			form.Set("redirect", tt.redirect)

			req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			userInfo := &auth.UserInfo{IsLoggedIn: false}
			req = req.WithContext(auth.ContextWithUserInfo(req.Context(), userInfo))
			rec := httptest.NewRecorder()

			h.PostLoginHandler(rec, req)

			if rec.Code != http.StatusSeeOther {
				t.Errorf("expected status %d, got %d", http.StatusSeeOther, rec.Code)
			}

			location := rec.Header().Get("Location")
			if location != tt.want {
				t.Errorf("expected redirect to %s, got %s", tt.want, location)
			}
		})
	}
}

func TestPostLoginHandler_ShowsErrorOnInvalidCredentials(t *testing.T) {
	accountRepo := &fakes.AccountRepository{
		GetUserByEmailFunc: func(ctx context.Context, email string) (accounts.User, error) {
			return accounts.User{}, domain.ErrNotFound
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
		Accounts:      newAccountService(accountRepo),
		SessionCookie: testCookie,
		Renderer:      mockRenderer,
	}

	form := url.Values{}
	form.Set("email", "wrong@example.com")
	form.Set("password", "wrongpassword")

	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	userInfo := &auth.UserInfo{IsLoggedIn: false}
	req = req.WithContext(auth.ContextWithUserInfo(req.Context(), userInfo))
	rec := httptest.NewRecorder()

	h.PostLoginHandler(rec, req)

	loginData, ok := capturedData.(LoginData)
	if !ok {
		t.Fatal("expected capturedData to be LoginData")
	}

	if loginData.Error == "" {
		t.Error("expected error message to be set")
	}
}

func TestLogoutHandler_ClearsSessionAndRedirects(t *testing.T) {
	invalidateCalled := false
	accountRepo := &fakes.AccountRepository{
		GetSessionFunc: func(ctx context.Context, sessionID string) (accounts.Session, error) {
			return accounts.Session{ID: sessionID, UserID: 1}, nil
		},
		DeleteSessionFunc: func(ctx context.Context, sessionID string) error {
			invalidateCalled = true
			return nil
		},
	}

	h := &Handler{
		Accounts:      newAccountService(accountRepo),
		SessionCookie: testCookie,
	}

	req := httptest.NewRequest(http.MethodPost, "/logout", nil)
	req.AddCookie(&http.Cookie{Name: "session", Value: "test-session"})
	rec := httptest.NewRecorder()

	h.LogoutHandler(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Errorf("expected status %d, got %d", http.StatusSeeOther, rec.Code)
	}

	location := rec.Header().Get("Location")
	if location != "/" {
		t.Errorf("expected redirect to /, got %s", location)
	}

	if !invalidateCalled {
		t.Error("expected session to be invalidated")
	}

	cookies := rec.Result().Cookies()
	for _, c := range cookies {
		if c.Name == "session" && c.MaxAge < 0 {
			return
		}
	}
	t.Error("expected session cookie to be cleared")
}

func TestGetRegisterHandler_RendersRegisterPage(t *testing.T) {
	var capturedTemplate string
	mockRenderer := &tmocks.MockRenderer{
		RenderPageFunc: func(w http.ResponseWriter, name string, data any) {
			capturedTemplate = name
			w.WriteHeader(http.StatusOK)
		},
	}

	h := &Handler{
		Renderer: mockRenderer,
	}

	req := httptest.NewRequest(http.MethodGet, "/register", nil)
	userInfo := &auth.UserInfo{IsLoggedIn: false}
	req = req.WithContext(auth.ContextWithUserInfo(req.Context(), userInfo))
	rec := httptest.NewRecorder()

	h.GetRegisterHandler(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, rec.Code)
	}

	if capturedTemplate != "register.gohtml" {
		t.Errorf("expected template register.gohtml, got %s", capturedTemplate)
	}
}

func TestPostRegisterHandler_ShowsErrorWhenPasswordsDontMatch(t *testing.T) {
	var capturedData any
	mockRenderer := &tmocks.MockRenderer{
		RenderPageFunc: func(w http.ResponseWriter, name string, data any) {
			capturedData = data
			w.WriteHeader(http.StatusOK)
		},
	}

	h := &Handler{
		Accounts: newAccountService(&fakes.AccountRepository{}),
		Renderer: mockRenderer,
	}

	form := url.Values{}
	form.Set("username", "testuser")
	form.Set("email", "test@example.com")
	form.Set("password", "password123")
	form.Set("confirm_password", "differentpassword")

	req := httptest.NewRequest(http.MethodPost, "/register", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	userInfo := &auth.UserInfo{IsLoggedIn: false}
	req = req.WithContext(auth.ContextWithUserInfo(req.Context(), userInfo))
	rec := httptest.NewRecorder()

	h.PostRegisterHandler(rec, req)

	registerData, ok := capturedData.(RegisterData)
	if !ok {
		t.Fatal("expected capturedData to be RegisterData")
	}

	if registerData.Error != "Passwords do not match" {
		t.Errorf("expected error 'Passwords do not match', got '%s'", registerData.Error)
	}
}

func TestGetRegistrationsHandler_ListsRegistrations(t *testing.T) {
	accountRepo := &fakes.AccountRepository{
		CountRegistrationsFunc: func(ctx context.Context) (int, error) {
			return 2, nil
		},
		ListRegistrationsFunc: func(ctx context.Context, limit, offset int) ([]accounts.RegistrationRequest, error) {
			return []accounts.RegistrationRequest{
				{ID: 1, Username: "user1", Email: "user1@example.com", Status: "pending"},
				{ID: 2, Username: "user2", Email: "user2@example.com", Status: "approved"},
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
		Accounts: newAccountService(accountRepo),
		Renderer: mockRenderer,
	}

	req := httptest.NewRequest(http.MethodGet, "/admin/registrations", nil)
	userInfo := &auth.UserInfo{IsLoggedIn: true, IsAdmin: true, UserID: 1, Username: "admin"}
	req = req.WithContext(auth.ContextWithUserInfo(req.Context(), userInfo))
	rec := httptest.NewRecorder()

	h.GetRegistrationsHandler(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, rec.Code)
	}

	regData, ok := capturedData.(RegistrationsData)
	if !ok {
		t.Fatal("expected capturedData to be RegistrationsData")
	}

	if len(regData.Registrations) != 2 {
		t.Errorf("expected 2 registrations, got %d", len(regData.Registrations))
	}
}

func TestGetRegistrationsHandler_ReturnsErrorWhenStoreFails(t *testing.T) {
	accountRepo := &fakes.AccountRepository{
		CountRegistrationsFunc: func(ctx context.Context) (int, error) {
			return 0, errors.New("database error")
		},
	}

	mockRenderer := &tmocks.MockRenderer{
		RenderErrorFunc: func(w http.ResponseWriter, r *http.Request, statusCode int, message string) {
			w.WriteHeader(statusCode)
		},
	}

	h := &Handler{
		Accounts: newAccountService(accountRepo),
		Renderer: mockRenderer,
	}

	req := httptest.NewRequest(http.MethodGet, "/admin/registrations", nil)
	req = withAdmin(req)
	rec := httptest.NewRecorder()

	h.GetRegistrationsHandler(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("expected status %d, got %d", http.StatusInternalServerError, rec.Code)
	}
}

func TestApproveRegistrationHandler_ReturnsBadRequestWhenIDMissing(t *testing.T) {
	mockRenderer := &tmocks.MockRenderer{
		RenderErrorFunc: func(w http.ResponseWriter, r *http.Request, statusCode int, message string) {
			w.WriteHeader(statusCode)
		},
	}

	h := &Handler{
		Accounts: newAccountService(&fakes.AccountRepository{}),
		Renderer: mockRenderer,
	}

	req := httptest.NewRequest(http.MethodPost, "/admin/registrations//approve", nil)
	req.SetPathValue("id", "")
	rec := httptest.NewRecorder()

	h.ApproveRegistrationHandler(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected status %d, got %d", http.StatusBadRequest, rec.Code)
	}
}

func TestApproveRegistrationHandler_ReturnsBadRequestWhenIDInvalid(t *testing.T) {
	mockRenderer := &tmocks.MockRenderer{
		RenderErrorFunc: func(w http.ResponseWriter, r *http.Request, statusCode int, message string) {
			w.WriteHeader(statusCode)
		},
	}

	h := &Handler{
		Accounts: newAccountService(&fakes.AccountRepository{}),
		Renderer: mockRenderer,
	}

	req := httptest.NewRequest(http.MethodPost, "/admin/registrations/abc/approve", nil)
	req.SetPathValue("id", "abc")
	rec := httptest.NewRecorder()

	h.ApproveRegistrationHandler(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected status %d, got %d", http.StatusBadRequest, rec.Code)
	}
}

func TestApproveRegistrationHandler_ReturnsUnauthorizedWhenNotLoggedIn(t *testing.T) {
	accountRepo := &fakes.AccountRepository{
		GetSessionFunc: func(ctx context.Context, sessionID string) (accounts.Session, error) {
			return accounts.Session{}, errors.New("no session")
		},
	}

	mockRenderer := &tmocks.MockRenderer{
		RenderErrorFunc: func(w http.ResponseWriter, r *http.Request, statusCode int, message string) {
			w.WriteHeader(statusCode)
		},
	}

	h := &Handler{
		Accounts: newAccountService(accountRepo),
		Renderer: mockRenderer,
	}

	req := httptest.NewRequest(http.MethodPost, "/admin/registrations/1/approve", nil)
	req.SetPathValue("id", "1")
	rec := httptest.NewRecorder()

	h.ApproveRegistrationHandler(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected status %d, got %d", http.StatusUnauthorized, rec.Code)
	}
}

func TestDenyRegistrationHandler_ReturnsBadRequestWhenIDMissing(t *testing.T) {
	mockRenderer := &tmocks.MockRenderer{
		RenderErrorFunc: func(w http.ResponseWriter, r *http.Request, statusCode int, message string) {
			w.WriteHeader(statusCode)
		},
	}

	h := &Handler{
		Accounts: newAccountService(&fakes.AccountRepository{}),
		Renderer: mockRenderer,
	}

	req := httptest.NewRequest(http.MethodPost, "/admin/registrations//deny", nil)
	req.SetPathValue("id", "")
	rec := httptest.NewRecorder()

	h.DenyRegistrationHandler(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected status %d, got %d", http.StatusBadRequest, rec.Code)
	}
}

func TestDenyRegistrationHandler_ReturnsUnauthorizedWhenNotLoggedIn(t *testing.T) {
	accountRepo := &fakes.AccountRepository{
		GetSessionFunc: func(ctx context.Context, sessionID string) (accounts.Session, error) {
			return accounts.Session{}, errors.New("no session")
		},
	}

	mockRenderer := &tmocks.MockRenderer{
		RenderErrorFunc: func(w http.ResponseWriter, r *http.Request, statusCode int, message string) {
			w.WriteHeader(statusCode)
		},
	}

	h := &Handler{
		Accounts: newAccountService(accountRepo),
		Renderer: mockRenderer,
	}

	req := httptest.NewRequest(http.MethodPost, "/admin/registrations/1/deny", nil)
	req.SetPathValue("id", "1")
	rec := httptest.NewRecorder()

	h.DenyRegistrationHandler(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected status %d, got %d", http.StatusUnauthorized, rec.Code)
	}
}

func TestGetUsersHandler_ListsUsers(t *testing.T) {
	accountRepo := &fakes.AccountRepository{
		ListUsersFunc: func(ctx context.Context) ([]accounts.User, error) {
			return []accounts.User{
				{ID: 1, Username: "admin", Email: "admin@example.com", IsAdmin: true},
				{ID: 2, Username: "user", Email: "user@example.com", IsAdmin: false},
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
		Accounts: newAccountService(accountRepo),
		Renderer: mockRenderer,
	}

	req := httptest.NewRequest(http.MethodGet, "/admin/users", nil)
	userInfo := &auth.UserInfo{IsLoggedIn: true, IsAdmin: true, UserID: 1, Username: "admin"}
	req = req.WithContext(auth.ContextWithUserInfo(req.Context(), userInfo))
	rec := httptest.NewRecorder()

	h.GetUsersHandler(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, rec.Code)
	}

	usersData, ok := capturedData.(UsersData)
	if !ok {
		t.Fatal("expected capturedData to be UsersData")
	}

	if len(usersData.Users) != 2 {
		t.Errorf("expected 2 users, got %d", len(usersData.Users))
	}
}

func TestGetUsersHandler_ReturnsErrorWhenStoreFails(t *testing.T) {
	accountRepo := &fakes.AccountRepository{
		ListUsersFunc: func(ctx context.Context) ([]accounts.User, error) {
			return nil, errors.New("database error")
		},
	}

	mockRenderer := &tmocks.MockRenderer{
		RenderErrorFunc: func(w http.ResponseWriter, r *http.Request, statusCode int, message string) {
			w.WriteHeader(statusCode)
		},
	}

	h := &Handler{
		Accounts: newAccountService(accountRepo),
		Renderer: mockRenderer,
	}

	req := httptest.NewRequest(http.MethodGet, "/admin/users", nil)
	req = withAdmin(req)
	rec := httptest.NewRecorder()

	h.GetUsersHandler(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("expected status %d, got %d", http.StatusInternalServerError, rec.Code)
	}
}

func TestDeleteUserHandler_ReturnsBadRequestWhenIDMissing(t *testing.T) {
	h := &Handler{Accounts: newAccountService(&fakes.AccountRepository{})}

	req := httptest.NewRequest(http.MethodDelete, "/admin/users/", nil)
	req.SetPathValue("id", "")
	rec := httptest.NewRecorder()

	h.DeleteUserHandler(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected status %d, got %d", http.StatusBadRequest, rec.Code)
	}
}

func TestDeleteUserHandler_ReturnsBadRequestWhenIDInvalid(t *testing.T) {
	h := &Handler{Accounts: newAccountService(&fakes.AccountRepository{})}

	req := httptest.NewRequest(http.MethodDelete, "/admin/users/abc", nil)
	req.SetPathValue("id", "abc")
	rec := httptest.NewRecorder()

	h.DeleteUserHandler(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected status %d, got %d", http.StatusBadRequest, rec.Code)
	}
}

func TestDeleteUserHandler_ReturnsForbiddenWhenDeletingOwnAccount(t *testing.T) {
	h := &Handler{Accounts: newAccountService(&fakes.AccountRepository{})}

	req := httptest.NewRequest(http.MethodDelete, "/admin/users/1", nil)
	req.SetPathValue("id", "1")
	userInfo := &auth.UserInfo{IsLoggedIn: true, IsAdmin: true, UserID: 1, Username: "admin"}
	req = req.WithContext(auth.ContextWithUserInfo(req.Context(), userInfo))
	rec := httptest.NewRecorder()

	h.DeleteUserHandler(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("expected status %d, got %d", http.StatusForbidden, rec.Code)
	}
}

func TestDeleteUserHandler_ReturnsNotFoundWhenUserDoesNotExist(t *testing.T) {
	accountRepo := &fakes.AccountRepository{
		GetUserFunc: func(ctx context.Context, userID int) (accounts.User, error) {
			return accounts.User{}, domain.ErrNotFound
		},
	}

	h := &Handler{
		Accounts: newAccountService(accountRepo),
	}

	req := httptest.NewRequest(http.MethodDelete, "/admin/users/999", nil)
	req.SetPathValue("id", "999")
	userInfo := &auth.UserInfo{IsLoggedIn: true, IsAdmin: true, UserID: 1, Username: "admin"}
	req = req.WithContext(auth.ContextWithUserInfo(req.Context(), userInfo))
	rec := httptest.NewRecorder()

	h.DeleteUserHandler(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Errorf("expected status %d, got %d", http.StatusNotFound, rec.Code)
	}
}

func TestDeleteUserHandler_ReturnsForbiddenWhenDeletingAdmin(t *testing.T) {
	accountRepo := &fakes.AccountRepository{
		GetUserFunc: func(ctx context.Context, userID int) (accounts.User, error) {
			return accounts.User{ID: 2, IsActive: true, Username: "otheradmin", IsAdmin: true}, nil
		},
	}

	h := &Handler{
		Accounts: newAccountService(accountRepo),
	}

	req := httptest.NewRequest(http.MethodDelete, "/admin/users/2", nil)
	req.SetPathValue("id", "2")
	userInfo := &auth.UserInfo{IsLoggedIn: true, IsAdmin: true, UserID: 1, Username: "admin"}
	req = req.WithContext(auth.ContextWithUserInfo(req.Context(), userInfo))
	rec := httptest.NewRecorder()

	h.DeleteUserHandler(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("expected status %d, got %d", http.StatusForbidden, rec.Code)
	}
}

func TestDeleteUserHandler_DeletesUserSuccessfully(t *testing.T) {
	deleteCalled := false
	accountRepo := &fakes.AccountRepository{
		GetUserFunc: func(ctx context.Context, userID int) (accounts.User, error) {
			return accounts.User{ID: 2, IsActive: true, Username: "regularuser", IsAdmin: false}, nil
		},
		DeleteUserFunc: func(ctx context.Context, userID int) error {
			deleteCalled = true
			return nil
		},
	}

	h := &Handler{
		Accounts: newAccountService(accountRepo),
	}

	req := httptest.NewRequest(http.MethodDelete, "/admin/users/2", nil)
	req.SetPathValue("id", "2")
	userInfo := &auth.UserInfo{IsLoggedIn: true, IsAdmin: true, UserID: 1, Username: "admin"}
	req = req.WithContext(auth.ContextWithUserInfo(req.Context(), userInfo))
	rec := httptest.NewRecorder()

	h.DeleteUserHandler(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, rec.Code)
	}

	if !deleteCalled {
		t.Error("expected delete to be called")
	}
}

func TestPostRegisterHandler_SendsNotificationEmailOnSuccess(t *testing.T) {
	emailSent := false
	var capturedRecipient string
	mockMailClient := &fakes.MockMailClient{
		SendEmailFunc: func(ctx context.Context, recipientEmail, recipientName, subject, plainContent string) error {
			emailSent = true
			capturedRecipient = recipientEmail
			return nil
		},
	}

	accountRepo := &fakes.AccountRepository{
		InsertRegistrationFunc: func(ctx context.Context, request accounts.RegistrationRequest) error {
			return nil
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
		Accounts: newAccountServiceWithMail(accountRepo, mockMailClient),
		Renderer: mockRenderer,
	}

	form := url.Values{}
	form.Set("username", "newuser")
	form.Set("email", "new@example.com")
	form.Set("password", "StrongPass123!")
	form.Set("confirm_password", "StrongPass123!")

	req := httptest.NewRequest(http.MethodPost, "/register", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	userInfo := &auth.UserInfo{IsLoggedIn: false}
	req = req.WithContext(auth.ContextWithUserInfo(req.Context(), userInfo))
	rec := httptest.NewRecorder()

	h.PostRegisterHandler(rec, req)

	if !emailSent {
		t.Error("expected notification email to be sent")
	}

	if capturedRecipient == "" {
		t.Error("expected recipient to be captured")
	}

	registerData, ok := capturedData.(RegisterData)
	if !ok {
		t.Fatal("expected capturedData to be RegisterData")
	}

	if registerData.Success == "" {
		t.Error("expected success message to be set")
	}
}

func TestPostRegisterHandler_ShowsErrorWithoutNotifyingAdminWhenRequestIsPending(t *testing.T) {
	var capturedData any
	h := &Handler{
		Accounts: newAccountServiceWithMail(&fakes.AccountRepository{
			InsertRegistrationFunc: func(ctx context.Context, request accounts.RegistrationRequest) error {
				return accounts.ErrRegistrationPending
			},
		}, &fakes.MockMailClient{
			SendEmailFunc: func(ctx context.Context, recipientEmail, recipientName, subject, plainContent string) error {
				t.Error("expected no notification email")
				return nil
			},
		}),
		Renderer: &tmocks.MockRenderer{
			RenderPageFunc: func(w http.ResponseWriter, name string, data any) {
				capturedData = data
			},
		},
	}

	form := url.Values{}
	form.Set("username", "newuser")
	form.Set("email", "new@example.com")
	form.Set("password", "StrongPass123!")
	form.Set("confirm_password", "StrongPass123!")
	req := httptest.NewRequest(http.MethodPost, "/register", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req = req.WithContext(auth.ContextWithUserInfo(req.Context(), &auth.UserInfo{}))

	h.PostRegisterHandler(httptest.NewRecorder(), req)

	registerData, ok := capturedData.(RegisterData)
	if !ok {
		t.Fatal("expected capturedData to be RegisterData")
	}
	if registerData.Error != accounts.ErrRegistrationPending.Error() {
		t.Errorf("expected the pending request error, got %q", registerData.Error)
	}
}

func TestPostRegisterHandler_SucceedsEvenWhenEmailFails(t *testing.T) {
	mockMailClient := &fakes.MockMailClient{
		SendEmailFunc: func(ctx context.Context, recipientEmail, recipientName, subject, plainContent string) error {
			return errors.New("email service unavailable")
		},
	}

	accountRepo := &fakes.AccountRepository{
		InsertRegistrationFunc: func(ctx context.Context, request accounts.RegistrationRequest) error {
			return nil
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
		Accounts: newAccountServiceWithMail(accountRepo, mockMailClient),
		Renderer: mockRenderer,
	}

	form := url.Values{}
	form.Set("username", "newuser")
	form.Set("email", "new@example.com")
	form.Set("password", "StrongPass123!")
	form.Set("confirm_password", "StrongPass123!")

	req := httptest.NewRequest(http.MethodPost, "/register", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	userInfo := &auth.UserInfo{IsLoggedIn: false}
	req = req.WithContext(auth.ContextWithUserInfo(req.Context(), userInfo))
	rec := httptest.NewRecorder()

	h.PostRegisterHandler(rec, req)

	registerData, ok := capturedData.(RegisterData)
	if !ok {
		t.Fatal("expected capturedData to be RegisterData")
	}

	if registerData.Success == "" {
		t.Error("expected success message to be set even when email fails")
	}
}

func TestApproveRegistrationHandler_SendsApprovalEmailOnSuccess(t *testing.T) {
	emailSent := false
	var capturedRecipient string
	mockMailClient := &fakes.MockMailClient{
		SendEmailFunc: func(ctx context.Context, recipientEmail, recipientName, subject, plainContent string) error {
			emailSent = true
			capturedRecipient = recipientEmail
			return nil
		},
	}

	accountRepo := &fakes.AccountRepository{
		GetRegistrationForReviewFunc: func(ctx context.Context, id int) (accounts.RegistrationRequest, error) {
			return accounts.RegistrationRequest{ID: id, Username: "newuser", Email: "new@example.com", Status: accounts.RegistrationPending}, nil
		},
	}

	mockRenderer := &tmocks.MockRenderer{}

	h := &Handler{
		Accounts: newAccountServiceWithMail(accountRepo, mockMailClient),
		Renderer: mockRenderer,
	}

	req := httptest.NewRequest(http.MethodPost, "/admin/registrations/1/approve", nil)
	req.SetPathValue("id", "1")
	userInfo := &auth.UserInfo{IsLoggedIn: true, IsAdmin: true, UserID: 1, Username: "admin"}
	req = req.WithContext(auth.ContextWithUserInfo(req.Context(), userInfo))
	rec := httptest.NewRecorder()

	h.ApproveRegistrationHandler(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Errorf("expected status %d, got %d", http.StatusSeeOther, rec.Code)
	}

	if !emailSent {
		t.Error("expected approval email to be sent")
	}

	if capturedRecipient != "new@example.com" {
		t.Errorf("expected recipient 'new@example.com', got '%s'", capturedRecipient)
	}
}

func TestApproveRegistrationHandler_SucceedsEvenWhenEmailFails(t *testing.T) {
	mockMailClient := &fakes.MockMailClient{
		SendEmailFunc: func(ctx context.Context, recipientEmail, recipientName, subject, plainContent string) error {
			return errors.New("email service unavailable")
		},
	}

	accountRepo := &fakes.AccountRepository{
		GetRegistrationForReviewFunc: func(ctx context.Context, id int) (accounts.RegistrationRequest, error) {
			return accounts.RegistrationRequest{ID: id, Username: "newuser", Email: "new@example.com", Status: accounts.RegistrationPending}, nil
		},
	}

	mockRenderer := &tmocks.MockRenderer{}

	h := &Handler{
		Accounts: newAccountServiceWithMail(accountRepo, mockMailClient),
		Renderer: mockRenderer,
	}

	req := httptest.NewRequest(http.MethodPost, "/admin/registrations/1/approve", nil)
	req.SetPathValue("id", "1")
	userInfo := &auth.UserInfo{IsLoggedIn: true, IsAdmin: true, UserID: 1, Username: "admin"}
	req = req.WithContext(auth.ContextWithUserInfo(req.Context(), userInfo))
	rec := httptest.NewRecorder()

	h.ApproveRegistrationHandler(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Errorf("expected status %d, got %d - registration should succeed even if email fails", http.StatusSeeOther, rec.Code)
	}
}

func TestGetForgotPasswordHandler_RendersForgotPasswordPage(t *testing.T) {
	var capturedTemplate string
	mockRenderer := &tmocks.MockRenderer{
		RenderPageFunc: func(w http.ResponseWriter, name string, data any) {
			capturedTemplate = name
			w.WriteHeader(http.StatusOK)
		},
	}

	h := &Handler{
		Renderer: mockRenderer,
	}

	req := httptest.NewRequest(http.MethodGet, "/forgot-password", nil)
	userInfo := &auth.UserInfo{IsLoggedIn: false}
	req = req.WithContext(auth.ContextWithUserInfo(req.Context(), userInfo))
	rec := httptest.NewRecorder()

	h.GetForgotPasswordHandler(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, rec.Code)
	}

	if capturedTemplate != "forgot-password.gohtml" {
		t.Errorf("expected template forgot-password.gohtml, got %s", capturedTemplate)
	}
}

func TestPostForgotPasswordHandler_RespondsIdenticallyWhateverHappensInTheBackground(t *testing.T) {
	existingUser := func(_ context.Context, email string) (accounts.User, error) {
		return accounts.User{ID: 1, IsActive: true, Username: "testuser", Email: email}, nil
	}
	tests := map[string]struct {
		getUser   func(context.Context, string) (accounts.User, error)
		insertErr error
		mailErr   error
		wantMails []string
	}{
		"existing account":      {getUser: existingUser, wantMails: []string{"test@example.com"}},
		"unknown account":       {getUser: nil},
		"token can't be stored": {getUser: existingUser, insertErr: errors.New("connection lost")},
		"email can't be sent":   {getUser: existingUser, mailErr: errors.New("unavailable"), wantMails: []string{"test@example.com"}},
		"user can't be looked up": {getUser: func(context.Context, string) (accounts.User, error) {
			return accounts.User{}, errors.New("connection lost")
		}},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var mails []string
				h := &Handler{
					Accounts: newAccountServiceWithMail(&fakes.AccountRepository{
						GetUserByEmailFunc:   tt.getUser,
						InsertResetTokenFunc: func(context.Context, accounts.PasswordResetToken) error { return tt.insertErr },
					}, &fakes.MockMailClient{
						SendEmailFunc: func(ctx context.Context, recipientEmail, _, _, _ string) error {
							time.Sleep(time.Minute)
							if ctx.Err() != nil {
								t.Error("expected the email not to depend on the request")
							}
							mails = append(mails, recipientEmail)
							return tt.mailErr
						},
					}),
					Renderer: &tmocks.MockRenderer{RenderPageFunc: func(_ http.ResponseWriter, name string, data any) {
						want := ForgotPasswordData{
							Email:    "test@example.com",
							Success:  "If an account exists with that email, you will receive a password reset link shortly.",
							UserInfo: data.(ForgotPasswordData).UserInfo,
						}
						if name != "forgot-password.gohtml" || data != want {
							t.Errorf("unexpected response: %s with %+v", name, data)
						}
					}},
				}
				ctx, cancel := context.WithCancel(context.Background())
				req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/forgot-password", strings.NewReader(url.Values{"email": {"test@example.com"}}.Encode()))
				req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				start := time.Now()

				h.PostForgotPasswordHandler(httptest.NewRecorder(), req)
				cancel()

				if waited := time.Since(start); waited != 0 {
					t.Errorf("expected the response not to wait for the email, took %v", waited)
				}
				time.Sleep(2 * time.Minute)
				synctest.Wait()
				if !slices.Equal(mails, tt.wantMails) {
					t.Errorf("expected emails to %v, got %v", tt.wantMails, mails)
				}
			})
		})
	}
}

func TestGetResetPasswordHandler_RendersResetPasswordPage(t *testing.T) {
	accountRepo := &fakes.AccountRepository{
		GetResetTokenFunc: func(ctx context.Context, tokenHash string) (accounts.PasswordResetToken, error) {
			return accounts.PasswordResetToken{
				ID:        1,
				UserID:    1,
				ExpiresAt: time.Now().Add(time.Hour),
				UsedAt:    nil,
			}, nil
		},
	}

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
		Accounts: newAccountService(accountRepo),
		Renderer: mockRenderer,
	}

	req := httptest.NewRequest(http.MethodGet, "/reset-password?token=validtoken123", nil)
	userInfo := &auth.UserInfo{IsLoggedIn: false}
	req = req.WithContext(auth.ContextWithUserInfo(req.Context(), userInfo))
	rec := httptest.NewRecorder()

	h.GetResetPasswordHandler(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, rec.Code)
	}

	if capturedTemplate != "reset-password.gohtml" {
		t.Errorf("expected template reset-password.gohtml, got %s", capturedTemplate)
	}

	resetData, ok := capturedData.(ResetPasswordData)
	if !ok {
		t.Fatal("expected capturedData to be ResetPasswordData")
	}

	if resetData.InvalidToken {
		t.Error("expected token to be valid")
	}

	if resetData.Token != "validtoken123" {
		t.Errorf("expected token 'validtoken123', got '%s'", resetData.Token)
	}
}

func TestGetResetPasswordHandler_ShowsInvalidTokenWhenMissing(t *testing.T) {
	var capturedData any
	mockRenderer := &tmocks.MockRenderer{
		RenderPageFunc: func(w http.ResponseWriter, name string, data any) {
			capturedData = data
			w.WriteHeader(http.StatusOK)
		},
	}

	h := &Handler{
		Accounts: newAccountService(&fakes.AccountRepository{}),
		Renderer: mockRenderer,
	}

	req := httptest.NewRequest(http.MethodGet, "/reset-password", nil)
	userInfo := &auth.UserInfo{IsLoggedIn: false}
	req = req.WithContext(auth.ContextWithUserInfo(req.Context(), userInfo))
	rec := httptest.NewRecorder()

	h.GetResetPasswordHandler(rec, req)

	resetData, ok := capturedData.(ResetPasswordData)
	if !ok {
		t.Fatal("expected capturedData to be ResetPasswordData")
	}

	if !resetData.InvalidToken {
		t.Error("expected InvalidToken to be true when token is missing")
	}
}

func TestGetResetPasswordHandler_ShowsInvalidTokenWhenExpired(t *testing.T) {
	accountRepo := &fakes.AccountRepository{
		GetResetTokenFunc: func(ctx context.Context, tokenHash string) (accounts.PasswordResetToken, error) {
			return accounts.PasswordResetToken{
				ID:        1,
				UserID:    1,
				ExpiresAt: time.Now().Add(-time.Hour),
				UsedAt:    nil,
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
		Accounts: newAccountService(accountRepo),
		Renderer: mockRenderer,
	}

	req := httptest.NewRequest(http.MethodGet, "/reset-password?token=expiredtoken", nil)
	userInfo := &auth.UserInfo{IsLoggedIn: false}
	req = req.WithContext(auth.ContextWithUserInfo(req.Context(), userInfo))
	rec := httptest.NewRecorder()

	h.GetResetPasswordHandler(rec, req)

	resetData, ok := capturedData.(ResetPasswordData)
	if !ok {
		t.Fatal("expected capturedData to be ResetPasswordData")
	}

	if !resetData.InvalidToken {
		t.Error("expected InvalidToken to be true for expired token")
	}
}

func TestPostResetPasswordHandler_ResetsPasswordSuccessfully(t *testing.T) {
	resetCalled := false
	accountRepo := &fakes.AccountRepository{
		ClaimValidResetTokenFunc: func(ctx context.Context, tokenHash string, now time.Time) (int, error) {
			return 1, nil
		},
		SetPasswordHashFunc: func(ctx context.Context, userID int, passwordHash string) error {
			resetCalled = true
			return nil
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
		Accounts: newAccountService(accountRepo),
		Renderer: mockRenderer,
	}

	form := url.Values{}
	form.Set("token", "validtoken")
	form.Set("password", "NewStrongPass123!")
	form.Set("confirm_password", "NewStrongPass123!")

	req := httptest.NewRequest(http.MethodPost, "/reset-password", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	userInfo := &auth.UserInfo{IsLoggedIn: false}
	req = req.WithContext(auth.ContextWithUserInfo(req.Context(), userInfo))
	rec := httptest.NewRecorder()

	h.PostResetPasswordHandler(rec, req)

	resetData, ok := capturedData.(ResetPasswordData)
	if !ok {
		t.Fatal("expected capturedData to be ResetPasswordData")
	}

	if resetData.Success == "" {
		t.Error("expected success message to be set")
	}

	if !resetCalled {
		t.Error("expected the password to be set")
	}
}

func TestPostResetPasswordHandler_ShowsErrorWhenPasswordsDontMatch(t *testing.T) {
	var capturedData any
	mockRenderer := &tmocks.MockRenderer{
		RenderPageFunc: func(w http.ResponseWriter, name string, data any) {
			capturedData = data
			w.WriteHeader(http.StatusOK)
		},
	}

	h := &Handler{
		Accounts: newAccountService(&fakes.AccountRepository{}),
		Renderer: mockRenderer,
	}

	form := url.Values{}
	form.Set("token", "validtoken")
	form.Set("password", "NewPassword123!")
	form.Set("confirm_password", "DifferentPassword123!")

	req := httptest.NewRequest(http.MethodPost, "/reset-password", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	userInfo := &auth.UserInfo{IsLoggedIn: false}
	req = req.WithContext(auth.ContextWithUserInfo(req.Context(), userInfo))
	rec := httptest.NewRecorder()

	h.PostResetPasswordHandler(rec, req)

	resetData, ok := capturedData.(ResetPasswordData)
	if !ok {
		t.Fatal("expected capturedData to be ResetPasswordData")
	}

	if resetData.Error != "Passwords do not match" {
		t.Errorf("expected error 'Passwords do not match', got '%s'", resetData.Error)
	}
}

func TestPostResetPasswordHandler_ShowsErrorWhenPasswordTooWeak(t *testing.T) {
	var capturedData any
	mockRenderer := &tmocks.MockRenderer{
		RenderPageFunc: func(w http.ResponseWriter, name string, data any) {
			capturedData = data
			w.WriteHeader(http.StatusOK)
		},
	}

	h := &Handler{
		Accounts: newAccountService(&fakes.AccountRepository{}),
		Renderer: mockRenderer,
	}

	form := url.Values{}
	form.Set("token", "validtoken")
	form.Set("password", "weak")
	form.Set("confirm_password", "weak")

	req := httptest.NewRequest(http.MethodPost, "/reset-password", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	userInfo := &auth.UserInfo{IsLoggedIn: false}
	req = req.WithContext(auth.ContextWithUserInfo(req.Context(), userInfo))
	rec := httptest.NewRecorder()

	h.PostResetPasswordHandler(rec, req)

	resetData, ok := capturedData.(ResetPasswordData)
	if !ok {
		t.Fatal("expected capturedData to be ResetPasswordData")
	}

	if resetData.Error == "" {
		t.Error("expected error message for weak password")
	}
}

func TestPostResetPasswordHandler_ShowsInvalidTokenWhenStoreRejectsToken(t *testing.T) {
	accountRepo := &fakes.AccountRepository{
		ClaimValidResetTokenFunc: func(ctx context.Context, tokenHash string, now time.Time) (int, error) {
			return 0, domain.ErrNotFound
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
		Accounts: newAccountService(accountRepo),
		Renderer: mockRenderer,
	}

	form := url.Values{}
	form.Set("token", "expiredtoken")
	form.Set("password", "NewStrongPass123!")
	form.Set("confirm_password", "NewStrongPass123!")

	req := httptest.NewRequest(http.MethodPost, "/reset-password", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	userInfo := &auth.UserInfo{IsLoggedIn: false}
	req = req.WithContext(auth.ContextWithUserInfo(req.Context(), userInfo))
	rec := httptest.NewRecorder()

	h.PostResetPasswordHandler(rec, req)

	resetData, ok := capturedData.(ResetPasswordData)
	if !ok {
		t.Fatal("expected capturedData to be ResetPasswordData")
	}

	if !resetData.InvalidToken {
		t.Error("expected InvalidToken to be true for rejected token")
	}
}

func TestPostRegisterHandler_HidesInternalErrors(t *testing.T) {
	const generic = "An error occurred while creating your registration request. Please try again."
	tests := map[string]struct {
		password, want string
		repoErr        error
	}{
		"weak password":  {"weak", accounts.ErrPasswordTooShort.Error(), nil},
		"existing user":  {"StrongPass123!", accounts.ErrUserExists.Error(), accounts.ErrUserExists},
		"internal error": {"StrongPass123!", generic, errors.New("pq: connection refused")},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			var got RegisterData
			h := &Handler{
				Accounts: newAccountService(&fakes.AccountRepository{
					InsertRegistrationFunc: func(ctx context.Context, request accounts.RegistrationRequest) error { return tt.repoErr },
				}),
				Renderer: &tmocks.MockRenderer{
					RenderPageFunc: func(w http.ResponseWriter, name string, data any) { got = data.(RegisterData) },
				},
			}
			form := url.Values{"username": {"newuser"}, "email": {"new@example.com"}, "password": {tt.password}, "confirm_password": {tt.password}}
			req := httptest.NewRequest(http.MethodPost, "/register", strings.NewReader(form.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

			h.PostRegisterHandler(httptest.NewRecorder(), req)

			if got.Error != tt.want || got.Success != "" {
				t.Errorf("expected error %q, got %+v", tt.want, got)
			}
		})
	}
}

func TestPostLoginHandler_ShowsErrorPageWhenDatabaseFails(t *testing.T) {
	var gotStatus int
	h := &Handler{
		Accounts: newAccountService(&fakes.AccountRepository{
			GetUserByEmailFunc: func(ctx context.Context, email string) (accounts.User, error) {
				return accounts.User{}, errors.New("pq: connection refused")
			},
		}),
		SessionCookie: testCookie,
		Renderer: &tmocks.MockRenderer{
			RenderPageFunc: func(w http.ResponseWriter, name string, data any) {
				t.Errorf("expected an error page instead of %s with %+v", name, data)
			},
			RenderErrorFunc: func(w http.ResponseWriter, r *http.Request, statusCode int, message string) {
				gotStatus = statusCode
				if strings.Contains(message, "pq") {
					t.Errorf("internal error leaked: %q", message)
				}
			},
		},
	}
	form := url.Values{"email": {"member@example.com"}, "password": {"StrongPass123!"}}
	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()

	h.PostLoginHandler(rec, req)

	if gotStatus != http.StatusInternalServerError {
		t.Errorf("expected status %d, got %d", http.StatusInternalServerError, gotStatus)
	}
	if cookies := rec.Result().Cookies(); len(cookies) != 0 {
		t.Errorf("expected no cookie, got %v", cookies)
	}
}

func TestReviewRegistrationHandlers_ReturnNotFoundWhenRequestWasAlreadyReviewed(t *testing.T) {
	var gotStatus int
	var gotMessage string
	h := &Handler{
		Accounts: newAccountService(&fakes.AccountRepository{
			GetRegistrationForReviewFunc: func(ctx context.Context, id int) (accounts.RegistrationRequest, error) {
				return accounts.RegistrationRequest{ID: id, Status: accounts.RegistrationRejected}, nil
			},
		}),
		Renderer: &tmocks.MockRenderer{
			RenderErrorFunc: func(w http.ResponseWriter, r *http.Request, statusCode int, message string) {
				gotStatus, gotMessage = statusCode, message
			},
		},
	}
	for name, handle := range map[string]http.HandlerFunc{"approve": h.ApproveRegistrationHandler, "deny": h.DenyRegistrationHandler} {
		req := withAdmin(httptest.NewRequest(http.MethodPost, "/admin/registrations/1/"+name, nil))
		req.SetPathValue("id", "1")
		handle(httptest.NewRecorder(), req)
		if gotStatus != http.StatusNotFound || gotMessage != "Registration request not found." {
			t.Errorf("%s: expected 404, got %d with %q", name, gotStatus, gotMessage)
		}
	}
}

func TestDenyRegistrationHandler_RedirectsOnSuccess(t *testing.T) {
	var saved accounts.RegistrationRequest
	h := &Handler{Accounts: newAccountService(&fakes.AccountRepository{
		GetRegistrationForReviewFunc: func(ctx context.Context, id int) (accounts.RegistrationRequest, error) {
			return accounts.RegistrationRequest{ID: id, Status: accounts.RegistrationPending}, nil
		},
		SaveReviewFunc: func(ctx context.Context, request accounts.RegistrationRequest) error {
			saved = request
			return nil
		},
	})}
	req := withAdmin(httptest.NewRequest(http.MethodPost, "/admin/registrations/1/deny", nil))
	req.SetPathValue("id", "1")
	rec := httptest.NewRecorder()

	h.DenyRegistrationHandler(rec, req)

	if location := rec.Header().Get("Location"); location != "/admin/registrations?success=Registration denied successfully" {
		t.Errorf("unexpected redirect to %q", location)
	}
	if saved.Status != accounts.RegistrationRejected {
		t.Errorf("expected the request to be rejected, got %+v", saved)
	}
}

func TestGetResetPasswordHandler_ReturnsServerErrorWhenTokenCanNotBeChecked(t *testing.T) {
	statusCode := 0
	h := &Handler{
		Accounts: newAccountService(&fakes.AccountRepository{
			GetResetTokenFunc: func(ctx context.Context, tokenHash string) (accounts.PasswordResetToken, error) {
				return accounts.PasswordResetToken{}, errors.New("connection lost")
			},
		}),
		Renderer: &tmocks.MockRenderer{RenderErrorFunc: func(_ http.ResponseWriter, _ *http.Request, code int, _ string) {
			statusCode = code
		}},
	}

	h.GetResetPasswordHandler(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/reset-password?token=token", nil))

	if statusCode != http.StatusInternalServerError {
		t.Errorf("expected status 500, got %d", statusCode)
	}
}
