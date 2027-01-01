package recipes

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/mr-flannery/go-recipe-book/src/domain"
)

var inlineAmountPattern = regexp.MustCompile(`<span class="inline-amount">(\([^<]*\))</span>`)

func inlineAmounts(conversion Conversion, ingredients, instructions string) (string, InlinedInstructions) {
	result := conversion.InlineAmounts(ingredients, instructions)
	return inlineAmountPattern.ReplaceAllString(result.Markdown, "$1"), result
}

type inlineTest struct{ instructions, want string }

func expectInlined(t *testing.T, conversion Conversion, ingredients string, tests []inlineTest) {
	t.Helper()
	for _, test := range tests {
		if got, _ := inlineAmounts(conversion, ingredients, test.instructions); got != test.want {
			t.Errorf("InlineAmounts(%q)\n got %q\nwant %q", test.instructions, got, test.want)
		}
	}
}

func TestInlineAmounts_AddsAmountsToEnglishInstructions(t *testing.T) {
	ingredients := `500 g flour
3 large eggs
1 onion, chopped
2 cups milk
1 cup (120 g) butter, softened
3 cloves garlic
4 chicken thighs
1 (15 ounce) can beans
100 g brown sugar
2 tbsp soy sauce
1 tbsp olive oil
50 g cream cheese
salt`
	expectInlined(t, Conversion{Language: domain.English}, ingredients, []inlineTest{
		{"Mix the flour and eggs.", "Mix the flour (500 g) and eggs (3)."},
		{"Add sugar, **butter** and salt.", "Add sugar (100 g), **butter (1 cup / 120 g)** and salt."},
		{"Chop the onion.", "Chop the onion."},
		{"Add the garlic cloves and the beans.", "Add the garlic cloves (3) and the beans (1 can, 15 ounce)."},
		{"Brown the chicken.", "Brown the chicken (4 thighs)."},

		// Shares
		{"Use half of the flour.\nAdd the remaining flour.", "Use half of the flour (250 g).\nAdd the remaining flour (250 g)."},
		{"Use half the butter, then the other half of the butter.", "Use half the butter (½ cup / 60 g), then the other half of the butter (½ cup / 60 g)."},
		{"Use 1/3 of the milk, later two thirds of the milk.", "Use 1/3 of the milk (⅔ cup), later two thirds of the milk (1⅓ cups)."},
		{"Use 10% of the flour.", "Use 10% of the flour (50 g)."},

		// It's unclear how much is meant.
		{"Add 2 tbsp flour.\nAdd the remaining flour.", "Add 2 tbsp flour.\nAdd the remaining flour."},
		{"Use half of the flour and sugar.", "Use half of the flour (250 g) and sugar."},
		{"Add the flour. Use half of the flour.", "Add the flour. Use half of the flour (250 g)."},
		{"Add a drizzle of olive oil.", "Add a drizzle of olive oil."},
		{"Add 5 tablespoons (or 55 g) of flour.", "Add 5 tablespoons (or 55 g) of flour."},
		{"Add flour (about 200 g).", "Add flour (about 200 g)."},

		// Something else is meant.
		{"Add the flour mixture and the egg whites.", "Add the flour mixture and the egg whites."},
		{"Stir the sauce.", "Stir the sauce."},
		{"Add coconut milk and cheese.", "Add coconut milk and cheese."},
		{"Butter the pan. Oil 2 bowls.", "Butter the pan. Oil 2 bowls."},
		{"Heat until the butter melts.", "Heat until the butter melts."},
		{"Mix everything except the flour.", "Mix everything except the flour."},
		{"See [the flour](https://example.com/flour) and `flour`.", "See [the flour (500 g)](https://example.com/flour) and `flour`."},

		// Once per step
		{"Sift the flour. Add the flour.\nKnead the flour.", "Sift the flour (500 g). Add the flour.\nKnead the flour (500 g)."},
	})
}

func TestInlineAmounts_AddsAmountsToGermanInstructions(t *testing.T) {
	ingredients := `500 g Weizenmehl
4 Eier
3 Knoblauchzehen
1 Cup Zwiebeln gewürfelt
100 g brauner Zucker
1/2 Cup Beeren
1 TL Salz
200 ml Wasser
1 Päckchen Vanillezucker
2 EL Zitronensaft`
	expectInlined(t, Conversion{Language: domain.German}, ingredients, []inlineTest{
		{"Mehl, Eier und Zucker verrühren", "Mehl (500 g), Eier (4) und Zucker (100 g) verrühren"},
		{"Zwiebeln und Knoblauch schneiden", "Zwiebeln (1 Cup) und Knoblauch (3 Zehen) schneiden"},
		{"Die Hälfte des Mehls sieben", "Die Hälfte des Mehls (250 g) sieben"},
		{"Hälfte der Beeren drüber streuen\nrestliche Beeren oben drauf", "Hälfte der Beeren (¼ Cup) drüber streuen\nrestliche Beeren (¼ Cup) oben drauf"},
		{"Ein Drittel vom Zucker zugeben", "Ein Drittel vom Zucker (33 g) zugeben"},
		{"Mit Salz würzen, dann salzen", "Mit Salz (1 TL) würzen, dann salzen"},
		{"Das Wasser aufkochen", "Das Wasser (200 ml) aufkochen"},

		{"Die Mehlmischung unterheben", "Die Mehlmischung unterheben"},
		{"In kaltem Wasser einweichen", "In kaltem Wasser einweichen"},
		{"Mit etwas Mehl bestäuben", "Mit etwas Mehl bestäuben"},
		{"Ohne Mehl kneten", "Ohne Mehl kneten"},
		{"Alles außer Eier und Zucker mischen", "Alles außer Eier und Zucker mischen"},
		{"Den Saft der Zwiebeln auffangen", "Den Saft der Zwiebeln auffangen"},
		{"Rühren, bis der Zucker gelöst ist", "Rühren, bis der Zucker gelöst ist"},
		{"Eis dazu servieren", "Eis dazu servieren"},
	})
}

func TestInlineAmounts_ChoosesIngredientOfGroup(t *testing.T) {
	ingredients := `## Teig
200 g Mehl
130 g Butter
1 Ei

## Füllung
75 g weiche Butter
3 Eier
1 Prise Zimt

Für den Guss:
50 g Zucker`
	expectInlined(t, Conversion{Language: domain.German}, ingredients, []inlineTest{
		{"Teig: Butter verkneten.\nKalt stellen und die Butter prüfen.\nFüllung: Butter schlagen.", "Teig: Butter (130 g) verkneten.\nKalt stellen und die Butter (130 g) prüfen.\nFüllung: Butter (75 g) schlagen."},
		{"### Füllung\n1. Butter und Eier schlagen", "### Füllung\n1. Butter (75 g) und Eier (3) schlagen"},
		{"**Mürbeteig:** Butter verkneten", "**Mürbeteig:** Butter (130 g) verkneten"},
		{"Die Butter und Eier für die Füllung aus dem Kühlschrank nehmen", "Die Butter (75 g) und Eier (3) für die Füllung aus dem Kühlschrank nehmen"},
		// A comparison is not about the group.
		{"Butter aufschlagen (so wie für den Teig)", "Butter aufschlagen (so wie für den Teig)"},
		{"Butter schmelzen", "Butter schmelzen"},
		// The label is about neither group.
		{"Füllung: Eier trennen.\nBacken: Butter verteilen", "Füllung: Eier (3) trennen.\nBacken: Butter verteilen"},
		// Zucker is only listed for another group.
		{"Füllung: Zucker und Zimt mischen", "Füllung: Zucker und Zimt (1 Prise) mischen"},
		{"Zucker schmelzen", "Zucker (50 g) schmelzen"},
	})
}

func TestInlineAmounts_ConvertsUnitsOfIngredientBeforeTakingShare(t *testing.T) {
	expectInlined(t, Conversion{UnitSystems: UnitSystems{Metric: true}, Language: domain.English}, "2 cups flour\n1 cup milk", []inlineTest{
		{"Use half of the flour and 1 cup milk at 350°F.", "Use half of the flour (1 cup / 120 g) and 1 cup (240 ml) milk at 350°F (175 °C)."},
	})
}

func TestInlineAmounts_FollowsReferences(t *testing.T) {
	ingredients := "For the dough:\n500 g flour\n2 cups milk\n\nSauce:\n50 g flour\n20 g flour for dusting\n100 g butter"
	expectInlined(t, Conversion{Language: domain.English}, ingredients, []inlineTest{
		{"Mix half of the {flour|dough}.", "Mix half of the flour (250 g)."},
		{"Use {flour|dusting}, then {flour|50 g flour}.", "Use flour (20 g), then flour (50 g)."},
		{"Warm up {it|milk}.", "Warm up it (2 cups)."},
		{"Melt the {butter|-}.", "Melt the butter."},
		{"Add {flour|cake}.", "Add flour."},
	})
}

func TestInlineAmounts_ReportsBrokenReferences(t *testing.T) {
	_, result := inlineAmounts(Conversion{Language: domain.English}, "500 g flour\n50 g flour", "Mix.\nAdd {flour|dough}, {flour}, {flour|500} and {flour|-}.")

	want := []BrokenReference{{Line: 2, Text: "{flour|dough}"}, {Line: 2, Text: "{flour}"}}
	if !slices.Equal(result.Broken, want) {
		t.Errorf("got %v, want %v", result.Broken, want)
	}
}

func TestInlineAmounts_OffersReferencesWhenIngredientIsUnclear(t *testing.T) {
	ingredients := "For the dough:\n500 g flour\n1 egg\n\nSauce:\n50 g flour\n20 g flour for dusting"
	instructions := "Beat.\n😀 {egg|-}: add the flour"

	inlined, result := inlineAmounts(Conversion{Language: domain.English}, ingredients, instructions)

	if want := "Beat.\n😀 egg: add the flour"; inlined != want {
		t.Errorf("got %q, want %q", inlined, want)
	}
	if len(result.Unclear) != 1 {
		t.Fatalf("expected one unclear mention, got %v", result.Unclear)
	}
	unclear := result.Unclear[0]
	// The emoji counts as two, like in JavaScript.
	if unclear.Line != 2 || unclear.Start != 20 || unclear.End != 25 || unclear.Text != "flour" {
		t.Errorf("unexpected position of %+v", unclear)
	}
	want := []string{"{flour|dough}", "{flour|50 g flour}", "{flour|flour for dusting}"}
	var references []string
	for i, ingredient := range unclear.Ingredients {
		references = append(references, ingredient.Reference)
		chosen, _ := inlineAmounts(Conversion{Language: domain.English}, ingredients, strings.Replace(instructions, "flour", ingredient.Reference, 1))
		if amount := []string{"(500 g)", "(50 g)", "(20 g)"}[i]; !strings.HasSuffix(chosen, amount) {
			t.Errorf("expected %s to lead to %s, got %q", ingredient.Reference, amount, chosen)
		}
	}
	if !slices.Equal(references, want) {
		t.Errorf("got references %v, want %v", references, want)
	}
}

func TestInlineAmounts_KeepsTextWhenThereAreNoIngredients(t *testing.T) {
	expectInlined(t, Conversion{}, "", []inlineTest{{"1. Mix\n\n2. Bake", "1. Mix\n\n2. Bake"}, {"", ""}})
}
