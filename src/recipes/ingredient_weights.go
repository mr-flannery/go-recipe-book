package recipes

import (
	"regexp"
	"strings"
)

// gramsPerCup contains what is usually weighed. Everything else, like liquids, is measured by
// volume. Most values are from https://www.kingarthurbaking.com/learn/ingredient-weight-chart.
var gramsPerCup = newIngredientWeights(map[float64]string{
	120: "flour, mehl, raspberries, himbeeren",
	113: "whole wheat flour, vollkornmehl, powdered sugar, icing sugar, confectioners' sugar, confectioners sugar, puderzucker, " +
		"cheese, käse, cheddar, mozzarella, gouda, emmentaler, feta, schafskäse, walnuts, walnüsse, pecans, pekannüsse, dried cranberries, getrocknete cranberries",
	106: "rye flour, roggenmehl",
	96:  "almond flour, mandelmehl, ground almonds, gemahlene mandeln",
	128: "coconut flour, kokosmehl",
	142: "rice flour, reismehl, almonds, mandeln, hazelnuts, haselnüsse, peanuts, erdnüsse, pine nuts, pinienkerne, sesame seeds, sesam",
	163: "semolina, grieß, polenta",
	138: "cornmeal, maismehl, maisgrieß",
	112: "cornstarch, corn starch, stärke, breadcrumbs, bread crumbs, semmelbrösel, paniermehl",
	152: "potato starch, kartoffelstärke",
	50:  "panko",
	198: "sugar, zucker, rice, reis",
	213: "brown sugar, brauner zucker, braunen zucker",
	226: "butter, margarine",
	270: "peanut butter, almond butter, erdnussbutter, erdnussmus, mandelmus",
	336: "honey, honig",
	312: "maple syrup, corn syrup, golden syrup, sirup",
	340: "molasses, melasse, jam, marmelade, konfitüre",
	84:  "cocoa, cocoa powder, kakao, kakaopulver",
	170: "chocolate chips, chocolate, schokolade, schokotropfen, schokodrops",
	89:  "oats, haferflocken",
	177: "quinoa",
	192: "baking powder, backpulver",
	288: "baking soda, natron, salt, salz, poppy seeds, mohn",
	144: "yeast, trockenhefe",
	227: "yogurt, yoghurt, joghurt, quark, sour cream, saure sahne, sauerrahm, schmand, crème fraîche, cream cheese, frischkäse, " +
		"ricotta, mascarpone, cottage cheese, hüttenkäse, mayonnaise",
	100: "parmesan, parmesan cheese",
	232: "tomato paste, tomatenmark",
	149: "raisins, rosinen",
	85:  "shredded coconut, desiccated coconut, kokosraspel, kokosraspeln",
	140: "flaxseed, flaxseeds, flax seeds, leinsamen, sunflower seeds, sonnenblumenkerne",
	148: "chia seeds, chiasamen",
	// Brands differ by a factor of two.
	0: "kosher salt",
})

func newIngredientWeights(namesByWeight map[float64]string) map[string]float64 {
	weights := map[string]float64{}
	for weight, names := range namesByWeight {
		for name := range strings.SplitSeq(names, ", ") {
			weights[name] = weight
		}
	}
	return weights
}

var (
	// A German word that ends with one of these is a kind of it, like "Dinkelmehl".
	compoundEndings = strings.Fields("mehl zucker butter käse stärke grieß reis sirup joghurt quark honig marmelade konfitüre schokolade mandeln kakao salz")

	leadingNotesPattern = regexp.MustCompile(`^(?:\s*\([^)]*\))?\s*(?:(?:of|the|vom|von|der|das|die|den)\s+)*`)
	// What follows describes the ingredient or is something else.
	nameEndPattern      = regexp.MustCompile(`(?i)[^\p{L}\s'’-]|\s(?:or|oder|od|for|für|to|zum|zur|nach|into|in|from|plus|at|aus|with|mit|on|auf|typ|type)(?:[\s.]|$)`)
	severalNamesPattern = regexp.MustCompile(`(?i)^\s*(?:/|&|\+)|\s(?:and|und)\s+\p{L}`)
	// What is left of "butter and 2 eggs" after the number was cut off.
	danglingAndPattern  = regexp.MustCompile(`(?i)\s(?:and|und)\s*$`)
	trailingDescription = wordSet(`softened melted sifted packed chopped minced diced sliced grated shredded crumbled divided toasted cooled optional
		weich weiche zerlassen geschmolzen gesiebt gehackt gerieben gemahlen zimmerwarm kalt`)
)

// findGramsPerCup expects the text after the quantity. The last word of the name decides, because
// "rice vinegar" is not rice.
func findGramsPerCup(text string) (float64, bool) {
	name := text[len(leadingNotesPattern.FindString(text)):]
	if end := nameEndPattern.FindStringIndex(name); end != nil {
		if name[end[0]] == '/' || name[end[0]] == '&' {
			return 0, false
		}
		name = name[:end[0]]
	}
	if severalNamesPattern.MatchString(name) {
		return 0, false
	}
	name = danglingAndPattern.ReplaceAllString(name, "")
	words := strings.Fields(strings.ToLower(strings.ReplaceAll(name, "’", "'")))
	for len(words) > 1 && trailingDescription[words[len(words)-1]] {
		words = words[:len(words)-1]
	}
	for start := range words {
		if weight, ok := gramsPerCup[strings.Join(words[start:], " ")]; ok {
			return weight, weight > 0
		}
	}
	if len(words) > 0 {
		for _, ending := range compoundEndings {
			if strings.HasSuffix(words[len(words)-1], ending) {
				return gramsPerCup[ending], true
			}
		}
	}
	return 0, false
}
