package recipes

import (
	"strings"
	"testing"

	"github.com/mr-flannery/go-recipe-book/src/domain"
)

func TestRecipeListItem_TotalTime_ReturnsSumOfPrepAndCookTime(t *testing.T) {
	tests := []struct {
		name     string
		prepTime int
		cookTime int
		expected int
	}{
		{"both zero", 0, 0, 0},
		{"only prep time", 10, 0, 10},
		{"only cook time", 0, 20, 20},
		{"both set", 15, 30, 45},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			recipe := RecipeListItem{PrepTime: tt.prepTime, CookTime: tt.cookTime}
			if got := recipe.TotalTime(); got != tt.expected {
				t.Errorf("TotalTime() = %d, want %d", got, tt.expected)
			}
		})
	}
}

func TestSummarize_ReturnsFirstLineOfInstructions(t *testing.T) {
	tests := []struct {
		name           string
		instructionsMD string
		wantContains   string
		maxLen         int
	}{
		{"empty string", "", "", 0},
		{"short first line", "Mix all ingredients together.", "Mix all ingredients together.", 80},
		{"strips leading hash", "# Instructions\nMix ingredients.", "Instructions", 80},
		{"strips leading dash", "- Mix the flour first.", "Mix the flour first.", 80},
		{"strips numbered prefix", "1. Preheat the oven to 350F.", "Preheat the oven to 350F.", 80},
		{"truncates long line", strings.Repeat("a", 100), "...", 83},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Summarize(tt.instructionsMD)

			if tt.wantContains != "" && !strings.Contains(got, tt.wantContains) {
				t.Errorf("Summarize() = %q, want to contain %q", got, tt.wantContains)
			}

			if tt.maxLen > 0 && len(got) > tt.maxLen {
				t.Errorf("Summarize() length = %d, want <= %d", len(got), tt.maxLen)
			}
		})
	}
}

func TestCountIngredients_CountsLinesStartingWithListMarkerOrDigit(t *testing.T) {
	tests := map[string]int{
		"":                                0,
		" \n ":                            0,
		"- 1 cup flour\n- 2 eggs\n- salt": 3,
		"* flour\n2 eggs\n3. salt":        3,
		"## Dough\n\n  - flour\n\t- eggs": 2,
		"- flour\r\n\r\n- eggs\r\n":       2,
		"flour\neggs":                     0,
		"\u00bd cup flour":                0,
	}
	for ingredients, want := range tests {
		if got := CountIngredients(ingredients); got != want {
			t.Errorf("CountIngredients(%q) = %d, want %d", ingredients, got, want)
		}
	}
}

func TestParseComparison_AcceptsOnlyKnownComparisons(t *testing.T) {
	for _, value := range []string{"eq", "gt", "gte", "lt", "lte"} {
		if got, ok := ParseComparison(value); !ok || string(got) != value {
			t.Errorf("expected %q to be known, got %q, %v", value, got, ok)
		}
	}
	for _, value := range []string{"", "foo", "EQ", "="} {
		if _, ok := ParseComparison(value); ok {
			t.Errorf("expected %q to be unknown", value)
		}
	}
}

func TestCanBeEditedBy_GivesOrphanedContentToAdminsOnly(t *testing.T) {
	member := domain.Actor{UserID: 1}
	admin := domain.Actor{UserID: 2, IsAdmin: true}
	visitor := domain.Actor{}

	tests := map[string]struct {
		authorID int
		actor    domain.Actor
		want     bool
	}{
		"author":                      {1, member, true},
		"admin on a member's content": {1, admin, false},
		"visitor on member's content": {1, visitor, false},
		"admin on orphaned content":   {0, admin, true},
		"member on orphaned content":  {0, member, false},
		"visitor on orphaned content": {0, visitor, false},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			if got := (Recipe{AuthorID: tt.authorID}).CanBeEditedBy(tt.actor); got != tt.want {
				t.Errorf("recipe: expected %v, got %v", tt.want, got)
			}
			if got := (Comment{AuthorID: tt.authorID}).CanBeEditedBy(tt.actor); got != tt.want {
				t.Errorf("comment: expected %v, got %v", tt.want, got)
			}
		})
	}
}

func TestFilter_VisibleTo_IncludesOrphanedRecipesOnlyInAdminsOwnRecipes(t *testing.T) {
	admin := domain.Actor{UserID: 2, IsAdmin: true}
	tests := map[string]struct {
		authorID int
		actor    domain.Actor
		want     bool
	}{
		"admin's own recipes":     {2, admin, true},
		"admin without filter":    {0, admin, false},
		"admin on another author": {1, admin, false},
		"member's own recipes":    {1, domain.Actor{UserID: 1}, false},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			if got := (Filter{AuthorID: tt.authorID}).visibleTo(tt.actor).IncludeOrphaned; got != tt.want {
				t.Errorf("expected %v, got %v", tt.want, got)
			}
		})
	}
}
