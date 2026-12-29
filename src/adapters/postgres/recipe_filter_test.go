package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/recipes"
	"github.com/mr-flannery/go-recipe-book/src/testutil"
)

func TestRecipeRepository_ListAndCountRecipes_ApplySameFilter(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	repo := NewRecipeRepository(testDB.DB)
	ownerID := testDB.SeedUser(t, "owner", "owner@example.com", "hash", false)
	otherID := testDB.SeedUser(t, "other", "other@example.com", "hash", false)
	soup := testDB.SeedRecipe(t, "Soup", "- water", "Boil", ownerID)
	cake := testDB.SeedRecipe(t, "Cake", "- flour", "Bake", otherID)
	if _, err := testDB.DB.Exec("UPDATE recipes SET calories = id * 100, prep_time = id * 10, cook_time = id"); err != nil {
		t.Fatalf("failed to set numbers: %v", err)
	}
	testDB.SeedRecipeTag(t, soup, testDB.SeedTag(t, "quick"))
	testDB.SeedUserTag(t, ownerID, cake, "favorite")
	testDB.SeedUserTag(t, otherID, soup, "favorite")

	tests := []struct {
		name   string
		filter recipes.Filter
		want   []int
	}{
		{"no filter", recipes.Filter{}, []int{cake, soup}},
		{"equal", recipes.Filter{Calories: recipes.NumberFilter{Comparison: recipes.Equal, Value: soup * 100}}, []int{soup}},
		{"greater", recipes.Filter{Calories: recipes.NumberFilter{Comparison: recipes.Greater, Value: soup * 100}}, []int{cake}},
		{"greater or equal", recipes.Filter{PrepTime: recipes.NumberFilter{Comparison: recipes.GreaterOrEqual, Value: soup * 10}}, []int{cake, soup}},
		{"less", recipes.Filter{PrepTime: recipes.NumberFilter{Comparison: recipes.Less, Value: cake * 10}}, []int{soup}},
		{"less or equal", recipes.Filter{CookTime: recipes.NumberFilter{Comparison: recipes.LessOrEqual, Value: soup}}, []int{soup}},
		{"unset number", recipes.Filter{CookTime: recipes.NumberFilter{Comparison: recipes.Less}}, []int{cake, soup}},
		{"author", recipes.Filter{AuthorID: ownerID}, []int{soup}},
		{"tag", recipes.Filter{Tags: []string{"quick"}}, []int{soup}},
		{"own personal tag", recipes.Filter{UserTags: []string{"favorite"}, UserTagOwnerID: ownerID}, []int{cake}},
		{"search in tags", recipes.Filter{Search: "QUICK"}, []int{soup}},
		{"search without personal tags", recipes.Filter{Search: "favorite"}, nil},
		{"search with personal tags", recipes.Filter{Search: "favorite", UserTagOwnerID: ownerID}, []int{cake}},
		{"combined", recipes.Filter{Search: "boil", Tags: []string{"quick"}, AuthorID: ownerID, CookTime: recipes.NumberFilter{Comparison: recipes.Equal, Value: soup}}, []int{soup}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			items, err := repo.ListRecipes(context.Background(), tt.filter)
			if err != nil {
				t.Fatalf("failed to list recipes: %v", err)
			}
			count, err := repo.CountRecipes(context.Background(), tt.filter)
			if err != nil {
				t.Fatalf("failed to count recipes: %v", err)
			}
			if len(items) != len(tt.want) || count != len(tt.want) {
				t.Fatalf("expected %v, got %d items and count %d", tt.want, len(items), count)
			}
			for i, item := range items {
				if item.ID != tt.want[i] {
					t.Errorf("expected recipe %d at position %d, got %d", tt.want[i], i, item.ID)
				}
			}
		})
	}
}

func TestRecipeRepository_SetMissingThumbnail_KeepsExistingThumbnailAndNewerImage(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	repo := NewRecipeRepository(testDB.DB)
	id := testDB.SeedRecipe(t, "Soup", "- water", "Boil", testDB.SeedUser(t, "testuser", "test@example.com", "hash", false))
	version := time.Now().Truncate(time.Microsecond)
	ctx := context.Background()

	steps := []struct {
		name      string
		existing  []byte
		forImage  time.Time
		wantIsNew bool
	}{
		{"missing", nil, version, true},
		{"already generated", []byte("old"), version, false},
		{"generated but empty", []byte{}, version, false},
		{"image was replaced meanwhile", nil, version.Add(-time.Second), false},
	}
	for _, tt := range steps {
		t.Run(tt.name, func(t *testing.T) {
			if err := repo.SetImage(ctx, id, []byte("image"), tt.existing, version); err != nil {
				t.Fatalf("failed to set image: %v", err)
			}
			if err := repo.SetMissingThumbnail(ctx, id, []byte("new"), tt.forImage); err != nil {
				t.Fatalf("failed to set thumbnail: %v", err)
			}
			thumbnail, err := repo.GetThumbnail(ctx, id)
			if err != nil {
				t.Fatalf("failed to get thumbnail: %v", err)
			}
			if isNew := string(thumbnail.Data) == "new"; isNew != tt.wantIsNew {
				t.Errorf("expected the thumbnail to be stored: %v, got %q", tt.wantIsNew, thumbnail.Data)
			}
		})
	}
}
