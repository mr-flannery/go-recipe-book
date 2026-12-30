package markdown

import (
	"bytes"
	stdhtml "html"
	"regexp"
	"strings"

	"github.com/microcosm-cc/bluemonday"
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
			// Needed for the ingredient spans; Render sanitizes the output.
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

	p.AllowAttrs("class").Matching(regexp.MustCompile(`^ingredient$`)).OnElements("span")
	p.AllowAttrs("data-name").OnElements("span")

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
	processed := processIngredients(source)

	var buf bytes.Buffer
	if err := md.Convert([]byte(processed), &buf); err != nil {
		return "", err
	}

	return policy.SanitizeReader(&buf).String(), nil
}

var ingredientRegex = regexp.MustCompile(`@ingredient\{([^|{}\n]+)\|([^}\n]+)\}`)

func processIngredients(source string) string {
	return ingredientRegex.ReplaceAllStringFunc(source, func(match string) string {
		parts := ingredientRegex.FindStringSubmatch(match)
		if len(parts) != 3 {
			return match
		}
		name := stdhtml.EscapeString(strings.TrimSpace(parts[1]))
		quantity := stdhtml.EscapeString(strings.TrimSpace(parts[2]))
		return `<span class="ingredient" data-name="` + name + `">` + quantity + " " + name + `</span>`
	})
}

var nonAlphanumericRegex = regexp.MustCompile(`[^a-z0-9]+`)

func slugify(s string) string {
	s = strings.ToLower(s)
	s = nonAlphanumericRegex.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	return s
}
