package recipes

import (
	"cmp"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/mr-flannery/go-recipe-book/src/domain"
)

// Conversion adds the quantities in other units to a text: "2 cups flour" becomes
// "2 cups (240 g / 8.5 oz) flour". What the author has written is never changed.
type Conversion struct {
	UnitSystems
	// Language is the one of the text.
	Language domain.Language
	// OriginalLanguage decides if "200°" can be Celsius. A translation doesn't change the number.
	OriginalLanguage domain.Language
}

// measurement is a quantity that can be converted, like "1-2 cups".
type measurement struct {
	start, end int
	dimension  dimension
	system     unitSystem
	// values are in grams, milliliters, centimeters or degrees Celsius.
	values []float64
	// separator is between the values.
	separator string
	// count is the number in front of the value in "2 x 400 g".
	count string
}

const amountSeparator = `\s*(?:[-–—/x×]|bis|to|or|oder)\s*`

var (
	measurementPattern = regexp.MustCompile(`(?i)(` + amountNumber + `(?:` + amountSeparator + amountNumber + `){0,2})[\s-]*` + unitModifier + unitName)
	temperaturePattern = regexp.MustCompile(`(?i:(\d+)(?:\s*[°º]?\s*[CF]?\s*(?:[-–—]|bis|to)\s*(\d+))?\s*(?:[°º]|degrees\b|grad\b)(?:\s*(c|f|celsius|fahrenheit)\b)?)` +
		`|(\d{2,3})\s?([CF])\b`)
	wordEndPattern    = regexp.MustCompile(`[\p{L}\p{N}][.,]?$`)
	amountPartPattern = regexp.MustCompile(`(?i)` + amountNumber)
	// In these, numbers are not quantities, or a change would break them.
	protectedPattern = regexp.MustCompile("\\[\\[[^\\]]*\\]\\]|\\]\\([^)]*\\)|https?://\\S+|`[^`]*`|<[^>]*>")

	approximation = `(?:(?:or|oder|about|around|approx\.?|ca\.?|etwa|bzw\.?|=|~)\s*)*`
	// Between quantities that mean the same or are alternatives, like "1 cup (240 ml" and "1 lb / 450 g".
	alternativePattern = regexp.MustCompile(`(?i)^\s*(?:[(/|,]\s*` + approximation + `|(?:or|oder|bzw\.?|=)\s*)$`)
	// Like "1 cup flour (120 g)".
	laterAlternativePattern = regexp.MustCompile(`(?i)^[^()\d,;/.]*\(\s*` + approximation + `$`)
	additionPattern         = regexp.MustCompile(`(?i)^\s*(?:(?:plus|and|und|\+)\s*)?$`)
)

func (c Conversion) Apply(text string) string {
	if !c.Metric && !c.Imperial {
		return text
	}
	var out strings.Builder
	for line := range strings.Lines(text) {
		out.WriteString(c.applyToLine(line))
	}
	return out.String()
}

func (c Conversion) applyToLine(line string) string {
	return insertAdditions(line, c.additions(line))
}

func (c Conversion) additions(line string) []addition {
	if !c.Metric && !c.Imperial {
		return nil
	}
	var additions []addition
	for _, group := range groupMeasurements(line, c.findMeasurements(line)) {
		additions = append(additions, c.convertGroup(line, group)...)
	}
	return additions
}

func insertAdditions(line string, additions []addition) string {
	var out strings.Builder
	written := 0
	for _, addition := range additions {
		out.WriteString(line[written:addition.position] + addition.text)
		written = addition.position
	}
	return out.String() + line[written:]
}

func (c Conversion) findMeasurements(line string) []measurement {
	protected := protectedPattern.FindAllStringIndex(line, -1)
	var found []measurement
	add := func(m measurement, ok bool) {
		overlaps := func(start, end int) bool { return m.start < end && start < m.end }
		if !ok || slices.ContainsFunc(protected, func(span []int) bool { return overlaps(span[0], span[1]) }) ||
			slices.ContainsFunc(found, func(other measurement) bool { return overlaps(other.start, other.end) }) {
			return
		}
		found = append(found, m)
	}
	// Temperatures come first, because "27C" could also be cups.
	for _, match := range temperaturePattern.FindAllStringSubmatchIndex(line, -1) {
		add(c.newTemperature(line, match))
	}
	for _, match := range measurementPattern.FindAllStringSubmatchIndex(line, -1) {
		add(newMeasurement(line, match))
	}
	slices.SortFunc(found, func(a, b measurement) int { return cmp.Compare(a.start, b.start) })
	return found
}

func (c Conversion) newTemperature(line string, match []int) (measurement, bool) {
	group := func(i int) string {
		if match[2*i] < 0 {
			return ""
		}
		return line[match[2*i]:match[2*i+1]]
	}
	before := line[:match[0]]
	m := measurement{start: match[0], end: match[1], dimension: temperature, separator: "–"}
	for _, text := range []string{group(1), group(2), group(4)} {
		if value, err := strconv.ParseFloat(text, 64); err == nil {
			m.values = append(m.values, value)
		}
	}
	if withoutMinus := strings.TrimRight(before, "-−"); withoutMinus != before && len(m.values) == 1 {
		m.values[0] = -m.values[0]
	}
	switch scale := strings.ToLower(group(3) + group(5)); {
	case strings.HasPrefix(scale, "f"):
		m.system = imperial
		for i, value := range m.values {
			m.values[i] = (value - 32) * 5 / 9
		}
	case strings.HasPrefix(scale, "c"):
		m.system = metric
	default:
		// Below 100, and after "um", it is more likely an angle.
		isCelsius := c.OriginalLanguage == domain.German && m.values[0] >= 100 && m.values[0] <= 300 && !strings.HasSuffix(before, "um ")
		if !isCelsius {
			return measurement{}, false
		}
		m.system = metric
	}
	return m, true
}

func newMeasurement(line string, match []int) (measurement, bool) {
	unit, ok := findUnit(line[match[4]:match[5]])
	if !ok || unit.dimension == noDimension || isPartOfWord(line, match[0]) {
		return measurement{}, false
	}
	amount := line[match[2]:match[3]]
	m := measurement{
		start: match[2] + len(amount) - len(strings.TrimLeft(amount, " \t")), end: match[1],
		dimension: unit.dimension, system: unit.system,
	}
	if m.values, m.separator, ok = parseAmounts(amount, unit); !ok {
		return measurement{}, false
	}
	if m.separator == "x" && unit.dimension != length {
		if len(m.values) != 2 {
			return measurement{}, false
		}
		m.count = strconv.FormatFloat(m.values[0], 'f', -1, 64)
		m.values = m.values[1:]
	}
	for i := range m.values {
		m.values[i] *= unit.size
	}
	return m, true
}

func isPartOfWord(line string, start int) bool {
	return start > 0 && wordEndPattern.MatchString(line[:start])
}

func parseAmounts(amount string, unit unit) (values []float64, separator string, ok bool) {
	parts := amountPartPattern.FindAllStringIndex(amount, -1)
	for i, part := range parts {
		if i > 0 {
			switch strings.TrimSpace(amount[parts[i-1][1]:part[0]]) {
			case "x", "X", "×":
				separator = "x"
			case "/":
				separator = "/"
			default:
				separator = "–"
			}
		}
		text := strings.ReplaceAll(strings.TrimSpace(amount[part[0]:part[1]]), "⁄", "/")
		partValues := parseNumber(text, unit)
		if len(partValues) == 0 {
			return nil, "", false
		}
		if len(partValues) > 1 {
			separator = "/"
		}
		values = append(values, partValues...)
	}
	// "1-1/2 cups" is another way to write "1 1/2 cups".
	if len(values) == 2 && separator == "–" && values[0] >= 1 && values[1] < 1 {
		return []float64{values[0] + values[1]}, "", true
	}
	return values, separator, len(values) > 0
}

// parseNumber returns two values for alternatives like "500/600", and none if it can't read the number.
func parseNumber(text string, unit unit) []float64 {
	parse := func(digits string) float64 {
		value, _ := strconv.ParseFloat(digits, 64)
		return value
	}
	match := numberPattern.FindStringSubmatch(text)
	if match == nil || match[0] != text {
		return nil
	}
	switch {
	case match[3] != "":
		numerator, denominator := parse(match[2]), parse(match[3])
		if numerator < denominator && denominator <= 16 {
			return []float64{parse(match[1]) + numerator/denominator}
		}
		if match[1] != "" {
			return nil
		}
		return []float64{numerator, denominator}
	case match[5] != "":
		return []float64{parse(match[4]) + fractions[match[5]]}
	// "1.500 g" are 1500 g, but "1.500 kg" are 1.5 kg.
	case thousandsPattern.MatchString(text) && unit.system == metric && unit.size <= 1:
		return []float64{parse(strings.NewReplacer(".", "", ",", "").Replace(text))}
	case strings.Count(text, ".")+strings.Count(text, ",") > 1:
		return nil
	}
	return []float64{parse(strings.ReplaceAll(text, ",", "."))}
}

type measurementGroup struct {
	measurements []measurement
	// isSum is true for "1 cup plus 2 tbsp".
	isSum bool
}

func groupMeasurements(line string, measurements []measurement) []measurementGroup {
	var groups []measurementGroup
	for i, m := range measurements {
		if i > 0 {
			previous := measurements[i-1]
			group := &groups[len(groups)-1]
			between := line[previous.end:m.start]
			isAddition := additionPattern.MatchString(between)
			after := strings.TrimSpace(line[m.end:])
			isAlternative := alternativePattern.MatchString(between) ||
				laterAlternativePattern.MatchString(between) && (after == "" || strings.ContainsAny(after[:1], ")/,"))
			if areComparable(previous, m) && (isAddition || isAlternative) {
				group.isSum = isAddition && (group.isSum || len(group.measurements) == 1)
				group.measurements = append(group.measurements, m)
				continue
			}
		}
		groups = append(groups, measurementGroup{measurements: []measurement{m}})
	}
	return groups
}

func areComparable(a, b measurement) bool {
	isAmount := func(m measurement) bool { return m.dimension == weight || m.dimension == volume }
	return a.dimension == b.dimension || isAmount(a) && isAmount(b)
}

type addition struct {
	position int
	text     string
}

func (c Conversion) convertGroup(line string, group measurementGroup) []addition {
	members := group.measurements
	last := members[len(members)-1]
	if gramsPerCup, ok := findGramsPerCup(line[last.end:]); ok {
		for i, m := range members {
			if m.dimension == volume {
				members[i] = m.toWeight(gramsPerCup)
			}
		}
	}

	hasSystem := func(system unitSystem) bool {
		return slices.ContainsFunc(members, func(m measurement) bool { return m.system == system })
	}
	var targets []unitSystem
	if c.Metric && !hasSystem(metric) {
		targets = append(targets, metric)
	}
	if c.Imperial && !hasSystem(imperial) {
		targets = append(targets, imperial)
	}

	if group.isSum {
		if sum, ok := addUp(members); ok {
			members = []measurement{sum}
		}
	} else if hasSystem(noSystem) && (hasSystem(metric) || hasSystem(imperial)) {
		// The author has already converted it, which is more precise than the cups.
		members = slices.DeleteFunc(slices.Clone(members), func(m measurement) bool { return m.system == noSystem })
	}

	var additions []addition
	for _, m := range members {
		var converted []string
		for _, target := range targets {
			if text := c.format(m, target); text != "" {
				converted = append(converted, text)
			}
		}
		if len(converted) == 0 {
			continue
		}
		text := strings.Join(converted, " / ")
		if strings.Count(line[:m.end], "(") > strings.Count(line[:m.end], ")") {
			text = " / " + text
		} else {
			text = " (" + text + ")"
		}
		additions = append(additions, addition{m.end, text})
	}
	return additions
}

func (m measurement) toWeight(gramsPerCup float64) measurement {
	m.dimension = weight
	m.values = slices.Clone(m.values)
	for i := range m.values {
		m.values[i] *= gramsPerCup / millilitersPerCup
	}
	return m
}

func addUp(members []measurement) (measurement, bool) {
	sum := members[len(members)-1]
	sum.values = []float64{0}
	for _, m := range members {
		if len(m.values) != 1 || m.count != "" || m.dimension != sum.dimension {
			return measurement{}, false
		}
		sum.values[0] += m.values[0]
	}
	return sum, true
}

// format returns an empty text if the quantity is too small to be measured.
func (c Conversion) format(m measurement, target unitSystem) string {
	largest := slices.Max(m.values)
	var symbol string
	var convert func(value float64) float64
	divideBy := func(size float64, round func(float64) float64) func(float64) float64 {
		return func(value float64) float64 { return round(value / size) }
	}

	switch {
	case m.dimension == temperature && target == metric:
		symbol, convert = "°C", roundTemperature
	case m.dimension == temperature:
		symbol, convert = "°F", func(celsius float64) float64 { return roundTemperature(celsius*9/5 + 32) }

	case m.dimension == length && target == metric && largest < 1:
		symbol, convert = "mm", divideBy(0.1, math.Round)
	case m.dimension == length && target == metric:
		symbol, convert = "cm", roundLength
	case m.dimension == length:
		symbol, convert = "in", divideBy(centimetersPerInch, roundLength)

	case target == metric && (m.dimension == weight && largest < 1 || m.dimension == volume && largest < 4):
		return ""
	case target == metric && largest >= largeUnitSize:
		symbol, convert = map[dimension]string{weight: "kg", volume: "l"}[m.dimension], divideBy(largeUnitSize, roundTo(0.01))
	case target == metric:
		symbol, convert = map[dimension]string{weight: "g", volume: "ml"}[m.dimension], roundWeight
		if m.dimension == volume {
			convert = roundVolume
		}

	case m.dimension == weight && largest < gramsPerOunce/4 || m.dimension == volume && largest < millilitersPerFluidOz/4:
		return ""
	case m.dimension == weight && largest < gramsPerPound:
		symbol, convert = "oz", divideBy(gramsPerOunce, roundTo(0.1))
	case m.dimension == weight:
		symbol, convert = "lb", divideBy(gramsPerPound, roundTo(0.1))
	case largest < millilitersPerQuart:
		symbol, convert = "fl oz", divideBy(millilitersPerFluidOz, roundTo(0.1))
	default:
		symbol, convert = "qt", divideBy(millilitersPerQuart, roundTo(0.1))
	}

	var numbers []string
	for _, value := range m.values {
		numbers = append(numbers, c.formatNumber(convert(value)))
	}
	separator := m.separator
	if separator == "x" || separator == "/" {
		separator = " " + separator + " "
	} else {
		numbers = slices.Compact(numbers)
	}
	text := strings.Join(numbers, separator) + " " + symbol
	if m.count != "" {
		text = m.count + " x " + text
	}
	return text
}

func (c Conversion) formatNumber(value float64) string {
	// Two digits are the most that is needed. They also hide the inaccuracy of floating point numbers.
	text := strings.TrimRight(strings.TrimRight(strconv.FormatFloat(value, 'f', 2, 64), "0"), ".")
	if text == "-0" {
		text = "0"
	}
	if c.Language == domain.German {
		text = strings.ReplaceAll(text, ".", ",")
	}
	return text
}

func roundTo(step float64) func(float64) float64 {
	return func(value float64) float64 { return math.Round(value/step) * step }
}

func roundWeight(grams float64) float64 {
	switch {
	case grams >= 250:
		return roundTo(10)(grams)
	case grams >= 50:
		return roundTo(5)(grams)
	}
	return math.Round(grams)
}

func roundVolume(milliliters float64) float64 {
	switch {
	case milliliters >= 100:
		return roundTo(10)(milliliters)
	case milliliters >= 10:
		return roundTo(5)(milliliters)
	}
	return math.Round(milliliters)
}

// roundTemperature keeps to steps that an oven has.
func roundTemperature(degrees float64) float64 {
	if degrees >= 100 {
		return roundTo(5)(degrees)
	}
	return math.Round(degrees)
}

func roundLength(value float64) float64 {
	if value >= 5 {
		return math.Round(value)
	}
	return roundTo(0.1)(value)
}
