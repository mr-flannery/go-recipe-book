package handlers

import (
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/mr-flannery/go-recipe-book/src/auth"
	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/recipes"
)

const maxRecipeFormMemory = 10 << 20

type recipeFormData struct {
	UserInfo *auth.UserInfo
	Recipe   recipes.Recipe
	// TranslationLanguage is only set if a translation is edited instead of the original.
	TranslationLanguage domain.Language
	// BackURL is where canceling leads. It is not used when creating a recipe.
	BackURL string
	// CroppedImage is only set when the form is shown again.
	CroppedImage string
	RemoveImage  bool
	Error        string
	// Proposal is nil if the user edits the recipe directly.
	Proposal *proposalFormData
}

func (d recipeFormData) InstructionsPreview() recipes.InlinedInstructions {
	recipe := d.Recipe
	if d.TranslationLanguage != "" {
		recipe.Language = d.TranslationLanguage
	}
	return recipe.PreviewInstructions()
}

func (h *Handler) renderRecipeForm(w http.ResponseWriter, r *http.Request, name string, recipe recipes.Recipe) {
	h.Renderer.RenderPage(w, r, name, recipeFormData{
		UserInfo: auth.GetUserInfoFromContext(r.Context()),
		Recipe:   recipe,
		BackURL:  originalRecipePath(r, recipe),
	})
}

// renderRejectedRecipeForm shows the form again with the values that the user entered.
func (h *Handler) renderRejectedRecipeForm(w http.ResponseWriter, r *http.Request, name string, recipe recipes.Recipe, draft recipes.Draft, err error) {
	backURL := originalRecipePath(r, recipe)
	recipe = draft.ApplyTo(recipe)
	recipe.Tags = recipes.NewTags(draft.TagNames)
	h.renderRejectedForm(w, r, name, recipeFormData{
		UserInfo:     auth.GetUserInfoFromContext(r.Context()),
		Recipe:       recipe,
		CroppedImage: r.FormValue("cropped_image_data"),
		RemoveImage:  draft.RemoveImage,
		BackURL:      backURL,
	}, err)
}

func (h *Handler) renderRejectedForm(w http.ResponseWriter, r *http.Request, name string, data recipeFormData, err error) {
	statusCode, message := errorMessages{}.resolve(r.Context(), err)
	data.Error = capitalize(message) + "."
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(statusCode)
	h.Renderer.RenderPage(w, r, name, data)
}

func capitalize(text string) string {
	if text == "" {
		return ""
	}
	first, size := utf8.DecodeRuneInString(text)
	return string(unicode.ToUpper(first)) + text[size:]
}

func parseRecipeForm(r *http.Request) (recipes.Draft, error) {
	draft := recipes.Draft{
		Title:          r.FormValue("title"),
		Description:    r.FormValue("description"),
		IngredientsMD:  r.FormValue("ingredients"),
		InstructionsMD: r.FormValue("instructions"),
		Source:         r.FormValue("source"),
		Language:       domain.Language(r.FormValue("language")),
		TagNames:       strings.Split(r.FormValue("tags"), ","),
		RemoveImage:    r.FormValue("remove_image") == "1",
	}
	numbers := []struct {
		field  string
		err    error
		target *int
	}{
		{"preptime", domain.Invalid("Invalid prep time"), &draft.PrepTime},
		{"cooktime", domain.Invalid("Invalid cook time"), &draft.CookTime},
		{"calories", domain.Invalid("Invalid calories"), &draft.Calories},
	}
	for _, number := range numbers {
		value := r.FormValue(number.field)
		if value == "" {
			continue
		}
		parsed, err := strconv.Atoi(value)
		if err != nil {
			return recipes.Draft{}, number.err
		}
		*number.target = parsed
	}

	var err error
	draft.Image, err = parseRecipeImage(r)
	return draft, err
}

// parseRecipeImage prefers the image that was cropped in the browser over the uploaded file.
func parseRecipeImage(r *http.Request) ([]byte, error) {
	if cropped := r.FormValue("cropped_image_data"); cropped != "" {
		image, err := decodeBase64Image(cropped)
		if err != nil {
			return nil, domain.Invalid("Failed to process cropped image")
		}
		return image, nil
	}

	file, _, err := r.FormFile("image")
	if errors.Is(err, http.ErrMissingFile) {
		return nil, nil
	}
	if err != nil {
		return nil, domain.Invalid("Error processing image file")
	}
	defer file.Close()
	image, err := io.ReadAll(file)
	if err != nil {
		return nil, fmt.Errorf("failed to read image file: %w", err)
	}
	return image, nil
}

// decodeBase64Image accepts plain base64 as well as data URLs.
func decodeBase64Image(encoded string) ([]byte, error) {
	if strings.HasPrefix(encoded, "data:image/") {
		if _, data, ok := strings.Cut(encoded, ","); ok {
			encoded = data
		}
	}
	return base64.StdEncoding.DecodeString(encoded)
}
