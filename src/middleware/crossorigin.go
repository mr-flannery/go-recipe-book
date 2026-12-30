package middleware

import (
	"net/http"

	"github.com/mr-flannery/go-recipe-book/src/i18n"
	"github.com/mr-flannery/go-recipe-book/src/templates"
)

// BlockCrossOrigin rejects state-changing requests that a browser sends from another
// site. Requests from non-browser clients, such as API key uploads, are let through.
func BlockCrossOrigin(renderer templates.Renderer) func(http.Handler) http.Handler {
	protection := http.NewCrossOriginProtection()
	protection.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		renderer.RenderError(w, r, http.StatusForbidden, i18n.T(r.Context(), "This request came from another website and was blocked."))
	}))
	return protection.Handler
}
