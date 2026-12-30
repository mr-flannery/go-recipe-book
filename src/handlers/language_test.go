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

func TestSetLanguageHandler_SavesOnlySupportedLanguagesOfUsers(t *testing.T) {
	tests := map[string]struct {
		language   string
		loggedIn   bool
		wantStatus int
		wantSaved  domain.Language
	}{
		"supported language":   {"de", true, http.StatusSeeOther, domain.German},
		"unsupported language": {"fr", true, http.StatusBadRequest, ""},
		"visitor":              {"de", false, http.StatusUnauthorized, ""},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			var saved domain.Language
			h := &Handler{Renderer: &mocks.MockRenderer{}, Accounts: newAccountService(&fakes.AccountRepository{
				SetLanguageFunc: func(_ context.Context, _ int, language domain.Language) error { saved = language; return nil },
			})}
			req := httptest.NewRequest(http.MethodPost, "/account/language", strings.NewReader("language="+tt.language))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			if tt.loggedIn {
				req = withUser(req, 1, "member")
			}
			rec := httptest.NewRecorder()

			h.SetLanguageHandler(rec, req)

			if rec.Code != tt.wantStatus || saved != tt.wantSaved {
				t.Errorf("got status %d, saved %q", rec.Code, saved)
			}
			hasCookie := strings.HasPrefix(rec.Header().Get("Set-Cookie"), "language="+tt.language+";")
			if hasCookie != (tt.wantSaved != "") {
				t.Errorf("unexpected cookie %q", rec.Header().Get("Set-Cookie"))
			}
		})
	}
}
