package i18n

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mr-flannery/go-recipe-book/src/domain"
)

func TestMiddleware_ChoosesLanguageOfRequest(t *testing.T) {
	tests := map[string]struct {
		cookie, acceptLanguage string
		want                   domain.Language
	}{
		"nothing sent":            {"", "", domain.English},
		"German browser":          {"", "de-DE,de;q=0.9,en-US;q=0.8", domain.German},
		"Austrian browser":        {"", "de-AT", domain.German},
		"English browser":         {"", "en-GB,en;q=0.9,de;q=0.5", domain.English},
		"unsupported, German 2nd": {"", "fr-FR,de;q=0.7", domain.German},
		"unsupported language":    {"", "fr-FR", domain.English},
		"malformed header":        {"", ";;;q=x", domain.English},
		"cookie wins":             {"en", "de-DE", domain.English},
		"unsupported cookie":      {"fr", "de-DE", domain.German},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.Header.Set("Accept-Language", tt.acceptLanguage)
			if tt.cookie != "" {
				req.AddCookie(&http.Cookie{Name: cookieName, Value: tt.cookie})
			}
			var got domain.Language
			Middleware(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				got = FromContext(r.Context())
			})).ServeHTTP(httptest.NewRecorder(), req)
			if got != tt.want {
				t.Errorf("expected %q, got %q", tt.want, got)
			}
		})
	}
}

func TestT_FormatsAndFallsBackToEnglish(t *testing.T) {
	ctx := WithLanguage(context.Background(), domain.German)
	if got := T(ctx, "Page %d of %d", 2, 5); got != "Seite 2 von 5" {
		t.Errorf("unexpected translation %q", got)
	}
	if got := T(ctx, "100% unknown"); got != "100% unknown" {
		t.Errorf("expected the text itself, got %q", got)
	}
	if got := T(context.Background(), "Page %d of %d", 2, 5); got != "Page 2 of 5" {
		t.Errorf("expected English without a language, got %q", got)
	}
}
