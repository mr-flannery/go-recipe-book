package templates

import (
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/accounts"
	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/frontend"
	"github.com/mr-flannery/go-recipe-book/src/i18n"
	"github.com/mr-flannery/go-recipe-book/src/markdown"
	"github.com/mr-flannery/go-recipe-book/src/recipes"
	"github.com/mr-flannery/go-recipe-book/src/utils"
)

var themeStylesheets = map[string]string{
	accounts.ThemeEditorial:   "css/editorial.css",
	accounts.ThemeNightowl:    "css/nightowl.css",
	accounts.ThemeBistro:      "css/bistro.css",
	accounts.ThemeSpeakeasy:   "css/speakeasy.css",
	accounts.ThemePizzeriaV3:  "css/pizzeria-v3.css",
	accounts.ThemePizzeriaV4:  "css/pizzeria-v4.css",
	accounts.ThemePizzeriaV8:  "css/pizzeria-v8.css",
	accounts.ThemePizzeriaV9:  "css/pizzeria-v9.css",
	accounts.ThemePizzeriaV10: "css/pizzeria-v10.css",
}

func stylesheetForTheme(theme string) (string, error) {
	path, ok := themeStylesheets[theme]
	if !ok {
		path = themeStylesheets[accounts.DefaultTheme]
	}
	return frontend.StaticURL(path)
}

var funcMap = template.FuncMap{
	"stylesheet":   stylesheetForTheme,
	"npmAsset":     frontend.AssetURL,
	"staticURL":    frontend.StaticURL,
	"imageURL":     imageURL,
	"thumbnailURL": thumbnailURL,
	"now":          time.Now,
	"languages":    func() []domain.Language { return domain.Languages },
	// These two are replaced for each language.
	"t":    translator(domain.English),
	"lang": func() domain.Language { return domain.English },
	"dict": func(values ...any) map[string]any {
		if len(values)%2 != 0 {
			panic("dict requires even number of arguments")
		}
		m := make(map[string]any, len(values)/2)
		for i := 0; i < len(values); i += 2 {
			key, ok := values[i].(string)
			if !ok {
				panic("dict keys must be strings")
			}
			m[key] = values[i+1]
		}
		return m
	},
	"joinTagNames": func(tags []recipes.Tag) string {
		return strings.Join(recipes.TagNames(tags), ",")
	},
	"renderMarkdown":    markdownRenderer(markdown.Render),
	"renderIngredients": markdownRenderer(markdown.RenderIngredients),
	"add": func(a, b int) int {
		return a + b
	},
	"subtract": func(a, b int) int {
		return a - b
	},
	"slice": func(items ...any) []any {
		return items
	},
	"renderSource": func(source string) template.HTML {
		if source == "" {
			return ""
		}
		source = strings.TrimSpace(source)
		parsed, err := url.Parse(source)
		if err == nil && (parsed.Scheme == "http" || parsed.Scheme == "https") {
			escaped := template.HTMLEscapeString(source)
			return template.HTML(`<a href="` + escaped + `" target="_blank" rel="noopener noreferrer">` + escaped + `</a>`)
		}
		return template.HTML(template.HTMLEscapeString(source))
	},
}

func markdownRenderer(render func(source string) (string, error)) func(source string) template.HTML {
	return func(source string) template.HTML {
		html, err := render(source)
		if err != nil {
			slog.Error("Failed to render markdown", "error", err)
			return template.HTML(template.HTMLEscapeString(source))
		}
		return template.HTML(html)
	}
}

// translator accepts any string type, so that templates can translate statuses. Dates are
// translated by their layout: {{.CreatedAt.Format (t "Jan 2, 2006")}}.
func translator(language domain.Language) func(text any, args ...any) string {
	return func(text any, args ...any) string {
		return i18n.Translate(language, fmt.Sprint(text), args...)
	}
}

// loadTemplates returns the same templates for each language, with different functions.
func loadTemplates(root string) (map[domain.Language]*template.Template, error) {
	var files []string

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if !d.IsDir() && strings.HasSuffix(path, ".gohtml") {
			files = append(files, path)
		}
		return nil
	})

	if err != nil {
		return nil, err
	}

	parsed, err := template.New("").Funcs(funcMap).ParseFiles(files...)
	if err != nil {
		return nil, err
	}

	localized := make(map[domain.Language]*template.Template, len(domain.Languages))
	for _, language := range domain.Languages {
		clone, err := parsed.Clone()
		if err != nil {
			return nil, err
		}
		localized[language] = clone.Funcs(template.FuncMap{
			"t":    translator(language),
			"lang": func() domain.Language { return language },
		})
	}
	return localized, nil
}

var Templates = mustLoadTemplates()

func mustLoadTemplates() map[domain.Language]*template.Template {
	localized, err := loadTemplates(filepath.Join(utils.GetBasePath(), "src", "templates"))
	if err != nil {
		panic(err)
	}
	return localized
}
