package recipes

import (
	"slices"
	"testing"
)

func TestCompareNumbers_AcceptsTimesOfDayInOtherNotations(t *testing.T) {
	for _, pair := range [][2]string{
		{"Take it out at 5 pm.", "Um 17 Uhr herausnehmen."},
		{"Take it out at 5 p.m. and salt it", "Um 17 Uhr herausnehmen und salzen"},
		{"Start at 5 pm", "Um 5 Uhr nachmittags anfangen"},
		{"Start at 5 pm", "Um fünf Uhr nachmittags anfangen"},
		{"Start at 7 am", "Um 7 Uhr anfangen"},
		{"3. Rest for 20 minutes and serve at half past 7.", "3. 20 Minuten ruhen lassen und um halb acht servieren."},
		{"Serve at 7:30 pm", "Um 19:30 Uhr servieren"},
		{"Serve at 7:30 pm", "Um 19.30 Uhr servieren"},
		{"Serve at 7:30", "Um halb 8 servieren"},
		{"Serve at quarter past 7", "Um Viertel nach sieben servieren"},
		{"Serve at quarter past 7", "Um viertel acht servieren"},
		{"Serve at quarter to 8", "Um Viertel vor 8 servieren"},
		{"Serve at half past 12", "Um halb eins servieren"},
		{"Serve at 8 o'clock", "Um 20 Uhr servieren"},
		{"Serve at 8 o'clock in the evening", "Um 8 Uhr abends servieren"},
		{"Come between 5 and 6 pm", "Zwischen 17 und 18 Uhr kommen"},
		{"Open 5-6 pm", "17–18 Uhr geöffnet"},
		{"Open 5 pm–6 pm", "17 Uhr–18 Uhr geöffnet"},
		{"Serve at 12 pm", "Um 12 Uhr servieren"},
		{"Serve at noon", "Um 12 Uhr servieren"},
		{"Start at 12 am", "Um 0 Uhr anfangen"},
		{"Start at 12 pm", "Mittags anfangen"},
		{"Cut 3 at the edge", "3 am Rand schneiden"},
		{"Serve 4 for lunch", "4 zu Mittag servieren"},
		{"Mix 80:20", "80:20 mischen"},
	} {
		for _, texts := range [][2]string{pair, {pair[1], pair[0]}} {
			if missing, added := compareNumbers(texts[0], texts[1]); len(missing)+len(added) > 0 {
				t.Errorf("%q -> %q: missing %q, added %q", texts[0], texts[1], missing, added)
			}
		}
	}
}

func TestCompareNumbers_FindsWrongTimesOfDayAndConvertedDurations(t *testing.T) {
	for _, test := range []struct {
		original, translated string
		missing, added       []string
	}{
		{"Start at 5 pm", "Um 5 Uhr anfangen", []string{"5 pm"}, []string{"5 Uhr"}},
		{"Start at 5 pm", "Um 18 Uhr anfangen", []string{"5 pm"}, []string{"18 Uhr"}},
		{"Serve at half past 7", "Um halb sieben servieren", []string{"half past 7"}, []string{"halb sieben"}},
		{"Start at 5 pm", "Anfangen", []string{"5"}, nil},
		{"Bake for 90 minutes", "1:30 Stunden backen", []string{"90"}, []string{"30"}},
		{"Bake for 5 to 8 minutes at 5 pm", "Um 17 Uhr 5 Minuten backen", []string{"8"}, nil},
	} {
		missing, added := compareNumbers(test.original, test.translated)
		if !slices.Equal(missing, test.missing) || !slices.Equal(added, test.added) {
			t.Errorf("%q -> %q: missing %q, added %q", test.original, test.translated, missing, added)
		}
	}
}
