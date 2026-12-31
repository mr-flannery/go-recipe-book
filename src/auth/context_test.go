package auth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/accounts"
	"github.com/mr-flannery/go-recipe-book/src/adapters/fakes"
	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/i18n"
	"github.com/mr-flannery/go-recipe-book/src/recipes"
)

// repositoryWithSession has one session, "valid-session", of an admin.
func repositoryWithSession() *fakes.AccountRepository {
	return &fakes.AccountRepository{
		GetSessionFunc: func(ctx context.Context, id string) (accounts.Session, error) {
			if id != "valid-session" {
				return accounts.Session{}, domain.ErrNotFound
			}
			return accounts.Session{ID: id, UserID: 1, ExpiresAt: time.Now().Add(time.Hour)}, nil
		},
		GetUserFunc: func(ctx context.Context, id int) (accounts.User, error) {
			return accounts.User{ID: id, Username: "testuser", Email: "test@example.com", IsAdmin: true, IsActive: true}, nil
		},
		GetPreferencesFunc: func(ctx context.Context, userID int) (accounts.Preferences, error) {
			return accounts.Preferences{Theme: accounts.ThemeBistro, PageSize: 50, ViewMode: accounts.ViewModeList}, nil
		},
	}
}

func newService(repo *fakes.AccountRepository) *accounts.Service {
	return accounts.NewService(accounts.ServiceDeps{Repo: repo, Now: time.Now})
}

func failOnError(t *testing.T) func(http.ResponseWriter, *http.Request, int, string) {
	return func(_ http.ResponseWriter, _ *http.Request, statusCode int, message string) {
		t.Errorf("unexpected error page: %d %s", statusCode, message)
	}
}

// userInfoFor returns what handlers see if a request has the given cookies.
func userInfoFor(t *testing.T, repo *fakes.AccountRepository, cookies ...*http.Cookie) UserInfo {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	for _, cookie := range cookies {
		req.AddCookie(cookie)
	}
	var captured *UserInfo
	handler := UserContextMiddleware(newService(repo), NewSessionCookie(true), failOnError(t))(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		captured, _ = r.Context().Value(userInfoKey).(*UserInfo)
	}))
	handler.ServeHTTP(httptest.NewRecorder(), req)
	if captured == nil {
		t.Fatal("expected user info in context")
	}
	// Functions can't be compared.
	captured.countProposals = nil
	return *captured
}

func TestUserContextMiddleware_PopulatesContextWhenSessionIsValid(t *testing.T) {
	got := userInfoFor(t, repositoryWithSession(), &http.Cookie{Name: "session", Value: "valid-session"})

	want := UserInfo{
		IsLoggedIn: true, IsAdmin: true, Username: "testuser", UserID: 1,
		Theme: accounts.ThemeBistro, PageSize: 50, ViewMode: accounts.ViewModeList,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("expected %+v, got %+v", want, got)
	}
}

func TestUserInfo_ProposalsToReview_CountsOnlyWhenNeeded(t *testing.T) {
	counts := 0
	service := newService(repositoryWithSession())
	service.Recipes = recipes.NewService(&fakes.RecipeRepository{
		CountProposalsFunc: func(_ context.Context, filter recipes.ProposalFilter) (int, error) {
			counts++
			return filter.AuthorID + 2, nil
		},
	}, nil, nil, time.Now)
	var userInfo *UserInfo
	handler := UserContextMiddleware(service, NewSessionCookie(true), failOnError(t))(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		userInfo = GetUserInfoFromContext(r.Context())
	}))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{Name: "session", Value: "valid-session"})
	handler.ServeHTTP(httptest.NewRecorder(), req)

	if counts != 0 {
		t.Error("expected no query before a page shows the count")
	}
	if got := userInfo.ProposalsToReview(); got != 3 || counts != 1 {
		t.Errorf("expected 3 proposals from one query, got %d from %d", got, counts)
	}
	if got := (&UserInfo{}).ProposalsToReview(); got != 0 {
		t.Errorf("expected none for visitors, got %d", got)
	}
}

func TestUserContextMiddleware_SetsGuestInfoWhenThereIsNoValidSession(t *testing.T) {
	guest := UserInfo{Theme: accounts.DefaultTheme}

	if got := userInfoFor(t, repositoryWithSession()); !reflect.DeepEqual(got, guest) {
		t.Errorf("without cookie: expected %+v, got %+v", guest, got)
	}
	if got := userInfoFor(t, repositoryWithSession(), &http.Cookie{Name: "session", Value: "invalid-session"}); !reflect.DeepEqual(got, guest) {
		t.Errorf("with invalid session: expected %+v, got %+v", guest, got)
	}
}

func TestUserContextMiddleware_ShowsErrorWhenSessionCanNotBeChecked(t *testing.T) {
	repo := repositoryWithSession()
	repo.GetSessionFunc = func(ctx context.Context, id string) (accounts.Session, error) {
		return accounts.Session{}, errors.New("database error")
	}
	statusCode := 0
	handler := UserContextMiddleware(newService(repo), NewSessionCookie(true), func(_ http.ResponseWriter, _ *http.Request, code int, _ string) {
		statusCode = code
	})(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("expected the user not to appear logged out")
	}))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{Name: "session", Value: "valid-session"})

	handler.ServeHTTP(httptest.NewRecorder(), req)

	if statusCode != http.StatusInternalServerError {
		t.Errorf("expected status 500, got %d", statusCode)
	}
}

func TestUserContextMiddleware_RenewsCookieOnlyWhenSessionWasExtended(t *testing.T) {
	for name, tt := range map[string]struct {
		left       time.Duration
		wantMaxAge int
	}{
		"most of the time left": {left: 5 * time.Hour},
		"50 minutes left":       {left: 50 * time.Minute, wantMaxAge: 110 * 60},
	} {
		t.Run(name, func(t *testing.T) {
			repo := repositoryWithSession()
			repo.GetSessionFunc = func(ctx context.Context, id string) (accounts.Session, error) {
				return accounts.Session{ID: id, UserID: 1, ExpiresAt: time.Now().Add(tt.left)}, nil
			}
			handler := UserContextMiddleware(newService(repo), NewSessionCookie(true), failOnError(t))(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.AddCookie(&http.Cookie{Name: "session", Value: "valid-session"})
			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, req)

			cookies := rec.Result().Cookies()
			if tt.wantMaxAge == 0 {
				if len(cookies) != 0 {
					t.Errorf("expected no cookie, got %v", cookies)
				}
				return
			}
			if len(cookies) != 1 || cookies[0].Value != "valid-session" || cookies[0].MaxAge > tt.wantMaxAge || cookies[0].MaxAge < tt.wantMaxAge-10 {
				t.Errorf("expected a cookie for %d seconds, got %v", tt.wantMaxAge, cookies)
			}
		})
	}
}

func TestUserContextMiddleware_UsesDefaultsWhenPreferencesCanNotBeLoaded(t *testing.T) {
	repo := repositoryWithSession()
	repo.GetPreferencesFunc = func(ctx context.Context, userID int) (accounts.Preferences, error) {
		return accounts.Preferences{}, errors.New("database error")
	}

	got := userInfoFor(t, repo, &http.Cookie{Name: "session", Value: "valid-session"})

	if !got.IsLoggedIn || got.Theme != accounts.DefaultTheme || got.PageSize != accounts.DefaultPageSize || got.ViewMode != accounts.DefaultViewMode {
		t.Errorf("expected a logged in user with default preferences, got %+v", got)
	}
}

func TestGetUserInfoFromContext_ReturnsUserInfoWhenPresent(t *testing.T) {
	userInfo := &UserInfo{
		IsLoggedIn: true,
		IsAdmin:    false,
		Username:   "contextuser",
		UserID:     42,
	}
	ctx := context.WithValue(context.Background(), userInfoKey, userInfo)

	result := GetUserInfoFromContext(ctx)
	if result == nil {
		t.Fatal("expected user info")
	}
	if result.Username != "contextuser" {
		t.Errorf("expected 'contextuser', got %s", result.Username)
	}
	if result.UserID != 42 {
		t.Errorf("expected UserID 42, got %d", result.UserID)
	}
}

func TestGetUserInfoFromContext_ReturnsDefaultWhenNoUserInfoPresent(t *testing.T) {
	ctx := context.Background()

	result := GetUserInfoFromContext(ctx)
	if result == nil {
		t.Fatal("expected default user info")
	}
	if result.IsLoggedIn {
		t.Error("expected IsLoggedIn to be false")
	}
	if result.Username != "" {
		t.Errorf("expected empty username, got %s", result.Username)
	}
}

func TestGetUserFromContext_ReturnsUserWhenLoggedIn(t *testing.T) {
	userInfo := &UserInfo{
		IsLoggedIn: true,
		IsAdmin:    true,
		Username:   "admin",
		UserID:     1,
	}
	ctx := context.WithValue(context.Background(), userInfoKey, userInfo)

	user := GetUserFromContext(ctx)
	if user == nil {
		t.Fatal("expected user")
	}
	if user.ID != 1 {
		t.Errorf("expected ID 1, got %d", user.ID)
	}
	if user.Username != "admin" {
		t.Errorf("expected 'admin', got %s", user.Username)
	}
	if !user.IsAdmin {
		t.Error("expected IsAdmin to be true")
	}
}

func TestGetUserFromContext_ReturnsNilWhenNotLoggedIn(t *testing.T) {
	userInfo := &UserInfo{
		IsLoggedIn: false,
	}
	ctx := context.WithValue(context.Background(), userInfoKey, userInfo)

	user := GetUserFromContext(ctx)
	if user != nil {
		t.Error("expected nil user when not logged in")
	}
}

func TestIsUserAdmin_ReturnsTrueOnlyWhenLoggedInAndAdmin(t *testing.T) {
	tests := []struct {
		name     string
		userInfo *UserInfo
		expected bool
	}{
		{
			name:     "returns true when logged in and admin",
			userInfo: &UserInfo{IsLoggedIn: true, IsAdmin: true},
			expected: true,
		},
		{
			name:     "returns false when logged in but not admin",
			userInfo: &UserInfo{IsLoggedIn: true, IsAdmin: false},
			expected: false,
		},
		{
			name:     "returns false when not logged in even with admin flag",
			userInfo: &UserInfo{IsLoggedIn: false, IsAdmin: true},
			expected: false,
		},
		{
			name:     "returns false when not logged in and not admin",
			userInfo: &UserInfo{IsLoggedIn: false, IsAdmin: false},
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.WithValue(context.Background(), userInfoKey, tt.userInfo)
			result := IsUserAdmin(ctx)
			if result != tt.expected {
				t.Errorf("expected %v, got %v", tt.expected, result)
			}
		})
	}
}

func TestGetUsernameFromContext_ReturnsUsernameFromUserInfo(t *testing.T) {
	userInfo := &UserInfo{Username: "myuser"}
	ctx := context.WithValue(context.Background(), userInfoKey, userInfo)

	result := GetUsernameFromContext(ctx)
	if result != "myuser" {
		t.Errorf("expected 'myuser', got %s", result)
	}
}

func TestGetUserIDFromContext_ReturnsUserIDFromUserInfo(t *testing.T) {
	userInfo := &UserInfo{UserID: 123}
	ctx := context.WithValue(context.Background(), userInfoKey, userInfo)

	result := GetUserIDFromContext(ctx)
	if result != 123 {
		t.Errorf("expected 123, got %d", result)
	}
}

func TestUserContextMiddleware_PrefersLanguageOfUserOverRequest(t *testing.T) {
	tests := map[string]struct{ chosen, want domain.Language }{
		"user has chosen one":    {domain.English, domain.English},
		"user hasn't chosen one": {"", domain.German},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			repo := repositoryWithSession()
			repo.GetUserFunc = func(_ context.Context, id int) (accounts.User, error) {
				return accounts.User{ID: id, IsActive: true, Language: tt.chosen}, nil
			}
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req = req.WithContext(i18n.WithLanguage(req.Context(), domain.German))
			req.AddCookie(&http.Cookie{Name: "session", Value: "valid-session"})

			var got domain.Language
			next := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got = i18n.FromContext(r.Context()) })
			UserContextMiddleware(newService(repo), NewSessionCookie(true), failOnError(t))(next).ServeHTTP(httptest.NewRecorder(), req)

			if got != tt.want {
				t.Errorf("expected %q, got %q", tt.want, got)
			}
		})
	}
}
