package markdown

import (
	"strings"
	"testing"
)

func TestRender_ConvertsMarkdownToHTML(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		contains []string
	}{
		{
			name:     "simple paragraph",
			input:    "Hello world",
			contains: []string{"<p>Hello world</p>"},
		},
		{
			name:     "headers",
			input:    "# Heading 1\n\n## Heading 2",
			contains: []string{"<h1", "Heading 1", "<h2", "Heading 2"},
		},
		{
			name:     "bold text",
			input:    "This is **bold** text",
			contains: []string{"<strong>bold</strong>"},
		},
		{
			name:     "unordered list",
			input:    "- item 1\n- item 2",
			contains: []string{"<ul>", "<li>item 1</li>", "<li>item 2</li>", "</ul>"},
		},
		{
			name:     "ordered list",
			input:    "1. first\n2. second",
			contains: []string{"<ol>", "<li>first</li>", "<li>second</li>", "</ol>"},
		},
		{
			name:     "links",
			input:    "[example](https://example.com)",
			contains: []string{`<a href="https://example.com">example</a>`},
		},
		{
			name:     "GFM strikethrough",
			input:    "~~deleted~~",
			contains: []string{"<del>deleted</del>"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := Render(tt.input)
			if err != nil {
				t.Fatalf("Render failed: %v", err)
			}

			for _, expected := range tt.contains {
				if !strings.Contains(result, expected) {
					t.Errorf("expected result to contain %q, got %q", expected, result)
				}
			}
		})
	}
}

func TestRender_ProcessesWikilinks(t *testing.T) {
	tests := []struct {
		name         string
		input        string
		wantContains []string
	}{
		{
			name:  "simple wikilink",
			input: "See [[Chocolate Cake]]",
			wantContains: []string{
				`href="/recipes/chocolate-cake"`,
				`>Chocolate Cake</a>`,
			},
		},
		{
			name:  "wikilink with special chars",
			input: "Try [[Mom's Apple Pie]]",
			wantContains: []string{
				`href="/recipes/mom-s-apple-pie"`,
			},
		},
		{
			name:  "multiple wikilinks",
			input: "Pair [[Pasta]] with [[Garlic Bread]]",
			wantContains: []string{
				`href="/recipes/pasta"`,
				`href="/recipes/garlic-bread"`,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := Render(tt.input)
			if err != nil {
				t.Fatalf("Render failed: %v", err)
			}

			for _, expected := range tt.wantContains {
				if !strings.Contains(result, expected) {
					t.Errorf("expected result to contain %q, got %q", expected, result)
				}
			}
		})
	}
}

func TestSlugify_ConvertsStringsToURLSlugs(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"Simple", "simple"},
		{"Two Words", "two-words"},
		{"Chocolate Cake", "chocolate-cake"},
		{"Mom's Apple Pie", "mom-s-apple-pie"},
		{"ALL CAPS", "all-caps"},
		{"  extra  spaces  ", "extra-spaces"},
		{"Special!@#Characters", "special-characters"},
		{"Numbers123", "numbers123"},
		{"---dashes---", "dashes"},
		{"", ""},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := slugify(tt.input)
			if got != tt.want {
				t.Errorf("slugify(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func assertRenderExcludes(t *testing.T, input string, forbidden ...string) {
	t.Helper()
	result, err := Render(input)
	if err != nil {
		t.Fatalf("Render failed: %v", err)
	}
	for _, f := range forbidden {
		if strings.Contains(strings.ToLower(result), f) {
			t.Errorf("Render(%q) = %q, must not contain %q", input, result, f)
		}
	}
}

func TestRender_RemovesActiveElementsWhenSourceContainsRawHTML(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		forbidden []string
	}{
		{"script block", "Hi\n\n<script>alert(1)</script>\n\nBye", []string{"<script", "alert(1)"}},
		{"inline script", "Hi <script>alert(1)</script>", []string{"<script"}},
		{"mixed case script", "<ScRiPt src=//evil.example/x.js></sCrIpT>", []string{"<script", "evil.example"}},
		{"iframe", `<iframe src="https://evil.example"></iframe>`, []string{"<iframe", "evil.example"}},
		{"svg", `<svg><script>alert(1)</script></svg>`, []string{"<svg", "<script"}},
		{"style", `<style>body{display:none}</style>`, []string{"<style", "display:none"}},
		{"form", `<form action="https://evil.example"><button>x</button></form>`, []string{"<form", "<button", "evil.example"}},
		{"text input", `<input type="text" name="password">`, []string{"text", "name="}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertRenderExcludes(t, tt.input, tt.forbidden...)
		})
	}
}

func TestRender_RemovesUnsafeAttributesWhenSourceContainsRawHTML(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		forbidden []string
	}{
		{"onerror", `<img src=x onerror=alert(1)>`, []string{"onerror", "alert"}},
		{"onclick", `<span onclick="alert(1)">x</span>`, []string{"onclick", "alert"}},
		{"htmx attributes", `<div hx-get="/x" hx-trigger="load" data-hx-get="/x" hx-on:click="alert(1)">x</div>`, []string{"hx-", "alert"}},
		{"inline style", `<div style="position:fixed">x</div>`, []string{"style"}},
		{"foreign class", `<span class="ingredient btn">x</span>`, []string{"class"}},
		{"id outside headings", `<div id="comment-count">x</div>`, []string{"id="}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertRenderExcludes(t, tt.input, tt.forbidden...)
		})
	}
}

func TestRender_RemovesURLWhenSchemeIsUnsafe(t *testing.T) {
	inputs := []string{
		`[x](javascript:alert(1))`,
		`[x](JaVaScRiPt:alert(1))`,
		`[x](java&#115;cript:alert(1))`,
		`<a href="java&#9;script:alert(1)">x</a>`,
		`<javascript:alert(1)>`,
		`![x](javascript:alert(1))`,
		`[x](vbscript:alert(1))`,
		`[x](data:text/html;base64,PHNjcmlwdD4=)`,
	}

	for _, input := range inputs {
		t.Run(input, func(t *testing.T) {
			assertRenderExcludes(t, input, "href=", "src=")
		})
	}
}

func TestRender_PreservesOutputWhenMarkdownIsLegitimate(t *testing.T) {
	tests := []struct {
		name         string
		input        string
		wantContains []string
	}{
		{"heading id", "## For the dough", []string{`<h2 id="for-the-dough">For the dough</h2>`}},
		{"wikilink", "[[Chocolate Cake]]", []string{`<a href="/recipes/chocolate-cake">Chocolate Cake</a>`}},
		{"aligned table", "| a | b |\n|:--|--:|\n| 1 | 2 |", []string{"<table>", "<thead>", `<th align="left">a</th>`, "<tbody>", `<td align="right">2</td>`}},
		{"task list", "- [x] done\n- [ ] todo", []string{`<li><input checked="" disabled="" type="checkbox"/> done</li>`, `<li><input disabled="" type="checkbox"/> todo</li>`}},
		{"hard break", "one\ntwo", []string{"one<br/>\ntwo"}},
		{"ordered list start", "3. three\n4. four", []string{`<ol start="3">`}},
		{"link with title and query", `[x](https://example.com/?a=1&b=2 "A: title")`, []string{`<a href="https://example.com/?a=1&amp;b=2" title="A: title">x</a>`}},
		{"relative link", "[x](/recipes/12#steps)", []string{`<a href="/recipes/12#steps">x</a>`}},
		{"autolink", "https://example.com", []string{`<a href="https://example.com">https://example.com</a>`}},
		{"mail link", "[x](mailto:a@example.com)", []string{`href="mailto:a@example.com"`}},
		{"image", `![Mom's cake: 50%](https://example.com/a.png "t")`, []string{`<img src="https://example.com/a.png" alt="Mom&#39;s cake: 50%" title="t"/>`}},
		{"relative image", "![x](/static/a.png)", []string{`<img src="/static/a.png" alt="x"/>`}},
		{"code block", "```\n<script>\n```", []string{"<pre><code>&lt;script&gt;\n</code></pre>"}},
		{"harmless raw HTML", "H<sub>2</sub>O<br>x", []string{"H<sub>2</sub>O<br>x"}},
		{"non-ASCII text", "Käse 180 °C ½ TL", []string{"Käse 180 °C ½ TL"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := Render(tt.input)
			if err != nil {
				t.Fatalf("Render failed: %v", err)
			}
			for _, expected := range tt.wantContains {
				if !strings.Contains(result, expected) {
					t.Errorf("expected result to contain %q, got %q", expected, result)
				}
			}
		})
	}
}

func TestRenderIngredients_TurnsLinesIntoListWithBoldQuantities(t *testing.T) {
	tests := map[string]struct{ input, want string }{
		"plain lines":                 {"250 g flour\n2 eggs\nsalt", "<ul><li><strong>250 g</strong> flour</li><li><strong>2</strong> eggs</li><li>salt</li></ul>"},
		"list markers":                {"- 250g flour\n* salt", "<ul><li><strong>250g</strong> flour</li></ul><ul><li>salt</li></ul>"},
		"numbered list":               {"1. 250 g flour\n2. salt", "<ol><li><strong>250 g</strong> flour</li><li>salt</li></ol>"},
		"task list":                   {"- [ ] 2 eggs", `<ul><li><input disabled="" type="checkbox"/> <strong>2</strong> eggs</li></ul>`},
		"blank lines between items":   {"flour\r\n\r\neggs\r\n", "<ul><li>flour</li><li>eggs</li></ul>"},
		"groups":                      {"Dough:\nflour\nSauce:\n2 tomatoes", "<p><strong>Dough:</strong></p><ul><li>flour</li></ul><p><strong>Sauce:</strong></p><ul><li><strong>2</strong> tomatoes</li></ul>"},
		"heading after an item":       {"flour\n## Sauce\ntomatoes", `<ul><li>flour</li></ul><h2 id="sauce">Sauce</h2><ul><li>tomatoes</li></ul>`},
		"nested item and note":        {"- flour\n  sifted\n- eggs\n  - whites", "<ul><li>flour<br/>sifted</li><li>eggs<ul><li>whites</li></ul></li></ul>"},
		"abbreviated unit":            {"1 Pck. Vanillezucker", "<ul><li><strong>1 Pck.</strong> Vanillezucker</li></ul>"},
		"wikilink":                    {"1 [[Pizza Dough]]", `<ul><li><strong>1</strong> <a href="/recipes/pizza-dough">Pizza Dough</a></li></ul>`},
		"table":                       {"| a | b |\n|---|---|\n| 1 | 2 |", "<table><thead><tr><th>a</th><th>b</th></tr></thead><tbody><tr><td>1</td><td>2</td></tr></tbody></table>"},
		"HTML is sanitized":           {"1 <script>alert(1)</script><b onclick=x>egg</b>", "<ul><li><strong>1</strong> <b>egg</b></li></ul>"},
		"quantity with a comma after": {"2, maybe 3 eggs", "<ul><li><strong>2</strong>, maybe 3 eggs</li></ul>"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := RenderIngredients(tt.input)
			if err != nil {
				t.Fatalf("RenderIngredients failed: %v", err)
			}
			if got = strings.ReplaceAll(got, "\n", ""); got != tt.want {
				t.Errorf("RenderIngredients(%q)\n got %s\nwant %s", tt.input, got, tt.want)
			}
		})
	}
}
