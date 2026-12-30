package handlers

import (
	"net/http"

	"github.com/mr-flannery/go-recipe-book/src/auth"
	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/i18n"
	"github.com/mr-flannery/go-recipe-book/src/logging"
)

func (h *Handler) SetLanguageHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if h.rejectAnonymous(w, r) {
		return
	}

	language := domain.Language(r.FormValue("language"))
	if err := h.Accounts.SaveLanguage(ctx, auth.ActorFromContext(ctx), language); err != nil {
		h.renderErrorPage(w, r, err, errorMessages{failed: "Failed to save language. Please try again."})
		return
	}
	i18n.SetCookie(w, language)
	logging.AddMany(ctx, map[string]any{"action": "account.language.set", "language": string(language)})
	http.Redirect(w, r, "/account", http.StatusSeeOther)
}
