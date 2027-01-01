package recipes

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var (
	listNumberPattern = regexp.MustCompile(`(?m)^\s*\d+[.)]\s`)
	numberPattern     = regexp.MustCompile(`(?:(\d+)[ \x{A0}\x{202F}]+)?(\d+)/(\d+)|(\d+)?[ \x{A0}\x{202F}]*([½⅓⅔¼¾⅕⅖⅗⅘⅙⅚⅛⅜⅝⅞])|\d+(?:[.,]\d+)*`)
	thousandsPattern  = regexp.MustCompile(`^[1-9]\d{0,2}([.,]\d{3})+$`)

	fractions = map[string]float64{"½": 1. / 2, "⅓": 1. / 3, "⅔": 2. / 3, "¼": 1. / 4, "¾": 3. / 4, "⅕": 1. / 5, "⅖": 2. / 5, "⅗": 3. / 5, "⅘": 4. / 5, "⅙": 1. / 6, "⅚": 5. / 6, "⅛": 1. / 8, "⅜": 3. / 8, "⅝": 5. / 8, "⅞": 7. / 8}

	// A word can replace a number in a translation, like "Hälfte" for "½".
	numberWords = map[string]*regexp.Regexp{
		formatNumber(1. / 4): numberWord(`quarters?|fourths?`, `viertel`),
		formatNumber(1. / 3): numberWord(`thirds?`, `drittel`),
		formatNumber(1. / 2): numberWord(`half|halves|halved?`, `halb|hälfte`),
		formatNumber(1.5):    numberWord(`one and a half`, `anderthalb|eineinhalb`),
		"2":                  numberWord(`two|twice|second|double|both|couple`, `zwei|doppel|beide|paar`),
		"3":                  numberWord(`three|third|thrice`, `drei|dritte`),
		"4":                  numberWord(`four|fourth`, `vier`),
		"5":                  numberWord(`five|fifth`, `fünf`),
		"6":                  numberWord(`six|sixth`, `sechs`),
		"7":                  numberWord(`seven|seventh`, `sieb`),
		"8":                  numberWord(`eight|eighth`, `acht`),
		"9":                  numberWord(`nine|ninth`, `neun`),
		"10":                 numberWord(`ten|tenth`, `zehn`),
		"11":                 numberWord(`eleven`, `elf`),
		"12":                 numberWord(`twelve|dozen`, `zwölf|dutzend`),
	}
)

// numberWord matches German words by their beginning, because they are inflected.
func numberWord(english, german string) *regexp.Regexp {
	return regexp.MustCompile(`(?i)\b(?:(?:` + english + `)\b|` + german + `)`)
}

func formatNumber(value float64) string {
	return strconv.FormatFloat(value, 'g', 4, 64)
}

type numberCount struct {
	count int
	// notation is how the text writes the number.
	notation string
}

// countNumbers ignores the notation, so "1½", "1 1/2", "1.5" and "1,5" are the same number.
func countNumbers(text string) map[string]numberCount {
	counts := map[string]numberCount{}
	for _, match := range numberPattern.FindAllStringSubmatch(text, -1) {
		number := normalizeNumber(match)
		counts[number] = numberCount{count: counts[number].count + 1, notation: strings.TrimSpace(match[0])}
	}
	return counts
}

func normalizeNumber(match []string) string {
	number := match[0]
	parse := func(digits string) float64 {
		value, _ := strconv.ParseFloat(digits, 64)
		return value
	}
	switch {
	case match[3] != "":
		if denominator := parse(match[3]); denominator != 0 {
			return formatNumber(parse(match[1]) + parse(match[2])/denominator)
		}
		return number
	case match[5] != "":
		return formatNumber(parse(match[4]) + fractions[match[5]])
	case thousandsPattern.MatchString(number):
		return strings.NewReplacer(".", "", ",", "").Replace(number)
	}
	number = strings.ReplaceAll(number, ",", ".")
	if value, err := strconv.ParseFloat(number, 64); err == nil && strings.Contains(number, ".") {
		return strconv.FormatFloat(value, 'f', -1, 64)
	}
	return number
}

// compareNumbers finds quantities that were dropped, changed or converted. Times of day may be
// written differently.
func compareNumbers(original, translated string) (missing, added []string) {
	original, translated = listNumberPattern.ReplaceAllString(original, ""), listNumberPattern.ReplaceAllString(translated, "")
	original, translated, missing, added = compareClockTimes(original, translated)
	return append(missing, surplusNumbers(original, translated)...), append(added, surplusNumbers(translated, original)...)
}

func surplusNumbers(text, reference string) []string {
	expected := countNumbers(reference)
	var surplus []string
	for number, found := range countNumbers(text) {
		// "1" often becomes an article, or the other way round.
		if number == "1" {
			continue
		}
		available := expected[number].count
		if word, ok := numberWords[number]; ok {
			available += len(word.FindAllString(reference, -1))
		}
		if found.count > available {
			surplus = append(surplus, found.notation)
		}
	}
	slices.Sort(surplus)
	return surplus
}
