package recipes

import (
	"strings"
	"testing"
)

func TestCheckNumbers_AcceptsOtherNotations(t *testing.T) {
	for original, translated := range map[string]string{
		"1½ cups":                        "1 1/2 Tassen",
		"4 ½ c, 0.45g":                   "4,5 Tassen, 0,45g",
		"1,000 ml":                       "1.000 ml",
		"1000 ml":                        "1.000 ml",
		"about ½ of the broth":           "etwa die Hälfte der Brühe",
		"Add two eggs, fold twice":       "2 Eier dazugeben, 2 Mal falten",
		"Add 1 egg":                      "Ein Ei dazugeben",
		"1. Mix\n2. Bake at 350F (180C)": "1. Mischen\n2. Bei 350F (180C) backen",
		"- @ingredient{flour|2 tbsp}":    "- @ingredient{Mehl|2 EL}",
	} {
		if err := checkNumbers(original, translated); err != nil {
			t.Errorf("%q -> %q: %v", original, translated, err)
		}
	}
}

func TestCheckNumbers_ReturnsErrorWhenQuantitiesDiffer(t *testing.T) {
	for _, test := range []struct{ original, translated, want string }{
		{"Cream 113g butter and 60g sugar", "Butter und 60g Zucker cremig rühren", "missing: 113, added: none"},
		{"1 pound beef", "450 g Rindfleisch", "missing: none, added: 450"},
		{"12-inch pan", "30-cm-Pfanne", "missing: 12, added: 30"},
		{"Rest for 5 minutes. Bake for 5 minutes.", "5 Minuten ruhen lassen. Backen.", "missing: 5"},
	} {
		if err := checkNumbers(test.original, test.translated); err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%q -> %q: expected %q, got %v", test.original, test.translated, test.want, err)
		}
	}
}
