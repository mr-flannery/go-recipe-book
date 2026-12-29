package models

import (
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type User struct {
	ID           int
	Username     string
	Email        string
	PasswordHash string
	IsAdmin      bool
	IsActive     bool
	LastLogin    *time.Time
	CreatedAt    time.Time
}

type Recipe struct {
	ID             int
	Title          string
	Description    string
	IngredientsMD  string
	InstructionsMD string
	PrepTime       int
	CookTime       int
	Calories       int
	Source         string
	AuthorID       int
	// Image is only used for writing. Reads leave it empty and set
	// ImageUpdatedAt instead; the bytes come from RecipeStore.GetImage.
	Image          []byte
	ImageUpdatedAt *time.Time
	ParentID       *int
	// ExtractionJobID is the job that created the recipe. RecipeStore.Update ignores it.
	ExtractionJobID *int
	CreatedAt       time.Time
	UpdatedAt       time.Time
	Tags            []Tag
	UserTags        []UserTag
}

func (r Recipe) ImageURL() string {
	return recipeImageURL(r.ID, r.ImageUpdatedAt, "")
}

// RecipeListItem holds what the recipe list needs, without the image and the
// full ingredients and instructions.
type RecipeListItem struct {
	ID              int
	Title           string
	Summary         string
	IngredientCount int
	PrepTime        int
	CookTime        int
	Calories        int
	AuthorID        int
	ImageUpdatedAt  *time.Time
	Tags            []Tag
	UserTags        []UserTag
}

func (r RecipeListItem) TotalTime() int {
	return r.PrepTime + r.CookTime
}

func (r RecipeListItem) ThumbnailURL() string {
	return recipeImageURL(r.ID, r.ImageUpdatedAt, "&size="+ImageSizeThumbnail)
}

const ImageSizeThumbnail = "thumb"

type RecipeImage struct {
	Data      []byte
	UpdatedAt time.Time
}

// ImageVersion identifies the content of a recipe's image in URLs and ETags.
func ImageVersion(updatedAt time.Time) string {
	return strconv.FormatInt(updatedAt.UnixMicro(), 10)
}

func recipeImageURL(recipeID int, updatedAt *time.Time, extraQuery string) string {
	if updatedAt == nil {
		return ""
	}
	return fmt.Sprintf("/recipes/%d/image?v=%s%s", recipeID, ImageVersion(*updatedAt), extraQuery)
}

// SummarizeInstructions returns the first line of the instructions without
// markdown list or heading markers, shortened to about 80 characters.
func SummarizeInstructions(instructionsMD string) string {
	if instructionsMD == "" {
		return ""
	}
	text := strings.TrimSpace(instructionsMD)
	lines := strings.SplitN(text, "\n", 2)
	firstLine := strings.TrimSpace(lines[0])
	firstLine = strings.TrimPrefix(firstLine, "#")
	firstLine = strings.TrimPrefix(firstLine, "-")
	firstLine = strings.TrimPrefix(firstLine, "*")
	firstLine = strings.TrimSpace(firstLine)
	if len(firstLine) > 0 && firstLine[0] >= '0' && firstLine[0] <= '9' {
		if idx := strings.Index(firstLine, "."); idx != -1 && idx < 4 {
			firstLine = strings.TrimSpace(firstLine[idx+1:])
		}
	}
	if utf8.RuneCountInString(firstLine) <= 80 {
		return firstLine
	}
	runes := []rune(firstLine)
	truncated := string(runes[:80])
	if lastSpace := strings.LastIndex(truncated, " "); lastSpace > 60 {
		truncated = truncated[:lastSpace]
	}
	return truncated + "..."
}

type Tag struct {
	ID   int
	Name string
}

type UserTag struct {
	ID       int
	UserID   int
	RecipeID int
	Name     string
}

type Comment struct {
	ID        int
	RecipeID  int
	AuthorID  int
	ContentMD string
	CreatedAt time.Time
	UpdatedAt time.Time
	// Only populated by CommentStore.GetByRecipeID.
	AuthorUsername string
}

type ProposedChange struct {
	ID             int
	RecipeID       int
	ProposerID     int
	Title          string
	IngredientsMD  string
	InstructionsMD string
	PrepTime       int
	CookTime       int
	Calories       int
	Image          []byte
	CreatedAt      time.Time
	Status         string // pending, accepted, rejected
}

type FilterParams struct {
	Search        string
	CaloriesOp    string
	CaloriesValue int
	PrepTimeOp    string
	PrepTimeValue int
	CookTimeOp    string
	CookTimeValue int
	Tags          []string
	UserID        int
	UserTags      []string
	AuthorID      int
	Limit         int
	Offset        int
}

type RecipeSearchResult struct {
	ID    int
	Title string
}

type UserPreferences struct {
	UserID   int
	PageSize int
	ViewMode string
	Theme    string
}

const (
	DefaultPageSize  = 20
	ViewModeGrid     = "grid"
	ViewModeList     = "list"
	DefaultViewMode  = ViewModeGrid
	ThemeEditorial   = "editorial"
	ThemeNightowl    = "nightowl"
	ThemeBistro      = "bistro"
	ThemeSpeakeasy   = "speakeasy"
	ThemePizzeriaV3  = "pizzeria-v3"
	ThemePizzeriaV4  = "pizzeria-v4"
	ThemePizzeriaV8  = "pizzeria-v8"
	ThemePizzeriaV9  = "pizzeria-v9"
	ThemePizzeriaV10 = "pizzeria-v10"
	DefaultTheme     = ThemeEditorial
)
