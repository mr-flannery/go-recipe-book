package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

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
