package postgres

import (
	"context"
	"strings"
	"testing"

	"github.com/mr-flannery/go-recipe-book/src/recipes"
	"github.com/mr-flannery/go-recipe-book/src/testutil"
)

func TestRecipeRepository_InsertRecipe_ReturnsIDWhenRecipeIsSaved(t *testing.T) {

	testDB := testutil.GetTestDatabase(t)

	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hashedpass", false)
	repo := NewRecipeRepository(testDB.DB)

	recipe := recipes.Recipe{
		Title:          "Test Recipe",
		Description:    "A delicious test recipe",
		IngredientsMD:  "- 1 cup flour",
		InstructionsMD: "Mix everything",
		PrepTime:       10,
		CookTime:       20,
		Calories:       300,
		Source:         "https://example.com/recipe",
		AuthorID:       userID,
	}

	id, err := repo.InsertRecipe(context.Background(), recipe)
	if err != nil {
		t.Fatalf("failed to save recipe: %v", err)
	}

	if id == 0 {
		t.Error("expected non-zero recipe ID")
	}

	saved, err := repo.GetRecipe(context.Background(), id)
	if err != nil {
		t.Fatalf("failed to get saved recipe: %v", err)
	}

	if saved.Description != "A delicious test recipe" {
		t.Errorf("expected description 'A delicious test recipe', got '%s'", saved.Description)
	}

	if saved.Source != "https://example.com/recipe" {
		t.Errorf("expected source 'https://example.com/recipe', got '%s'", saved.Source)
	}
}

func TestRecipeRepository_GetRecipe_ReturnsRecipeWhenExists(t *testing.T) {

	testDB := testutil.GetTestDatabase(t)

	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hashedpass", false)
	recipeID := testDB.SeedRecipe(t, "Test Recipe", "- flour", "Mix it", userID)
	repo := NewRecipeRepository(testDB.DB)

	recipe, err := repo.GetRecipe(context.Background(), recipeID)
	if err != nil {
		t.Fatalf("failed to get recipe: %v", err)
	}

	if recipe.Title != "Test Recipe" {
		t.Errorf("expected title 'Test Recipe', got '%s'", recipe.Title)
	}

	if recipe.AuthorID != userID {
		t.Errorf("expected author ID %d, got %d", userID, recipe.AuthorID)
	}
}

func TestRecipeRepository_GetRecipe_ReturnsErrorWhenNotFound(t *testing.T) {

	testDB := testutil.GetTestDatabase(t)

	repo := NewRecipeRepository(testDB.DB)

	_, err := repo.GetRecipe(context.Background(), 99999)
	if err == nil {
		t.Error("expected error for non-existent recipe")
	}
}

func TestRecipeRepository_UpdateRecipe_ModifiesExistingRecipe(t *testing.T) {

	testDB := testutil.GetTestDatabase(t)

	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hashedpass", false)
	recipeID := testDB.SeedRecipe(t, "Original Title", "- flour", "Mix it", userID)
	repo := NewRecipeRepository(testDB.DB)

	recipe, _ := repo.GetRecipe(context.Background(), recipeID)
	recipe.Title = "Updated Title"
	recipe.Calories = 500

	err := repo.UpdateRecipe(context.Background(), recipe)
	if err != nil {
		t.Fatalf("failed to update recipe: %v", err)
	}

	updated, _ := repo.GetRecipe(context.Background(), recipeID)
	if updated.Title != "Updated Title" {
		t.Errorf("expected title 'Updated Title', got '%s'", updated.Title)
	}
	if updated.Calories != 500 {
		t.Errorf("expected calories 500, got %d", updated.Calories)
	}
}

func TestRecipeRepository_DeleteRecipe_RemovesRecipe(t *testing.T) {

	testDB := testutil.GetTestDatabase(t)

	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hashedpass", false)
	recipeID := testDB.SeedRecipe(t, "To Delete", "- flour", "Mix it", userID)
	repo := NewRecipeRepository(testDB.DB)

	err := repo.DeleteRecipe(context.Background(), recipeID)
	if err != nil {
		t.Fatalf("failed to delete recipe: %v", err)
	}

	_, err = repo.GetRecipe(context.Background(), recipeID)
	if err == nil {
		t.Error("expected error after deleting recipe")
	}
}

func TestRecipeRepository_ListRecipes_FiltersBySearch(t *testing.T) {

	testDB := testutil.GetTestDatabase(t)

	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hashedpass", false)
	testDB.SeedRecipe(t, "Chocolate Cake", "- cocoa", "Bake it", userID)
	testDB.SeedRecipe(t, "Vanilla Ice Cream", "- vanilla", "Freeze it", userID)
	repo := NewRecipeRepository(testDB.DB)

	filter := recipes.Filter{Search: "chocolate"}
	recipes, err := repo.ListRecipes(context.Background(), filter)
	if err != nil {
		t.Fatalf("failed to filter recipes: %v", err)
	}

	if len(recipes) != 1 {
		t.Errorf("expected 1 recipe, got %d", len(recipes))
	}

	if len(recipes) > 0 && recipes[0].Title != "Chocolate Cake" {
		t.Errorf("expected 'Chocolate Cake', got '%s'", recipes[0].Title)
	}
}

func TestRecipeRepository_ListRecipes_FiltersByCalories(t *testing.T) {

	testDB := testutil.GetTestDatabase(t)

	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hashedpass", false)

	var lowCalID int
	err := testDB.DB.QueryRow(`
		INSERT INTO recipes (title, ingredients_md, instructions_md, author_id, prep_time, cook_time, calories, created_at, updated_at)
		VALUES ('Low Cal', '- lettuce', 'Toss it', $1, 5, 0, 100, NOW(), NOW())
		RETURNING id
	`, userID).Scan(&lowCalID)
	if err != nil {
		t.Fatalf("failed to seed low cal recipe: %v", err)
	}

	var highCalID int
	err = testDB.DB.QueryRow(`
		INSERT INTO recipes (title, ingredients_md, instructions_md, author_id, prep_time, cook_time, calories, created_at, updated_at)
		VALUES ('High Cal', '- butter', 'Fry it', $1, 10, 30, 800, NOW(), NOW())
		RETURNING id
	`, userID).Scan(&highCalID)
	if err != nil {
		t.Fatalf("failed to seed high cal recipe: %v", err)
	}

	repo := NewRecipeRepository(testDB.DB)

	filter := recipes.Filter{Calories: recipes.NumberFilter{Comparison: recipes.Less, Value: 500}}
	recipes, err := repo.ListRecipes(context.Background(), filter)
	if err != nil {
		t.Fatalf("failed to filter recipes: %v", err)
	}

	if len(recipes) != 1 {
		t.Errorf("expected 1 recipe with calories < 500, got %d", len(recipes))
	}
}

func TestRecipeRepository_ListRecipes_FiltersByTags(t *testing.T) {

	testDB := testutil.GetTestDatabase(t)

	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hashedpass", false)
	recipeID := testDB.SeedRecipe(t, "Tagged Recipe", "- flour", "Mix it", userID)
	testDB.SeedRecipe(t, "Untagged Recipe", "- sugar", "Stir it", userID)
	tagID := testDB.SeedTag(t, "dessert")
	testDB.SeedRecipeTag(t, recipeID, tagID)
	repo := NewRecipeRepository(testDB.DB)

	filter := recipes.Filter{Tags: []string{"dessert"}}
	recipes, err := repo.ListRecipes(context.Background(), filter)
	if err != nil {
		t.Fatalf("failed to filter recipes: %v", err)
	}

	if len(recipes) != 1 {
		t.Errorf("expected 1 recipe with tag, got %d", len(recipes))
	}

	if len(recipes) > 0 && recipes[0].Title != "Tagged Recipe" {
		t.Errorf("expected 'Tagged Recipe', got '%s'", recipes[0].Title)
	}
}

func TestRecipeRepository_ListRecipes_AppliesPagination(t *testing.T) {

	testDB := testutil.GetTestDatabase(t)

	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hashedpass", false)
	for i := 0; i < 5; i++ {
		testDB.SeedRecipe(t, "Recipe", "- flour", "Mix it", userID)
	}
	repo := NewRecipeRepository(testDB.DB)

	filter := recipes.Filter{Page: 2, PageSize: 2}
	recipes, err := repo.ListRecipes(context.Background(), filter)
	if err != nil {
		t.Fatalf("failed to filter recipes: %v", err)
	}

	if len(recipes) != 2 {
		t.Errorf("expected 2 recipes with pagination, got %d", len(recipes))
	}
}

func TestRecipeRepository_CountRecipes_ReturnsTotalCount(t *testing.T) {

	testDB := testutil.GetTestDatabase(t)

	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hashedpass", false)
	testDB.SeedRecipe(t, "Recipe 1", "- flour", "Mix it", userID)
	testDB.SeedRecipe(t, "Recipe 2", "- sugar", "Stir it", userID)
	testDB.SeedRecipe(t, "Recipe 3", "- eggs", "Beat it", userID)
	repo := NewRecipeRepository(testDB.DB)

	count, err := repo.CountRecipes(context.Background(), recipes.Filter{})
	if err != nil {
		t.Fatalf("failed to count recipes: %v", err)
	}

	if count != 3 {
		t.Errorf("expected count 3, got %d", count)
	}
}

func TestRecipeRepository_GetRandomRecipeID_ReturnsValidID(t *testing.T) {

	testDB := testutil.GetTestDatabase(t)

	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hashedpass", false)
	testDB.SeedRecipe(t, "Recipe 1", "- flour", "Mix it", userID)
	repo := NewRecipeRepository(testDB.DB)

	id, err := repo.GetRandomRecipeID(context.Background())
	if err != nil {
		t.Fatalf("failed to get random ID: %v", err)
	}

	if id == 0 {
		t.Error("expected non-zero random ID")
	}
}

func TestRecipeRepository_GetRandomRecipeID_ReturnsErrorWhenNoRecipes(t *testing.T) {

	testDB := testutil.GetTestDatabase(t)

	repo := NewRecipeRepository(testDB.DB)

	_, err := repo.GetRandomRecipeID(context.Background())
	if err == nil {
		t.Error("expected error when no recipes exist")
	}
}

func TestRecipeRepository_SearchRecipesByTitle_ReturnsMatchingRecipes(t *testing.T) {

	testDB := testutil.GetTestDatabase(t)

	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hashedpass", false)
	testDB.SeedRecipe(t, "Chocolate Cake", "- cocoa", "Bake it", userID)
	testDB.SeedRecipe(t, "Carrot Cake", "- carrots", "Bake it too", userID)
	testDB.SeedRecipe(t, "Vanilla Ice Cream", "- vanilla", "Freeze it", userID)
	repo := NewRecipeRepository(testDB.DB)

	t.Run("finds recipes matching query", func(t *testing.T) {
		results, err := repo.SearchRecipesByTitle(context.Background(), "cake", 10)
		if err != nil {
			t.Fatalf("failed to search recipes: %v", err)
		}

		if len(results) != 2 {
			t.Errorf("expected 2 recipes matching 'cake', got %d", len(results))
		}
	})

	t.Run("search is case-insensitive", func(t *testing.T) {
		results, err := repo.SearchRecipesByTitle(context.Background(), "CHOCOLATE", 10)
		if err != nil {
			t.Fatalf("failed to search recipes: %v", err)
		}

		if len(results) != 1 {
			t.Errorf("expected 1 recipe matching 'CHOCOLATE', got %d", len(results))
		}
		if len(results) > 0 && results[0].Title != "Chocolate Cake" {
			t.Errorf("expected 'Chocolate Cake', got '%s'", results[0].Title)
		}
	})

	t.Run("respects limit parameter", func(t *testing.T) {
		results, err := repo.SearchRecipesByTitle(context.Background(), "cake", 1)
		if err != nil {
			t.Fatalf("failed to search recipes: %v", err)
		}

		if len(results) != 1 {
			t.Errorf("expected 1 recipe with limit 1, got %d", len(results))
		}
	})

	t.Run("returns empty slice when no matches", func(t *testing.T) {
		results, err := repo.SearchRecipesByTitle(context.Background(), "pizza", 10)
		if err != nil {
			t.Fatalf("failed to search recipes: %v", err)
		}

		if len(results) != 0 {
			t.Errorf("expected 0 recipes matching 'pizza', got %d", len(results))
		}
	})
}

func TestRecipeRepository_SearchIngredients_ListsNamesThatStartWithQueryFirst(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	if _, err := testDB.DB.Exec("INSERT INTO ingredients (name) VALUES ('Aaxyz'), ('Xyz'), ('xyzzy') ON CONFLICT DO NOTHING"); err != nil {
		t.Fatalf("failed to insert ingredients: %v", err)
	}

	names, err := NewRecipeRepository(testDB.DB).SearchIngredients(context.Background(), "Xyz", 2)

	if err != nil || strings.Join(names, ",") != "Xyz,xyzzy" {
		t.Errorf("expected Xyz and xyzzy, got %v, %v", names, err)
	}
}
