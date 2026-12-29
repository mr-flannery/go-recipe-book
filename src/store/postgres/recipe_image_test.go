package postgres

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"sync"
	"testing"

	"github.com/mr-flannery/go-recipe-book/src/models"
	"github.com/mr-flannery/go-recipe-book/src/testutil"
	"github.com/mr-flannery/go-recipe-book/src/utils"
)

func saveRecipeWithImage(t *testing.T, store *RecipeStore, userID int, image []byte) int {
	t.Helper()
	id, err := store.Save(context.Background(), models.Recipe{
		Title: "Soup", IngredientsMD: "- water", InstructionsMD: "Boil", AuthorID: userID, Image: image,
	}, nil)
	if err != nil {
		t.Fatalf("failed to save recipe: %v", err)
	}
	return id
}

func storedThumbnail(t *testing.T, db *sql.DB, recipeID int) (thumbnail []byte, isNull bool) {
	t.Helper()
	err := db.QueryRow("SELECT image_thumbnail, image_thumbnail IS NULL FROM recipes WHERE id = $1", recipeID).Scan(&thumbnail, &isNull)
	if err != nil {
		t.Fatalf("failed to read thumbnail: %v", err)
	}
	return thumbnail, isNull
}

// makeLegacyImage turns a row into one written before the thumbnail migration.
func makeLegacyImage(t *testing.T, db *sql.DB, recipeID int) {
	t.Helper()
	if _, err := db.Exec("UPDATE recipes SET image_thumbnail = NULL, image_updated_at = NULL WHERE id = $1", recipeID); err != nil {
		t.Fatalf("failed to reset thumbnail: %v", err)
	}
}

func TestRecipeStore_Save_StoresThumbnailWhenRecipeHasImage(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	store := NewRecipeStore(testDB.DB)
	original := testutil.PNGImage(t, 1000, 800)
	id := saveRecipeWithImage(t, store, testDB.SeedUser(t, "testuser", "test@example.com", "hashedpass", false), original)

	stored, _ := storedThumbnail(t, testDB.DB, id)
	if len(stored) == 0 || len(stored) >= len(original) {
		t.Fatalf("expected a thumbnail smaller than %d bytes, got %d bytes", len(original), len(stored))
	}

	thumbnail, err := store.GetThumbnail(context.Background(), id)
	if err != nil || !bytes.Equal(thumbnail.Data, stored) {
		t.Errorf("expected stored thumbnail to be returned, error: %v", err)
	}
	image, err := store.GetImage(context.Background(), id)
	if err != nil || !bytes.Equal(image.Data, original) {
		t.Errorf("expected original image to be returned, error: %v", err)
	}
	if updatedAt, err := store.GetImageUpdatedAt(context.Background(), id); err != nil || !updatedAt.Equal(image.UpdatedAt) {
		t.Errorf("expected version %v, got %v, error: %v", image.UpdatedAt, updatedAt, err)
	}
}

func TestRecipeStore_Update_KeepsImageAndVersionWhenNoImageIsGiven(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	store := NewRecipeStore(testDB.DB)
	original := testutil.PNGImage(t, 700, 700)
	id := saveRecipeWithImage(t, store, testDB.SeedUser(t, "testuser", "test@example.com", "hashedpass", false), original)
	before, _ := store.GetThumbnail(context.Background(), id)

	recipe, err := store.GetByID(context.Background(), itoa(id))
	if err != nil {
		t.Fatalf("failed to get recipe: %v", err)
	}
	if recipe.Image != nil || recipe.ImageUpdatedAt == nil {
		t.Error("expected GetByID to report the image without loading it")
	}
	recipe.Title = "Stew"
	if err := store.Update(context.Background(), recipe, nil); err != nil {
		t.Fatalf("failed to update recipe: %v", err)
	}

	after, _ := store.GetThumbnail(context.Background(), id)
	if !after.UpdatedAt.Equal(before.UpdatedAt) || !bytes.Equal(after.Data, before.Data) {
		t.Error("expected thumbnail and version to stay the same")
	}
	if image, _ := store.GetImage(context.Background(), id); !bytes.Equal(image.Data, original) {
		t.Error("expected image to stay the same")
	}
}

func TestRecipeStore_Update_ReplacesThumbnailAndVersionWhenImageIsGiven(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	store := NewRecipeStore(testDB.DB)
	id := saveRecipeWithImage(t, store, testDB.SeedUser(t, "testuser", "test@example.com", "hashedpass", false), testutil.PNGImage(t, 700, 700))
	before, _ := store.GetThumbnail(context.Background(), id)

	recipe, _ := store.GetByID(context.Background(), itoa(id))
	recipe.Image = testutil.PNGImage(t, 900, 700)
	if err := store.Update(context.Background(), recipe, nil); err != nil {
		t.Fatalf("failed to update recipe: %v", err)
	}

	after, _ := store.GetThumbnail(context.Background(), id)
	if !after.UpdatedAt.After(before.UpdatedAt) || bytes.Equal(after.Data, before.Data) {
		t.Error("expected a new thumbnail and version")
	}
}

func TestRecipeStore_GetThumbnail_GeneratesAndStoresThumbnailWhenImageIsLegacy(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	store := NewRecipeStore(testDB.DB)
	id := saveRecipeWithImage(t, store, testDB.SeedUser(t, "testuser", "test@example.com", "hashedpass", false), testutil.PNGImage(t, 1000, 800))
	makeLegacyImage(t, testDB.DB, id)

	var wg sync.WaitGroup
	results := make([]models.RecipeImage, 5)
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var err error
			if results[i], err = store.GetThumbnail(context.Background(), id); err != nil {
				t.Errorf("failed to get thumbnail: %v", err)
			}
		}()
	}
	wg.Wait()

	stored, isNull := storedThumbnail(t, testDB.DB, id)
	if isNull || len(stored) == 0 {
		t.Fatal("expected thumbnail to be stored")
	}
	recipe, _ := store.GetByID(context.Background(), itoa(id))
	for _, result := range results {
		if !bytes.Equal(result.Data, stored) {
			t.Error("expected every request to get the stored thumbnail")
		}
		if !result.UpdatedAt.Equal(recipe.CreatedAt) {
			t.Errorf("expected creation time as version, got %v", result.UpdatedAt)
		}
	}
}

func TestRecipeStore_GetThumbnail_ReturnsOriginalWhenImageCannotBeDecoded(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	store := NewRecipeStore(testDB.DB)
	original := []byte("\x00\x00\x00\x20ftypavif not decodable")
	id := saveRecipeWithImage(t, store, testDB.SeedUser(t, "testuser", "test@example.com", "hashedpass", false), original)

	assertOriginal := func() {
		t.Helper()
		thumbnail, err := store.GetThumbnail(context.Background(), id)
		if err != nil || !bytes.Equal(thumbnail.Data, original) {
			t.Errorf("expected original image, got %d bytes, error: %v", len(thumbnail.Data), err)
		}
		if stored, isNull := storedThumbnail(t, testDB.DB, id); isNull || len(stored) != 0 {
			t.Error("expected an empty thumbnail to be stored so that generation is not repeated")
		}
	}

	assertOriginal()
	makeLegacyImage(t, testDB.DB, id)
	assertOriginal()
}

func TestRecipeStore_GetImage_ReturnsErrNoRowsWhenThereIsNoImage(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	store := NewRecipeStore(testDB.DB)
	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hashedpass", false)
	withNull := testDB.SeedRecipe(t, "No image", "- water", "Boil", userID)
	withEmpty := testDB.SeedRecipe(t, "Empty image", "- water", "Boil", userID)
	if _, err := testDB.DB.Exec("UPDATE recipes SET image = '' WHERE id = $1", withEmpty); err != nil {
		t.Fatalf("failed to set empty image: %v", err)
	}

	for _, id := range []int{withNull, withEmpty, 99999} {
		if _, err := store.GetImage(context.Background(), id); !errors.Is(err, sql.ErrNoRows) {
			t.Errorf("GetImage(%d): expected sql.ErrNoRows, got %v", id, err)
		}
		if _, err := store.GetThumbnail(context.Background(), id); !errors.Is(err, sql.ErrNoRows) {
			t.Errorf("GetThumbnail(%d): expected sql.ErrNoRows, got %v", id, err)
		}
		if _, err := store.GetImageUpdatedAt(context.Background(), id); !errors.Is(err, sql.ErrNoRows) {
			t.Errorf("GetImageUpdatedAt(%d): expected sql.ErrNoRows, got %v", id, err)
		}
	}
}

func TestRecipeStore_GetFiltered_ReportsImageOnlyWhenRecipeHasOne(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	store := NewRecipeStore(testDB.DB)
	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hashedpass", false)
	withImage := saveRecipeWithImage(t, store, userID, testutil.PNGImage(t, 10, 10))
	saveRecipeWithImage(t, store, userID, nil)

	recipes, err := store.GetFiltered(context.Background(), models.FilterParams{})
	if err != nil {
		t.Fatalf("failed to get recipes: %v", err)
	}
	if len(recipes) != 2 {
		t.Fatalf("expected 2 recipes, got %d", len(recipes))
	}
	for _, recipe := range recipes {
		if hasImage := recipe.ThumbnailURL() != ""; hasImage != (recipe.ID == withImage) {
			t.Errorf("recipe %d: unexpected thumbnail URL %q", recipe.ID, recipe.ThumbnailURL())
		}
	}
}

func TestRecipeStore_GetFiltered_DerivesSummaryAndIngredientCountFromMarkdown(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	store := NewRecipeStore(testDB.DB)
	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hashedpass", false)

	tests := []struct {
		name            string
		ingredients     string
		instructions    string
		wantIngredients int
		wantSummary     string
	}{
		{"empty", "", "", 0, ""},
		{"only whitespace", " \n ", " \n\n ", 0, ""},
		{"dashes", "- 1 cup flour\n- 2 eggs\n- salt", "Mix it", 3, "Mix it"},
		{"asterisks and numbers", "* flour\n2 eggs\n3. salt", "1. Preheat the oven.\n2. Bake.", 3, "Preheat the oven."},
		{"header, blank lines and indentation", "## Dough\n\n  - flour\n\t- eggs", "\n\n# Steps\nMix", 2, "Steps"},
		{"windows line endings", "- flour\r\n\r\n- eggs\r\n", "- Mix the flour\r\n- Bake", 2, "Mix the flour"},
		{"plain text", "flour\neggs", "Mix", 0, "Mix"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			id := testDB.SeedRecipe(t, tt.name, tt.ingredients, tt.instructions, userID)
			recipes, err := store.GetFiltered(context.Background(), models.FilterParams{Limit: 1})
			if err != nil {
				t.Fatalf("failed to get recipes: %v", err)
			}
			if len(recipes) != 1 || recipes[0].ID != id {
				t.Fatalf("expected only the newest recipe %d, got %+v", id, recipes)
			}
			if recipes[0].IngredientCount != tt.wantIngredients {
				t.Errorf("expected %d ingredients, got %d", tt.wantIngredients, recipes[0].IngredientCount)
			}
			if recipes[0].Summary != tt.wantSummary {
				t.Errorf("expected summary %q, got %q", tt.wantSummary, recipes[0].Summary)
			}
		})
	}
}

func TestRecipeStore_GetByAuthorID_ReturnsFullTextOfOwnRecipes(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	store := NewRecipeStore(testDB.DB)
	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hashedpass", false)
	otherID := testDB.SeedUser(t, "other", "other@example.com", "hashedpass", false)
	testDB.SeedRecipe(t, "Mine", "- flour\n- eggs", "Mix\nBake", userID)
	testDB.SeedRecipe(t, "Not mine", "- salt", "Stir", otherID)

	recipes, err := store.GetByAuthorID(context.Background(), userID)
	if err != nil {
		t.Fatalf("failed to get recipes: %v", err)
	}
	if len(recipes) != 1 || recipes[0].IngredientsMD != "- flour\n- eggs" || recipes[0].InstructionsMD != "Mix\nBake" {
		t.Errorf("expected own recipe with full text, got %+v", recipes)
	}
}

func TestThumbnailOrEmpty_ReturnsEmptyWhenThumbnailWouldNotBeSmaller(t *testing.T) {
	thumbnail, err := utils.GenerateThumbnail(testutil.PNGImage(t, 1000, 1000))
	if err != nil {
		t.Fatalf("failed to generate thumbnail: %v", err)
	}
	if got := thumbnailOrEmpty(context.Background(), thumbnail); got == nil || len(got) != 0 {
		t.Errorf("expected non-nil empty slice, got %d bytes", len(got))
	}
}
