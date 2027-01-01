package recipes

import (
	"cmp"
	"html"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/mr-flannery/go-recipe-book/src/domain"
)

// InlinedInstructions are instructions with the amounts of the ingredients that they mention.
type InlinedInstructions struct {
	Markdown string
	// Unclear are mentions without an amount, because several ingredients fit.
	Unclear []UnclearMention
	// Broken are references like "{flour|dough}" that don't fit to exactly one ingredient.
	Broken []BrokenReference
}

type UnclearMention struct {
	// Line counts from 1. Start and End are the columns of the mention in UTF-16 code units, which is
	// how browsers count.
	Line, Start, End int
	Text             string
	Ingredients      []MentionedIngredient
}

type MentionedIngredient struct {
	Text  string
	Group string
	// Reference is what the author can write instead of the mention, like "{flour|dough}".
	Reference string
}

type BrokenReference struct {
	Line int
	Text string
}

// InlineAmounts adds the amounts to the ingredients in the instructions, so that readers don't have
// to look them up: "half of the flour" becomes "half of the flour (250 g)". Nothing is added if it is
// unclear which ingredient or how much of it is meant, because a wrong amount is worse than none.
func (c Conversion) InlineAmounts(ingredientsMD, instructionsMD string) InlinedInstructions {
	inliner := &amountInliner{Conversion: c, ingredients: newInlineIngredients(ingredientsMD, c.Language)}
	for line := range strings.Lines(instructionsMD) {
		inliner.addLine(line)
	}
	return inliner.finish()
}

// PreviewInstructions shows the instructions like on the recipe page, but without converted units.
func (r Recipe) PreviewInstructions() InlinedInstructions {
	return Conversion{Language: r.OriginalLanguage()}.InlineAmounts(r.IngredientsMD, r.InstructionsMD)
}

type usage int

const (
	// fullUse is a mention without any hint to the amount, like "the flour".
	fullUse usage = iota
	shareUse
	// restUse is "the remaining flour".
	restUse
	// ownAmount is a mention that already has an amount, like "2 tbsp flour", or a vague one, like "a little flour".
	ownAmount
	// unclearShare is the "sugar" in "half of the flour and sugar".
	unclearShare
	// notUsed is a mention that isn't about using it, like "until the butter has melted" or "except flour".
	notUsed
)

type mention struct {
	line, start, end int
	// nameStart is where the modifiers of the ingredient begin, like "brown" in "brown sugar".
	nameStart int
	text      string
	usage     usage
	share     float64
	// candidates are the indexes of the ingredients that fit. It is only clear with exactly one.
	candidates []int
	part       string
	// writtenPart is "cloves" in "garlic cloves", so that the unit of "3 cloves garlic" isn't repeated.
	writtenPart string
}

type instructionLine struct {
	text       string
	references []reference
}

// reference is "{flour|dough}". Start and end are those of "flour" in the line without the braces.
type reference struct {
	start, end int
	text, hint string
	// original is the whole reference with its braces.
	original string
}

type amountInliner struct {
	Conversion
	ingredients []inlineIngredient
	lines       []instructionLine
	mentions    []mention
	broken      []BrokenReference
	// group is the one that the last label like "For the dough:" has chosen.
	group string
}

const (
	// InlineAmountClass is the CSS class of the amounts that InlineAmounts adds.
	InlineAmountClass = "inline-amount"
	// ignoringHint is for mentions without an amount, like "{butter|-}".
	ignoringHint = "-"
)

var (
	referencePattern = regexp.MustCompile(`\{([^{}|\n]+)(?:\|([^{}|\n]*))?\}`)
	headingPattern   = regexp.MustCompile(`^\s*#+\s`)
	// Like "Filling:", "**Filling:**" and "**Filling**".
	labelPattern     = regexp.MustCompile(`^\s*(?:[-+*]\s+|\d{1,9}[.)]\s+)?(?:\*\*([^*:]{2,60}):?\*\*:?|([^*:.,;!?]{2,60}):)(?:\s|$)`)
	purposePattern   = regexp.MustCompile(`(?i)(?:^|[^\p{L}])(für|for)\s+(?:the|den|die|das)\s+`)
	comparison       = regexp.MustCompile(`(?i)(?:\b(?:wie|as|like)\s+|\([^)]*)$`)
	sentenceStart    = regexp.MustCompile(`(?:^\s*(?:[-+*]\s+|\d{1,9}[.)]\s+)?|[.!?:]\*{0,2}\s+)\*{0,2}$`)
	sentenceEnd      = regexp.MustCompile(`[.!?;]\s|[.!?;]$`)
	clauseEnd        = regexp.MustCompile(`[.,:;!?()]`)
	onlySpacePattern = regexp.MustCompile(`^[ \t*_]+$`)
	// The word before is part of the same name only if there is nothing in between.
	coordinationPattern = regexp.MustCompile(`(?i)^(?:\s*,\s*|\s+|\s*,?\s*(?:and|und|&|sowie|or|oder)\s+)$`)
	followingAmount     = regexp.MustCompile(`^\s*\(\s*(?:\p{L}+\.?\s+){0,2}~?\s*[\d½⅓⅔¼¾⅛]`)

	determiners = `(?:(?:the|your|this|that|these|der|die|das|des|dem|den|vom|von)\s+)*`
	restWords   = `(?:remaining|remainder|rest|leftover|restliche[nrsm]?|übrige[nrsm]?|verbleibende[nrsm]?)`
	shareWords  = `(half|halves|thirds?|quarters?|fourths?|fifths?|hälfte|drittel|viertel|fünftel)`
	shareCounts = `(?:(a|an|one|two|three|four|ein|eine|einem|einer|zwei|drei|vier|[1-9])\s+)?(?:(?:the|other|second|first|last|another|andere[nr]?|zweite[nr]?|erste[nrs]?|letzte[nrs]?|weitere[sn]?)\s+)?`

	wordSharePattern = regexp.MustCompile(`(?i)(?:^|[^\p{L}\d])` + shareCounts + shareWords + `\s+(?:of|des|der|vom|von)\s+` + determiners + `(` + restWords + `\s+)?$`)
	// "Half an onion" and "eine halbe Zwiebel" aren't half of the onions from the list.
	halfPattern    = regexp.MustCompile(`(?i)(?:^|[^\p{L}])(?:half\s+(?:the|your)|(?:die|das|den|der|dem)\s+halbe[nrsm]?)\s+$`)
	numberShare    = regexp.MustCompile(`(?i)(?:^|[^\d.,/])(` + amountNumber + `)\s*(%)?\s+(?:of|des|der|vom|von)\s+` + determiners + `$`)
	restPattern    = regexp.MustCompile(`(?i)(?:^|[^\p{L}])` + restWords + `\s+(?:(?:of|des|der|vom|von)\s+)?` + determiners + `$`)
	vaguePattern   = regexp.MustCompile(`(?i)(?:^|[^\p{L}])(?:some|little|bit|few|part|most|more|extra|additional|several|another|a|an|one|two|three|four|five|six|half|etwas|wenig|weniger|bisschen|paar|teil|großteil|einige|mehr|extra|zusätzlich\p{L}*|weitere[nrsm]?|noch|ein|eine[nrm]?|zwei|drei|vier|fünf|sechs|halbe[nrsm]?)\s+(?:(?:of|von|vom|des|der|dem)\s+)?` + determiners + `$`)
	ownUnitPattern = regexp.MustCompile(`(?i)(\p{L}+\.?)\s+((?:of|vom|von)\s+)?` + determiners + `$`)
	ownNumber      = regexp.MustCompile(`(?i)[\d½⅓⅔¼¾⅛]\s*%?\s*x?\s*(?:(?:of|vom|von)\s+)?` + determiners + `$`)
	excluded       = regexp.MustCompile(`(?i)(?:^|[^\p{L}])(?:without|except|unlike|instead\s+of|each|every|per|je|jeweils|jede[nrsm]?|einzelne[nrsm]?|pro|ohne|außer|statt|anstatt|anstelle|keine?n?)\s+` + determiners + `$`)
	// Like the "juice of the lemons", "Saft der Zitronen" and "dreifache Menge Wasser".
	partPattern         = regexp.MustCompile(`(?:^|[^\p{L}])(?:\p{L}+\s+of\s+(?:the\s+)?|(\p{Lu}\p{Ll}+)\s+(?:der|des)\s+|(?:Menge|Hälfte|Portion|amount)\s+)$`)
	cookingWaterPattern = regexp.MustCompile(`(?i)(?:^|[^\p{L}])(?:in|under|unter|(?:pot|bowl|pan|topf|schüssel)\s+(?:with|mit|of)|cover\p{L}*\s+(?:\p{L}+\s+)?with)\s+` +
		`(?:(?:viel|plenty\s+of|salted|gesalzene\p{L}*|cold|ice|warm|hot|boiling|simmering|lukewarm|kalte\p{L}*|eiskalte\p{L}*|warme\p{L}*|lauwarme\p{L}*|heiße\p{L}*|kochende\p{L}*)\s+)*$`)
	// Like "5 tablespoons (or 55 g) of cornstarch".
	trailingNotePattern = regexp.MustCompile(`\s*\([^)]*\)\s*(?:of\s+)?$`)
	stateWords          = wordSet(`until till once while when whenever if after before bis sobald während wenn falls nachdem bevor solange`)

	smallAmounts = wordSet(`drizzle splash touch sprinkle sprinkling knob dollop glug squeeze kleckser klecks hauch`)
	// These words in front of an ingredient don't belong to its name.
	functionWords = wordSet(`the a an of and or with in into to on onto over from for by at as your this that these then plus is are be it
		der die das des dem den ein eine einen einem einer und oder mit in im ins zu zum zur auf aus für von vom bei am an als sowie dann dazu
		man du wir ich sich nicht you we if when while until once wenn bis
		half halbe halben halber halbes some little more extra each every remaining leftover rest restliche restlichen restlicher restliches
		übrige übrigen übriger übriges verbleibende verbleibenden etwas wenig mehr je jeweils pro
		one two three four five six zwei drei vier fünf sechs`)
	// After an ingredient, these make something else of it, or show that it is a verb: "butter the pan".
	foreignFollowers = wordSet(`mixture mix batter dough sauce paste powder frosting cream glaze syrup water wash white whites yolk yolks cake cakes
		crust filling juice zest skin skins side slurry broth stock soup salad layer bowl pan seed seeds base puree cubes topping milk chips bread rub crumbs liquid fat marinade dressing flakes
		the a an your each both it them generously well together lightly mischung masse creme`)
	// At the beginning of a sentence, these are verbs: "Oil 2 bowls".
	englishVerbs = wordSet(`oil butter salt flour water pepper season cream`)
	verbs        = wordSet(`salzen pfeffern buttern zuckern ölen mehlen würzen wässern`)

	shareDivisors = map[string]float64{"hal": 2, "häl": 2, "thi": 3, "dri": 3, "qua": 4, "fou": 4, "vie": 4, "fif": 5, "fün": 5}
	shareNumbers  = map[string]float64{"two": 2, "zwei": 2, "three": 3, "drei": 3, "four": 4, "vier": 4}
)

func (a *amountInliner) addLine(text string) {
	line := removeReferences(text)
	a.lines = append(a.lines, line)
	isHeading := headingPattern.MatchString(line.text)
	a.updateGroup(line.text, isHeading)
	if !isHeading {
		a.findMentions(len(a.lines)-1, line)
	}
}

func removeReferences(text string) instructionLine {
	var line instructionLine
	written := 0
	var out strings.Builder
	for _, match := range referencePattern.FindAllStringSubmatchIndex(text, -1) {
		out.WriteString(text[written:match[0]])
		found := reference{start: out.Len(), text: text[match[2]:match[3]], original: text[match[0]:match[1]]}
		if match[4] >= 0 {
			found.hint = strings.TrimSpace(text[match[4]:match[5]])
		}
		out.WriteString(found.text)
		found.end = out.Len()
		line.references = append(line.references, found)
		written = match[1]
	}
	out.WriteString(text[written:])
	line.text = out.String()
	return line
}

// originalColumn returns where the position is in the line with the references.
func (l instructionLine) originalColumn(position int) int {
	column := utf16Length(l.text[:position])
	for _, reference := range l.references {
		if reference.end <= position {
			column += utf16Length(reference.original) - utf16Length(reference.text)
		}
	}
	return column
}

func utf16Length(text string) int { return len(utf16.Encode([]rune(text))) }

func (a *amountInliner) updateGroup(text string, isHeading bool) {
	if isHeading {
		a.group = a.findGroup(text)
		return
	}
	label := labelPattern.FindStringSubmatch(text)
	if label == nil {
		return
	}
	group := a.findGroup(label[1] + label[2])
	isLongLabel := len(strings.Fields(label[1]+label[2])) > 5
	// Any other bold text at the beginning of a line doesn't have to be a label.
	if group != "" || label[2] != "" && !isLongLabel {
		a.group = group
	}
}

// findGroup returns an empty text if not exactly one group fits.
func (a *amountInliner) findGroup(text string) string {
	words := wordPattern.FindAllString(text, -1)
	var found, exact []string
	for _, ingredient := range a.ingredients {
		if ingredient.group == "" || slices.Contains(found, ingredient.group) {
			continue
		}
		titleWords := slices.DeleteFunc(wordPattern.FindAllString(parenthesesPattern.ReplaceAllString(ingredient.group, ""), -1),
			func(word string) bool { return functionWords[strings.ToLower(word)] })
		if len(titleWords) == 0 {
			continue
		}
		isIn := func(title string) bool {
			return slices.ContainsFunc(words, func(word string) bool { return isSameWord(title, word, a.Language) })
		}
		head := titleWords[len(titleWords)-1]
		isCompound := slices.ContainsFunc(words, func(word string) bool {
			_, isPart := compoundModifier(head, word, a.Language)
			_, contains := compoundModifier(word, head, a.Language)
			return isPart || contains
		})
		if isIn(head) || isCompound {
			found = append(found, ingredient.group)
			if !slices.ContainsFunc(titleWords, func(word string) bool { return !isIn(word) }) {
				exact = append(exact, ingredient.group)
			}
		}
	}
	for _, groups := range [][]string{exact, found} {
		if len(groups) == 1 {
			return groups[0]
		}
	}
	return ""
}

// groupAt prefers "for the dough" in the same sentence, or earlier in the line, to the last label.
func (a *amountInliner) groupAt(line string, position int) string {
	group := a.group
	for _, match := range purposePattern.FindAllStringSubmatchIndex(line, -1) {
		if comparison.MatchString(line[:match[2]]) {
			continue
		}
		after := line[match[1]:]
		if end := clauseEnd.FindStringIndex(after); end != nil {
			after = after[:end[0]]
		}
		words := strings.Fields(after)
		purpose := a.findGroup(strings.Join(words[:min(len(words), 4)], " "))
		isInLaterSentence := position < match[2] && sentenceEnd.MatchString(line[position:match[2]])
		if purpose != "" && !isInLaterSentence {
			group = purpose
		}
	}
	return group
}

func (a *amountInliner) findMentions(lineNumber int, line instructionLine) {
	protected := protectedPattern.FindAllStringIndex(line.text, -1)
	words := wordPattern.FindAllStringIndex(line.text, -1)
	first := len(a.mentions)
	for i, word := range words {
		if slices.ContainsFunc(protected, func(span []int) bool { return word[0] < span[1] && span[0] < word[1] }) ||
			slices.ContainsFunc(line.references, func(r reference) bool { return word[0] < r.end && r.start < word[1] }) {
			continue
		}
		if found, ok := a.findMention(line.text, words, i); ok {
			found.line = lineNumber
			a.mentions = append(a.mentions, found)
		}
	}
	for _, reference := range line.references {
		if found, ok := a.resolveReference(line.text, reference); ok {
			found.line = lineNumber
			a.mentions = append(a.mentions, found)
		} else if reference.hint != ignoringHint {
			a.broken = append(a.broken, BrokenReference{Line: lineNumber + 1, Text: reference.original})
		}
	}
	slices.SortFunc(a.mentions[first:], func(a, b mention) int { return cmp.Compare(a.start, b.start) })
	markUnclearShares(line.text, a.mentions[first:])
}

func (a *amountInliner) findMention(line string, words [][]int, index int) (mention, bool) {
	start, end := words[index][0], words[index][1]
	word := line[start:end]
	if verbs[strings.ToLower(word)] || start > 0 && line[start-1] == '-' || end < len(line) && (line[end] == '-' || line[end] == '(') {
		return mention{}, false
	}
	if a.Language == domain.English && englishVerbs[strings.ToLower(word)] && sentenceStart.MatchString(line[:start]) {
		return mention{}, false
	}
	// These could be modifiers, like "brown" in "brown sugar".
	firstBefore := index
	for firstBefore > 0 && index-firstBefore < 4 && onlySpacePattern.MatchString(line[words[firstBefore-1][1]:words[firstBefore][0]]) &&
		!functionWords[strings.ToLower(line[words[firstBefore-1][0]:words[firstBefore-1][1]])] {
		firstBefore--
	}
	var name []string
	for _, span := range words[firstBefore : index+1] {
		name = append(name, line[span[0]:span[1]])
	}

	candidates, match := a.findCandidates(name, a.groupAt(line, start))
	if len(candidates) == 0 {
		return mention{}, false
	}
	if index+1 < len(words) && onlySpacePattern.MatchString(line[end:words[index+1][0]]) {
		next := strings.ToLower(line[words[index+1][0]:words[index+1][1]])
		switch {
		case partWords[next]:
			end, match.part, match.writtenPart = words[index+1][1], "", next
		case foreignFollowers[next], a.Language == domain.English && a.isIngredientHead(next):
			return mention{}, false
		}
	}
	found := mention{start: start, end: end, text: line[start:end], nameStart: words[firstBefore+match.firstWord][0], candidates: candidates, part: match.part, writtenPart: match.writtenPart}
	found.usage, found.share = findUsage(line, words[firstBefore:index+1], end)
	return found, true
}

func (a *amountInliner) isIngredientHead(word string) bool {
	return slices.ContainsFunc(a.ingredients, func(ingredient inlineIngredient) bool {
		return slices.ContainsFunc(ingredient.names, func(name ingredientName) bool { return isSameWord(name.head, word, a.Language) })
	})
}

// findCandidates returns all ingredients that fit equally well.
func (a *amountInliner) findCandidates(name []string, group string) ([]int, nameMatch) {
	matches := map[int]nameMatch{}
	var candidates []int
	for i, ingredient := range a.ingredients {
		for _, ingredientName := range ingredient.names {
			if match, ok := ingredientName.match(name, a.Language); ok {
				matches[i] = match
				candidates = append(candidates, i)
				break
			}
		}
	}
	if len(candidates) == 0 {
		return nil, nameMatch{}
	}
	keep := func(condition func(i int) bool) bool {
		kept := slices.DeleteFunc(slices.Clone(candidates), func(i int) bool { return !condition(i) })
		if len(kept) > 0 {
			candidates = kept
		}
		return len(kept) > 0
	}
	if group != "" && !keep(func(i int) bool { return a.ingredients[i].group == group }) {
		// It's probably not listed for this group, like some salt to taste.
		if !keep(func(i int) bool { return a.ingredients[i].group == "" }) {
			return nil, nameMatch{}
		}
	}
	mostMatched := 0
	for _, i := range candidates {
		mostMatched = max(mostMatched, matches[i].matched)
	}
	keep(func(i int) bool { return matches[i].matched == mostMatched })
	isSameGroup := !slices.ContainsFunc(candidates, func(i int) bool { return a.ingredients[i].group != a.ingredients[candidates[0]].group })
	if isSameGroup {
		keep(func(i int) bool { return matches[i].unmatched == 0 })
	}
	return candidates, matches[candidates[0]]
}

// findUsage reads how much of the ingredient is meant. The words are those that could belong to its name.
func findUsage(line string, words [][]int, end int) (usage, float64) {
	name := words[len(words)-1]
	clause := line[:name[0]]
	if ends := clauseEnd.FindAllStringIndex(clause, -1); len(ends) > 0 {
		clause = clause[ends[len(ends)-1][1]:]
	}
	isState := slices.ContainsFunc(wordPattern.FindAllString(clause, -1), func(word string) bool { return stateWords[strings.ToLower(word)] })
	if isState || isCookingWater(line[name[0]:name[1]], line[:name[0]]) {
		return notUsed, 0
	}
	if followingAmount.MatchString(line[end:]) {
		return ownAmount, 0
	}
	// Each of the words before the name could also be an adjective or belong to the amount.
	for i := len(words) - 1; i >= 0; i-- {
		before := line[:words[i][0]]
		if notes := trailingNotePattern.FindStringIndex(before); notes != nil {
			before = before[:notes[0]] + " " + before[notes[1]:]
		}
		if usage, share := usageFromTextBefore(before); usage != fullUse {
			return usage, share
		}
	}
	return fullUse, 1
}

func usageFromTextBefore(before string) (usage, float64) {
	if excluded.MatchString(before) {
		return notUsed, 0
	}
	if share, isOfRest, ok := findShare(before); ok {
		if isOfRest {
			return restUse, share
		}
		return shareUse, share
	}
	if restPattern.MatchString(before) {
		return restUse, 1
	}
	if vaguePattern.MatchString(before) || ownNumber.MatchString(before) {
		return ownAmount, 0
	}
	if unit := ownUnitPattern.FindStringSubmatch(before); unit != nil {
		if isUnit(unit[1]) || unit[2] != "" && smallAmounts[strings.ToLower(unit[1])] {
			return ownAmount, 0
		}
	}
	if part := partPattern.FindStringSubmatch(before); part != nil && !functionWords[strings.ToLower(part[1])] {
		return notUsed, 0
	}
	return fullUse, 1
}

// isCookingWater returns true for water that is usually not the one from the list, like in "soak in cold water".
func isCookingWater(name, before string) bool {
	name = strings.ToLower(name)
	return (name == "water" || name == "wasser") && cookingWaterPattern.MatchString(before)
}

func findShare(before string) (share float64, isOfRest, ok bool) {
	if halfPattern.MatchString(before) {
		return 0.5, false, true
	}
	if match := wordSharePattern.FindStringSubmatch(before); match != nil {
		count := cmp.Or(shareNumbers[strings.ToLower(match[1])], 1)
		if number, err := strconv.ParseFloat(match[1], 64); err == nil {
			count = number
		}
		share = count / shareDivisors[string([]rune(strings.ToLower(match[2]))[:3])]
		return share, match[3] != "", share < 1
	}
	if match := numberShare.FindStringSubmatch(before); match != nil {
		values := parseNumber(strings.TrimSpace(match[1]), unit{})
		if len(values) != 1 {
			return 0, false, false
		}
		share = values[0]
		if match[2] != "" {
			share /= 100
		}
		return share, false, share > 0 && share < 1
	}
	return 0, false, false
}

// markUnclearShares handles lists like "half of the flour and sugar", where it isn't clear whether
// the share also applies to the sugar.
func markUnclearShares(line string, mentions []mention) {
	for i := 1; i < len(mentions); i++ {
		previous, current := mentions[i-1], &mentions[i]
		if current.usage == fullUse && previous.usage != fullUse && previous.end <= current.nameStart &&
			coordinationPattern.MatchString(line[previous.end:current.nameStart]) {
			current.usage = unclearShare
			if previous.usage == notUsed {
				current.usage = notUsed
			}
		}
	}
}

func (a *amountInliner) resolveReference(line string, reference reference) (mention, bool) {
	if reference.hint == ignoringHint {
		return mention{}, false
	}
	words := wordPattern.FindAllString(reference.text, -1)
	var candidates []int
	part := ""
	if len(words) > 0 {
		group := ""
		if reference.hint == "" {
			group = a.groupAt(line, reference.start)
		}
		for i, ingredient := range a.ingredients {
			for _, name := range ingredient.names {
				if match, ok := name.match(words, a.Language); ok {
					candidates, part = append(candidates, i), match.part
					break
				}
			}
		}
		if reference.hint == "" {
			var match nameMatch
			candidates, match = a.findCandidates(words, group)
			part = match.part
		}
	}
	if reference.hint != "" {
		// The text can be anything, like in "add {it|flour}".
		if fitting := a.fitToHint(candidates, reference.hint); len(fitting) > 0 {
			candidates = fitting
		} else {
			all := make([]int, len(a.ingredients))
			for i := range all {
				all[i] = i
			}
			candidates, part = a.fitToHint(all, reference.hint), ""
		}
	}
	if len(candidates) != 1 {
		return mention{}, false
	}
	usage, share := findUsage(line, [][]int{{reference.start, reference.end}}, reference.end)
	if usage == notUsed {
		usage, share = fullUse, 1
	}
	return mention{start: reference.start, nameStart: reference.start, end: reference.end, text: reference.text, candidates: candidates, part: part, usage: usage, share: share}, true
}

var hintPartPattern = regexp.MustCompile(`[\p{L}\p{M}]+|` + amountNumber)

// fitToHint returns the ingredients that contain all words of the hint in their line or group.
func (a *amountInliner) fitToHint(indexes []int, hint string) []int {
	parts := hintPartPattern.FindAllString(hint, -1)
	if len(parts) == 0 {
		return nil
	}
	var fitting, exact []int
	for _, i := range indexes {
		ingredient := a.ingredients[i]
		available := hintPartPattern.FindAllString(ingredient.text+" "+ingredient.group, -1)
		isMissing := func(part string) bool {
			return !slices.ContainsFunc(available, func(word string) bool {
				_, isCompound := compoundModifier(word, part, a.Language)
				return isCompound || isSameWord(word, part, a.Language)
			})
		}
		if !slices.ContainsFunc(parts, isMissing) {
			fitting = append(fitting, i)
			if slices.ContainsFunc(ingredient.exactHints(), func(exactHint string) bool { return strings.EqualFold(hint, exactHint) }) {
				exact = append(exact, i)
			}
		}
	}
	if len(exact) > 0 {
		fitting = exact
	}
	// If all lines are the same, it doesn't matter which one is meant.
	if len(fitting) > 1 && !slices.ContainsFunc(fitting, func(i int) bool { return a.ingredients[i].text != a.ingredients[fitting[0]].text }) {
		return fitting[:1]
	}
	return fitting
}

func (a *amountInliner) finish() InlinedInstructions {
	result := InlinedInstructions{Broken: a.broken}
	// An ingredient is split if at least one mention means only some of it. Then it's unclear how much
	// the mentions without a share mean.
	isSplit := map[int]bool{}
	for _, mention := range a.mentions {
		if mention.usage == shareUse || mention.usage == restUse || mention.usage == ownAmount {
			for _, i := range mention.candidates {
				isSplit[i] = true
			}
		}
	}

	used := map[int]float64{}
	additions := make([][]addition, len(a.lines))
	shownInLine := map[[2]int]bool{}
	for _, mention := range a.mentions {
		key := [2]int{mention.line, mention.candidates[0]}
		if len(mention.candidates) > 1 {
			if !shownInLine[key] && mention.usage != ownAmount && mention.usage != notUsed {
				result.addUnclear(a, mention)
				shownInLine[key] = true
			}
			continue
		}
		i := mention.candidates[0]
		share := 0.0
		switch mention.usage {
		case fullUse:
			if !isSplit[i] && !shownInLine[key] {
				share = 1
			}
		case shareUse:
			share = mention.share
			used[i] += share
		case restUse:
			if rest := 1 - used[i]; used[i] > 0 && rest > 0.001 {
				share = rest * mention.share
				used[i] += share
			}
		case ownAmount, unclearShare:
			// It can't be known how much is left.
			used[i] = 1
		}
		if share == 0 {
			continue
		}
		ingredient := a.ingredients[i]
		if mention.writtenPart != "" && ingredient.Unit != "" && isSameWord(mention.writtenPart, ingredient.Unit, a.Language) {
			ingredient.Quantity, ingredient.Unit = strings.TrimSpace(strings.TrimSuffix(ingredient.Quantity, ingredient.Unit)), ""
		}
		if text := a.quantityText(ingredient, share, mention.part); text != "" {
			additions[mention.line] = append(additions[mention.line], addition{mention.end, ` <span class="` + InlineAmountClass + `">(` + html.EscapeString(text) + `)</span>`})
			shownInLine[key] = true
		}
	}

	var out strings.Builder
	for i, line := range a.lines {
		all := append(a.additions(line.text), additions[i]...)
		slices.SortStableFunc(all, func(a, b addition) int { return cmp.Compare(a.position, b.position) })
		out.WriteString(insertAdditions(line.text, all))
	}
	result.Markdown = out.String()
	return result
}

func (r *InlinedInstructions) addUnclear(a *amountInliner, mention mention) {
	hasQuantity := func(i int) bool { return a.ingredients[i].Quantity != "" }
	if !slices.ContainsFunc(mention.candidates, hasQuantity) {
		return
	}
	start := a.lines[mention.line].originalColumn(mention.start)
	unclear := UnclearMention{Line: mention.line + 1, Start: start, End: start + utf16Length(mention.text), Text: mention.text}
	for _, i := range mention.candidates {
		reference := a.newReference(mention.text, i, mention.candidates)
		isKnown := slices.ContainsFunc(unclear.Ingredients, func(known MentionedIngredient) bool { return known.Reference == reference })
		if !hasQuantity(i) || reference == "" || isKnown {
			continue
		}
		unclear.Ingredients = append(unclear.Ingredients, MentionedIngredient{
			Text: a.ingredients[i].text, Group: a.ingredients[i].group, Reference: reference,
		})
	}
	r.Unclear = append(r.Unclear, unclear)
}

// exactHints are preferred to all other lines that contain the same words. The first one is the
// title of the group without words like "for the".
func (i inlineIngredient) exactHints() []string {
	words := strings.Fields(cleanHint(i.group))
	for len(words) > 1 && functionWords[strings.ToLower(words[0])] {
		words = words[1:]
	}
	line := cleanHint(i.text)
	return []string{strings.Join(words, " "), line, strings.TrimSpace(line + " " + cleanHint(i.group))}
}

var hintCleaner = strings.NewReplacer("{", "", "}", "", "|", "", "*", "", "_", "")

func cleanHint(text string) string {
	return strings.Join(strings.Fields(hintCleaner.Replace(text)), " ")
}

// newReference uses the shortest hint that fits to no other ingredient. It is empty if there is none.
func (a *amountInliner) newReference(text string, index int, candidates []int) string {
	ingredient := a.ingredients[index]
	exact := ingredient.exactHints()
	hints := append([]string{exact[0], cleanHint(parenthesesPattern.ReplaceAllString(ingredient.Name, "")), cleanHint(ingredient.Name)}, exact[1:]...)
	for _, hint := range hints {
		if hint == "" {
			continue
		}
		fitting := a.fitToHint(candidates, hint)
		if len(fitting) == 1 && a.ingredients[fitting[0]].text == ingredient.text && a.ingredients[fitting[0]].group == ingredient.group {
			return "{" + text + "|" + hint + "}"
		}
	}
	return ""
}
