package recipes

import (
	"strings"
	"unicode"

	"github.com/mr-flannery/go-recipe-book/src/domain"
)

// OtherLanguage stands for all languages that the site is not available in.
const OtherLanguage domain.Language = "other"

// One in this many words has to be typical of a language, so that single matches in a text in
// another language don't count.
const wordsPerTypicalWord = 25

// typicalWords leaves out words that also exist in the other language or in related ones, like
// "in", "die" or "water".
var typicalWords = map[domain.Language]map[string]bool{
	domain.English: wordSet(`the and with for until into from of to then your it is are or about over
		add stir cook bake heat place serve chop chopped minced sliced peeled boil simmer preheat remove combine
		cup cups tbsp tsp tablespoon tablespoons teaspoon teaspoons ounces pound pounds clove cloves minutes
		flour sugar salt pepper egg eggs onion onions garlic milk rice chicken beef cheese dough oil bread cake recipe`),
	domain.German: wordSet(`und der das mit für bis dann auf aus den dem ein eine einen einer nach zum zur oder ist sind
		wird werden etwa ca lassen geben hinzufügen kochen backen braten rühren verrühren schneiden schälen gehackt
		vorheizen servieren würzen mischen vermengen unterheben tl prise stück dose zehe zehen minuten
		mehl zucker salz pfeffer eier zwiebel zwiebeln knoblauch milch reis hähnchen käse teig öl brot kuchen
		kartoffel kartoffeln wasser sahne rezept`),
}

func wordSet(words string) map[string]bool {
	set := map[string]bool{}
	for _, word := range strings.Fields(words) {
		set[word] = true
	}
	return set
}

func detectLanguage(text string) domain.Language {
	words := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) })
	hits := map[domain.Language]int{}
	for _, word := range words {
		for language, typical := range typicalWords {
			if typical[word] {
				hits[language]++
			}
		}
	}
	language, other := domain.English, domain.German
	if hits[other] > hits[language] {
		language, other = other, language
	}
	if hits[language] == hits[other] || hits[language]*wordsPerTypicalWord < len(words) {
		return OtherLanguage
	}
	return language
}

// OriginalLanguage returns the chosen language of the recipe, or else detects it. It is
// OtherLanguage if the texts are in no supported language or too short to tell.
func (r Recipe) OriginalLanguage() domain.Language {
	if r.Language != "" {
		return r.Language
	}
	texts := r.Texts()
	return detectLanguage(strings.Join([]string{texts.Title, texts.Description, texts.IngredientsMD, texts.InstructionsMD}, "\n"))
}
