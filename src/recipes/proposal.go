package recipes

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/domain"
)

type ProposalStatus string

const (
	ProposalOpen      ProposalStatus = "open"
	ProposalAccepted  ProposalStatus = "accepted"
	ProposalRejected  ProposalStatus = "rejected"
	ProposalWithdrawn ProposalStatus = "withdrawn"
)

var ProposalStatuses = []ProposalStatus{ProposalOpen, ProposalAccepted, ProposalRejected, ProposalWithdrawn}

type ImageChange string

const (
	ImageKept     ImageChange = "kept"
	ImageReplaced ImageChange = "replaced"
	ImageRemoved  ImageChange = "removed"
)

func (c ImageChange) IsKept() bool { return c == ImageKept }

// ProposalContent is a version of a recipe, or only the Texts if it is one of a translation.
type ProposalContent struct {
	Texts
	PrepTime int
	CookTime int
	Calories int
	Source   string
	Language domain.Language
	TagNames []string
	// ImageUpdatedAt is nil if there is no image. A proposed image is only stored with the Proposal.
	ImageUpdatedAt *time.Time
}

// newProposalContent makes versions comparable: browsers change line endings when a form is saved.
func newProposalContent(recipe Recipe, translation domain.Language) ProposalContent {
	content := ProposalContent{Texts: recipe.Texts()}
	for _, part := range TextParts {
		text := content.part(part)
		*text = strings.TrimSpace(strings.ReplaceAll(*text, "\r\n", "\n"))
	}
	if translation != "" {
		return content
	}
	content.PrepTime = recipe.PrepTime
	content.CookTime = recipe.CookTime
	content.Calories = recipe.Calories
	content.Source = strings.TrimSpace(recipe.Source)
	content.Language = recipe.Language
	content.TagNames = slices.Compact(slices.Sorted(slices.Values(TagNames(recipe.Tags))))
	if recipe.ImageUpdatedAt != nil {
		updatedAt := recipe.ImageUpdatedAt.UTC()
		content.ImageUpdatedAt = &updatedAt
	}
	return content
}

// version differs between different contents.
func (c ProposalContent) version() string {
	encoded, _ := json.Marshal(c)
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}

func (c ProposalContent) applyTo(recipe Recipe, translation domain.Language) Recipe {
	recipe = recipe.withTexts(c.Texts)
	if translation != "" {
		return recipe
	}
	recipe.PrepTime = c.PrepTime
	recipe.CookTime = c.CookTime
	recipe.Calories = c.Calories
	recipe.Source = c.Source
	recipe.Language = c.Language
	recipe.Tags = NewTags(c.TagNames)
	return recipe
}

type ProposalField string

const (
	TitleField        ProposalField = "Title"
	DescriptionField  ProposalField = "Description"
	PrepTimeField     ProposalField = "Prep Time (minutes)"
	CookTimeField     ProposalField = "Cook Time (minutes)"
	CaloriesField     ProposalField = "Calories (per serving)"
	TagsField         ProposalField = "Tags"
	IngredientsField  ProposalField = "Ingredients"
	InstructionsField ProposalField = "Instructions"
	SourceField       ProposalField = "Source"
	LanguageField     ProposalField = "Language"
	ImageField        ProposalField = "Recipe Image"
)

// ProposalFields is ordered like the form.
var ProposalFields = []ProposalField{
	TitleField, DescriptionField, ImageField, PrepTimeField, CookTimeField, CaloriesField, TagsField,
	IngredientsField, InstructionsField, SourceField, LanguageField,
}

func (f ProposalField) IsLanguage() bool { return f == LanguageField }

// lines returns the value of a field for comparing it. Images can't be compared like that.
func (c ProposalContent) lines(field ProposalField) []string {
	number := func(value int) []string {
		if value == 0 {
			return nil
		}
		return []string{strconv.Itoa(value)}
	}
	switch field {
	case TitleField:
		return splitLines(c.Title)
	case DescriptionField:
		return splitLines(c.Description)
	case IngredientsField:
		return splitLines(c.IngredientsMD)
	case InstructionsField:
		return splitLines(c.InstructionsMD)
	case SourceField:
		return splitLines(c.Source)
	case LanguageField:
		return splitLines(languageChoiceName(c.Language))
	case TagsField:
		return c.TagNames
	case PrepTimeField:
		return number(c.PrepTime)
	case CookTimeField:
		return number(c.CookTime)
	case CaloriesField:
		return number(c.Calories)
	}
	return nil
}

// languageChoiceName returns the text of the option in the recipe form.
func languageChoiceName(language domain.Language) string {
	switch language {
	case "":
		return "Detect automatically"
	case OtherLanguage:
		return "Another language"
	}
	return language.Name()
}

type ProposalChange struct {
	Field ProposalField
	Lines []DiffLine
}

func (c ProposalContent) changesTo(other ProposalContent) []ProposalChange {
	var changes []ProposalChange
	for _, field := range ProposalFields {
		before, after := c.lines(field), other.lines(field)
		if !slices.Equal(before, after) {
			changes = append(changes, ProposalChange{Field: field, Lines: diffLines(before, after)})
		}
	}
	return changes
}

// Proposal is a change that a user suggests to the author of a recipe.
type Proposal struct {
	ID       int
	RecipeID int
	// Translation is the language of the translation that should change. It is empty for the original.
	Translation domain.Language
	ProposerID  int
	Status      ProposalStatus
	// Base is the version that the proposer has changed into Proposed. The recipe can change later.
	Base        ProposalContent
	Proposed    ProposalContent
	ImageChange ImageChange
	// Message is what the proposer wants to tell the author, and Answer the other way round.
	Message   string
	Answer    string
	CreatedAt time.Time
	// ClosedAt is nil as long as the proposal is open.
	ClosedAt *time.Time
	// Only populated by Repository.GetProposal.
	ProposerName string
}

func newProposal(actor domain.Actor, recipe Recipe, translation domain.Language, base ProposalContent, draft Draft, message string, now time.Time) Proposal {
	changed := draft.ApplyTo(recipe)
	changed.Tags = NewTags(draft.TagNames)
	imageChange := ImageKept
	switch {
	case len(draft.Image) > 0:
		imageChange = ImageReplaced
	case draft.RemoveImage && recipe.ImageUpdatedAt != nil:
		imageChange = ImageRemoved
	}
	return Proposal{
		RecipeID:    recipe.ID,
		Translation: translation,
		ProposerID:  actor.UserID,
		Status:      ProposalOpen,
		Base:        base,
		Proposed:    newProposalContent(changed, translation),
		ImageChange: imageChange,
		Message:     strings.TrimSpace(message),
		CreatedAt:   now,
	}
}

func (p Proposal) IsOpen() bool        { return p.Status == ProposalOpen }
func (p Proposal) IsAccepted() bool    { return p.Status == ProposalAccepted }
func (p Proposal) IsForOriginal() bool { return p.Translation == "" }
func (p Proposal) ReplacesImage() bool { return p.ImageChange == ImageReplaced }
func (p Proposal) RemovesImage() bool  { return p.ImageChange == ImageRemoved }

func (p Proposal) canBeSeenBy(actor domain.Actor, recipe Recipe) bool {
	return recipe.CanBeEditedBy(actor) || actor.Is(p.ProposerID)
}

func (p Proposal) closed(status ProposalStatus, answer string, now time.Time) Proposal {
	p.Status = status
	p.Answer = strings.TrimSpace(answer)
	p.ClosedAt = &now
	return p
}

func (p Proposal) isEmpty() bool {
	return p.ImageChange == ImageKept && len(p.Base.changesTo(p.Proposed)) == 0
}

// mergedInto applies what the proposer has changed. Everything else stays as it is in current,
// which can be newer than Base.
func (p Proposal) mergedInto(current ProposalContent) ProposalContent {
	merged := current
	for _, part := range TextParts {
		*merged.part(part) = changedOr(*p.Base.part(part), *p.Proposed.part(part), *current.part(part))
	}
	merged.PrepTime = changedOr(p.Base.PrepTime, p.Proposed.PrepTime, current.PrepTime)
	merged.CookTime = changedOr(p.Base.CookTime, p.Proposed.CookTime, current.CookTime)
	merged.Calories = changedOr(p.Base.Calories, p.Proposed.Calories, current.Calories)
	merged.Source = changedOr(p.Base.Source, p.Proposed.Source, current.Source)
	merged.Language = changedOr(p.Base.Language, p.Proposed.Language, current.Language)

	merged.TagNames = nil
	for _, name := range current.TagNames {
		isRemoved := slices.Contains(p.Base.TagNames, name) && !slices.Contains(p.Proposed.TagNames, name)
		if !isRemoved {
			merged.TagNames = append(merged.TagNames, name)
		}
	}
	for _, name := range p.Proposed.TagNames {
		if !slices.Contains(p.Base.TagNames, name) && !slices.Contains(merged.TagNames, name) {
			merged.TagNames = append(merged.TagNames, name)
		}
	}
	slices.Sort(merged.TagNames)
	return merged
}

func changedOr[T comparable](base, proposed, current T) T {
	if proposed == base {
		return current
	}
	return proposed
}

// conflictsWith returns the fields that both the proposer and the author have changed since Base,
// in different ways. Accepting the proposal would undo the author's change. Tags are merged instead.
func (p Proposal) conflictsWith(current ProposalContent) []ProposalField {
	var conflicts []ProposalField
	for _, field := range ProposalFields {
		base, proposed, now := p.Base.lines(field), p.Proposed.lines(field), current.lines(field)
		isConflict := !slices.Equal(proposed, base) && !slices.Equal(now, base) && !slices.Equal(now, proposed)
		if field == ImageField {
			isConflict = p.ImageChange != ImageKept && !isSameTime(p.Base.ImageUpdatedAt, current.ImageUpdatedAt)
		}
		if isConflict && field != TagsField {
			conflicts = append(conflicts, field)
		}
	}
	return conflicts
}

func isSameTime(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Equal(*b)
}

// ProposalListItem holds what lists of proposals need.
type ProposalListItem struct {
	ID           int
	RecipeID     int
	RecipeTitle  string
	Translation  domain.Language
	ProposerID   int
	ProposerName string
	Status       ProposalStatus
	CreatedAt    time.Time
}

// ProposalFilter ignores fields that have their zero value.
type ProposalFilter struct {
	// AuthorID is the author of the recipe.
	AuthorID int
	// IncludeOrphaned adds proposals for recipes without an author to those for AuthorID.
	IncludeOrphaned bool
	ProposerID      int
	RecipeID        int
	OnlyOpen        bool
}

// proposalsToReview selects the proposals for all recipes that the actor may edit.
func proposalsToReview(actor domain.Actor) ProposalFilter {
	return ProposalFilter{AuthorID: actor.UserID, IncludeOrphaned: actor.IsAdmin}
}
