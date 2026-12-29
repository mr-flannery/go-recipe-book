package recipes_test

import (
	"os"
	"testing"

	"github.com/mr-flannery/go-recipe-book/src/testutil"
)

func TestMain(m *testing.M) {
	if testutil.IsShortMode() {
		os.Exit(m.Run())
	}

	testutil.SetupSharedTestDatabase()
	code := m.Run()
	testutil.TeardownSharedTestDatabase()
	os.Exit(code)
}
