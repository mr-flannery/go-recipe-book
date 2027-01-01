package handlers

import (
	"encoding/json"
	"net/http"

	"github.com/mr-flannery/go-recipe-book/src/auth"
	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/logging"
	"github.com/mr-flannery/go-recipe-book/src/recipes"
	"github.com/mr-flannery/go-recipe-book/src/utils"
)

type APIRecipeRequest struct {
	Title          string `json:"title"`
	Description    string `json:"description,omitempty"`
	IngredientsMD  string `json:"ingredients_md"`
	InstructionsMD string `json:"instructions_md"`
	PrepTime       int    `json:"prep_time"`
	CookTime       int    `json:"cook_time"`
	Calories       int    `json:"calories"`
	Source         string `json:"source,omitempty"`
	ImageBase64    string `json:"image_base64,omitempty"`
}

type APIRecipeResponse struct {
	Success  bool   `json:"success"`
	Message  string `json:"message"`
	RecipeID int    `json:"recipe_id,omitempty"`
}

func (h *Handler) APICreateRecipeHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logging.Add(ctx, "action", "api.recipe.create")
	if r.Method != http.MethodPost {
		sendJSONError(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req APIRecipeRequest
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil {
		logging.AddError(ctx, err, "Failed to decode API recipe request")
		sendJSONError(w, "Invalid JSON format", http.StatusBadRequest)
		return
	}
	actor := auth.ActorFromContext(ctx)
	if actor.IsAnonymous() {
		sendJSONError(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	image, err := decodeBase64Image(req.ImageBase64)
	if err != nil {
		logging.AddError(ctx, err, "Failed to decode base64 image data")
		sendJSONError(w, "Invalid base64 image data", http.StatusBadRequest)
		return
	}

	recipeID, err := h.Recipes.Create(ctx, actor, recipes.Draft{
		Title:          req.Title,
		Description:    req.Description,
		IngredientsMD:  req.IngredientsMD,
		InstructionsMD: req.InstructionsMD,
		PrepTime:       req.PrepTime,
		CookTime:       req.CookTime,
		Calories:       req.Calories,
		Source:         req.Source,
		Image:          image,
	})
	if err != nil {
		sendJSONFailure(w, r, err, errorMessages{failed: "Failed to save recipe"})
		return
	}

	logging.AddMany(ctx, map[string]any{"recipe.id": recipeID, "recipe.title": req.Title})
	sendJSON(w, http.StatusCreated, APIRecipeResponse{Success: true, Message: "Recipe created successfully", RecipeID: recipeID})
}

func APIHealthHandler(w http.ResponseWriter, r *http.Request) {
	APIHealthHandlerWithReadiness(nil)(w, r)
}

type ReadinessChecker interface {
	IsReady() bool
}

func APIHealthHandlerWithReadiness(readiness ReadinessChecker) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			sendJSONError(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		ready := true
		if readiness != nil {
			ready = readiness.IsReady()
		}

		status := http.StatusOK
		message := "API is healthy"
		if !ready {
			status = http.StatusServiceUnavailable
			message = "API is starting: database not ready"
		}

		sendJSON(w, status, map[string]any{
			"success": ready,
			"message": message,
			"version": "1.0.0",
			"commit":  utils.GetCommitHash(),
			"ready":   ready,
		})
	}
}

// ingredientSuggestions are names that can replace the one at the end of an unfinished line.
type ingredientSuggestions struct {
	TypedName string   `json:"typed_name"`
	Names     []string `json:"names"`
}

func (h *Handler) APISearchIngredientsHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logging.Add(ctx, "action", "api.ingredients.search")
	if r.Method != http.MethodGet {
		sendJSONError(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	typedName := recipes.ParseIngredient(r.URL.Query().Get("line")).Name
	names, err := h.Recipes.SearchIngredients(ctx, typedName)
	if err != nil {
		sendJSONFailure(w, r, err, errorMessages{failed: "Failed to search ingredients"})
		return
	}
	logging.Add(ctx, "result.count", len(names))
	sendJSON(w, http.StatusOK, ingredientSuggestions{TypedName: typedName, Names: names})
}

// PreviewIngredientsHandler shows authors how their ingredients are understood while they write them.
func (h *Handler) PreviewIngredientsHandler(w http.ResponseWriter, r *http.Request) {
	logging.Add(r.Context(), "action", "ingredients.preview")
	h.Renderer.RenderFragment(w, r, "ingredients-preview", r.FormValue("ingredients"))
}

// PreviewInstructionsHandler shows authors which amounts are added to their instructions, and where
// it is unclear which ingredient they mean.
func (h *Handler) PreviewInstructionsHandler(w http.ResponseWriter, r *http.Request) {
	logging.Add(r.Context(), "action", "instructions.preview")
	h.Renderer.RenderFragment(w, r, "instructions-preview", recipes.Recipe{
		Language: domain.Language(r.FormValue("language")), IngredientsMD: r.FormValue("ingredients"), InstructionsMD: r.FormValue("instructions"),
	}.PreviewInstructions())
}

func (h *Handler) APISearchRecipesHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logging.Add(ctx, "action", "api.recipes.search")
	if r.Method != http.MethodGet {
		sendJSONError(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	results, err := h.Recipes.SearchByTitle(ctx, r.URL.Query().Get("q"))
	if err != nil {
		sendJSONFailure(w, r, err, errorMessages{failed: "Failed to search recipes"})
		return
	}
	sendSearchResults(w, r, results)
}

// sendSearchResults sends an empty list instead of null if there are no results.
func sendSearchResults[T any](w http.ResponseWriter, r *http.Request, results []T) {
	logging.Add(r.Context(), "result.count", len(results))
	if results == nil {
		results = []T{}
	}
	sendJSON(w, http.StatusOK, results)
}
