package postgres

import (
	"context"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/recipes"
)

const translationColumns = "tr.recipe_id, tr.language, tr.title, tr.description, tr.ingredients_md, tr.instructions_md, tr.source_fingerprint, tr.is_edited, tr.mistakes, tr.updated_at"

func scanTranslation(row scanner) (recipes.Translation, error) {
	var t recipes.Translation
	err := row.Scan(&t.RecipeID, &t.Language, &t.Title, &t.Description, &t.IngredientsMD, &t.InstructionsMD, &t.SourceFingerprint, &t.IsEdited, asJSON(&t.Mistakes), &t.UpdatedAt)
	return t, err
}

func (r *RecipeRepository) SetRecipeLanguage(ctx context.Context, recipeID int, language domain.Language) error {
	_, err := r.ExecContext(ctx, "UPDATE recipes SET language = NULLIF($2, '') WHERE id = $1", recipeID, language)
	return err
}

func (r *RecipeRepository) GetTranslations(ctx context.Context, recipeID int) ([]recipes.Translation, error) {
	return queryAll(ctx, r, "translations", scanTranslation,
		"SELECT "+translationColumns+" FROM recipe_translations tr WHERE tr.recipe_id = $1", recipeID)
}

func (r *RecipeRepository) GetEditedTranslationsByAuthor(ctx context.Context, authorID int) ([]recipes.Translation, error) {
	return queryAll(ctx, r, "edited translations", scanTranslation,
		"SELECT "+translationColumns+" FROM recipe_translations tr JOIN recipes r ON r.id = tr.recipe_id WHERE r.author_id = $1 AND tr.is_edited ORDER BY tr.recipe_id, tr.language", authorID)
}

func (r *RecipeRepository) SaveTranslation(ctx context.Context, t recipes.Translation) error {
	_, err := r.ExecContext(ctx, `
		INSERT INTO recipe_translations (recipe_id, language, title, description, ingredients_md, instructions_md, source_fingerprint, is_edited, mistakes, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		ON CONFLICT (recipe_id, language) DO UPDATE SET
			title = EXCLUDED.title, description = EXCLUDED.description, ingredients_md = EXCLUDED.ingredients_md, instructions_md = EXCLUDED.instructions_md,
			source_fingerprint = EXCLUDED.source_fingerprint, is_edited = EXCLUDED.is_edited, mistakes = EXCLUDED.mistakes, updated_at = EXCLUDED.updated_at`,
		t.RecipeID, t.Language, t.Title, t.Description, t.IngredientsMD, t.InstructionsMD, t.SourceFingerprint, t.IsEdited, asJSON(&t.Mistakes), t.UpdatedAt)
	return err
}

func (r *RecipeRepository) DeleteTranslation(ctx context.Context, recipeID int, language domain.Language) error {
	_, err := r.ExecContext(ctx, "DELETE FROM recipe_translations WHERE recipe_id = $1 AND language = $2", recipeID, language)
	return err
}

const translationJobColumns = "recipe_id, language, status, attempt_count, retry_after, COALESCE(requested_by, 0), error_message, created_at, updated_at"

func translationJobFields(job *recipes.TranslationJob) []any {
	return []any{&job.RecipeID, &job.Language, &job.Status, &job.AttemptCount, &job.RetryAfter, &job.RequestedBy, &job.ErrorMessage, &job.CreatedAt, &job.UpdatedAt}
}

func scanTranslationJob(row scanner) (recipes.TranslationJob, error) {
	var job recipes.TranslationJob
	err := row.Scan(translationJobFields(&job)...)
	return job, notFoundOr(err)
}

func scanTranslationJobListItem(row scanner) (recipes.TranslationJobListItem, error) {
	var item recipes.TranslationJobListItem
	err := row.Scan(append(translationJobFields(&item.TranslationJob), &item.RecipeTitle, &item.Username, &item.MistakeCount)...)
	return item, err
}

func (r *RecipeRepository) ListTranslationJobs(ctx context.Context, limit, offset int) ([]recipes.TranslationJobListItem, error) {
	return queryAll(ctx, r, "translation jobs", scanTranslationJobListItem, `
		SELECT j.recipe_id, j.language, j.status, j.attempt_count, j.retry_after, COALESCE(j.requested_by, 0), j.error_message, j.created_at, j.updated_at,
			r.title, COALESCE(u.username, ''), COALESCE(jsonb_array_length(tr.mistakes), 0)
		FROM translation_jobs j
		JOIN recipes r ON r.id = j.recipe_id
		LEFT JOIN users u ON u.id = j.requested_by
		LEFT JOIN recipe_translations tr ON tr.recipe_id = j.recipe_id AND tr.language = j.language
		ORDER BY j.created_at DESC, j.recipe_id DESC, j.language
		LIMIT $1 OFFSET $2`, limit, offset)
}

func (r *RecipeRepository) CountTranslationJobs(ctx context.Context) (int, error) {
	return scanValue[int](r.QueryRowContext(ctx, "SELECT COUNT(*) FROM translation_jobs"))
}

func (r *RecipeRepository) GetTranslationJobs(ctx context.Context, recipeID int) ([]recipes.TranslationJob, error) {
	return queryAll(ctx, r, "translation jobs", scanTranslationJob,
		"SELECT "+translationJobColumns+" FROM translation_jobs WHERE recipe_id = $1", recipeID)
}

func (r *RecipeRepository) SaveTranslationJob(ctx context.Context, job recipes.TranslationJob) error {
	_, err := r.ExecContext(ctx, `
		INSERT INTO translation_jobs (recipe_id, language, status, attempt_count, retry_after, requested_by, error_message, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, NULLIF($6, 0), $7, $8, $9)
		ON CONFLICT (recipe_id, language) DO UPDATE SET
			status = EXCLUDED.status, attempt_count = EXCLUDED.attempt_count, retry_after = EXCLUDED.retry_after,
			requested_by = EXCLUDED.requested_by, error_message = EXCLUDED.error_message, created_at = EXCLUDED.created_at, updated_at = EXCLUDED.updated_at`,
		job.RecipeID, job.Language, job.Status, job.AttemptCount, job.RetryAfter, job.RequestedBy, job.ErrorMessage, job.CreatedAt, job.UpdatedAt)
	return err
}

func (r *RecipeRepository) ClaimTranslationJob(ctx context.Context, now, staleBefore time.Time) (recipes.TranslationJob, error) {
	return scanTranslationJob(r.QueryRowContext(ctx, `
		UPDATE translation_jobs SET status = $3, attempt_count = attempt_count + 1, retry_after = NULL, updated_at = $1
		WHERE (recipe_id, language) = (
			SELECT recipe_id, language FROM translation_jobs
			WHERE (status = $4 AND (retry_after IS NULL OR retry_after <= $1)) OR (status = $3 AND updated_at < $2)
			ORDER BY updated_at LIMIT 1
			FOR UPDATE SKIP LOCKED
		)
		RETURNING `+translationJobColumns,
		now, staleBefore, recipes.TranslationJobProcessing, recipes.TranslationJobPending))
}

func (r *RecipeRepository) UpdateClaimedTranslationJob(ctx context.Context, claimed, updated recipes.TranslationJob) (bool, error) {
	count, err := r.execCounting(ctx, `
		UPDATE translation_jobs SET status = $5, attempt_count = $6, retry_after = $7, error_message = $8, updated_at = $9
		WHERE recipe_id = $1 AND language = $2 AND status = $3 AND updated_at = $4`,
		claimed.RecipeID, claimed.Language, claimed.Status, claimed.UpdatedAt,
		updated.Status, updated.AttemptCount, updated.RetryAfter, updated.ErrorMessage, updated.UpdatedAt)
	return count > 0, err
}

func (r *RecipeRepository) DeleteUnfinishedTranslationJob(ctx context.Context, recipeID int, language domain.Language) error {
	_, err := r.ExecContext(ctx, "DELETE FROM translation_jobs WHERE recipe_id = $1 AND language = $2 AND status <> $3", recipeID, language, recipes.TranslationJobCompleted)
	return err
}

const translationTryColumns = "recipe_id, language, requested_at, attempt, is_correction, model, original, translated, mistakes, used_parts, error_message, created_at"

func translationTryFields(try *recipes.TranslationTry) []any {
	return []any{
		&try.RecipeID, &try.Language, &try.RequestedAt, &try.Attempt, &try.IsCorrection, &try.Model,
		asJSON(&try.Original), asJSON(&try.Translated), asJSON(&try.Mistakes), asJSON(&try.UsedParts), &try.ErrorMessage, &try.CreatedAt,
	}
}

func (r *RecipeRepository) InsertTranslationTry(ctx context.Context, try recipes.TranslationTry) error {
	_, err := r.ExecContext(ctx, "INSERT INTO translation_tries ("+translationTryColumns+") VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)",
		translationTryFields(&try)...)
	return err
}

func (r *RecipeRepository) GetTranslationTries(ctx context.Context, recipeID int, language domain.Language, limit int) ([]recipes.TranslationTry, error) {
	scan := func(row scanner) (recipes.TranslationTry, error) {
		var try recipes.TranslationTry
		err := row.Scan(translationTryFields(&try)...)
		return try, err
	}
	return queryAll(ctx, r, "translation tries", scan,
		"SELECT "+translationTryColumns+" FROM translation_tries WHERE recipe_id = $1 AND language = $2 ORDER BY id DESC LIMIT $3", recipeID, language, limit)
}
