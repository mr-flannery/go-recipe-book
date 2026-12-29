package main

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const modulePath = "github.com/mr-flannery/go-recipe-book/src/"

var domainPackages = []string{"domain", "recipes", "extraction", "accounts"}

// These parts of the standard library belong to adapters.
var forbiddenInDomain = []string{"database/sql", "net/http", "html/template", "os"}

func isAllowedInDomain(importPath string) bool {
	if internal, ok := strings.CutPrefix(importPath, modulePath); ok {
		return slices.Contains(domainPackages, internal)
	}
	for _, forbidden := range forbiddenInDomain {
		if importPath == forbidden || strings.HasPrefix(importPath, forbidden+"/") {
			return false
		}
	}
	firstElement, _, _ := strings.Cut(importPath, "/")
	isStandardLibrary := !strings.Contains(firstElement, ".")
	return isStandardLibrary || strings.HasPrefix(importPath, "golang.org/x/crypto/")
}

// importsOf returns the imports of all non-test files below dir, by file.
func importsOf(t *testing.T, dir string) map[string][]string {
	t.Helper()
	imports := map[string][]string{}
	err := filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, spec := range file.Imports {
			importPath, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return err
			}
			imports[path] = append(imports[path], importPath)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("failed to read imports of %s: %v", dir, err)
	}
	return imports
}

func TestDomainPackages_DoNotDependOnAdapters(t *testing.T) {
	for _, dir := range domainPackages {
		imports := importsOf(t, dir)
		if len(imports) == 0 {
			t.Errorf("found no imports in %s, has the package moved?", dir)
		}
		for file, paths := range imports {
			for _, path := range paths {
				if !isAllowedInDomain(path) {
					t.Errorf("%s must not import %s", file, path)
				}
			}
		}
	}
}

func TestDatabaseSQL_IsOnlyImportedByPostgresCode(t *testing.T) {
	allowed := []string{"adapters/postgres/", "db/", "testutil/", "main.go"}
	for file, paths := range importsOf(t, ".") {
		isAllowed := slices.ContainsFunc(allowed, func(prefix string) bool { return strings.HasPrefix(file, prefix) })
		if slices.Contains(paths, "database/sql") && !isAllowed {
			t.Errorf("%s must not import database/sql", file)
		}
	}
}

func TestIsAllowedInDomain_RejectsAdapterImports(t *testing.T) {
	tests := map[string]bool{
		"context":                     true,
		"log/slog":                    true,
		"golang.org/x/crypto/argon2":  true,
		modulePath + "recipes":        true,
		"os":                          false,
		"os/exec":                     false,
		"net/http":                    false,
		"net/url":                     true,
		"database/sql":                false,
		"html/template":               false,
		"go.opentelemetry.io/otel":    false,
		"github.com/lib/pq":           false,
		modulePath + "adapters/fakes": false,
		modulePath + "logging":        false,
		modulePath + "config":         false,
	}
	for path, want := range tests {
		if got := isAllowedInDomain(path); got != want {
			t.Errorf("isAllowedInDomain(%q) = %v, want %v", path, got, want)
		}
	}
}
