package handlers

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/mr-flannery/go-recipe-book/src/accounts"
	"github.com/mr-flannery/go-recipe-book/src/auth"
	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/i18n"
	"github.com/mr-flannery/go-recipe-book/src/logging"
	"github.com/mr-flannery/go-recipe-book/src/recipes"
)

const recipeNotFoundMessage = "The recipe you're looking for doesn't exist or has been removed."

func (h *Handler) GetCreateRecipeHandler(w http.ResponseWriter, r *http.Request) {
	h.renderRecipeForm(w, r, "create.gohtml", recipes.Recipe{})
}

func (h *Handler) PostCreateRecipeHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logging.Add(ctx, "action", "recipe.create")
	if err := r.ParseMultipartForm(maxRecipeFormMemory); err != nil {
		logging.AddError(ctx, err, "Failed to parse multipart form")
		http.Error(w, i18n.T(ctx, "Failed to parse form data"), http.StatusBadRequest)
		return
	}
	if auth.GetUserFromContext(ctx) == nil {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	draft, err := parseRecipeForm(r)
	if err != nil {
		sendTextError(w, r, err, errorMessages{failed: "Failed to read image file"})
		return
	}
	logging.Add(ctx, "recipe.title", draft.Title)

	recipeID, err := h.Recipes.Create(ctx, auth.ActorFromContext(ctx), draft)
	if errors.Is(err, domain.ErrInvalid) {
		h.renderRejectedRecipeForm(w, r, "create.gohtml", recipes.Recipe{}, draft, err)
		return
	}
	if err != nil {
		sendTextError(w, r, err, errorMessages{failed: "Failed to save recipe"})
		return
	}

	logging.Add(ctx, "recipe.id", recipeID)
	http.Redirect(w, r, fmt.Sprintf("/recipes/%d", recipeID), http.StatusSeeOther)
}

func listPreferences(userInfo *auth.UserInfo) (pageSize int, viewMode string) {
	pageSize, viewMode = accounts.DefaultPageSize, accounts.DefaultViewMode
	if userInfo.PageSize > 0 {
		pageSize = userInfo.PageSize
	}
	if userInfo.ViewMode != "" {
		viewMode = userInfo.ViewMode
	}
	return pageSize, viewMode
}

// recipeListData is embedded, so that the page and the fragment use the same field names.
type recipeListData struct {
	Recipes     []recipes.RecipeListItem
	IsLoggedIn  bool
	CurrentUser *accounts.User
	ViewMode    string
	PaginationData
}

func (h *Handler) listRecipes(r *http.Request, filterState FilterState, viewMode string) (recipeListData, error) {
	ctx := r.Context()
	actor := auth.ActorFromContext(ctx)
	filter := filterState.toFilter(actor)
	filter.Language = i18n.FromContext(ctx)
	result, err := h.Recipes.List(ctx, actor, filter)
	if err != nil {
		return recipeListData{}, err
	}
	logging.AddMany(ctx, map[string]any{
		"result.count": len(result.Recipes),
		"result.total": result.Total,
		"filter.page":  filterState.Page,
	})
	currentUser := auth.GetUserFromContext(ctx)
	return recipeListData{
		Recipes:        result.Recipes,
		IsLoggedIn:     currentUser != nil,
		CurrentUser:    currentUser,
		ViewMode:       viewMode,
		PaginationData: CalculatePagination(result.Total, filterState.Page, filterState.PageSize),
	}, nil
}

func (h *Handler) ListRecipesHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logging.Add(ctx, "action", "recipe.list")
	userInfo := auth.GetUserInfoFromContext(ctx)
	pageSize, viewMode := listPreferences(userInfo)
	filterState := parseFilterState(r.URL.Query(), pageSize)

	list, err := h.listRecipes(r, filterState, viewMode)
	if err != nil {
		h.renderErrorPage(w, r, err, errorMessages{failed: "Failed to fetch recipes. Please try again later."})
		return
	}
	h.Renderer.RenderPage(w, r, "list.gohtml", struct {
		recipeListData
		UserInfo    *auth.UserInfo
		FilterState FilterState
	}{list, userInfo, filterState})
}

func (h *Handler) FilterRecipesHTMXHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logging.Add(ctx, "action", "recipe.filter")
	r.ParseForm()
	pageSize, viewMode := listPreferences(auth.GetUserInfoFromContext(ctx))
	filterState := parseFilterState(r.Form, pageSize)

	if requested := r.FormValue("view_mode"); accounts.IsViewMode(requested) {
		viewMode = requested
		if actor := auth.ActorFromContext(ctx); !actor.IsAnonymous() {
			if err := h.Accounts.SaveViewMode(ctx, actor, viewMode); err != nil {
				logging.AddError(ctx, err, "Failed to save view mode preference")
			}
		}
	}

	list, err := h.listRecipes(r, filterState, viewMode)
	if err != nil {
		sendTextError(w, r, err, errorMessages{failed: "Failed to fetch filtered recipes"})
		return
	}
	w.Header().Set("HX-Replace-Url", filterState.ToURLQuery())
	h.Renderer.RenderFragment(w, r, "recipe-cards", list)
}

func (h *Handler) GetUpdateRecipeHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	messages := errorMessages{notFound: recipeNotFoundMessage, forbidden: "You can only edit your own recipes."}
	recipeID, err := parsePageID(r)
	if err != nil {
		h.renderErrorPage(w, r, err, messages)
		return
	}

	recipe, err := h.Recipes.GetForEditing(ctx, auth.ActorFromContext(ctx), recipeID)
	if errors.Is(err, domain.ErrForbidden) && auth.GetUserFromContext(ctx) == nil {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	if err != nil {
		h.renderErrorPage(w, r, err, messages)
		return
	}
	h.renderRecipeForm(w, r, "update.gohtml", recipe)
}

// parsePageID treats malformed IDs like those of things that don't exist.
func parsePageID(r *http.Request) (int, error) {
	recipeID, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		return 0, domain.ErrNotFound
	}
	return recipeID, nil
}

func (h *Handler) PostUpdateRecipeHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logging.Add(ctx, "action", "recipe.update")
	messages := errorMessages{
		notFound:  "Recipe not found",
		forbidden: "Forbidden: You can only edit your own recipes",
		failed:    "Failed to update recipe",
	}
	recipeID, err := parsePathID(r, "id", "Recipe ID")
	if err != nil {
		sendTextError(w, r, err, messages)
		return
	}
	logging.Add(ctx, "recipe.id", recipeID)
	if err := r.ParseMultipartForm(maxRecipeFormMemory); err != nil {
		logging.AddError(ctx, err, "Failed to parse multipart form")
		http.Error(w, i18n.T(ctx, "Failed to parse form data"), http.StatusBadRequest)
		return
	}
	if auth.GetUserFromContext(ctx) == nil {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	// The form shows the current image, so it needs the recipe if the input is rejected.
	actor := auth.ActorFromContext(ctx)
	recipe, err := h.Recipes.GetForEditing(ctx, actor, recipeID)
	if err != nil {
		sendTextError(w, r, err, messages)
		return
	}
	draft, err := parseRecipeForm(r)
	if err != nil {
		sendTextError(w, r, err, errorMessages{failed: "Failed to read image file"})
		return
	}
	logging.Add(ctx, "recipe.title", draft.Title)

	err = h.Recipes.Update(ctx, actor, recipeID, draft)
	if errors.Is(err, domain.ErrInvalid) {
		h.renderRejectedRecipeForm(w, r, "update.gohtml", recipe, draft, err)
		return
	}
	if err != nil {
		sendTextError(w, r, err, messages)
		return
	}
	http.Redirect(w, r, originalRecipePath(r, draft.ApplyTo(recipe)), http.StatusSeeOther)
}

func (h *Handler) ViewRecipeHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logging.Add(ctx, "action", "recipe.view")
	if r.PathValue("id") == "" {
		h.Renderer.RenderError(w, r, http.StatusBadRequest, i18n.T(r.Context(), "No recipe specified."))
		return
	}
	messages := errorMessages{notFound: recipeNotFoundMessage, failed: "Failed to load comments. Please try again later."}
	recipeID, err := parsePageID(r)
	if err != nil {
		h.renderErrorPage(w, r, err, messages)
		return
	}
	logging.Add(ctx, "recipe.id", recipeID)

	actor := auth.ActorFromContext(ctx)
	view, err := h.Recipes.View(ctx, actor, recipeID, recipeLanguage(r))
	if err != nil {
		h.renderErrorPage(w, r, err, messages)
		return
	}
	logging.Add(ctx, "recipe.title", view.Recipe.Title)

	var comments []CommentTemplateData
	for _, comment := range view.Comments {
		comments = append(comments, newCommentTemplateData(ctx, comment, comment.AuthorUsername, comment.CanBeEditedBy(actor)))
	}
	currentUser := auth.GetUserFromContext(ctx)
	h.Renderer.RenderPage(w, r, "view.gohtml", struct {
		Recipe        recipes.Recipe
		Translation   translationStatusData
		Texts         recipeTextsData
		UserTags      []recipes.UserTag
		Comments      []CommentTemplateData
		IsLoggedIn    bool
		CurrentUser   *accounts.User
		IsAuthor      bool
		Proposals     []recipes.ProposalListItem
		OwnProposalID int
		UserInfo      *auth.UserInfo
	}{
		Recipe:        view.Recipe,
		Translation:   newTranslationStatusData(r, view.Translation),
		Texts:         newRecipeTextsData(view, chosenUnits(r)),
		UserTags:      view.Recipe.UserTags,
		Comments:      comments,
		IsLoggedIn:    currentUser != nil,
		CurrentUser:   currentUser,
		IsAuthor:      view.Recipe.CanBeEditedBy(actor),
		Proposals:     view.Proposals,
		OwnProposalID: view.OwnProposalID,
		UserInfo:      auth.GetUserInfoFromContext(ctx),
	})
}

func (h *Handler) DeleteRecipeHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logging.AddMany(ctx, map[string]any{"action": "recipe.delete", "recipe.id": r.PathValue("id")})
	if r.PathValue("id") == "" {
		http.Error(w, "Recipe ID is required", http.StatusBadRequest)
		return
	}
	if auth.GetUserFromContext(ctx) == nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	messages := errorMessages{
		notFound:  "Recipe not found",
		forbidden: "Forbidden: You can only delete your own recipes",
		failed:    "Failed to delete recipe",
	}
	recipeID, err := parsePageID(r)
	if err != nil {
		sendTextError(w, r, err, messages)
		return
	}
	recipe, err := h.Recipes.Delete(ctx, auth.ActorFromContext(ctx), recipeID)
	logging.Add(ctx, "recipe.title", recipe.Title)
	if err != nil {
		sendTextError(w, r, err, messages)
		return
	}
	w.WriteHeader(http.StatusOK)
	w.Write([]byte("Recipe deleted successfully"))
}

func (h *Handler) RandomRecipeHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logging.Add(ctx, "action", "recipe.random")
	recipeID, err := h.Recipes.RandomID(ctx)
	if err != nil {
		logging.AddError(ctx, err, "Failed to get random recipe")
		http.Redirect(w, r, "/recipes", http.StatusSeeOther)
		return
	}
	logging.Add(ctx, "recipe.id", recipeID)
	http.Redirect(w, r, fmt.Sprintf("/recipes/%d", recipeID), http.StatusSeeOther)
}

func (h *Handler) SetPageSizeHandler(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	pageSize := parsePositive(r.FormValue("page_size"))
	savePreference(w, r, "page_size", pageSize, func(ctx context.Context, actor domain.Actor) error {
		return h.Accounts.SavePageSize(ctx, actor, pageSize)
	})
}

func (h *Handler) SetViewModeHandler(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	viewMode := r.FormValue("view_mode")
	savePreference(w, r, "view_mode", viewMode, func(ctx context.Context, actor domain.Actor) error {
		return h.Accounts.SaveViewMode(ctx, actor, viewMode)
	})
}

// savePreference answers requests of scripts. The name and value are only logged.
func savePreference(w http.ResponseWriter, r *http.Request, name string, value any, save func(context.Context, domain.Actor) error) {
	ctx := r.Context()
	actor := auth.ActorFromContext(ctx)
	if actor.IsAnonymous() {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	logging.Add(ctx, "action", "preferences."+name)
	if err := save(ctx, actor); err != nil {
		sendTextError(w, r, err, errorMessages{failed: "Failed to save preference"})
		return
	}
	logging.Add(ctx, "preferences."+name, value)
	w.WriteHeader(http.StatusOK)
}
