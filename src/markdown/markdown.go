package markdown

import (
	"bytes"
	"cmp"
	"regexp"
	"strings"

	"github.com/microcosm-cc/bluemonday"
	"github.com/mr-flannery/go-recipe-book/src/recipes"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer/html"
	"go.abhg.dev/goldmark/wikilink"
)

type recipeResolver struct{}

func (r *recipeResolver) ResolveWikilink(n *wikilink.Node) ([]byte, error) {
	slug := slugify(string(n.Target))
	return []byte("/recipes/" + slug), nil
}

var md goldmark.Markdown

func init() {
	md = goldmark.New(
		goldmark.WithExtensions(
			extension.GFM,
			&wikilink.Extender{
				Resolver: &recipeResolver{},
			},
		),
		goldmark.WithParserOptions(
			parser.WithAutoHeadingID(),
		),
		goldmark.WithRendererOptions(
			html.WithHardWraps(),
			html.WithXHTML(),
			// Recipes may contain HTML; Render sanitizes the output.
			html.WithUnsafe(),
		),
	)
}

var policy = newPolicy()

// newPolicy is an explicit allowlist rather than bluemonday.UGCPolicy, which
// permits id on every element (letting a recipe shadow ids the page scripts
// look up) and drops the start attribute of ordered lists.
func newPolicy() *bluemonday.Policy {
	p := bluemonday.NewPolicy()

	p.AllowElements(
		"h1", "h2", "h3", "h4", "h5", "h6",
		"p", "br", "hr", "div", "span", "blockquote", "pre", "code",
		"strong", "em", "b", "i", "u", "s", "del", "ins", "mark", "small", "sub", "sup", "kbd",
		"details", "summary",
	)
	p.AllowAttrs("id").Matching(regexp.MustCompile(`^[\p{L}\p{N}_-]+$`)).OnElements("h1", "h2", "h3", "h4", "h5", "h6")

	p.AllowAttrs("class").Matching(regexp.MustCompile(`^` + recipes.InlineAmountClass + `$`)).OnElements("span")

	p.AllowLists()
	p.AllowAttrs("start").Matching(bluemonday.Integer).OnElements("ol")
	p.AllowTables()

	p.AllowAttrs("type").Matching(regexp.MustCompile(`^checkbox$`)).OnElements("input")
	p.AllowAttrs("checked", "disabled").Matching(regexp.MustCompile(`^$`)).OnElements("input")

	p.AllowStandardURLs()
	p.RequireNoFollowOnLinks(false)
	p.AllowAttrs("href", "title").OnElements("a")
	p.AllowAttrs("src", "alt", "title").OnElements("img")
	p.AllowAttrs("width", "height").Matching(bluemonday.NumberOrPercent).OnElements("img")

	return p
}

func Render(source string) (string, error) {
	var buf bytes.Buffer
	if err := md.Convert([]byte(source), &buf); err != nil {
		return "", err
	}

	return policy.SanitizeReader(&buf).String(), nil
}

// RenderIngredients renders each ingredient as a list item with a bold quantity, so that readers
// and authors see how it was understood.
func RenderIngredients(source string) (string, error) {
	return Render(ingredientsToMarkdown(source))
}

func ingredientsToMarkdown(source string) string {
	var out strings.Builder
	previous := recipes.BlankLine
	isAfterBlankLine := false
	for _, line := range recipes.ParseIngredientLines(source) {
		if line.Kind == recipes.BlankLine {
			isAfterBlankLine = true
			continue
		}
		isNote := line.Kind == recipes.IngredientNote
		// Blank lines between list items would add space to each item of the list. Before other
		// lines they are needed, or these would become part of the last item.
		continuesList := line.Kind == recipes.IngredientItem && previous == recipes.IngredientItem
		if !continuesList && (isAfterBlankLine || line.Kind != previous && !isNote) {
			out.WriteString("\n")
		}
		out.WriteString(ingredientLineToMarkdown(line) + "\n")
		isAfterBlankLine = false
		if !isNote {
			previous = line.Kind
		}
	}
	return out.String()
}

func ingredientLineToMarkdown(line recipes.IngredientLine) string {
	switch line.Kind {
	case recipes.IngredientItem:
		text := line.Text
		if quantity := recipes.ParseIngredient(text).Quantity; quantity != "" {
			text = "**" + quantity + "**" + strings.TrimPrefix(text, quantity)
		}
		return cmp.Or(line.Marker, "- ") + text
	case recipes.IngredientGroup:
		if strings.ContainsAny(line.Text, "*_") {
			return line.Text
		}
		return "**" + line.Text + "**"
	default:
		return line.Text
	}
}

var nonAlphanumericRegex = regexp.MustCompile(`[^a-z0-9]+`)

func slugify(s string) string {
	s = strings.ToLower(s)
	s = nonAlphanumericRegex.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	return s
}
