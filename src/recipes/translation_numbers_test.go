package recipes

import (
	"testing"
)

func TestFindMistakes_AcceptsOtherNotations(t *testing.T) {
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
		if mistakes := (Texts{IngredientsMD: original}).findMistakes(Texts{IngredientsMD: translated}); len(mistakes) > 0 {
			t.Errorf("%q -> %q: %v", original, translated, mistakes)
		}
	}
}

func TestFindMistakes_TellsWhereQuantitiesDiffer(t *testing.T) {
	for _, test := range []struct{ original, translated, want string }{
		{"Mix\n\nCream 113g butter and 60g sugar", "Mischen\nButter und 60g Zucker cremig rühren", "ingredients, line 2: missing numbers: 113"},
		{"1 pound beef", "450 g Rindfleisch", "ingredients, line 1: numbers that are not in the original: 450"},
		{"⅓ cup", "80 ml", "ingredients, line 1: missing numbers: ⅓; numbers that are not in the original: 80"},
		{"Rest for 5 minutes. Bake for 5 minutes.", "5 Minuten ruhen lassen. Backen.", "ingredients, line 1: missing numbers: 5"},
		{"2 eggs\n3 onions", "Eier und 3 Zwiebeln", "ingredients: missing numbers: 2"},
		{"2 eggs", " ", "ingredients: the text is missing"},
	} {
		mistakes := Texts{IngredientsMD: test.original}.findMistakes(Texts{IngredientsMD: test.translated})
		if len(mistakes) != 1 || mistakes[0].String() != test.want {
			t.Errorf("%q -> %q: expected %q, got %v", test.original, test.translated, test.want, mistakes)
		}
	}
}
