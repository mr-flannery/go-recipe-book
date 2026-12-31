package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"text/template/parse"

	"github.com/mr-flannery/go-recipe-book/src/accounts"
	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/extraction"
	"github.com/mr-flannery/go-recipe-book/src/i18n"
	"github.com/mr-flannery/go-recipe-book/src/recipes"
	"github.com/mr-flannery/go-recipe-book/src/templates"
)

var (
	translatingFunctions = []string{"i18n.T", "domain.Invalid", "domain.Forbidden"}
	errorMessageFields   = []string{"notFound", "forbidden", "failed"}
)

// computedTexts are translated without being written next to the translating function.
func computedTexts() []string {
	texts := []string{
		string(extraction.JobStatusPending), string(extraction.JobStatusProcessing),
		string(extraction.JobStatusCompleted), string(extraction.JobStatusFailed),
		string(extraction.JobTypeWebsite), string(extraction.JobTypeVideo), string(extraction.JobTypeImage),
		string(accounts.RegistrationPending), string(accounts.RegistrationApproved), string(accounts.RegistrationRejected),
		string(extraction.FeedbackTypeGood), string(extraction.FeedbackTypeMissingInfo),
		string(extraction.FeedbackTypeInaccurate), string(extraction.FeedbackTypeOther),
	}
	for _, language := range domain.Languages {
		texts = append(texts, language.Name())
	}
	for _, status := range recipes.ProposalStatuses {
		texts = append(texts, string(status))
	}
	for _, field := range recipes.ProposalFields {
		texts = append(texts, string(field))
	}
	for _, part := range recipes.TextParts {
		texts = append(texts, part.Name())
	}
	for _, theme := range accounts.AvailableThemes {
		texts = append(texts, theme.Name, theme.Description)
	}
	return texts
}

// translatableTexts maps each text to a place where it is used.
func translatableTexts(t *testing.T) map[string]string {
	t.Helper()
	texts := map[string]string{}
	for _, text := range computedTexts() {
		texts[text] = "computedTexts"
	}
	for _, tmpl := range templates.Templates[domain.English].Templates() {
		if tmpl.Tree != nil {
			collectFromTemplate(reflect.ValueOf(tmpl.Tree.Root), tmpl.Name(), texts)
		}
	}
	err := filepath.WalkDir(".", func(path string, _ fs.DirEntry, err error) error {
		if err != nil || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err == nil {
			collectFromGo(file, path, texts)
		}
		return err
	})
	if err != nil {
		t.Fatalf("failed to read the code: %v", err)
	}
	return texts
}

func collectFromTemplate(value reflect.Value, name string, texts map[string]string) {
	switch value.Kind() {
	case reflect.Interface, reflect.Pointer:
		if value.IsNil() {
			return
		}
		if command, ok := value.Interface().(*parse.CommandNode); ok && len(command.Args) > 1 {
			function, isFunction := command.Args[0].(*parse.IdentifierNode)
			text, isText := command.Args[1].(*parse.StringNode)
			if isFunction && isText && function.Ident == "t" {
				texts[text.Text] = name
			}
		}
		// Every node links back to its tree.
		if _, isTree := value.Interface().(*parse.Tree); !isTree {
			collectFromTemplate(value.Elem(), name, texts)
		}
	case reflect.Struct:
		for i := range value.NumField() {
			if value.Type().Field(i).IsExported() {
				collectFromTemplate(value.Field(i), name, texts)
			}
		}
	case reflect.Slice:
		for i := range value.Len() {
			collectFromTemplate(value.Index(i), name, texts)
		}
	}
}

func collectFromGo(file *ast.File, path string, texts map[string]string) {
	add := func(expression ast.Expr) {
		if literal, ok := expression.(*ast.BasicLit); ok && literal.Kind == token.STRING {
			if text, err := strconv.Unquote(literal.Value); err == nil {
				texts[text] = path
			}
		}
	}
	ast.Inspect(file, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.CallExpr:
			selector, ok := node.Fun.(*ast.SelectorExpr)
			if !ok {
				break
			}
			if pkg, ok := selector.X.(*ast.Ident); ok && slices.Contains(translatingFunctions, pkg.Name+"."+selector.Sel.Name) {
				for _, argument := range node.Args[:min(len(node.Args), 2)] {
					add(argument)
				}
			}
		case *ast.KeyValueExpr:
			if key, ok := node.Key.(*ast.Ident); ok && slices.Contains(errorMessageFields, key.Name) {
				add(node.Value)
			}
		case *ast.ValueSpec:
			for i, name := range node.Names {
				if strings.HasSuffix(name.Name, "Message") && i < len(node.Values) {
					add(node.Values[i])
				}
			}
		}
		return true
	})
}

func TestTranslations_CoverExactlyTheTextsInUse(t *testing.T) {
	texts := translatableTexts(t)
	for language, translations := range i18n.Translations {
		for text, place := range texts {
			if translations[text] == "" {
				t.Errorf("%s has no translation for %q (%s)", language, text, place)
			}
		}
		for text := range translations {
			if _, ok := texts[text]; !ok {
				t.Errorf("%s translates %q, which isn't used", language, text)
			}
		}
	}
}

func TestTranslations_KeepPlaceholders(t *testing.T) {
	placeholder := regexp.MustCompile(`%(\[\d+\])?[a-z]|\{\w+\}`)
	index := regexp.MustCompile(`\[\d+\]`)
	placeholdersOf := func(text string) []string {
		found := placeholder.FindAllString(text, -1)
		for i := range found {
			found[i] = strings.Replace(index.ReplaceAllString(found[i], ""), "{lowercaseField}", "{field}", 1)
		}
		slices.Sort(found)
		return found
	}
	for language, translations := range i18n.Translations {
		for text, translated := range translations {
			if want, got := placeholdersOf(text), placeholdersOf(translated); !slices.Equal(want, got) {
				t.Errorf("%s: %q has placeholders %v, but its translation has %v", language, text, want, got)
			}
		}
	}
}

func TestTranslations_AreAvailableForAllLanguages(t *testing.T) {
	for _, language := range domain.Languages {
		if i18n.Translations[language] == nil && language != domain.English {
			t.Errorf("no translations for %s", language)
		}
	}
}
