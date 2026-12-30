package frontend

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/mr-flannery/go-recipe-book/src/utils"
)

//go:embed package.json
var packageJSON []byte

type manifest struct {
	Dependencies map[string]string   `json:"dependencies"`
	Assets       map[string][]string `json:"assets"`
}

var packages = mustParse(packageJSON)

func mustParse(data []byte) manifest {
	var m manifest
	if err := json.Unmarshal(data, &m); err != nil {
		panic(fmt.Sprintf("failed to parse package.json: %v", err))
	}
	return m
}

// AssetURL expects a path like "htmx.org/dist/htmx.min.js". The URL contains the
// package version, so that browsers don't use a cached file after an update.
func AssetURL(path string) (string, error) {
	name, file, _ := strings.Cut(path, "/")
	if !slices.Contains(packages.Assets[name], file) {
		return "", fmt.Errorf("%s is not listed under assets in src/frontend/package.json", path)
	}
	return "/static/npm/" + path + "?v=" + url.QueryEscape(packages.Dependencies[name]), nil
}

var fileHashes sync.Map

// StaticURL expects a path below src/static like "css/editorial.css". The URL contains a hash of
// the file, so that browsers don't use a cached file after a release that changes it.
func StaticURL(path string) (string, error) {
	hash, known := fileHashes.Load(path)
	if !known {
		content, err := os.ReadFile(filepath.Join(utils.GetBasePath(), "src", "static", filepath.FromSlash(path)))
		if err != nil {
			return "", fmt.Errorf("failed to read static file: %w", err)
		}
		sum := sha256.Sum256(content)
		hash = hex.EncodeToString(sum[:6])
		fileHashes.Store(path, hash)
	}
	return fmt.Sprintf("/static/%s?v=%s", path, hash), nil
}
