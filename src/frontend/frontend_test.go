package frontend

import (
	"regexp"
	"testing"
)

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

func TestStaticURL_ContainsHashOfFile(t *testing.T) {
	got, err := StaticURL("css/editorial.css")
	if err != nil || !regexp.MustCompile(`^/static/css/editorial\.css\?v=[0-9a-f]{12}$`).MatchString(got) {
		t.Errorf("unexpected URL %q (%v)", got, err)
	}
	other, err := StaticURL("js/form-validation.js")
	if err != nil || got[len(got)-12:] == other[len(other)-12:] {
		t.Errorf("expected another hash for another file, got %q and %q (%v)", got, other, err)
	}
}

func TestStaticURL_ReturnsErrorWhenFileIsMissing(t *testing.T) {
	if got, err := StaticURL("css/missing.css"); err == nil {
		t.Errorf("expected an error, got %s", got)
	}
}
