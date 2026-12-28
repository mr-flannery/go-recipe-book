package auth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/mr-flannery/go-recipe-book/src/store"
	"github.com/mr-flannery/go-recipe-book/src/store/mocks"
)

func TestAuthenticate_ReturnsUserWhenCredentialsAreValid(t *testing.T) {
	password := "TestPassword123!"
	hash, _ := HashPassword(password)

	mockStore := &mocks.MockAuthStore{
		GetUserByEmailFunc: func(ctx context.Context, email string) (*store.AuthUser, string, error) {
			return &store.AuthUser{
				ID:       1,
				Username: "testuser",
				Email:    email,
				IsAdmin:  false,
				IsActive: true,
			}, hash, nil
		},
		UpdateLastLoginFunc: func(ctx context.Context, userID int) error {
			return nil
		},
	}

	user, err := Authenticate(context.Background(), mockStore, "test@example.com", password)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if user == nil {
		t.Fatal("expected user, got nil")
	}
	if user.ID != 1 {
		t.Errorf("expected user ID 1, got %d", user.ID)
	}
	if user.Username != "testuser" {
		t.Errorf("expected username 'testuser', got %s", user.Username)
	}
	if user.Email != "test@example.com" {
		t.Errorf("expected email 'test@example.com', got %s", user.Email)
	}
}

func TestAuthenticate_ReturnsErrorWhenUserDoesNotExist(t *testing.T) {
	mockStore := &mocks.MockAuthStore{
		GetUserByEmailFunc: func(ctx context.Context, email string) (*store.AuthUser, string, error) {
			return nil, "", errors.New("user not found")
		},
	}

	user, err := Authenticate(context.Background(), mockStore, "notfound@example.com", "password")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if user != nil {
		t.Fatal("expected nil user, got user")
	}
	if err.Error() != "invalid email or password" {
		t.Errorf("expected 'invalid email or password', got %s", err.Error())
	}
}

func TestAuthenticate_ReturnsErrorWhenPasswordIsIncorrect(t *testing.T) {
	hash, _ := HashPassword("CorrectPassword123!")

	mockStore := &mocks.MockAuthStore{
		GetUserByEmailFunc: func(ctx context.Context, email string) (*store.AuthUser, string, error) {
			return &store.AuthUser{
				ID:       1,
				Username: "testuser",
				Email:    email,
				IsAdmin:  false,
				IsActive: true,
			}, hash, nil
		},
	}

	user, err := Authenticate(context.Background(), mockStore, "test@example.com", "WrongPassword123!")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if user != nil {
		t.Fatal("expected nil user, got user")
	}
	if err.Error() != "invalid email or password" {
		t.Errorf("expected 'invalid email or password', got %s", err.Error())
	}
}

func TestAuthenticate_SucceedsEvenWhenUpdateLastLoginFails(t *testing.T) {
	password := "TestPassword123!"
	hash, _ := HashPassword(password)

	mockStore := &mocks.MockAuthStore{
		GetUserByEmailFunc: func(ctx context.Context, email string) (*store.AuthUser, string, error) {
			return &store.AuthUser{
				ID:       1,
				Username: "testuser",
				Email:    email,
				IsAdmin:  false,
				IsActive: true,
			}, hash, nil
		},
		UpdateLastLoginFunc: func(ctx context.Context, userID int) error {
			return errors.New("database error")
		},
	}

	user, err := Authenticate(context.Background(), mockStore, "test@example.com", password)
	if err != nil {
		t.Fatalf("expected no error (UpdateLastLogin failure is non-fatal), got %v", err)
	}
	if user == nil {
		t.Fatal("expected user, got nil")
	}
}

func TestGetUserBySession_ReturnsUserWhenSessionIsValid(t *testing.T) {
	mockStore := &mocks.MockAuthStore{
		GetSessionFunc: func(ctx context.Context, sessionID string) (*store.Session, error) {
			return &store.Session{
				ID:     sessionID,
				UserID: 1,
			}, nil
		},
		GetUserByIDFunc: func(ctx context.Context, userID int) (*store.AuthUser, error) {
			return &store.AuthUser{
				ID:       userID,
				Username: "testuser",
				Email:    "test@example.com",
				IsAdmin:  true,
				IsActive: true,
			}, nil
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{Name: "session", Value: "test-session-id"})

	user, err := GetUserBySession(context.Background(), mockStore, req)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if user == nil {
		t.Fatal("expected user, got nil")
	}
	if user.ID != 1 {
		t.Errorf("expected user ID 1, got %d", user.ID)
	}
	if !user.IsAdmin {
		t.Error("expected user to be admin")
	}
}

func TestGetUserBySession_ReturnsErrorWhenNoCookiePresent(t *testing.T) {
	mockStore := &mocks.MockAuthStore{}

	req := httptest.NewRequest(http.MethodGet, "/", nil)

	user, err := GetUserBySession(context.Background(), mockStore, req)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if user != nil {
		t.Fatal("expected nil user, got user")
	}
}

func TestGetUserBySession_ReturnsErrorWhenSessionIsInvalid(t *testing.T) {
	mockStore := &mocks.MockAuthStore{
		GetSessionFunc: func(ctx context.Context, sessionID string) (*store.Session, error) {
			return nil, errors.New("session not found")
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{Name: "session", Value: "invalid-session"})

	user, err := GetUserBySession(context.Background(), mockStore, req)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if user != nil {
		t.Fatal("expected nil user, got user")
	}
}

func TestGetUserBySession_ReturnsErrorWhenUserDoesNotExist(t *testing.T) {
	mockStore := &mocks.MockAuthStore{
		GetSessionFunc: func(ctx context.Context, sessionID string) (*store.Session, error) {
			return &store.Session{
				ID:     sessionID,
				UserID: 999,
			}, nil
		},
		GetUserByIDFunc: func(ctx context.Context, userID int) (*store.AuthUser, error) {
			return nil, errors.New("user not found")
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{Name: "session", Value: "test-session"})

	user, err := GetUserBySession(context.Background(), mockStore, req)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if user != nil {
		t.Fatal("expected nil user, got user")
	}
}

func TestIsSessionValid_ReturnsTrueOrFalseBasedOnSessionValidity(t *testing.T) {
	tests := []struct {
		name     string
		mock     *mocks.MockAuthStore
		cookie   *http.Cookie
		expected bool
	}{
		{
			name: "returns true when session is valid",
			mock: &mocks.MockAuthStore{
				GetSessionFunc: func(ctx context.Context, sessionID string) (*store.Session, error) {
					return &store.Session{ID: sessionID, UserID: 1}, nil
				},
				GetUserByIDFunc: func(ctx context.Context, userID int) (*store.AuthUser, error) {
					return &store.AuthUser{ID: userID}, nil
				},
			},
			cookie:   &http.Cookie{Name: "session", Value: "valid"},
			expected: true,
		},
		{
			name:     "returns false when no cookie present",
			mock:     &mocks.MockAuthStore{},
			cookie:   nil,
			expected: false,
		},
		{
			name: "returns false when session is invalid",
			mock: &mocks.MockAuthStore{
				GetSessionFunc: func(ctx context.Context, sessionID string) (*store.Session, error) {
					return nil, errors.New("not found")
				},
			},
			cookie:   &http.Cookie{Name: "session", Value: "invalid"},
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			if tt.cookie != nil {
				req.AddCookie(tt.cookie)
			}

			result := IsSessionValid(context.Background(), tt.mock, req)
			if result != tt.expected {
				t.Errorf("expected %v, got %v", tt.expected, result)
			}
		})
	}
}

func TestGetUserIDByUsername_ReturnsIDWhenUserExistsAndErrorWhenNot(t *testing.T) {
	mockStore := &mocks.MockAuthStore{
		GetUserIDByUsernameFunc: func(ctx context.Context, username string) (int, error) {
			if username == "admin" {
				return 1, nil
			}
			return 0, errors.New("user not found")
		},
	}

	id, err := GetUserIDByUsername(context.Background(), mockStore, "admin")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if id != 1 {
		t.Errorf("expected ID 1, got %d", id)
	}

	_, err = GetUserIDByUsername(context.Background(), mockStore, "unknown")
	if err == nil {
		t.Fatal("expected error for unknown user, got nil")
	}
}

func TestRequireAuth_ControlsAccessBasedOnAuthenticationStatus(t *testing.T) {
	middleware := RequireAuth()

	t.Run("redirects to login when user not authenticated", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/protected/a%2Fb?foo=bar&tag=x%26y", nil)
		rec := httptest.NewRecorder()

		handler := middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t.Error("handler should not be called when not logged in")
		}))

		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusSeeOther {
			t.Errorf("expected status %d, got %d", http.StatusSeeOther, rec.Code)
		}

		location := rec.Header().Get("Location")
		loginURL, err := url.Parse(location)
		if err != nil {
			t.Fatalf("failed to parse location %q: %v", location, err)
		}
		if loginURL.Path != "/login" {
			t.Errorf("expected redirect to /login, got %s", location)
		}
		expected := "/protected/a%2Fb?foo=bar&tag=x%26y"
		if got := loginURL.Query().Get("redirect"); got != expected {
			t.Errorf("expected redirect parameter %s, got %s", expected, got)
		}
	})

	t.Run("allows access when user is authenticated", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/protected", nil)
		userInfo := &UserInfo{IsLoggedIn: true, UserID: 1, Username: "testuser"}
		req = req.WithContext(context.WithValue(req.Context(), userInfoKey, userInfo))
		rec := httptest.NewRecorder()

		called := false
		handler := middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			called = true
			w.WriteHeader(http.StatusOK)
		}))

		handler.ServeHTTP(rec, req)

		if !called {
			t.Error("handler should be called when logged in")
		}
		if rec.Code != http.StatusOK {
			t.Errorf("expected status %d, got %d", http.StatusOK, rec.Code)
		}
	})
}

func TestUserFromAuthUser_ConvertsAuthUserToUser(t *testing.T) {
	t.Run("returns nil when input is nil", func(t *testing.T) {
		result := userFromAuthUser(nil)
		if result != nil {
			t.Error("expected nil, got non-nil")
		}
	})

	t.Run("correctly maps all fields from AuthUser to User", func(t *testing.T) {
		authUser := &store.AuthUser{
			ID:       42,
			Username: "testuser",
			Email:    "test@example.com",
			IsAdmin:  true,
			IsActive: true,
		}

		result := userFromAuthUser(authUser)
		if result == nil {
			t.Fatal("expected non-nil, got nil")
		}
		if result.ID != 42 {
			t.Errorf("expected ID 42, got %d", result.ID)
		}
		if result.Username != "testuser" {
			t.Errorf("expected username 'testuser', got %s", result.Username)
		}
		if result.Email != "test@example.com" {
			t.Errorf("expected email 'test@example.com', got %s", result.Email)
		}
		if !result.IsAdmin {
			t.Error("expected IsAdmin true")
		}
		if !result.IsActive {
			t.Error("expected IsActive true")
		}
	})
}
