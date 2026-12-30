package recipes

import (
	"time"

	"github.com/mr-flannery/go-recipe-book/src/domain"
)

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
	// Language is empty unless it was chosen, see OriginalLanguage.
	Language domain.Language
	// AuthorID is 0 if the author's account was deleted.
	AuthorID int
	// ImageUpdatedAt is nil if the recipe has no image.
	ImageUpdatedAt *time.Time
	ParentID       *int
	// ExtractionJobID is the job that created the recipe.
	ExtractionJobID *int
	CreatedAt       time.Time
	UpdatedAt       time.Time
	Tags            []Tag
	UserTags        []UserTag
}

func (r Recipe) CanBeEditedBy(actor domain.Actor) bool {
	return owns(actor, r.AuthorID)
}

// owns reports whether the actor may change what the author wrote. Admins take over what
// deleted users leave behind.
func owns(actor domain.Actor, authorID int) bool {
	if authorID == 0 {
		return actor.IsAdmin
	}
	return actor.Is(authorID)
}

// RecipeListItem holds what the recipe list needs.
type RecipeListItem struct {
	ID            int
	Title         string
	IngredientsMD string
	// InstructionsStart holds at most SummarySourceLength characters.
	InstructionsStart string
	PrepTime          int
	CookTime          int
	Calories          int
	AuthorID          int
	ImageUpdatedAt    *time.Time
	Tags              []Tag
	UserTags          []UserTag
}

func (r RecipeListItem) TotalTime() int {
	return r.PrepTime + r.CookTime
}

func (r RecipeListItem) Summary() string {
	return Summarize(r.InstructionsStart)
}

func (r RecipeListItem) IngredientCount() int {
	return CountIngredients(r.IngredientsMD)
}

type RecipeImage struct {
	Data      []byte
	UpdatedAt time.Time
}

// Thumbnail is empty if IsGenerated is set but the original image should be served instead.
// IsGenerated is not set for images that were stored before thumbnails were introduced.
type Thumbnail struct {
	RecipeImage
	IsGenerated bool
}

type RecipeSearchResult struct {
	ID    int
	Title string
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
	ID       int
	RecipeID int
	// AuthorID is 0 if the author's account was deleted.
	AuthorID  int
	ContentMD string
	CreatedAt time.Time
	UpdatedAt time.Time
	// Only populated by Repository.GetComments. Empty if the author's account was deleted.
	AuthorUsername string
}

func (c Comment) CanBeEditedBy(actor domain.Actor) bool {
	return owns(actor, c.AuthorID)
}

func (c Comment) IsOrphaned() bool {
	return c.AuthorID == 0
}
