package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/mr-flannery/go-recipe-book/src/recipes"
)

// RecipeRepository implements recipes.Repository.
type RecipeRepository struct {
	session
}

func NewRecipeRepository(db *sql.DB) *RecipeRepository {
	return &RecipeRepository{newSession(db)}
}

func (r *RecipeRepository) Atomically(ctx context.Context, run func(tx recipes.Repository) error) error {
	return r.atomically(ctx, func(tx session) error { return run(&RecipeRepository{tx}) })
}

const recipeColumns = "r.id, r.title, COALESCE(r.description, ''), r.ingredients_md, r.instructions_md, r.prep_time, r.cook_time, r.calories, COALESCE(r.source, ''), COALESCE(r.language, ''), COALESCE(r.author_id, 0), " + nullableImageUpdatedAtExpr + ", r.parent_id, r.extraction_job_id, r.created_at, r.updated_at"

func scanRecipe(row scanner) (recipes.Recipe, error) {
	var recipe recipes.Recipe
	err := row.Scan(&recipe.ID, &recipe.Title, &recipe.Description, &recipe.IngredientsMD, &recipe.InstructionsMD, &recipe.PrepTime, &recipe.CookTime, &recipe.Calories, &recipe.Source, &recipe.Language, &recipe.AuthorID, &recipe.ImageUpdatedAt, &recipe.ParentID, &recipe.ExtractionJobID, &recipe.CreatedAt, &recipe.UpdatedAt)
	if err != nil {
		return recipes.Recipe{}, notFoundOr(err)
	}
	return recipe, nil
}

func (r *RecipeRepository) InsertRecipe(ctx context.Context, recipe recipes.Recipe) (int, error) {
	var id int
	err := r.QueryRowContext(ctx, `
		INSERT INTO recipes (title, description, ingredients_md, instructions_md, prep_time, cook_time, calories, source, author_id, parent_id, created_at, updated_at, extraction_job_id, language)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, NULLIF($14, ''))
		ON CONFLICT (extraction_job_id) DO NOTHING RETURNING id`,
		recipe.Title, recipe.Description, recipe.IngredientsMD, recipe.InstructionsMD, recipe.PrepTime, recipe.CookTime, recipe.Calories, recipe.Source, recipe.AuthorID, recipe.ParentID, recipe.CreatedAt, recipe.UpdatedAt, recipe.ExtractionJobID, recipe.Language,
	).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, recipes.ErrJobHasRecipe
	}
	return id, err
}

func (r *RecipeRepository) UpdateRecipe(ctx context.Context, recipe recipes.Recipe) error {
	_, err := r.ExecContext(ctx, `
		UPDATE recipes SET title = $2, description = $3, ingredients_md = $4, instructions_md = $5, prep_time = $6, cook_time = $7, calories = $8, source = $9, updated_at = $10, language = NULLIF($11, '')
		WHERE id = $1`,
		recipe.ID, recipe.Title, recipe.Description, recipe.IngredientsMD, recipe.InstructionsMD, recipe.PrepTime, recipe.CookTime, recipe.Calories, recipe.Source, recipe.UpdatedAt, recipe.Language)
	return err
}

func (r *RecipeRepository) DeleteRecipe(ctx context.Context, recipeID int) error {
	_, err := r.ExecContext(ctx, "DELETE FROM recipes WHERE id = $1", recipeID)
	return err
}

func (r *RecipeRepository) GetRecipe(ctx context.Context, recipeID int) (recipes.Recipe, error) {
	return scanRecipe(r.QueryRowContext(ctx, "SELECT "+recipeColumns+" FROM recipes r WHERE r.id = $1", recipeID))
}

func (r *RecipeRepository) GetRecipeByExtractionJob(ctx context.Context, jobID int) (recipes.Recipe, error) {
	return scanRecipe(r.QueryRowContext(ctx, "SELECT "+recipeColumns+" FROM recipes r WHERE r.extraction_job_id = $1", jobID))
}

func (r *RecipeRepository) GetRecipesByAuthor(ctx context.Context, authorID int) ([]recipes.Recipe, error) {
	return queryAll(ctx, r, "recipes", scanRecipe, "SELECT "+recipeColumns+" FROM recipes r WHERE r.author_id = $1 ORDER BY r.created_at DESC", authorID)
}

// queryBuilder collects the arguments of a query while it is being put together.
type queryBuilder struct {
	strings.Builder
	args []any
}

// add appends text in which every ? stands for the argument.
func (b *queryBuilder) add(text string, arg any) {
	b.args = append(b.args, arg)
	b.WriteString(strings.ReplaceAll(text, "?", fmt.Sprintf("$%d", len(b.args))))
}

var comparisonOperators = map[recipes.Comparison]string{
	recipes.Equal:          "=",
	recipes.Greater:        ">",
	recipes.GreaterOrEqual: ">=",
	recipes.Less:           "<",
	recipes.LessOrEqual:    "<=",
}

func (b *queryBuilder) addNumberFilter(column string, filter recipes.NumberFilter) {
	operator, isKnown := comparisonOperators[filter.Comparison]
	if filter.IsSet() && isKnown {
		b.add(" AND "+column+" "+operator+" ?", filter.Value)
	}
}

// containsPattern is meant for comparing with LIKE to a lowercase text.
func containsPattern(text string) string {
	return "%" + strings.ToLower(text) + "%"
}

func (b *queryBuilder) addMatchingRecipes(filter recipes.Filter) {
	b.WriteString(" FROM recipes r")
	searchedColumns := []string{"r.title", "r.ingredients_md", "r.instructions_md"}
	if filter.Search != "" {
		b.WriteString(" LEFT JOIN recipe_tags rt ON r.id = rt.recipe_id LEFT JOIN tags t ON rt.tag_id = t.id")
		searchedColumns = append(searchedColumns, "t.name")
		if filter.UserTagOwnerID > 0 {
			b.add(" LEFT JOIN user_tags ut ON r.id = ut.recipe_id AND ut.user_id = ?", filter.UserTagOwnerID)
			searchedColumns = append(searchedColumns, "ut.name")
		}
	}

	b.WriteString(" WHERE 1=1")
	if filter.Search != "" {
		b.add(" AND (LOWER("+strings.Join(searchedColumns, ") LIKE ? OR LOWER(")+") LIKE ?"+
			" OR EXISTS (SELECT 1 FROM recipe_translations st WHERE st.recipe_id = r.id"+
			" AND (LOWER(st.title) LIKE ? OR LOWER(st.ingredients_md) LIKE ? OR LOWER(st.instructions_md) LIKE ?)))", containsPattern(filter.Search))
	}
	for _, name := range filter.Tags {
		b.add(" AND r.id IN (SELECT rt2.recipe_id FROM recipe_tags rt2 INNER JOIN tags t2 ON rt2.tag_id = t2.id WHERE t2.name = ?)", name)
	}
	for _, name := range filter.UserTags {
		b.add(" AND r.id IN (SELECT ut2.recipe_id FROM user_tags ut2 WHERE ut2.user_id = ?", filter.UserTagOwnerID)
		b.add(" AND ut2.name = ?)", name)
	}
	b.addNumberFilter("r.calories", filter.Calories)
	b.addNumberFilter("r.prep_time", filter.PrepTime)
	b.addNumberFilter("r.cook_time", filter.CookTime)
	if filter.AuthorID > 0 {
		b.add(" AND (r.author_id = ?", filter.AuthorID)
		if filter.IncludeOrphaned {
			b.WriteString(" OR r.author_id IS NULL")
		}
		b.WriteString(")")
	}
}

// ListRecipes only reads the start of the instructions, because they can be long.
func (r *RecipeRepository) ListRecipes(ctx context.Context, filter recipes.Filter) ([]recipes.RecipeListItem, error) {
	var b queryBuilder
	b.add("SELECT r.id, COALESCE(tr.title, r.title), COALESCE(tr.ingredients_md, r.ingredients_md), COALESCE(left(substring(COALESCE(tr.instructions_md, r.instructions_md) from '\\S.*'), ?), ''), r.prep_time, r.cook_time, r.calories, COALESCE(r.author_id, 0), "+nullableImageUpdatedAtExpr, recipes.SummarySourceLength)
	b.WriteString(" FROM recipes r JOIN (SELECT DISTINCT r.id, r.created_at")
	b.addMatchingRecipes(filter)
	b.WriteString(" ORDER BY r.created_at DESC, r.id DESC")
	if filter.PageSize > 0 {
		b.add(" LIMIT ?", filter.PageSize)
		b.add(" OFFSET ?", filter.Offset())
	}
	b.add(") page ON page.id = r.id LEFT JOIN recipe_translations tr ON tr.recipe_id = r.id AND tr.language = ?", filter.Language)
	b.WriteString(" ORDER BY r.created_at DESC, r.id DESC")

	return queryAll(ctx, r, "filtered recipes", func(row scanner) (recipes.RecipeListItem, error) {
		var item recipes.RecipeListItem
		err := row.Scan(&item.ID, &item.Title, &item.IngredientsMD, &item.InstructionsStart, &item.PrepTime, &item.CookTime, &item.Calories, &item.AuthorID, &item.ImageUpdatedAt)
		return item, err
	}, b.String(), b.args...)
}

func (r *RecipeRepository) CountRecipes(ctx context.Context, filter recipes.Filter) (int, error) {
	var b queryBuilder
	b.WriteString("SELECT COUNT(DISTINCT r.id)")
	b.addMatchingRecipes(filter)

	count, err := scanValue[int](r.QueryRowContext(ctx, b.String(), b.args...))
	if err != nil {
		return 0, fmt.Errorf("failed to count filtered recipes: %w", err)
	}
	return count, nil
}

func (r *RecipeRepository) GetRandomRecipeID(ctx context.Context) (int, error) {
	id, err := scanValue[int](r.QueryRowContext(ctx, "SELECT id FROM recipes ORDER BY RANDOM() LIMIT 1"))
	if err != nil {
		return 0, fmt.Errorf("failed to get random recipe: %w", notFoundOr(err))
	}
	return id, nil
}

func (r *RecipeRepository) SearchRecipesByTitle(ctx context.Context, query string, limit int) ([]recipes.RecipeSearchResult, error) {
	return queryAll(ctx, r, "recipe search results", func(row scanner) (recipes.RecipeSearchResult, error) {
		var result recipes.RecipeSearchResult
		err := row.Scan(&result.ID, &result.Title)
		return result, err
	}, "SELECT id, title FROM recipes WHERE LOWER(title) LIKE $1 ORDER BY title LIMIT $2", containsPattern(query), limit)
}

func (r *RecipeRepository) SearchIngredients(ctx context.Context, query string, limit int) ([]string, error) {
	return queryAll(ctx, r, "ingredients", scanValue[string],
		"SELECT name FROM ingredients WHERE LOWER(name) LIKE $1 ORDER BY NOT starts_with(LOWER(name), LOWER($2)), name LIMIT $3", containsPattern(query), query, limit)
}
