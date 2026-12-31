package recipes

import (
	"strings"

	"github.com/mr-flannery/go-recipe-book/src/domain"
)

type Comparison string

const (
	Equal          Comparison = "eq"
	Greater        Comparison = "gt"
	GreaterOrEqual Comparison = "gte"
	Less           Comparison = "lt"
	LessOrEqual    Comparison = "lte"
)

// ParseComparison returns false for unknown comparisons.
func ParseComparison(value string) (Comparison, bool) {
	switch comparison := Comparison(value); comparison {
	case Equal, Greater, GreaterOrEqual, Less, LessOrEqual:
		return comparison, true
	}
	return "", false
}

// NumberFilter matches everything unless it has a comparison and a positive value.
type NumberFilter struct {
	Comparison Comparison
	Value      int
}

func (f NumberFilter) IsSet() bool {
	return f.Comparison != "" && f.Value > 0
}

// Filter selects a page of recipes. Its zero value matches all recipes.
type Filter struct {
	// Language is the one that the recipes are listed in if they have been translated.
	Language domain.Language
	// Search looks at all translations.
	Search   string
	Tags     []string
	Calories NumberFilter
	PrepTime NumberFilter
	CookTime NumberFilter
	AuthorID int
	// IncludeOrphaned makes a filter by AuthorID also match recipes whose author was deleted.
	IncludeOrphaned bool
	// UserTags are personal tags of the user with UserTagOwnerID. Search looks at the owner's
	// personal tags, too.
	UserTags       []string
	UserTagOwnerID int
	Page           int
	// PageSize is 0 if all recipes should be returned.
	PageSize int
}

func (f Filter) Offset() int {
	return max(f.Page-1, 0) * f.PageSize
}

// visibleTo normalizes the filter and limits it to what the actor may see: personal tags are
// only visible to their owner. Orphaned recipes count as the admins' own.
func (f Filter) visibleTo(actor domain.Actor) Filter {
	f.Search = strings.TrimSpace(f.Search)
	f.Tags = NormalizeTagNames(f.Tags)
	f.UserTags = NormalizeTagNames(f.UserTags)
	f.IncludeOrphaned = actor.IsAdmin && actor.Is(f.AuthorID)
	f.UserTagOwnerID = actor.UserID
	if actor.IsAnonymous() {
		f.UserTags = nil
	}
	return f
}
