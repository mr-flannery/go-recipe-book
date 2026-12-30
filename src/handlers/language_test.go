package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mr-flannery/go-recipe-book/src/adapters/fakes"
	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/templates/mocks"
)

func TestSetLanguageHandler_RemembersSupportedLanguages(t *testing.T) {
	tests := map[string]struct {
		language, referer string
		loggedIn          bool
		wantStatus        int
		wantLocation      string
		wantSaved         domain.Language
	}{
		"visitor":               {"de", "http://example.com/recipes?page=2", false, http.StatusSeeOther, "/recipes?page=2", ""},
		"user":                  {"de", "http://example.com/account", true, http.StatusSeeOther, "/account", domain.German},
		"no referer":            {"en", "", true, http.StatusSeeOther, "/", domain.English},
		"referer of other site": {"en", "https://evil.example/recipes", false, http.StatusSeeOther, "/", ""},
		"unsupported language":  {"fr", "", true, http.StatusBadRequest, "", ""},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			var saved domain.Language
			h := &Handler{Renderer: &mocks.MockRenderer{}, Accounts: newAccountService(&fakes.AccountRepository{
				SetLanguageFunc: func(_ context.Context, _ int, language domain.Language) error { saved = language; return nil },
			})}
			req := httptest.NewRequest(http.MethodPost, "/language", strings.NewReader("language="+tt.language))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req.Header.Set("Referer", tt.referer)
			if tt.loggedIn {
				req = withUser(req, 1, "member")
			}
			rec := httptest.NewRecorder()

			h.SetLanguageHandler(rec, req)

			if rec.Code != tt.wantStatus || rec.Header().Get("Location") != tt.wantLocation || saved != tt.wantSaved {
				t.Errorf("got status %d, location %q, saved %q", rec.Code, rec.Header().Get("Location"), saved)
			}
			hasCookie := strings.HasPrefix(rec.Header().Get("Set-Cookie"), "language="+tt.language+";")
			if hasCookie != (tt.wantStatus == http.StatusSeeOther) {
				t.Errorf("unexpected cookie %q", rec.Header().Get("Set-Cookie"))
			}
		})
	}
}
