package recipes

import (
	"slices"
	"strings"
)

type DiffLine struct {
	Text      string
	IsAdded   bool
	IsRemoved bool
}

// Comparing takes memory for each pair of lines, so longer texts are shown as replaced completely.
const maxComparedLinePairs = 1_000_000

func splitLines(text string) []string {
	if text == "" {
		return nil
	}
	return strings.Split(text, "\n")
}

// diffLines returns the lines of both texts, with removed lines before those that replace them.
func diffLines(before, after []string) []DiffLine {
	start := 0
	for start < min(len(before), len(after)) && before[start] == after[start] {
		start++
	}
	end := 0
	for end < min(len(before), len(after))-start && before[len(before)-1-end] == after[len(after)-1-end] {
		end++
	}
	diff := make([]DiffLine, 0, max(len(before), len(after)))
	for _, line := range before[:start] {
		diff = append(diff, DiffLine{Text: line})
	}
	diff = append(diff, diffChangedLines(before[start:len(before)-end], after[start:len(after)-end])...)
	for _, line := range before[len(before)-end:] {
		diff = append(diff, DiffLine{Text: line})
	}
	return diff
}

func diffChangedLines(before, after []string) []DiffLine {
	var diff []DiffLine
	i, j := 0, 0
	if len(before)*len(after) <= maxComparedLinePairs {
		common := commonLineCounts(before, after)
		for i < len(before) && j < len(after) {
			switch {
			case before[i] == after[j]:
				diff = append(diff, DiffLine{Text: before[i]})
				i++
				j++
			case common[i+1][j] >= common[i][j+1]:
				diff = append(diff, DiffLine{Text: before[i], IsRemoved: true})
				i++
			default:
				diff = append(diff, DiffLine{Text: after[j], IsAdded: true})
				j++
			}
		}
	}
	for _, line := range before[i:] {
		diff = append(diff, DiffLine{Text: line, IsRemoved: true})
	}
	for _, line := range after[j:] {
		diff = append(diff, DiffLine{Text: line, IsAdded: true})
	}
	return diff
}

// commonLineCounts returns how many lines before[i:] and after[j:] have in common, in the same order.
func commonLineCounts(before, after []string) [][]int {
	counts := make([][]int, len(before)+1)
	counts[len(before)] = make([]int, len(after)+1)
	for i := range slices.Backward(before) {
		counts[i] = make([]int, len(after)+1)
		for j := range slices.Backward(after) {
			if before[i] == after[j] {
				counts[i][j] = counts[i+1][j+1] + 1
			} else {
				counts[i][j] = max(counts[i+1][j], counts[i][j+1])
			}
		}
	}
	return counts
}
