// Package auth connects HTTP requests with users: session cookies, API keys and the user in
// the request context. The rules about accounts are in the accounts package.
package auth

import (
	"net/http"
	"net/url"
)

// FailureMessage is for failures that have nothing to do with the request, like a database outage.
const FailureMessage = "Something went wrong. Please try again later."

func RequireAuth() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			user := GetUserFromContext(r.Context())
			if user == nil {
				redirectURL := "/login?redirect=" + url.QueryEscape(r.URL.RequestURI())
				http.Redirect(w, r, redirectURL, http.StatusSeeOther)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
