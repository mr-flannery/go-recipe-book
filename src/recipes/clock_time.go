package recipes

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

type dayHalf int

const (
	unknownHalf dayHalf = iota
	morningHalf
	eveningHalf
)

// clockTime is a time of day in a text, like "5 pm", "17 Uhr" or "halb acht".
type clockTime struct {
	start, end int
	// minutes counts from 0:00 or 12:00.
	minutes int
	half    dayHalf
}

func (c clockTime) isSameAs(other clockTime) bool {
	return c.minutes == other.minutes && (c.half == other.half || c.half == unknownHalf || other.half == unknownHalf)
}

const (
	hourPattern   = `(\d{1,2}|one|two|three|four|five|six|seven|eight|nine|ten|eleven|twelve|eins?|zwei|drei|vier|fünf|sechs|sieben|acht|neun|zehn|elf|zwölf)`
	minutePattern = `(?:[:.](\d{2}))?`
	rangePattern  = `(?:\b(\d{1,2})` + minutePattern + `\s*(?:-|–|to|and|bis|und)\s*)?\b`
	endPattern    = `([^\p{L}\d]|$)`
)

var hourWords = map[string]int{
	"one": 1, "two": 2, "three": 3, "four": 4, "five": 5, "six": 6, "seven": 7, "eight": 8, "nine": 9, "ten": 10, "eleven": 11, "twelve": 12,
	"ein": 1, "eins": 1, "zwei": 2, "drei": 3, "vier": 4, "fünf": 5, "sechs": 6, "sieben": 7, "acht": 8, "neun": 9, "zehn": 10, "elf": 11, "zwölf": 12,
}

// Groups of rangedTimes: hour and minute of the start of a range, hour, minute, half of the day, end.
var rangedTimes = []struct {
	pattern *regexp.Regexp
	// isExact is true if a time without half of the day is one of the 24-hour clock.
	isExact bool
}{
	{regexp.MustCompile(`(?i)` + rangePattern + hourPattern + minutePattern + `\s*(a\.?m\b\.?|p\.?m\b\.?)` + endPattern), false},
	{regexp.MustCompile(`(?i)` + rangePattern + hourPattern + minutePattern + `\s*o['’]clock(?:\s+(?:in\s+the\s+|at\s+)(morning|afternoon|evening|night))?` + endPattern), false},
	{regexp.MustCompile(`(?i)` + rangePattern + hourPattern + minutePattern + `\s*Uhr(?:\s+(morgens|früh|vormittags|mittags|nachmittags|abends|nachts))?` + endPattern), true},
	{regexp.MustCompile(`()()\b(\d{1,2}):(\d{2})()` + endPattern), false},
}

// relativeTimes contain the hour and add the offset in minutes to it.
var relativeTimes = []struct {
	pattern *regexp.Regexp
	offset  int
}{
	{regexp.MustCompile(`(?i)\bhalf\s+past\s+` + hourPattern + endPattern), 30},
	{regexp.MustCompile(`(?i)\bquarter\s+past\s+` + hourPattern + endPattern), 15},
	{regexp.MustCompile(`(?i)\bquarter\s+to\s+` + hourPattern + endPattern), -15},
	{regexp.MustCompile(`(?i)\bviertel\s+nach\s+` + hourPattern + endPattern), 15},
	{regexp.MustCompile(`(?i)\bviertel\s+vor\s+` + hourPattern + endPattern), -15},
	{regexp.MustCompile(`(?i)\bhalb\s+` + hourPattern + endPattern), -30},
	{regexp.MustCompile(`(?i)\bdrei\s?viertel\s+` + hourPattern + endPattern), -15},
	{regexp.MustCompile(`(?i)\bviertel\s+` + hourPattern + endPattern), -45},
}

var namedTimes = []struct {
	pattern *regexp.Regexp
	half    dayHalf
}{
	{regexp.MustCompile(`(?i)\b(noon|midday|mittags?)` + endPattern), eveningHalf},
	{regexp.MustCompile(`(?i)\b(midnight|mitternachts?)` + endPattern), morningHalf},
}

func parseHour(text string) int {
	if hour, ok := hourWords[strings.ToLower(text)]; ok {
		return hour
	}
	hour, _ := strconv.Atoi(text)
	return hour
}

func newClockTime(start, end int, hourText, minuteText, halfText string, isExact bool) (clockTime, bool) {
	hour := parseHour(hourText)
	minute, _ := strconv.Atoi(minuteText)
	if hour > 24 || minute > 59 {
		return clockTime{}, false
	}
	c := clockTime{start: start, end: end, minutes: hour%12*60 + minute}
	switch half := strings.ToLower(halfText); {
	case hour == 0 || hour == 24:
		c.half = morningHalf
	case hour > 12:
		c.half = eveningHalf
	case half == "nachts" || half == "night":
		c.half = morningHalf
		if hour != 12 && hour > 6 {
			c.half = eveningHalf
		}
	case half == "morning" || half == "morgens" || half == "früh" || half == "vormittags" || strings.HasPrefix(half, "a") && half != "abends" && half != "afternoon":
		c.half = morningHalf
	case half != "":
		c.half = eveningHalf
	case isExact && hour == 12:
		c.half = eveningHalf
	case isExact:
		c.half = morningHalf
	}
	return c, true
}

func findClockTimes(text string) []clockTime {
	var times []clockTime
	// add keeps the length of the text, so that all positions stay valid.
	add := func(c clockTime) {
		times = append(times, c)
		text = blank(text, c)
	}
	group := func(match []int, i int) string {
		if match[2*i] < 0 {
			return ""
		}
		return text[match[2*i]:match[2*i+1]]
	}
	for _, relative := range relativeTimes {
		for _, match := range relative.pattern.FindAllStringSubmatchIndex(text, -1) {
			if hour := parseHour(group(match, 1)); hour <= 24 {
				add(clockTime{start: match[0], end: match[3], minutes: (hour%12*60 + relative.offset + 720) % 720})
			}
		}
	}
	for _, ranged := range rangedTimes {
		for _, match := range ranged.pattern.FindAllStringSubmatchIndex(text, -1) {
			c, ok := newClockTime(match[6], match[12], group(match, 3), group(match, 4), group(match, 5), ranged.isExact)
			if !ok {
				continue
			}
			if match[2] >= 0 && match[2] < match[3] {
				rangeEnd := max(match[3], match[5])
				if from, ok := newClockTime(match[2], rangeEnd, group(match, 1), group(match, 2), group(match, 5), ranged.isExact); ok {
					add(from)
				}
			}
			add(c)
		}
	}
	for _, named := range namedTimes {
		for _, match := range named.pattern.FindAllStringSubmatchIndex(text, -1) {
			add(clockTime{start: match[2], end: match[3], half: named.half})
		}
	}
	return times
}

func blank(text string, times ...clockTime) string {
	for _, c := range times {
		text = text[:c.start] + strings.Repeat("_", c.end-c.start) + text[c.end:]
	}
	return text
}

// compareClockTimes returns the texts without their times of day, and the times that differ. If
// only one of the texts has more times, these stay in it, because they may be something else:
// "3 am Rand" is not a time.
func compareClockTimes(original, translated string) (restOfOriginal, restOfTranslated string, missing, added []string) {
	unmatched := findClockTimes(original)
	var surplus []clockTime
	restOfOriginal, restOfTranslated = original, translated
	for _, c := range findClockTimes(translated) {
		i := slices.IndexFunc(unmatched, c.isSameAs)
		if i < 0 {
			surplus = append(surplus, c)
			continue
		}
		restOfOriginal, restOfTranslated = blank(restOfOriginal, unmatched[i]), blank(restOfTranslated, c)
		unmatched = slices.Delete(unmatched, i, i+1)
	}
	if len(unmatched) == 0 || len(surplus) == 0 {
		return restOfOriginal, restOfTranslated, nil, nil
	}
	for _, c := range unmatched {
		missing = append(missing, original[c.start:c.end])
	}
	for _, c := range surplus {
		added = append(added, translated[c.start:c.end])
	}
	return blank(restOfOriginal, unmatched...), blank(restOfTranslated, surplus...), missing, added
}
