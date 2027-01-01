package recipes

import (
	"strings"
	"testing"
)

func TestParseIngredient_SeparatesQuantityFromName(t *testing.T) {
	tests := map[string]Ingredient{
		"250 g Mehl (Type 405)":    {"250 g", "250", "g", "Mehl (Type 405)"},
		"250g flour":               {"250g", "250", "g", "flour"},
		"2 Eier":                   {"2", "2", "", "Eier"},
		"2 T butter":               {"2 T", "2", "T", "butter"},
		"500 ml":                   {"500 ml", "500", "ml", ""},
		"1.000 g Mehl":             {"1.000 g", "1.000", "g", "Mehl"},
		"1,5 l Wasser":             {"1,5 l", "1,5", "l", "Wasser"},
		"1 1/2 TL Salz":            {"1 1/2 TL", "1 1/2", "TL", "Salz"},
		"1½ cups milk":             {"1½ cups", "1½", "cups", "milk"},
		"½ cup of flour":           {"½ cup", "½", "cup", "flour"},
		"1-2 EL Öl":                {"1-2 EL", "1-2", "EL", "Öl"},
		"1 bis 2 Zehe/n Knoblauch": {"1 bis 2 Zehe/n", "1 bis 2", "Zehe/n", "Knoblauch"},
		"1 Prise(n) Salz":          {"1 Prise(n)", "1", "Prise(n)", "Salz"},
		"1 Pck. Vanillezucker":     {"1 Pck.", "1", "Pck.", "Vanillezucker"},
		"2 fl. oz. rum":            {"2 fl. oz.", "2", "fl. oz.", "rum"},
		"2 geh. EL Mehl":           {"2 geh. EL", "2", "EL", "Mehl"},
		"ca. 250 ml Milch":         {"ca. 250 ml", "250", "ml", "Milch"},
		"2 x 400 g Dosen Tomaten":  {"2 x 400 g", "2 x 400", "g", "Dosen Tomaten"},
		"2x Eier":                  {"2x", "2", "", "Eier"},
		"2 xylitol sachets":        {"2", "2", "", "xylitol sachets"},
		"1 can (400 g) tomatoes":   {"1 can", "1", "can", "(400 g) tomatoes"},
		"250 gr Mehl":              {"250 gr", "250", "gr", "Mehl"},
		"1 gr. Zwiebel":            {"1", "1", "", "gr. Zwiebel"},
		"70 % Wasser":              {"70 %", "70", "%", "Wasser"},
		"3 + Knoblauchzehen":       {"3 +", "3", "", "Knoblauchzehen"},
		"50 + g Parmesan":          {"50 + g", "50", "g", "Parmesan"},
		"1P. Citro-Back":           {"1P.", "1", "P.", "Citro-Back"},
		"Salz":                     {Name: "Salz"},
		"etwas Öl":                 {Name: "etwas Öl"},
		"Mehl, 250 g":              {Name: "Mehl, 250 g"},
		"7up":                      {Name: "7up"},
		"3-Minuten-Eier":           {Name: "3-Minuten-Eier"},
		"1/2-inch piece of ginger": {Name: "1/2-inch piece of ginger"},
		"2% milk":                  {Name: "2% milk"},
		"":                         {},
	}
	for text, want := range tests {
		if got := ParseIngredient(text); got != want {
			t.Errorf("ParseIngredient(%q) = %+v, want %+v", text, got, want)
		}
	}
}

func TestParseIngredientLines_RecognizesIngredientsWithAndWithoutMarkers(t *testing.T) {
	tests := map[string]IngredientLine{
		"250 g Mehl":          {IngredientItem, "", "250 g Mehl"},
		"   250 g Mehl":       {IngredientItem, "", "250 g Mehl"},
		"- 250 g Mehl":        {IngredientItem, "- ", "250 g Mehl"},
		"  * Mehl":            {IngredientItem, "  * ", "Mehl"},
		"2. Mehl":             {IngredientItem, "2. ", "Mehl"},
		"- [x] Mehl":          {IngredientItem, "- [x] ", "Mehl"},
		"-250 g Mehl":         {IngredientItem, "- ", "250 g Mehl"},
		"  • 250 g Mehl":      {IngredientItem, "- ", "250 g Mehl"},
		"▢ Mehl":              {IngredientItem, "- ", "Mehl"},
		"1.5 kg Mehl":         {IngredientItem, "", "1.5 kg Mehl"},
		"1 [[Teig|Hefeteig]]": {IngredientItem, "", "1 [[Teig|Hefeteig]]"},
		"Für den Teig:":       {IngredientGroup, "", "Für den Teig:"},
		"**Teig**":            {IngredientGroup, "", "**Teig**"},
		"- **Teig:**":         {IngredientGroup, "", "**Teig:**"},
		"## Teig":             {OtherMarkdown, "", "## Teig"},
		"| Mehl | 250 g |":    {OtherMarkdown, "", "| Mehl | 250 g |"},
		"Mehl | 250 g":        {OtherMarkdown, "", "Mehl | 250 g"},
		"---":                 {OtherMarkdown, "", "---"},
		" \t":                 {Kind: BlankLine},
	}
	for text, want := range tests {
		if got := ParseIngredientLines(text); len(got) != 1 || got[0] != want {
			t.Errorf("ParseIngredientLines(%q) = %+v, want %+v", text, got, want)
		}
	}
}

func TestParseIngredientLines_TreatsIndentedLineAsNoteOnlyBelowListMarker(t *testing.T) {
	for text, want := range map[string]IngredientLineKind{
		"- Mehl\n  gesiebt":   IngredientNote,
		"- Mehl\n\n  gesiebt": IngredientNote,
		"- Mehl\n  - gesiebt": IngredientItem,
		"Mehl\n  Eier":        IngredientItem,
		"- Mehl\nEier\n  Öl":  IngredientItem,
	} {
		lines := ParseIngredientLines(text)
		if got := lines[len(lines)-1].Kind; got != want {
			t.Errorf("last line of %q has kind %d, want %d", text, got, want)
		}
	}
}

func TestCountIngredients_CountsOnlyIngredients(t *testing.T) {
	tests := map[string]int{
		"":                                  0,
		" \n ":                              0,
		"- 1 cup flour\n- 2 eggs\n- salt":   3,
		"* flour\n2 eggs\n3. salt":          3,
		"## Dough\n\n  - flour\n\t- eggs":   2,
		"- flour\r\n\r\n- eggs\r\n":         2,
		"Dough:\nflour\n½ cup milk\n---":    2,
		strings.Repeat("250 g flour\n", 20): 20,
	}
	for ingredients, want := range tests {
		if got := CountIngredients(ingredients); got != want {
			t.Errorf("CountIngredients(%q) = %d, want %d", ingredients, got, want)
		}
	}
}
