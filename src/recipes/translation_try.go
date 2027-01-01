package recipes

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/domain"
)

// TextPart is one of the Texts.
type TextPart string

const (
	TitlePart        TextPart = "title"
	DescriptionPart  TextPart = "description"
	IngredientsPart  TextPart = "ingredients"
	InstructionsPart TextPart = "instructions"
)

var TextParts = []TextPart{TitlePart, DescriptionPart, IngredientsPart, InstructionsPart}

func (p TextPart) Name() string {
	return strings.ToUpper(string(p[:1])) + string(p[1:])
}

func (t *Texts) part(part TextPart) *string {
	switch part {
	case TitlePart:
		return &t.Title
	case DescriptionPart:
		return &t.Description
	case IngredientsPart:
		return &t.IngredientsMD
	default:
		return &t.InstructionsMD
	}
}

// TranslationMistake is something that looks wrong to an automatic check, which can be mistaken.
type TranslationMistake struct {
	Part TextPart
	// Line counts the lines that are not empty. It is 0 if the texts can't be compared line by
	// line. Then, Original and Translated are empty.
	Line       int
	Original   string
	Translated string
	Missing    []string
	Added      []string
	// BrokenReferences are those like "{Mehl|Teig}" that fit to no ingredient, or to several.
	BrokenReferences []string `json:",omitempty"`
	// IsLost is true if the whole part is missing.
	IsLost bool
}

func (m TranslationMistake) MissingNumbers() string { return strings.Join(m.Missing, ", ") }
func (m TranslationMistake) AddedNumbers() string   { return strings.Join(m.Added, ", ") }

func (m TranslationMistake) BrokenReferencesText() string {
	return strings.Join(m.BrokenReferences, ", ")
}

func (m TranslationMistake) String() string {
	place := string(m.Part)
	if m.Line > 0 {
		place = fmt.Sprintf("%s, line %d", m.Part, m.Line)
	}
	if m.IsLost {
		return place + ": the text is missing"
	}
	var problems []string
	if len(m.Missing) > 0 {
		problems = append(problems, "missing numbers: "+m.MissingNumbers())
	}
	if len(m.Added) > 0 {
		problems = append(problems, "numbers that are not in the original: "+m.AddedNumbers())
	}
	if len(m.BrokenReferences) > 0 {
		problems = append(problems, "references that don't fit to exactly one translated ingredient: "+m.BrokenReferencesText())
	}
	return place + ": " + strings.Join(problems, "; ")
}

// TranslationMistakes is ordered like the text.
type TranslationMistakes []TranslationMistake

func (m TranslationMistakes) in(part TextPart) TranslationMistakes {
	return slices.DeleteFunc(slices.Clone(m), func(mistake TranslationMistake) bool { return mistake.Part != part })
}

func (m TranslationMistakes) hasLostText() bool {
	return slices.ContainsFunc(m, func(mistake TranslationMistake) bool { return mistake.IsLost })
}

func (m TranslationMistakes) weight() int {
	weight := 0
	for _, mistake := range m {
		weight += len(mistake.Missing) + len(mistake.Added) + len(mistake.BrokenReferences)
	}
	return weight
}

func nonEmptyLines(text string) []string {
	var lines []string
	for line := range strings.Lines(text) {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

// findMistakes looks for lost texts, and for quantities that were dropped, changed or converted.
func (t Texts) findMistakes(translated Texts) TranslationMistakes {
	var mistakes TranslationMistakes
	for _, part := range TextParts {
		original, translation := *t.part(part), *translated.part(part)
		originalLines, translatedLines := nonEmptyLines(original), nonEmptyLines(translation)
		if len(originalLines) > 0 && len(translatedLines) == 0 {
			mistakes = append(mistakes, TranslationMistake{Part: part, IsLost: true})
			continue
		}
		if len(originalLines) != len(translatedLines) {
			if missing, added := compareNumbers(original, translation); len(missing)+len(added) > 0 {
				mistakes = append(mistakes, TranslationMistake{Part: part, Missing: missing, Added: added})
			}
			continue
		}
		for i, line := range originalLines {
			if missing, added := compareNumbers(line, translatedLines[i]); len(missing)+len(added) > 0 {
				mistakes = append(mistakes, TranslationMistake{
					Part: part, Line: i + 1, Original: line, Translated: translatedLines[i], Missing: missing, Added: added,
				})
			}
		}
	}
	return append(mistakes, t.findBrokenReferences(translated)...)
}

// findBrokenReferences ignores the number of a reference that is already broken in the original.
func (t Texts) findBrokenReferences(translated Texts) TranslationMistakes {
	brokenReferences := func(texts Texts) []string {
		var broken []string
		for _, reference := range (Conversion{}).InlineAmounts(texts.IngredientsMD, texts.InstructionsMD).Broken {
			broken = append(broken, reference.Text)
		}
		return broken
	}
	broken := brokenReferences(translated)
	if len(broken) <= len(brokenReferences(t)) {
		return nil
	}
	return TranslationMistakes{{Part: InstructionsPart, BrokenReferences: broken}}
}

// correctedBy takes over only the parts that had mistakes and now have fewer. A correction must not
// be able to damage the rest.
func (t Texts) correctedBy(corrected Texts, mistakes, remaining TranslationMistakes) (Texts, TranslationMistakes, []TextPart) {
	var left TranslationMistakes
	var taken []TextPart
	for _, part := range TextParts {
		before, after := mistakes.in(part), remaining.in(part)
		isBetter := before.hasLostText() && !after.hasLostText() || !after.hasLostText() && after.weight() < before.weight()
		if !isBetter {
			left = append(left, before...)
			continue
		}
		*t.part(part) = *corrected.part(part)
		left = append(left, after...)
		taken = append(taken, part)
	}
	return t, left, taken
}

// TranslationTry records one answer of the translator. A correction is a try of its own.
type TranslationTry struct {
	RecipeID int
	Language domain.Language
	// RequestedAt is when the job was created. Tries with the same one belong together.
	RequestedAt  time.Time
	Attempt      int
	IsCorrection bool
	Model        string
	Original     Texts
	// Translated is the whole answer. It is empty if there is an ErrorMessage.
	Translated Texts
	Mistakes   TranslationMistakes
	// UsedParts are those that were saved as the translation.
	UsedParts    []TextPart
	ErrorMessage string
	CreatedAt    time.Time
}

func (t TranslationTry) IsUsed(part TextPart) bool { return slices.Contains(t.UsedParts, part) }

// ComparedLine puts a line of the original next to its translation.
type ComparedLine struct {
	Original   string
	Translated string
	// Before is what the correction has replaced. It is empty if the line is the same.
	Before  string
	Mistake *TranslationMistake
}

type ComparedPart struct {
	Part   TextPart
	IsUsed bool
	Lines  []ComparedLine
	// Mistakes are those that belong to no particular line.
	Mistakes TranslationMistakes
}

// CompareWithOriginal also shows what has changed since previous, the try that this one corrects.
func (t TranslationTry) CompareWithOriginal(previous *TranslationTry) []ComparedPart {
	var parts []ComparedPart
	for _, part := range TextParts {
		original, translated := nonEmptyLines(*t.Original.part(part)), nonEmptyLines(*t.Translated.part(part))
		var before []string
		if previous != nil {
			before = nonEmptyLines(*previous.Translated.part(part))
		}
		compared := ComparedPart{Part: part, IsUsed: t.IsUsed(part), Lines: make([]ComparedLine, max(len(original), len(translated)))}
		for i := range compared.Lines {
			line := &compared.Lines[i]
			if i < len(original) {
				line.Original = original[i]
			}
			if i < len(translated) {
				line.Translated = translated[i]
			}
			if i < len(before) && before[i] != line.Translated {
				line.Before = before[i]
			}
		}
		for _, mistake := range t.Mistakes.in(part) {
			if mistake.Line > 0 && mistake.Line <= len(compared.Lines) {
				compared.Lines[mistake.Line-1].Mistake = &mistake
			} else {
				compared.Mistakes = append(compared.Mistakes, mistake)
			}
		}
		if len(compared.Lines) > 0 {
			parts = append(parts, compared)
		}
	}
	return parts
}
