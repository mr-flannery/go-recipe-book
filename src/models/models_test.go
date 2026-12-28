package models

import (
	"strings"
	"testing"
	"time"
)

func TestRecipe_ImageURL_ChangesWhenImageIsReplaced(t *testing.T) {
	firstUpload := time.UnixMicro(1000)
	secondUpload := time.UnixMicro(2000)

	if got := (Recipe{ID: 7, ImageUpdatedAt: &firstUpload}).ImageURL(); got != "/recipes/7/image?v=1000" {
		t.Errorf("unexpected image URL %q", got)
	}
	if got := (Recipe{ID: 7, ImageUpdatedAt: &secondUpload}).ImageURL(); got != "/recipes/7/image?v=2000" {
		t.Errorf("unexpected image URL %q", got)
	}
}

func TestRecipe_ImageURL_ReturnsEmptyStringWhenRecipeHasNoImage(t *testing.T) {
	if got := (Recipe{ID: 7}).ImageURL(); got != "" {
		t.Errorf("expected empty URL, got %q", got)
	}
}

func TestRecipeListItem_ThumbnailURL_RequestsThumbnailSize(t *testing.T) {
	updatedAt := time.UnixMicro(1000)
	if got := (RecipeListItem{ID: 7, ImageUpdatedAt: &updatedAt}).ThumbnailURL(); got != "/recipes/7/image?v=1000&size=thumb" {
		t.Errorf("unexpected thumbnail URL %q", got)
	}
}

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

func TestSummarizeInstructions_ReturnsFirstLineOfInstructions(t *testing.T) {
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
			got := SummarizeInstructions(tt.instructionsMD)

			if tt.wantContains != "" && !strings.Contains(got, tt.wantContains) {
				t.Errorf("SummarizeInstructions() = %q, want to contain %q", got, tt.wantContains)
			}

			if tt.maxLen > 0 && len(got) > tt.maxLen {
				t.Errorf("SummarizeInstructions() length = %d, want <= %d", len(got), tt.maxLen)
			}
		})
	}
}
