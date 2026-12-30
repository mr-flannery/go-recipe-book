package handlers

import (
	"net/http"
	"net/url"

	"github.com/mr-flannery/go-recipe-book/src/auth"
	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/i18n"
	"github.com/mr-flannery/go-recipe-book/src/logging"
	"github.com/mr-flannery/go-recipe-book/src/utils"
)

// SetLanguageHandler is also for visitors, whose choice is only stored in a cookie.
func (h *Handler) SetLanguageHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	language := domain.Language(r.FormValue("language"))
	if !language.IsSupported() {
		h.Renderer.RenderError(w, r, http.StatusBadRequest, i18n.T(ctx, "This language is not available."))
		return
	}

	if actor := auth.ActorFromContext(ctx); !actor.IsAnonymous() {
		if err := h.Accounts.SaveLanguage(ctx, actor, language); err != nil {
			h.renderErrorPage(w, r, err, errorMessages{failed: "Failed to save language. Please try again."})
			return
		}
	}
	i18n.SetCookie(w, language)
	logging.AddMany(ctx, map[string]any{"action": "language.set", "language": string(language)})
	http.Redirect(w, r, previousPage(r), http.StatusSeeOther)
}

func previousPage(r *http.Request) string {
	referer, err := url.Parse(r.Referer())
	if err != nil || referer.Host != r.Host {
		return "/"
	}
	return utils.SafeRedirectPath(referer.RequestURI())
}
