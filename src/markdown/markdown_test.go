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

func TestRender_ProcessesIngredientSyntax(t *testing.T) {
	tests := []struct {
		name         string
		input        string
		wantContains []string
	}{
		{
			name:  "single ingredient",
			input: "@ingredient{flour|2 cups}",
			wantContains: []string{
				`<span class="ingredient" data-name="flour">2 cups flour</span>`,
			},
		},
		{
			name:  "ingredient with spaces in name",
			input: "@ingredient{olive oil|3 tbsp}",
			wantContains: []string{
				`<span class="ingredient" data-name="olive oil">3 tbsp olive oil</span>`,
			},
		},
		{
			name:  "multiple ingredients",
			input: "@ingredient{sugar|1 cup} and @ingredient{butter|2 tbsp}",
			wantContains: []string{
				`data-name="sugar">1 cup sugar</span>`,
				`data-name="butter">2 tbsp butter</span>`,
			},
		},
		{
			name:  "ingredient in list",
			input: "- @ingredient{eggs|3}",
			wantContains: []string{
				`<span class="ingredient" data-name="eggs">3 eggs</span>`,
			},
		},
		{
			name:  "trims whitespace in name and quantity",
			input: "@ingredient{ salt | 1 tsp }",
			wantContains: []string{
				`data-name="salt">1 tsp salt</span>`,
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

func TestRender_CombinesIngredientAndWikilink(t *testing.T) {
	input := "Use @ingredient{butter|2 tbsp} from [[Homemade Butter]]"

	result, err := Render(input)
	if err != nil {
		t.Fatalf("Render failed: %v", err)
	}

	if !strings.Contains(result, `data-name="butter">2 tbsp butter</span>`) {
		t.Errorf("expected ingredient span, got %q", result)
	}
	if !strings.Contains(result, `href="/recipes/homemade-butter"`) {
		t.Errorf("expected wikilink href, got %q", result)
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

func TestProcessIngredients_HandlesEdgeCases(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "no ingredients",
			input: "plain text",
			want:  "plain text",
		},
		{
			name:  "incomplete syntax - no closing brace",
			input: "@ingredient{flour|2 cups",
			want:  "@ingredient{flour|2 cups",
		},
		{
			name:  "incomplete syntax - no pipe",
			input: "@ingredient{flour}",
			want:  "@ingredient{flour}",
		},
		{
			name:  "incomplete syntax before a valid ingredient",
			input: "- @ingredient{peter]enis}\n- @ingredient{Mehl|250 g}",
			want:  "- @ingredient{peter]enis}\n- <span class=\"ingredient\" data-name=\"Mehl\">250 g Mehl</span>",
		},
		{
			name:  "incomplete syntax before a valid ingredient on the same line",
			input: "@ingredient{salt} and @ingredient{flour|2 cups}",
			want:  `@ingredient{salt} and <span class="ingredient" data-name="flour">2 cups flour</span>`,
		},
		{
			name:  "no closing brace before a valid ingredient",
			input: "@ingredient{salt|1 tsp\n@ingredient{flour|2 cups}",
			want:  "@ingredient{salt|1 tsp\n<span class=\"ingredient\" data-name=\"flour\">2 cups flour</span>",
		},
		{
			name:  "valid syntax",
			input: "@ingredient{flour|2 cups}",
			want:  `<span class="ingredient" data-name="flour">2 cups flour</span>`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := processIngredients(tt.input)
			if got != tt.want {
				t.Errorf("processIngredients(%q) = %q, want %q", tt.input, got, tt.want)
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

func TestRender_EscapesIngredientWhenItContainsHTML(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "attribute breakout in name",
			input: `@ingredient{x" onmouseover="alert(1)|1}`,
			want:  `<p><span class="ingredient" data-name="x&#34; onmouseover=&#34;alert(1)">1 x&#34; onmouseover=&#34;alert(1)</span></p>`,
		},
		{
			name:  "tag in name",
			input: `@ingredient{"><script>alert(1)</script>|1}`,
			want:  `<p><span class="ingredient" data-name="&#34;&gt;&lt;script&gt;alert(1)&lt;/script&gt;">1 &#34;&gt;&lt;script&gt;alert(1)&lt;/script&gt;</span></p>`,
		},
		{
			name:  "tag in quantity",
			input: `@ingredient{salt|<img src=x onerror=alert(1)>}`,
			want:  `<p><span class="ingredient" data-name="salt">&lt;img src=x onerror=alert(1)&gt; salt</span></p>`,
		},
		{
			name:  "ordinary punctuation",
			input: `@ingredient{M&M's|< 1 cup}`,
			want:  `<p><span class="ingredient" data-name="M&amp;M&#39;s">&lt; 1 cup M&amp;M&#39;s</span></p>`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Render(tt.input)
			if err != nil {
				t.Fatalf("Render failed: %v", err)
			}
			if strings.TrimSpace(got) != tt.want {
				t.Errorf("Render(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestProcessIngredients_EscapesNameAndQuantityWhenTheyContainHTML(t *testing.T) {
	got := processIngredients(`@ingredient{a"b|<i>}`)
	want := `<span class="ingredient" data-name="a&#34;b">&lt;i&gt; a&#34;b</span>`
	if got != want {
		t.Errorf("processIngredients() = %q, want %q", got, want)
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
