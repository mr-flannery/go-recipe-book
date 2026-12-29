package extraction

import (
	"fmt"

	"github.com/mr-flannery/go-recipe-book/src/recipes"
)

type ExtractedRecipe struct {
	Title              string   `json:"title"`
	Description        string   `json:"description"`
	IngredientsMD      string   `json:"ingredients_md"`
	InstructionsMD     string   `json:"instructions_md"`
	PrepTimeMinutes    *int     `json:"prep_time_minutes"`
	CookTimeMinutes    *int     `json:"cook_time_minutes"`
	CaloriesPerServing *int     `json:"calories_per_serving"`
	SuggestedTags      []string `json:"suggested_tags"`
	Confidence         float64  `json:"confidence"`
	ConfidenceNotes    string   `json:"confidence_notes"`
}

// summary is stored with the job for troubleshooting.
func (r ExtractedRecipe) summary() string {
	return fmt.Sprintf(`{"title": %q, "description": %q, "confidence": %.2f}`, r.Title, r.Description, r.Confidence)
}

func (r ExtractedRecipe) toDraft(source *string) recipes.Draft {
	draft := recipes.Draft{
		Title:          r.Title,
		Description:    r.Description,
		IngredientsMD:  r.IngredientsMD,
		InstructionsMD: r.InstructionsMD,
		PrepTime:       numberOrZero(r.PrepTimeMinutes),
		CookTime:       numberOrZero(r.CookTimeMinutes),
		Calories:       numberOrZero(r.CaloriesPerServing),
		TagNames:       r.SuggestedTags,
	}
	if source != nil {
		draft.Source = *source
	}
	return draft
}

func numberOrZero(number *int) int {
	if number == nil {
		return 0
	}
	return *number
}
