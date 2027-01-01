package recipes

import (
	"maps"
	"regexp"
	"strings"
)

// UnitSystems are those that quantities are converted to.
type UnitSystems struct {
	Metric   bool
	Imperial bool
}

type unitSystem int

const (
	// noSystem is also the one of cups and spoons, because they are common everywhere.
	noSystem unitSystem = iota
	metric
	imperial
)

type dimension int

const (
	// noDimension is the one of units that can't be converted, like "bunch".
	noDimension dimension = iota
	weight
	volume
	length
	temperature
)

type unit struct {
	dimension dimension
	system    unitSystem
	// size is in grams, milliliters or centimeters.
	size float64
}

const (
	gramsPerOunce         = 28.3495
	gramsPerPound         = 16 * gramsPerOunce
	millilitersPerCup     = 236.588
	millilitersPerFluidOz = millilitersPerCup / 8
	millilitersPerQuart   = millilitersPerCup * 4
	centimetersPerInch    = 2.54
	// largeUnitSize is how many grams or milliliters a kilogram or liter has.
	largeUnitSize = 1000
)

var units = newUnits(map[string]unit{
	"mg":                    {weight, metric, 0.001},
	"g gr gramm gram grams": {weight, metric, 1},
	"kg kilo kilos kilogramm kilogram kilograms": {weight, metric, 1000},
	"pfund pfd":           {weight, metric, 500},
	"oz ounce ounces":     {weight, imperial, gramsPerOunce},
	"lb lbs pound pounds": {weight, imperial, gramsPerPound},

	"ml milliliter milliliters millilitre millilitres": {volume, metric, 1},
	"cl":                          {volume, metric, 10},
	"dl":                          {volume, metric, 100},
	"l liter liters litre litres": {volume, metric, 1000},
	"pt pint pints":               {volume, imperial, millilitersPerCup * 2},
	"qt quart quarts":             {volume, imperial, millilitersPerQuart},
	"gal gallon gallons":          {volume, imperial, millilitersPerCup * 16},
	"c cup cups tasse tassen":     {volume, noSystem, millilitersPerCup},
	"tbs tbsp tbsps tablespoon tablespoons el esslöffel eßlöffel": {volume, noSystem, millilitersPerCup / 16},
	"t tsp tsps teaspoon teaspoons tl teelöffel":                  {volume, noSystem, millilitersPerCup / 48},

	"mm":               {length, metric, 0.1},
	"cm zentimeter":    {length, metric, 1},
	"inch inches zoll": {length, imperial, centimetersPerInch},

	"prise prisen pinch pinches dash dashes msp messerspitze messerspitzen schuss schuß spritzer tropfen drop drops":                  {},
	"handvoll handful handfuls bund bd bunch bunches zweig zweige sprig sprigs stange stangen stiel stiele stalk stalks stick sticks": {},
	"zehe zehen clove cloves knolle knollen bulb bulbs kopf köpfe head heads blatt blätter leaf leaves":                               {},
	"scheibe scheiben slice slices stück stücke stk st piece pieces würfel kugel kugeln rolle rollen":                                 {},
	"dose dosen can cans tin tins glas gläser jar jars becher flasche flaschen bottle bottles beutel bag bags tube tuben":             {},
	"p pr paket pakete packung packungen päckchen päcken pck pkg pkt pack packs package packages packet packets":                      {},
	"teil teile part parts topf töpfe tüte tüten %":                                                                                   {},
})

func newUnits(unitsByNames map[string]unit) map[string]unit {
	units := map[string]unit{}
	fluidOunce := unit{volume, imperial, millilitersPerFluidOz}
	maps.Copy(units, map[string]unit{"fl oz": fluidOunce, "fluid ounce": fluidOunce, "fluid ounces": fluidOunce})
	for names, unit := range unitsByNames {
		for _, name := range strings.Fields(names) {
			units[name] = unit
		}
	}
	return units
}

var unitSuffixPattern = regexp.MustCompile(`[/(].*$`)

func findUnit(text string) (unit, bool) {
	// The only unit whose meaning depends on its case.
	if strings.TrimSuffix(text, ".") == "T" {
		text = "tbsp"
	}
	text = unitSuffixPattern.ReplaceAllString(strings.ToLower(text), "")
	// "1 gr. Zwiebel" is a large onion, while "250 gr Mehl" are grams.
	if text == "gr." {
		return unit{}, false
	}
	text = strings.ReplaceAll(text, ".", " ")
	found, ok := units[strings.Join(strings.Fields(text), " ")]
	return found, ok
}

func isUnit(text string) bool {
	_, ok := findUnit(text)
	return ok
}
