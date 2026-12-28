package frontend

import "testing"

func TestAssetURL_ContainsPackageVersion(t *testing.T) {
	got, err := AssetURL("htmx.org/dist/htmx.min.js")
	want := "/static/npm/htmx.org/dist/htmx.min.js?v=" + packages.Dependencies["htmx.org"]
	if err != nil || got != want {
		t.Errorf("expected %s, got %s (%v)", want, got, err)
	}
}

func TestAssetURL_ReturnsErrorWhenFileIsNotListed(t *testing.T) {
	if got, err := AssetURL("htmx.org/dist/missing.js"); err == nil {
		t.Errorf("expected an error, got %s", got)
	}
}

func TestPackages_EveryAssetBelongsToADependency(t *testing.T) {
	for name := range packages.Assets {
		if packages.Dependencies[name] == "" {
			t.Errorf("%s has assets but is not a dependency", name)
		}
	}
}
