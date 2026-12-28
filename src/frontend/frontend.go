package frontend

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"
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
