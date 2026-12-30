package handlers

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/mr-flannery/go-recipe-book/src/auth"
	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/i18n"
	"github.com/mr-flannery/go-recipe-book/src/logging"
	"github.com/mr-flannery/go-recipe-book/src/recipes"
)

const recipeLanguageParameter = "lang"

// recipeLanguage is the language to show a recipe in, which doesn't change the rest of the page.
func recipeLanguage(r *http.Request) domain.Language {
	if values := r.URL.Query(); values.Has(recipeLanguageParameter) {
		return domain.Language(values.Get(recipeLanguageParameter))
	}
	return i18n.FromContext(r.Context())
}

func recipePath(recipeID int, language domain.Language) string {
	return fmt.Sprintf("/recipes/%d?%s=%s", recipeID, recipeLanguageParameter, language)
}

// originalRecipePath leads to the original even if there is a translation into the user's language.
func originalRecipePath(r *http.Request, recipe recipes.Recipe) string {
	original := recipe.OriginalLanguage()
	if original == i18n.FromContext(r.Context()) {
		return fmt.Sprintf("/recipes/%d", recipe.ID)
	}
	return recipePath(recipe.ID, original)
}

type translationStatusData struct {
	recipes.TranslationState
	IsLoggedIn bool
	// IsReady offers to load the translation. The page doesn't reload by itself, because that would
	// discard a comment that is being written.
	IsReady bool
}

func newTranslationStatusData(r *http.Request, state recipes.TranslationState) translationStatusData {
	return translationStatusData{TranslationState: state, IsLoggedIn: auth.GetUserFromContext(r.Context()) != nil}
}

var translationMessages = errorMessages{
	notFound:  "Recipe not found",
	forbidden: "Forbidden: You can only edit your own recipes",
	failed:    "Failed to load the translation. Please try again.",
}

// GetTranslationStatusHandler is polled while a translation is in progress.
func (h *Handler) GetTranslationStatusHandler(w http.ResponseWriter, r *http.Request) {
	recipeID, err := parsePathID(r, "id", "Recipe ID")
	if err != nil {
		sendTextError(w, r, err, translationMessages)
		return
	}
	state, err := h.Recipes.GetTranslationState(r.Context(), recipeID, domain.Language(r.PathValue("language")))
	if err != nil {
		sendTextError(w, r, err, translationMessages)
		return
	}
	data := newTranslationStatusData(r, state)
	data.IsReady = state.IsCurrent()
	h.Renderer.RenderFragment(w, r, "translation-status", data)
}

func (h *Handler) RequestTranslationHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	language := domain.Language(r.PathValue("language"))
	logging.AddMany(ctx, map[string]any{"action": "recipe.translation.request", "recipe.id": r.PathValue("id"), "translation.language": string(language)})
	recipeID, err := parsePathID(r, "id", "Recipe ID")
	if err != nil {
		sendTextError(w, r, err, translationMessages)
		return
	}
	state, err := h.Recipes.RequestTranslation(ctx, auth.ActorFromContext(ctx), recipeID, language)
	if err != nil {
		sendTextError(w, r, err, translationMessages)
		return
	}
	data := newTranslationStatusData(r, state)
	data.IsReady = state.IsCurrent()
	h.Renderer.RenderFragment(w, r, "translation-status", data)
}

func newTranslationFormData(r *http.Request, recipe recipes.Recipe, language domain.Language) recipeFormData {
	return recipeFormData{
		UserInfo:            auth.GetUserInfoFromContext(r.Context()),
		Recipe:              recipe,
		TranslationLanguage: language,
		BackURL:             recipePath(recipe.ID, language),
	}
}

func (h *Handler) GetUpdateTranslationHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	messages := errorMessages{
		notFound:  recipeNotFoundMessage,
		forbidden: "You can only edit your own recipes.",
		failed:    "Failed to load the translation. Please try again.",
	}
	recipeID, err := parseRecipePageID(r)
	if err != nil {
		h.renderErrorPage(w, r, err, messages)
		return
	}
	language := domain.Language(r.PathValue("language"))
	recipe, err := h.Recipes.GetTranslationForEditing(ctx, auth.ActorFromContext(ctx), recipeID, language)
	if err != nil {
		h.renderErrorPage(w, r, err, messages)
		return
	}
	h.Renderer.RenderPage(w, r, "update.gohtml", newTranslationFormData(r, recipe, language))
}

func (h *Handler) PostUpdateTranslationHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	language := domain.Language(r.PathValue("language"))
	logging.AddMany(ctx, map[string]any{"action": "recipe.translation.update", "recipe.id": r.PathValue("id"), "translation.language": string(language)})
	recipeID, err := parsePathID(r, "id", "Recipe ID")
	if err != nil {
		sendTextError(w, r, err, translationMessages)
		return
	}
	if err := r.ParseMultipartForm(maxRecipeFormMemory); err != nil {
		logging.AddError(ctx, err, "Failed to parse multipart form")
		http.Error(w, i18n.T(ctx, "Failed to parse form data"), http.StatusBadRequest)
		return
	}
	draft, err := parseRecipeForm(r)
	if err != nil {
		sendTextError(w, r, err, translationMessages)
		return
	}

	err = h.Recipes.UpdateTranslation(ctx, auth.ActorFromContext(ctx), recipeID, language, draft)
	if errors.Is(err, domain.ErrInvalid) {
		data := newTranslationFormData(r, draft.ApplyTo(recipes.Recipe{ID: recipeID}), language)
		h.renderRejectedForm(w, r, "update.gohtml", data, err)
		return
	}
	if err != nil {
		sendTextError(w, r, err, errorMessages{notFound: translationMessages.notFound, forbidden: translationMessages.forbidden, failed: "Failed to update recipe"})
		return
	}
	http.Redirect(w, r, recipePath(recipeID, language), http.StatusSeeOther)
}
