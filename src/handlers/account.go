package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/accounts"
	"github.com/mr-flannery/go-recipe-book/src/auth"
	"github.com/mr-flannery/go-recipe-book/src/i18n"
	"github.com/mr-flannery/go-recipe-book/src/logging"
	"github.com/mr-flannery/go-recipe-book/src/recipes"
)

type AccountSettingsData struct {
	UserInfo *auth.UserInfo
	APIKeys  []accounts.RevealedAPIKey
	NewKey   string
	Success  string
	Error    string
}

func (h *Handler) GetAccountSettingsHandler(w http.ResponseWriter, r *http.Request) {
	userInfo := auth.GetUserInfoFromContext(r.Context())
	data := AccountSettingsData{
		UserInfo: userInfo,
	}
	h.Renderer.RenderPage(w, r, "account-settings.gohtml", data)
}

func (h *Handler) GetAccountAPIKeysHandler(w http.ResponseWriter, r *http.Request) {
	h.renderAPIKeysPage(w, r, AccountSettingsData{
		Success: r.URL.Query().Get("success"),
		Error:   r.URL.Query().Get("error"),
	})
}

func (h *Handler) renderAPIKeysPage(w http.ResponseWriter, r *http.Request, data AccountSettingsData) {
	ctx := r.Context()
	data.UserInfo = auth.GetUserInfoFromContext(ctx)

	apiKeys, err := h.Accounts.ListAPIKeys(ctx, auth.ActorFromContext(ctx))
	if err != nil {
		logging.AddError(ctx, err, "Failed to fetch API keys")
	}

	data.APIKeys = apiKeys
	w.Header().Set("Cache-Control", "no-store")
	h.Renderer.RenderPage(w, r, "account-api-keys.gohtml", data)
}

func (h *Handler) GetAccountExportHandler(w http.ResponseWriter, r *http.Request) {
	userInfo := auth.GetUserInfoFromContext(r.Context())
	data := AccountSettingsData{
		UserInfo: userInfo,
	}
	h.Renderer.RenderPage(w, r, "account-export.gohtml", data)
}

func (h *Handler) GetAccountDeleteHandler(w http.ResponseWriter, r *http.Request) {
	userInfo := auth.GetUserInfoFromContext(r.Context())
	data := AccountSettingsData{
		UserInfo: userInfo,
		Error:    r.URL.Query().Get("error"),
	}
	h.Renderer.RenderPage(w, r, "account-delete.gohtml", data)
}

type UserDataExport struct {
	ExportedAt   string                `json:"exported_at"`
	Account      UserDataAccount       `json:"account"`
	Preferences  accounts.Preferences  `json:"preferences"`
	Recipes      []UserDataRecipe      `json:"recipes"`
	Translations []UserDataTranslation `json:"translations"`
	Comments     []UserDataComment     `json:"comments"`
	UserTags     []UserDataUserTag     `json:"user_tags"`
	Proposals    []UserDataProposal    `json:"proposals"`
	// ProposalAnswers are what the user has written about the proposals of others.
	ProposalAnswers []UserDataProposalAnswer `json:"proposal_answers"`
}

type UserDataAccount struct {
	Username  string  `json:"username"`
	Email     string  `json:"email"`
	CreatedAt string  `json:"created_at"`
	LastLogin *string `json:"last_login,omitempty"`
	Language  string  `json:"language,omitempty"`
}

type UserDataRecipe struct {
	ID           int      `json:"id"`
	Title        string   `json:"title"`
	Description  string   `json:"description"`
	Source       string   `json:"source"`
	Language     string   `json:"language,omitempty"`
	Ingredients  string   `json:"ingredients"`
	Instructions string   `json:"instructions"`
	PrepTime     int      `json:"prep_time_minutes"`
	CookTime     int      `json:"cook_time_minutes"`
	Calories     int      `json:"calories"`
	Tags         []string `json:"tags"`
	CreatedAt    string   `json:"created_at"`
	UpdatedAt    string   `json:"updated_at"`
}

type UserDataTranslation struct {
	RecipeID     int    `json:"recipe_id"`
	Language     string `json:"language"`
	Title        string `json:"title"`
	Description  string `json:"description"`
	Ingredients  string `json:"ingredients"`
	Instructions string `json:"instructions"`
	UpdatedAt    string `json:"updated_at"`
}

type UserDataComment struct {
	RecipeID  int    `json:"recipe_id"`
	Content   string `json:"content"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

type UserDataUserTag struct {
	RecipeID int    `json:"recipe_id"`
	Name     string `json:"name"`
}

type UserDataProposal struct {
	RecipeID     int      `json:"recipe_id"`
	Translation  string   `json:"translation,omitempty"`
	Status       string   `json:"status"`
	Message      string   `json:"message"`
	Title        string   `json:"title"`
	Description  string   `json:"description"`
	Source       string   `json:"source"`
	Language     string   `json:"language,omitempty"`
	Ingredients  string   `json:"ingredients"`
	Instructions string   `json:"instructions"`
	PrepTime     int      `json:"prep_time_minutes"`
	CookTime     int      `json:"cook_time_minutes"`
	Calories     int      `json:"calories"`
	Tags         []string `json:"tags"`
	CreatedAt    string   `json:"created_at"`
}

type UserDataProposalAnswer struct {
	RecipeID  int    `json:"recipe_id"`
	Answer    string `json:"answer"`
	CreatedAt string `json:"created_at"`
}

func newUserDataExport(data accounts.DataExport) UserDataExport {
	export := UserDataExport{
		ExportedAt: data.ExportedAt.UTC().Format(time.RFC3339),
		Account: UserDataAccount{
			Username:  data.User.Username,
			Email:     data.User.Email,
			CreatedAt: data.User.CreatedAt.Format(time.RFC3339),
			Language:  string(data.User.Language),
		},
		Preferences:  data.Preferences,
		Recipes:      []UserDataRecipe{},
		Translations: []UserDataTranslation{},
		Comments:     []UserDataComment{},
		UserTags:     []UserDataUserTag{},
		Proposals:    []UserDataProposal{},

		ProposalAnswers: []UserDataProposalAnswer{},
	}
	if data.User.LastLogin != nil {
		formatted := data.User.LastLogin.Format(time.RFC3339)
		export.Account.LastLogin = &formatted
	}
	for _, translation := range data.Translations {
		export.Translations = append(export.Translations, UserDataTranslation{
			RecipeID:     translation.RecipeID,
			Language:     string(translation.Language),
			Title:        translation.Title,
			Description:  translation.Description,
			Ingredients:  translation.IngredientsMD,
			Instructions: translation.InstructionsMD,
			UpdatedAt:    translation.UpdatedAt.Format(time.RFC3339),
		})
	}
	for _, recipe := range data.Recipes {
		export.Recipes = append(export.Recipes, UserDataRecipe{
			ID:           recipe.ID,
			Title:        recipe.Title,
			Description:  recipe.Description,
			Source:       recipe.Source,
			Language:     string(recipe.Language),
			Ingredients:  recipe.IngredientsMD,
			Instructions: recipe.InstructionsMD,
			PrepTime:     recipe.PrepTime,
			CookTime:     recipe.CookTime,
			Calories:     recipe.Calories,
			Tags:         recipes.TagNames(recipe.Tags),
			CreatedAt:    recipe.CreatedAt.Format(time.RFC3339),
			UpdatedAt:    recipe.UpdatedAt.Format(time.RFC3339),
		})
	}
	for _, comment := range data.Comments {
		export.Comments = append(export.Comments, UserDataComment{
			RecipeID:  comment.RecipeID,
			Content:   comment.ContentMD,
			CreatedAt: comment.CreatedAt.Format(time.RFC3339),
			UpdatedAt: comment.UpdatedAt.Format(time.RFC3339),
		})
	}
	for _, tag := range data.UserTags {
		export.UserTags = append(export.UserTags, UserDataUserTag{RecipeID: tag.RecipeID, Name: tag.Name})
	}
	for _, proposal := range data.Proposals {
		if proposal.ProposerID != data.User.ID {
			answer := UserDataProposalAnswer{RecipeID: proposal.RecipeID, Answer: proposal.Answer}
			if proposal.ClosedAt != nil {
				answer.CreatedAt = proposal.ClosedAt.Format(time.RFC3339)
			}
			export.ProposalAnswers = append(export.ProposalAnswers, answer)
			continue
		}
		proposed := proposal.Proposed
		export.Proposals = append(export.Proposals, UserDataProposal{
			RecipeID:     proposal.RecipeID,
			Translation:  string(proposal.Translation),
			Status:       string(proposal.Status),
			Message:      proposal.Message,
			Title:        proposed.Title,
			Description:  proposed.Description,
			Source:       proposed.Source,
			Language:     string(proposed.Language),
			Ingredients:  proposed.IngredientsMD,
			Instructions: proposed.InstructionsMD,
			PrepTime:     proposed.PrepTime,
			CookTime:     proposed.CookTime,
			Calories:     proposed.Calories,
			Tags:         append([]string{}, proposed.TagNames...),
			CreatedAt:    proposal.CreatedAt.Format(time.RFC3339),
		})
	}
	return export
}

func (h *Handler) ExportUserDataHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if h.rejectAnonymous(w, r) {
		return
	}

	const failureMessage = "Failed to export data. Please try again."
	data, err := h.Accounts.ExportData(ctx, auth.ActorFromContext(ctx))
	if err != nil {
		logging.AddError(ctx, err, "Failed to export data")
		h.Renderer.RenderError(w, r, http.StatusInternalServerError, i18n.T(r.Context(), failureMessage))
		return
	}

	export := newUserDataExport(data)
	jsonData, err := json.MarshalIndent(export, "", "  ")
	if err != nil {
		logging.AddError(ctx, err, "Failed to marshal export data")
		h.Renderer.RenderError(w, r, http.StatusInternalServerError, i18n.T(r.Context(), failureMessage))
		return
	}

	filename := "recipe-book-data-" + data.ExportedAt.Format("2006-01-02") + ".json"
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", "attachment; filename=\""+filename+"\"")
	w.Write(jsonData)

	logging.AddMany(ctx, map[string]any{
		"action":               "account.export",
		"export.recipe_count":  len(export.Recipes),
		"export.comment_count": len(export.Comments),
	})
}

func (h *Handler) DeleteOwnAccountHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if h.rejectAnonymous(w, r) {
		return
	}

	r.ParseForm()
	user, err := h.Accounts.DeleteOwnAccount(ctx, auth.ActorFromContext(ctx), r.FormValue("password"), r.FormValue("confirm_delete"))
	if err != nil {
		redirectWithFailure(w, r, "/account/delete", err, errorMessages{
			notFound: "Failed to verify account. Please try again.",
			failed:   "Failed to delete account. Please try again.",
		})
		return
	}

	h.SessionCookie.Clear(w)

	logging.AddMany(ctx, map[string]any{
		"action":           "account.delete_self",
		"deleted.user_id":  user.ID,
		"deleted.username": user.Username,
	})

	http.Redirect(w, r, "/?account_deleted=true", http.StatusSeeOther)
}

func (h *Handler) CreateAPIKeyHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if h.rejectAnonymous(w, r) {
		return
	}

	if err := r.ParseForm(); err != nil {
		redirectWithError(w, r, "/account/api-keys", i18n.T(r.Context(), "Invalid form data."))
		return
	}

	key, err := h.Accounts.CreateAPIKey(ctx, auth.ActorFromContext(ctx), r.FormValue("name"))
	if err != nil {
		redirectWithFailure(w, r, "/account/api-keys", err, errorMessages{failed: "Failed to create API key."})
		return
	}

	logging.AddMany(ctx, map[string]any{
		"action":         "account.api_key.create",
		"api_key.name":   key.Name,
		"api_key.prefix": key.KeyPrefix,
	})

	if key.EncryptedKey == "" {
		h.renderAPIKeysPage(w, r, AccountSettingsData{NewKey: key.DecryptedKey})
		return
	}

	http.Redirect(w, r, "/account/api-keys?success="+i18n.T(ctx, "API key created. You can reveal it anytime from the list below."), http.StatusSeeOther)
}

func (h *Handler) DeleteAPIKeyHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if h.rejectAnonymous(w, r) {
		return
	}

	keyID, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		sendAPIKeyError(w, r, http.StatusBadRequest, i18n.T(ctx, "Invalid API key ID"))
		return
	}

	if err := h.Accounts.DeleteAPIKey(ctx, auth.ActorFromContext(ctx), keyID); err != nil {
		logging.AddError(ctx, err, "Failed to delete API key")
		sendAPIKeyError(w, r, http.StatusInternalServerError, i18n.T(ctx, "Failed to delete API key"))
		return
	}

	logging.AddMany(ctx, map[string]any{
		"action":     "account.api_key.delete",
		"api_key.id": keyID,
	})

	if r.Header.Get("HX-Request") == "true" {
		w.WriteHeader(http.StatusOK)
		return
	}

	http.Redirect(w, r, "/account/api-keys?success="+i18n.T(ctx, "API key deleted."), http.StatusSeeOther)
}

func sendAPIKeyError(w http.ResponseWriter, r *http.Request, statusCode int, message string) {
	if r.Header.Get("HX-Request") != "true" {
		redirectWithError(w, r, "/account/api-keys", message+".")
		return
	}
	w.Header().Set("Content-Type", "text/html")
	w.WriteHeader(statusCode)
	fmt.Fprintf(w, `<tr><td colspan="5" style="color: red; padding: 16px;">%s</td></tr>`, message)
}

type ThemeSettingsData struct {
	UserInfo     *auth.UserInfo
	CurrentTheme string
	Themes       []accounts.Theme
	Success      string
	Error        string
}

func (h *Handler) GetThemeSettingsHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userInfo := auth.GetUserInfoFromContext(ctx)

	currentTheme := userInfo.Theme
	if currentTheme == "" {
		currentTheme = accounts.DefaultTheme
	}

	data := ThemeSettingsData{
		UserInfo:     userInfo,
		CurrentTheme: currentTheme,
		Themes:       accounts.AvailableThemes,
		Success:      r.URL.Query().Get("success"),
		Error:        r.URL.Query().Get("error"),
	}
	h.Renderer.RenderPage(w, r, "account-theme.gohtml", data)
}

func (h *Handler) SetThemeHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if h.rejectAnonymous(w, r) {
		return
	}

	if err := r.ParseForm(); err != nil {
		redirectWithError(w, r, "/account/theme", i18n.T(r.Context(), "Invalid form data."))
		return
	}

	theme := r.FormValue("theme")
	if err := h.Accounts.SaveTheme(ctx, auth.ActorFromContext(ctx), theme); err != nil {
		redirectWithFailure(w, r, "/account/theme", err, errorMessages{failed: "Failed to save theme."})
		return
	}

	logging.AddMany(ctx, map[string]any{
		"action": "account.theme.set",
		"theme":  theme,
	})

	http.Redirect(w, r, "/account/theme?success="+i18n.T(ctx, "Theme updated."), http.StatusSeeOther)
}
