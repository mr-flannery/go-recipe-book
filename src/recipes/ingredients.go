package recipes

import (
	"regexp"
	"strings"
)

// Ingredient is a line like "250 g flour". The parts are kept as the author has written them.
type Ingredient struct {
	// Quantity is the beginning of the line up to the unit, like "about 1-2 heaped tbsp". It is
	// empty if the line doesn't start with a number.
	Quantity string
	Amount   string
	// Unit is empty if the ingredient is counted, like "2 eggs".
	Unit string
	Name string
}

type IngredientLineKind int

const (
	BlankLine IngredientLineKind = iota
	IngredientItem
	// IngredientGroup is the title of the following ingredients, like "For the dough:".
	IngredientGroup
	// IngredientNote is an indented line that belongs to the ingredient above it.
	IngredientNote
	// OtherMarkdown is a line that is neither, like a heading or a part of a table.
	OtherMarkdown
)

type IngredientLine struct {
	Kind IngredientLineKind
	// Marker is the list marker of an ingredient with its indentation. It is optional.
	Marker string
	// Text is the line without its marker.
	Text string
}

const (
	amountNumber = `(?:\d+\s+\d+[/⁄]\d+|\d+[/⁄]\d+|\d*\s*[¼-¾⅐-⅞]|\d+(?:[.,]\d+)*)`
	// Recipes from websites often have units like "Zehe/n" and "Prise(n)".
	unitWord = `\p{L}+(?:/\p{L}{1,2}|\(\p{L}{1,2}\))?\.?`
)

var (
	amountPattern = regexp.MustCompile(`(?i)^(?:(?:ca\.?|circa|etwa|ungefähr|about|around|approx\.?|approximately|~)\s*)?` +
		`(` + amountNumber + `(?:\s*(?:[-–—/x×]|bis|to|or|oder)\s*` + amountNumber + `)?)(?:\s?x\b|\s*\+)?`)
	unitPattern = regexp.MustCompile(`(?i)^\s*(?:(?:gehäufte[rns]?|geh\.|gestrichene[rns]?|gestr\.|heaped|heaping|level|scant)\s+)?` +
		`(fl\.?\s*oz\.?|fluid\s+ounces?|` + unitWord + `)`)
	// Without a space, it belongs to the name, like in "2% milk".
	percentPattern    = regexp.MustCompile(`^\s+(%)`)
	unitSuffixPattern = regexp.MustCompile(`[/(].*$`)

	// Copied lists have bullets that markdown doesn't know, and on phones the space is easily forgotten.
	looseMarkerPattern = regexp.MustCompile(`^\s*(?:-([\p{L}\p{N}])|[–•·▢☐]\s*)`)
	listMarkerPattern  = regexp.MustCompile(`^(\s*(?:[-+*]|\d{1,9}[.)])\s+(?:\[[ xX]\]\s+)?)(.*)$`)
	blockPattern       = regexp.MustCompile("^\\s*(?:[#>|<]|!\\[|```)|^[^\\p{L}\\p{N}]*$")
	boldLinePattern    = regexp.MustCompile(`^(?:\*\*[^*]+\*\*|__[^_]+__):?$`)
	wikilinkPattern    = regexp.MustCompile(`\[\[[^\]]*\]\]`)
)

var units = newUnits(
	"mg g gr gramm gram grams kg kilo kilos kilogramm kilogram kilograms",
	"ml milliliter milliliters millilitre millilitres cl dl l liter liters litre litres",
	"oz ounce ounces lb lbs pound pounds pfund pfd",
	"c cup cups tasse tassen pt pint pints qt quart quarts gal gallon gallons",
	"t tsp tsps teaspoon teaspoons tl teelöffel tbs tbsp tbsps tablespoon tablespoons el esslöffel eßlöffel",
	"prise prisen pinch pinches dash dashes msp messerspitze messerspitzen schuss schuß spritzer tropfen drop drops",
	"handvoll handful handfuls bund bd bunch bunches zweig zweige sprig sprigs stange stangen stiel stiele stalk stalks stick sticks",
	"zehe zehen clove cloves knolle knollen kopf köpfe head heads blatt blätter leaf leaves",
	"scheibe scheiben slice slices stück stücke stk st piece pieces würfel kugel kugeln rolle rollen",
	"dose dosen can cans tin tins glas gläser jar jars becher flasche flaschen bottle bottles beutel bag bags tube tuben",
	"teil teile part parts topf töpfe tüte tüten bulb bulbs",
	"p pr paket pakete packung packungen päckchen päcken pck pkg pkt pack packs package packages packet packets",
)

func newUnits(lines ...string) map[string]bool {
	units := map[string]bool{"%": true, "fl oz": true, "fluid ounce": true, "fluid ounces": true}
	for _, line := range lines {
		for _, unit := range strings.Fields(line) {
			units[unit] = true
		}
	}
	return units
}

func isUnit(text string) bool {
	text = unitSuffixPattern.ReplaceAllString(strings.ToLower(text), "")
	// "1 gr. Zwiebel" is a large onion, while "250 gr Mehl" are grams.
	if text == "gr." {
		return false
	}
	text = strings.ReplaceAll(text, ".", " ")
	return units[strings.Join(strings.Fields(text), " ")]
}

// ParseIngredient expects a line without list marker. If it can't find a quantity, the whole text
// is the name.
func ParseIngredient(text string) Ingredient {
	text = strings.TrimSpace(text)
	amount := amountPattern.FindStringSubmatchIndex(text)
	if amount == nil {
		return Ingredient{Name: text}
	}
	ingredient := Ingredient{Amount: text[amount[2]:amount[3]]}
	end := amount[1]
	rest := text[end:]
	unit := percentPattern.FindStringSubmatchIndex(rest)
	if unit == nil {
		unit = unitPattern.FindStringSubmatchIndex(rest)
	}
	if unit != nil && isUnit(rest[unit[2]:unit[3]]) {
		ingredient.Unit = rest[unit[2]:unit[3]]
		end += unit[1]
	} else if rest != "" && !strings.ContainsAny(rest[:1], " \t,(") {
		// The number is part of a word, like in "7up" or "3-minute eggs".
		return Ingredient{Name: text}
	}
	ingredient.Quantity = text[:end]
	ingredient.Name = strings.TrimPrefix(strings.TrimSpace(text[end:]), "of ")
	return ingredient
}

// ParseIngredientLines treats every line as an ingredient, unless it is clearly something else.
func ParseIngredientLines(ingredientsMD string) []IngredientLine {
	var lines []IngredientLine
	// Without a list marker above it, an indented line is an ingredient that was copied with its indentation.
	canHaveNotes := false
	for line := range strings.Lines(ingredientsMD) {
		parsed := parseIngredientLine(strings.TrimRight(line, "\r\n"), canHaveNotes)
		lines = append(lines, parsed)
		if parsed.Kind != BlankLine && parsed.Kind != IngredientNote {
			canHaveNotes = parsed.Marker != ""
		}
	}
	return lines
}

func parseIngredientLine(line string, canHaveNotes bool) IngredientLine {
	text := strings.TrimSpace(line)
	if text == "" {
		return IngredientLine{Kind: BlankLine}
	}
	if blockPattern.MatchString(line) || strings.Contains(wikilinkPattern.ReplaceAllString(line, ""), "|") {
		return IngredientLine{Kind: OtherMarkdown, Text: line}
	}
	if marked := listMarkerPattern.FindStringSubmatch(looseMarkerPattern.ReplaceAllString(line, "- $1")); marked != nil {
		markedText := strings.TrimSpace(marked[2])
		if boldLinePattern.MatchString(markedText) {
			return IngredientLine{Kind: IngredientGroup, Text: markedText}
		}
		return IngredientLine{Kind: IngredientItem, Marker: marked[1], Text: markedText}
	}
	switch {
	case canHaveNotes && text[0] != line[0]:
		return IngredientLine{Kind: IngredientNote, Text: line}
	case strings.HasSuffix(text, ":"), boldLinePattern.MatchString(text):
		return IngredientLine{Kind: IngredientGroup, Text: text}
	default:
		return IngredientLine{Kind: IngredientItem, Text: text}
	}
}

func CountIngredients(ingredientsMD string) int {
	count := 0
	for _, line := range ParseIngredientLines(ingredientsMD) {
		if line.Kind == IngredientItem {
			count++
		}
	}
	return count
}
