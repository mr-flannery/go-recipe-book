package recipes

import (
	"testing"

	"github.com/mr-flannery/go-recipe-book/src/domain"
)

var (
	toMetric   = Conversion{UnitSystems: UnitSystems{Metric: true}}
	toImperial = Conversion{UnitSystems: UnitSystems{Imperial: true}}
	toBoth     = Conversion{UnitSystems: UnitSystems{Metric: true, Imperial: true}}
)

func TestConversion_Apply_AddsOnlyChosenSystemsThatAuthorDoesNotUse(t *testing.T) {
	tests := map[string]struct{ metric, imperial, both string }{
		"2 cups flour":         {"2 cups (240 g) flour", "2 cups (8.5 oz) flour", "2 cups (240 g / 8.5 oz) flour"},
		"250 g Mehl":           {"250 g Mehl", "250 g (8.8 oz) Mehl", "250 g (8.8 oz) Mehl"},
		"1.5 lbs eggplant":     {"1.5 lbs (680 g) eggplant", "1.5 lbs eggplant", "1.5 lbs (680 g) eggplant"},
		"1 cup milk":           {"1 cup (240 ml) milk", "1 cup (8 fl oz) milk", "1 cup (240 ml / 8 fl oz) milk"},
		"1 TL Backpulver":      {"1 TL (4 g) Backpulver", "1 TL Backpulver", "1 TL (4 g) Backpulver"},
		"1/4 tsp black pepper": {"1/4 tsp black pepper", "1/4 tsp black pepper", "1/4 tsp black pepper"},
		"Bake at 350 °F.":      {"Bake at 350 °F (175 °C).", "Bake at 350 °F.", "Bake at 350 °F (175 °C)."},
	}
	for text, want := range tests {
		for _, conversion := range []struct {
			Conversion
			want string
		}{{Conversion{}, text}, {toMetric, want.metric}, {toImperial, want.imperial}, {toBoth, want.both}} {
			if got := conversion.Apply(text); got != conversion.want {
				t.Errorf("Apply(%q) to %+v = %q, want %q", text, conversion.UnitSystems, got, conversion.want)
			}
		}
	}
}

func TestConversion_Apply_ConvertsToBothSystems(t *testing.T) {
	tests := map[string]string{
		// Amounts
		"1½ cups sugar":             "1½ cups (300 g / 10.5 oz) sugar",
		"⅕ cup milk":                "⅕ cup (45 ml / 1.6 fl oz) milk",
		"1-1/2 cups milk":           "1-1/2 cups (350 ml / 12 fl oz) milk",
		"2-3 tbsp butter":           "2-3 tbsp (28–42 g / 1–1.5 oz) butter",
		"2 x 400 g Dosen Tomaten":   "2 x 400 g (2 x 14.1 oz) Dosen Tomaten",
		"500/600 g Mehl":            "500/600 g (1.1 / 1.3 lb) Mehl",
		"1.000 g Mehl":              "1.000 g (2.2 lb) Mehl",
		"1.500 kg Mehl":             "1.500 kg (3.3 lb) Mehl",
		"1,5 l Wasser":              "1,5 l (1.6 qt) Wasser",
		"2 heaped tbsp cocoa":       "2 heaped tbsp (11 g / 0.4 oz) cocoa",
		"1 T butter and 1 t butter": "1 T (14 g / 0.5 oz) butter and 1 t (5 g) butter",
		"5 pounds beef":             "5 pounds (2.27 kg) beef",
		"1 Pfund Hack":              "1 Pfund (1.1 lb) Hack",

		// Several quantities
		"1 cup (120 g) flour":           "1 cup (120 g / 4.2 oz) flour",
		"1 cup flour (120 g)":           "1 cup flour (120 g / 4.2 oz)",
		"5 tbsp (or 55g) cornstarch":    "5 tbsp (or 55g / 1.9 oz) cornstarch",
		"1 lb (450 g) beef":             "1 lb (450 g) beef",
		"2 cups (240 g / 8.5 oz) flour": "2 cups (240 g / 8.5 oz) flour",
		"1 (15 ounce) can beans":        "1 (15 ounce / 430 g) can beans",
		"300 g / 450g Mehl":             "300 g (10.6 oz) / 450g (15.9 oz) Mehl",
		"1 cup plus 2 tbsp flour":       "1 cup plus 2 tbsp (135 g / 4.8 oz) flour",
		"350g/12oz Mehl":                "350g/12oz Mehl",
		"26cm/28cm Springform":          "26cm (10 in)/28cm (11 in) Springform",
		"1 lb 8 oz beef":                "1 lb 8 oz (680 g) beef",
		"100 g butter and 2 cups sugar": "100 g (3.5 oz) butter and 2 cups (400 g / 14 oz) sugar",
		"85g milk, around 80F (27C)":    "85g (3 oz) milk, around 80F (27C)",
		"- 250 g Mehl\n- 1 cup milk\n":  "- 250 g (8.8 oz) Mehl\n- 1 cup (240 ml / 8 fl oz) milk\n",
		"1. Mix 2 cups of the flour.":   "1. Mix 2 cups (240 g / 8.5 oz) of the flour.",

		// Lengths and temperatures
		"a 9-inch pan":                  "a 9-inch (23 cm) pan",
		"12x16 inch piece of parchment": "12x16 inch (30 x 41 cm) piece of parchment",
		"(about 1/4 inch thick)":        "(about 1/4 inch / 6 mm thick)",
		"2 - 3 cm dick":                 "2 - 3 cm (0.8–1.2 in) dick",
		"175 - 180°C":                   "175 - 180°C (345–355 °F)",
		"180 Grad Celsius":              "180 Grad Celsius (355 °F)",
		"350°F/175°C":                   "350°F/175°C",
		"-18 °C":                        "-18 °C (0 °F)",

		// No quantities, or none that can be converted
		"2 Eier":                          "2 Eier",
		"1 Bund Petersilie":               "1 Bund Petersilie",
		"10 minutes":                      "10 minutes",
		"[[200 g Brot]]":                  "[[200 g Brot]]",
		"[Link](https://a.de/250 g)":      "[Link](https://a.de/250 g)",
		"https://a.de/250g":               "https://a.de/250g",
		"![](/recipes/3/image?size=20cm)": "![](/recipes/3/image?size=20cm)",
		"Ofen auf 200° vorheizen":         "Ofen auf 200° vorheizen",
	}
	for text, want := range tests {
		if got := toBoth.Apply(text); got != want {
			t.Errorf("Apply(%q) = %q, want %q", text, got, want)
		}
	}
}

func TestConversion_Apply_ReadsPlainDegreesAsCelsiusWhenOriginalIsGerman(t *testing.T) {
	conversion := Conversion{UnitSystems: UnitSystems{Imperial: true}, Language: domain.English, OriginalLanguage: domain.German}
	for text, want := range map[string]string{
		"Preheat to 200°":         "Preheat to 200° (390 °F)",
		"Bei 180 Grad backen":     "Bei 180 Grad (355 °F) backen",
		"Den Teig um 180° drehen": "Den Teig um 180° drehen",
		"45° schräg":              "45° schräg",
		"350° backen":             "350° backen",
	} {
		if got := conversion.Apply(text); got != want {
			t.Errorf("Apply(%q) = %q, want %q", text, got, want)
		}
	}
}

func TestConversion_Apply_WritesDecimalCommaWhenTextIsGerman(t *testing.T) {
	conversion := toBoth
	conversion.Language = domain.German
	if got, want := conversion.Apply("2 Tassen Mehl"), "2 Tassen (240 g / 8,5 oz) Mehl"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestFindGramsPerCup_RecognizesIngredientByLastWordOfName(t *testing.T) {
	tests := map[string]float64{
		"flour":                              120,
		"all-purpose flour, sifted":          120,
		"of the flour":                       120,
		"Dinkelmehl (Type 630)":              120,
		"Mandelmehl":                         96,
		"packed brown sugar":                 213,
		"confectioners’ sugar":               113,
		"butter softened":                    226,
		"Butter für die Form":                226,
		"(melted) butter":                    226,
		"Trockenhefe od. ein Würfel frische": 144,
		"sugar or honey":                     198,
		"Basmatireis":                        198,
		"rice vinegar":                       0,
		"sugar snap peas":                    0,
		"Buttermilch":                        0,
		"almond milk":                        0,
		"kosher salt (divided)":              0,
		"salt and pepper":                    0,
		"Butter/Ricotta":                     0,
		"":                                   0,
	}
	for text, want := range tests {
		if got, ok := findGramsPerCup(text); got != want || ok != (want > 0) {
			t.Errorf("findGramsPerCup(%q) = %v, %v, want %v", text, got, ok, want)
		}
	}
}

func TestIngredientWeights_ContainEveryCompoundEnding(t *testing.T) {
	for _, ending := range compoundEndings {
		if gramsPerCup[ending] == 0 {
			t.Errorf("no weight for %q", ending)
		}
	}
}
