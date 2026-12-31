package recipes

import (
	"strings"

	"github.com/mr-flannery/go-recipe-book/src/domain"
)

// Draft is what a user or an extraction provides to create or change a recipe.
type Draft struct {
	Title          string
	Description    string
	IngredientsMD  string
	InstructionsMD string
	PrepTime       int
	CookTime       int
	Calories       int
	Source         string
	// Language is empty if it should be detected.
	Language domain.Language
	TagNames []string
	// Image is empty if the recipe should have no image, or keep the one it has.
	Image []byte
	// RemoveImage removes the image that the recipe has. A new Image still replaces it.
	RemoveImage bool
}

func (d Draft) trimmed() Draft {
	d.Title = strings.TrimSpace(d.Title)
	d.Description = strings.TrimSpace(d.Description)
	d.IngredientsMD = strings.TrimSpace(d.IngredientsMD)
	d.InstructionsMD = strings.TrimSpace(d.InstructionsMD)
	d.Source = strings.TrimSpace(d.Source)
	if !d.Language.IsSupported() && d.Language != OtherLanguage {
		d.Language = ""
	}
	return d
}

// onlyTexts drops everything that a translation doesn't have.
func (d Draft) onlyTexts() Draft {
	return Draft{Title: d.Title, Description: d.Description, IngredientsMD: d.IngredientsMD, InstructionsMD: d.InstructionsMD}
}

// withoutNegativeNumbers replaces negative numbers with 0, which means that the number is unknown.
func (d Draft) withoutNegativeNumbers() Draft {
	d.PrepTime = max(d.PrepTime, 0)
	d.CookTime = max(d.CookTime, 0)
	d.Calories = max(d.Calories, 0)
	return d
}

func (d Draft) validateTitle() error {
	if d.Title == "" {
		return domain.Invalid("title is required")
	}
	return nil
}

// validate holds the rules for recipes that a user writes. Extracted recipes only need a title.
func (d Draft) validate() error {
	if err := d.validateTitle(); err != nil {
		return err
	}
	switch {
	case d.IngredientsMD == "":
		return domain.Invalid("ingredients are required")
	case d.InstructionsMD == "":
		return domain.Invalid("instructions are required")
	case d.PrepTime < 0:
		return domain.Invalid("prep time cannot be negative")
	case d.CookTime < 0:
		return domain.Invalid("cook time cannot be negative")
	case d.Calories < 0:
		return domain.Invalid("calories cannot be negative")
	}
	return nil
}

// ApplyTo returns the recipe with the texts and numbers of the draft.
func (d Draft) ApplyTo(recipe Recipe) Recipe {
	recipe.Title = d.Title
	recipe.Description = d.Description
	recipe.IngredientsMD = d.IngredientsMD
	recipe.InstructionsMD = d.InstructionsMD
	recipe.PrepTime = d.PrepTime
	recipe.CookTime = d.CookTime
	recipe.Calories = d.Calories
	recipe.Source = d.Source
	recipe.Language = d.Language
	return recipe
}
