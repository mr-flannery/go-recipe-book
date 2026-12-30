package i18n

import (
	"net/http"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/domain"
	"golang.org/x/text/language"
)

const (
	cookieName     = "language"
	cookieLifetime = 365 * 24 * time.Hour
)

// The first language is the fallback.
var matcher = language.NewMatcher([]language.Tag{language.English, language.German})

// Middleware puts the language of the visitor into the context: the one from the cookie, or else
// the one that the browser prefers. For logged-in users, auth.UserContextMiddleware replaces it.
func Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(WithLanguage(r.Context(), requestedLanguage(r))))
	})
}

func requestedLanguage(r *http.Request) domain.Language {
	if cookie, err := r.Cookie(cookieName); err == nil {
		if chosen := domain.Language(cookie.Value); chosen.IsSupported() {
			return chosen
		}
	}
	tag, _ := language.MatchStrings(matcher, r.Header.Get("Accept-Language"))
	base, _ := tag.Base()
	return domain.Language(base.String())
}

// SetCookie keeps the language that a user chose while they are logged out.
func SetCookie(w http.ResponseWriter, chosen domain.Language) {
	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    string(chosen),
		Path:     "/",
		MaxAge:   int(cookieLifetime.Seconds()),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}
