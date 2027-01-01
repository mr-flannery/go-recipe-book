package recipes

import (
	"maps"
	"math"
	"regexp"
	"slices"
	"strings"
)

var (
	trailingMultiplierPattern = regexp.MustCompile(`(?i)\s?(?:x|\+)$`)
	// Like "(15 ounce) can beans".
	packageSizePattern = regexp.MustCompile(`^\(([^)]*\d[^)]*)\)\s+(\p{L}+)`)
	alternativePrefix  = regexp.MustCompile(`(?i)^\s*(?:(?:or|oder|about|around|approximately|approx\.?|ca\.?|etwa|bzw\.?|=|~)\s*)*`)
)

// quantityText returns what is shown behind a mention of the ingredient, like "1 cup / 120 g". It
// is empty if there is nothing to show.
func (c Conversion) quantityText(ingredient inlineIngredient, share float64, part string) string {
	if ingredient.Quantity == "" {
		return ""
	}
	quantity := trailingMultiplierPattern.ReplaceAllString(strings.TrimSpace(ingredient.Quantity), "")
	unit, _ := findUnit(ingredient.Unit)
	values, _, ok := parseAmounts(ingredient.Amount, unit)

	if ingredient.Unit == "" {
		if size := packageSizePattern.FindStringSubmatch(ingredient.Name); size != nil && isUnit(size[2]) {
			if share == 1 {
				return quantity + " " + size[2] + ", " + size[1]
			}
			part = size[2]
		}
		isSingle := ok && len(values) == 1 && values[0] == 1
		if isSingle && part == "" {
			return ""
		}
	}
	if share != 1 {
		scaled, ok := c.scaleAmount(ingredient.Amount, unit, share)
		if !ok {
			return ""
		}
		quantity = strings.Replace(quantity, ingredient.Amount, scaled, 1)
		if scaledValues, _, ok := parseAmounts(scaled, unit); ok && slices.Max(scaledValues) <= 1 {
			quantity, part = withSingularUnit(quantity, ingredient.Unit), singularUnit(part)
		}
	}
	if ingredient.Unit == "" {
		return strings.TrimSpace(quantity + " " + part)
	}
	return c.withAlternatives(quantity, ingredient.Name, share)
}

// withAlternatives adds the same quantity in other units, whether it is from the author or converted.
func (c Conversion) withAlternatives(quantity, name string, share float64) string {
	if alternative := parenthesesPattern.FindString(name); alternative != "" && strings.HasPrefix(name, alternative) && share != 1 {
		name = c.scaleMeasurements(alternative, share) + strings.TrimPrefix(name, alternative)
	}
	converted := strings.TrimSpace(strings.TrimPrefix(c.applyToLine(quantity+" "+name), quantity))
	alternative := parenthesesPattern.FindString(converted)
	if alternative == "" || !strings.HasPrefix(converted, alternative) || len(c.findMeasurements(alternative)) == 0 {
		return quantity
	}
	return quantity + " / " + alternativePrefix.ReplaceAllString(strings.Trim(alternative, "()"), "")
}

func (c Conversion) scaleMeasurements(text string, share float64) string {
	return measurementPattern.ReplaceAllStringFunc(text, func(measurement string) string {
		match := measurementPattern.FindStringSubmatch(measurement)
		unit, _ := findUnit(match[2])
		scaled, ok := c.scaleAmount(strings.TrimSpace(match[1]), unit, share)
		if !ok {
			return ""
		}
		return strings.Replace(measurement, strings.TrimSpace(match[1]), scaled, 1)
	})
}

func (c Conversion) scaleAmount(amount string, unit unit, share float64) (string, bool) {
	values, separator, ok := parseAmounts(amount, unit)
	if !ok {
		return "", false
	}
	var numbers []string
	for i, value := range values {
		// "2 x 400 g" are two packages.
		if separator != "x" || i == 0 {
			value *= share
		}
		numbers = append(numbers, c.formatScaled(value, unit))
	}
	if separator == "x" || separator == "/" {
		separator = " " + separator + " "
	}
	return strings.Join(numbers, separator), true
}

func (c Conversion) formatScaled(value float64, unit unit) string {
	if unit.system == metric {
		switch {
		case unit.size >= largeUnitSize:
			return c.formatNumber(value)
		case value >= 10:
			return c.formatNumber(math.Round(value))
		}
		return c.formatNumber(roundTo(0.1)(value))
	}
	whole, rest := math.Modf(value + 0.005)
	rest -= 0.005
	if math.Abs(rest) < 0.01 {
		return c.formatNumber(whole)
	}
	for _, symbol := range slices.Sorted(maps.Keys(fractions)) {
		if math.Abs(rest-fractions[symbol]) < 0.01 {
			if whole == 0 {
				return symbol
			}
			return c.formatNumber(whole) + symbol
		}
	}
	return c.formatNumber(roundTo(0.1)(value))
}

func singularUnit(unit string) string {
	for _, ending := range []string{"s", "n"} {
		if singular, ok := strings.CutSuffix(unit, ending); ok && len(singular) > 2 && isUnit(singular) {
			return singular
		}
	}
	return unit
}

func withSingularUnit(quantity, unit string) string {
	if before, ok := strings.CutSuffix(quantity, unit); ok {
		return before + singularUnit(unit)
	}
	return quantity
}
