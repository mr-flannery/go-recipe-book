package recipes

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/mr-flannery/go-recipe-book/src/domain"
)

// inlineIngredient is a line of the ingredients that the instructions can mention.
type inlineIngredient struct {
	Ingredient
	text  string
	group string
	names []ingredientName
}

// ingredientName is what the instructions may call an ingredient. The last word is the head, all
// others are modifiers, like in "brown sugar".
type ingredientName struct {
	modifiers []string
	head      string
	// part is "Zehen" if the name is "Knoblauch" and the ingredient "3 Knoblauchzehen".
	part string
}

var (
	wordPattern          = regexp.MustCompile(`\p{L}[\p{L}\p{M}]*(?:[-'’]\p{L}[\p{L}\p{M}]*)*`)
	parenthesesPattern   = regexp.MustCompile(`\([^)]*\)`)
	inlineNameEndPattern = regexp.MustCompile(`(?i)[^\p{L}\p{M}\s'’-]|\s[-–]\s|\s(?:or|oder|od|for|für|to|zum|zur|nach|into|in|from|plus|at|aus|with|mit|on|auf|typ|type|size|größe|davon)(?:[\s.]|$)`)
	conjunctionPattern   = regexp.MustCompile(`(?i)\s(?:and|und)\s`)

	moreTrailingDescriptions = wordSet(`drained rinsed peeled beaten pitted deveined zested juiced thawed frozen cold warm lukewarm`)
	// These are only a part of the ingredient, so "chicken" can mean the "chicken thighs".
	partWords = wordSet(`clove cloves stalk stalks stick sticks sprig sprigs leaf leaves breast breasts thigh thighs leg legs wing wings
		fillet fillets floret florets extract bulb bulbs head heads`)
	partEndings = strings.Fields("zehen zehe brustfilets brustfilet brüste brust keulen keule schenkel filets filet blätter stangen stange")

	// With only these words, the instructions rarely mean an ingredient: "the sauce" is not the soy sauce.
	genericHeads = wordSet(`sauce sauces soße soßen sosse powder pulver paste juice saft water wasser dough teig creme soda seeds samen kerne schale
		mix mischung topping stock leaves blätter oils gewürz gewürze spice spices masse stücke würfel scheiben`)
	// Without these words, something else is meant: "milk" is not the coconut milk.
	essentialModifiers = wordSet(`sesame sesam cream frisch coconut kokos kokosnuss butter peanut erdnuss vanilla vanille sour saure spring frühlings
		bell cayenne chayenne sweet süß fish fisch soy soja baking back garlic knoblauch onion tomato tomaten condensed kondens zitronen lemon limetten lime
		puder powdered`)
	// Followed by an ingredient, these make it another one: "coconut milk" is not the milk.
	foreignModifiers = wordSet(`cocoa baking sour coconut sesame soy fish cream peanut almond oat rice bell chili chilli cayenne lemon lime orange tomato powdered
		icing garlic onion chicken beef curry mustard wine balsamic apple spring sweet brown browned pasta cooking saure saurer sauren sauer`)
	colors = wordSet(`white red black green yellow brown weiß weiße weißer weißen rot rote roter roten schwarz schwarze schwarzer schwarzen grün grüne grüner grünen gelb gelbe gelber gelben
		braun braune brauner braunen`)
)

func newInlineIngredients(ingredientsMD string, language domain.Language) []inlineIngredient {
	var ingredients []inlineIngredient
	group := ""
	for _, line := range ParseIngredientLines(ingredientsMD) {
		switch line.Kind {
		case IngredientGroup:
			group = groupTitle(line.Text)
		case OtherMarkdown:
			if text := strings.TrimSpace(line.Text); strings.HasPrefix(text, "#") {
				group = groupTitle(text)
			}
		case IngredientItem:
			ingredient := inlineIngredient{Ingredient: ParseIngredient(line.Text), text: line.Text, group: group}
			ingredient.setNames(language)
			ingredients = append(ingredients, ingredient)
		}
	}
	return ingredients
}

func groupTitle(text string) string {
	return strings.TrimSpace(strings.Trim(strings.TrimSpace(text), "#*_: "))
}

func (i *inlineIngredient) setNames(language domain.Language) {
	text := wikilinkPattern.ReplaceAllStringFunc(i.Name, func(link string) string { return strings.Trim(link, "[]") })
	text = strings.TrimSpace(strings.NewReplacer("*", "", "_", "", "`", "").Replace(parenthesesPattern.ReplaceAllString(text, "")))
	if end := inlineNameEndPattern.FindStringIndex(text); end != nil {
		text = text[:end[0]]
	}
	several := conjunctionPattern.Split(text, -1)
	if len(several) > 1 {
		// The quantity is the one of both together.
		i.Quantity = ""
	}
	for _, name := range several {
		i.addName(wordPattern.FindAllString(name, -1), language)
	}
}

func (i *inlineIngredient) addName(words []string, language domain.Language) {
	isDescription := func(position int) bool {
		word := strings.ToLower(words[position])
		if trailingDescription[word] || moreTrailingDescriptions[word] {
			return true
		}
		if language == domain.English {
			return strings.HasSuffix(word, "ed")
		}
		// German nouns are written in upper case, so "gewürfelt" is no part of the name in "Zwiebeln gewürfelt".
		return !startsUpper(words[position]) && startsUpper(words[position-1]) && !strings.HasPrefix(strings.ToLower(words[position-1]), "cr")
	}
	for len(words) > 1 && isDescription(len(words)-1) {
		words = words[:len(words)-1]
	}
	if len(words) == 0 {
		return
	}
	last := len(words) - 1
	i.names = append(i.names, ingredientName{modifiers: words[:last], head: words[last]})

	part := strings.ToLower(words[last])
	if last > 0 && partWords[part] {
		if part == "extract" {
			part = ""
		}
		i.names = append(i.names, ingredientName{modifiers: words[:last-1], head: words[last-1], part: part})
		return
	}
	for _, ending := range partEndings {
		if whole := strings.TrimSuffix(part, ending); whole != part && len(whole) > 3 {
			i.names = append(i.names, ingredientName{modifiers: words[:last], head: words[last][:len(whole)], part: strings.ToUpper(ending[:1]) + ending[1:]})
			return
		}
	}
}

func startsUpper(word string) bool {
	first, _ := utf8.DecodeRuneInString(word)
	return unicode.IsUpper(first)
}

var letterFolder = strings.NewReplacer("ä", "a", "ö", "o", "ü", "u", "ß", "ss", "é", "e", "è", "e", "ê", "e", "î", "i", "â", "a", "ñ", "n", "’", "'")

func foldWord(word string) string { return letterFolder.Replace(strings.ToLower(word)) }

var (
	englishEndings   = strings.Fields("s es")
	germanEndings    = strings.Fields("n en e er s es ern nen ns")
	adjectiveEndings = strings.Fields("em en er es e")
)

// isSameWord ignores plural and case: "Zwiebeln" and "Zwiebel" are the same word.
func isSameWord(a, b string, language domain.Language) bool {
	a, b = foldWord(a), foldWord(b)
	if a == b {
		return true
	}
	if len(a) > len(b) {
		a, b = b, a
	}
	if stem, ok := strings.CutSuffix(a, "y"); ok && b == stem+"ies" {
		return true
	}
	if stem, ok := strings.CutSuffix(a, "f"); ok && b == stem+"ves" {
		return true
	}
	ending, ok := strings.CutPrefix(b, a)
	if !ok {
		return false
	}
	// "Eis" is not the plural of "Ei".
	if len(a) < 3 {
		return a == "ei" && (ending == "er" || ending == "ern")
	}
	if language == domain.English {
		return slices.Contains(englishEndings, ending)
	}
	return slices.Contains(germanEndings, ending)
}

func isSameModifier(a, b string, language domain.Language) bool {
	if isSameWord(a, b, language) {
		return true
	}
	return language != domain.English && adjectiveStem(a) == adjectiveStem(b)
}

func adjectiveStem(word string) string {
	word = foldWord(word)
	for _, ending := range adjectiveEndings {
		if stem, ok := strings.CutSuffix(word, ending); ok && len(stem) > 3 {
			return stem
		}
	}
	return word
}

// compoundModifier returns "Weizen" if the word is "Mehl" and the compound "Weizenmehl".
func compoundModifier(compound, word string, language domain.Language) (string, bool) {
	if language == domain.English || !startsUpper(word) {
		return "", false
	}
	for position := range compound {
		if position >= 3 && len(compound)-position >= 3 && isSameWord(compound[position:], word, language) {
			return compound[:position], true
		}
	}
	return "", false
}

// nameMatch tells how well a name fits to a word of the instructions and the words before it.
type nameMatch struct {
	// matched and unmatched count the modifiers of the name.
	matched, unmatched int
	// firstWord is the index of the first word that belongs to the name.
	firstWord   int
	part        string
	writtenPart string
}

// match expects the words that are directly in front of the last one as its possible modifiers.
func (n ingredientName) match(words []string, language domain.Language) (nameMatch, bool) {
	last := len(words) - 1
	word, before := words[last], words[:last]
	match := nameMatch{firstWord: last, part: n.part}
	isEssential := func(modifier string) bool {
		return essentialModifiers[strings.ToLower(modifier)] || essentialModifiers[strings.TrimRight(strings.ToLower(modifier), "-")]
	}

	modifiers := n.modifiers
	if !isSameWord(n.head, word, language) {
		modifier, ok := compoundModifier(n.head, word, language)
		if !ok || isEssential(modifier) || genericHeads[strings.ToLower(word)] {
			return nameMatch{}, false
		}
		match.unmatched++
	} else if language != domain.English && !startsUpper(word) && startsUpper(n.head) && foldWord(word) != foldWord(n.head) {
		// "salzen" is a verb.
		return nameMatch{}, false
	}

	for _, modifier := range modifiers {
		index := slices.IndexFunc(before, func(word string) bool { return isSameModifier(word, modifier, language) })
		if index >= 0 {
			match.matched++
			match.firstWord = min(match.firstWord, index)
			continue
		}
		if isEssential(modifier) {
			return nameMatch{}, false
		}
		match.unmatched++
	}
	if genericHeads[strings.ToLower(word)] && match.matched == 0 && match.unmatched > 0 {
		return nameMatch{}, false
	}
	return match, !n.contradicts(before, language)
}

// contradicts returns true if the words before the head belong to another ingredient.
func (n ingredientName) contradicts(before []string, language domain.Language) bool {
	hasColor := slices.ContainsFunc(n.modifiers, func(modifier string) bool { return colors[strings.ToLower(modifier)] })
	for _, word := range before {
		lower := strings.ToLower(word)
		if !foreignModifiers[lower] && (!hasColor || !colors[lower]) {
			continue
		}
		if !slices.ContainsFunc(n.modifiers, func(modifier string) bool { return isSameModifier(modifier, word, language) }) {
			return true
		}
	}
	return false
}
