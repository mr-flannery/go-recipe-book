package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/extraction"
)

// ExtractionRepository implements extraction.Repository.
type ExtractionRepository struct {
	session
}

func NewExtractionRepository(db *sql.DB) *ExtractionRepository {
	return &ExtractionRepository{session: newSession(db)}
}

func (r *ExtractionRepository) InsertJob(ctx context.Context, job extraction.Job) (int, error) {
	query := `
		INSERT INTO extraction_jobs (user_id, job_type, input_url, input_data, status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id`
	id, err := scanValue[int](r.QueryRowContext(ctx, query,
		job.UserID, job.JobType, job.InputURL, job.InputData, job.Status, job.CreatedAt, job.UpdatedAt))
	if err != nil {
		return 0, fmt.Errorf("failed to insert extraction job: %w", err)
	}
	return id, nil
}

// The input data and what the LLM got and returned are left out, because they can be large.
const selectJobs = `
	SELECT ej.id, ej.user_id, u.username, ej.job_type, ej.input_url, r.id, r.title, ej.attempt_count, ej.created_at,
	       ej.status, ej.error_message, ej.retry_after, ej.completed_at, ej.failed_permanently, ej.failure_notified_at, ej.updated_at
	FROM extraction_jobs ej
	JOIN users u ON ej.user_id = u.id
	LEFT JOIN recipes r ON r.extraction_job_id = ej.id`

func scanJob(row scanner) (extraction.Job, error) {
	var job extraction.Job
	err := row.Scan(
		&job.ID, &job.UserID, &job.Username, &job.JobType, &job.InputURL, &job.RecipeID, &job.RecipeTitle, &job.AttemptCount, &job.CreatedAt,
		&job.Status, &job.ErrorMessage, &job.RetryAfter, &job.CompletedAt, &job.FailedPermanently, &job.FailureNotifiedAt, &job.UpdatedAt,
	)
	return job, err
}

func (r *ExtractionRepository) GetJob(ctx context.Context, id int) (extraction.Job, error) {
	job, err := scanJob(r.QueryRowContext(ctx, selectJobs+" WHERE ej.id = $1", id))
	if err != nil {
		return job, fmt.Errorf("failed to get extraction job: %w", notFoundOr(err))
	}
	return job, nil
}

// $1 is extraction.JobFilter.UserID.
const matchingJobs = " WHERE ($1 = 0 OR ej.user_id = $1)"

func (r *ExtractionRepository) ListJobs(ctx context.Context, filter extraction.JobFilter, limit, offset int) ([]extraction.Job, error) {
	return queryAll(ctx, r, "extraction jobs", scanJob,
		selectJobs+matchingJobs+" ORDER BY ej.created_at DESC LIMIT $2 OFFSET $3", filter.UserID, limit, offset)
}

func (r *ExtractionRepository) CountJobs(ctx context.Context, filter extraction.JobFilter) (int, error) {
	count, err := scanValue[int](r.QueryRowContext(ctx, "SELECT COUNT(*) FROM extraction_jobs ej"+matchingJobs, filter.UserID))
	if err != nil {
		return 0, fmt.Errorf("failed to count extraction jobs: %w", err)
	}
	return count, nil
}

func (r *ExtractionRepository) ClaimPendingJob(ctx context.Context, now time.Time) (extraction.Job, error) {
	query := `
		UPDATE extraction_jobs
		SET status = $1, updated_at = $3
		WHERE id = (
			SELECT id FROM extraction_jobs
			WHERE status = $2
			  AND (retry_after IS NULL OR retry_after <= $3)
			ORDER BY created_at ASC
			LIMIT 1
			FOR UPDATE SKIP LOCKED
		)
		RETURNING id, user_id, job_type, input_url, input_data, attempt_count, created_at,
		          status, error_message, retry_after, completed_at, failed_permanently, failure_notified_at, updated_at`

	var job extraction.Job
	err := r.QueryRowContext(ctx, query, extraction.JobStatusProcessing, extraction.JobStatusPending, now).Scan(
		&job.ID, &job.UserID, &job.JobType, &job.InputURL, &job.InputData, &job.AttemptCount, &job.CreatedAt,
		&job.Status, &job.ErrorMessage, &job.RetryAfter, &job.CompletedAt, &job.FailedPermanently, &job.FailureNotifiedAt, &job.UpdatedAt,
	)
	if err != nil {
		return job, fmt.Errorf("failed to claim pending job: %w", notFoundOr(err))
	}
	return job, nil
}

const setJobState = `
	UPDATE extraction_jobs
	SET status = $2, error_message = $3, retry_after = $4, completed_at = $5, failed_permanently = $6, failure_notified_at = $7, updated_at = $8
	WHERE id = $1`

func jobStateArgs(id int, state extraction.JobState) []any {
	return []any{id, state.Status, state.ErrorMessage, state.RetryAfter, state.CompletedAt, state.FailedPermanently, state.FailureNotifiedAt, state.UpdatedAt}
}

func (r *ExtractionRepository) SetJobState(ctx context.Context, id int, state extraction.JobState) error {
	if _, err := r.ExecContext(ctx, setJobState, jobStateArgs(id, state)...); err != nil {
		return fmt.Errorf("failed to set state of extraction job: %w", err)
	}
	return nil
}

func (r *ExtractionRepository) SetJobStateIfUnchanged(ctx context.Context, id int, expected, state extraction.JobState) (bool, error) {
	count, err := r.execCounting(ctx, setJobState+" AND status = $9 AND updated_at = $10",
		append(jobStateArgs(id, state), expected.Status, expected.UpdatedAt)...)
	if err != nil {
		return false, fmt.Errorf("failed to set state of unchanged extraction job: %w", err)
	}
	return count > 0, nil
}

func (r *ExtractionRepository) SetFailureNotifiedAt(ctx context.Context, id int, at time.Time) error {
	if _, err := r.ExecContext(ctx, "UPDATE extraction_jobs SET failure_notified_at = $2 WHERE id = $1", id, at); err != nil {
		return fmt.Errorf("failed to set time of failure notification: %w", err)
	}
	return nil
}

func (r *ExtractionRepository) IncrementAttemptCount(ctx context.Context, id int, now time.Time) error {
	if _, err := r.ExecContext(ctx, "UPDATE extraction_jobs SET attempt_count = attempt_count + 1, updated_at = $2 WHERE id = $1", id, now); err != nil {
		return fmt.Errorf("failed to increment attempt count: %w", err)
	}
	return nil
}

func (r *ExtractionRepository) SetLLMData(ctx context.Context, id int, llmInput, llmOutput string, now time.Time) error {
	if _, err := r.ExecContext(ctx, "UPDATE extraction_jobs SET llm_input = $2, llm_output = $3, updated_at = $4 WHERE id = $1", id, llmInput, llmOutput, now); err != nil {
		return fmt.Errorf("failed to update LLM data: %w", err)
	}
	return nil
}

func (r *ExtractionRepository) Heartbeat(ctx context.Context, id int, now time.Time) error {
	if _, err := r.ExecContext(ctx, "UPDATE extraction_jobs SET updated_at = $2 WHERE id = $1 AND status = $3", id, now, extraction.JobStatusProcessing); err != nil {
		return fmt.Errorf("failed to update job heartbeat: %w", err)
	}
	return nil
}

func (r *ExtractionRepository) RequeueStaleJobs(ctx context.Context, staleBefore, now time.Time) (int, error) {
	query := `
		UPDATE extraction_jobs
		SET status = $1, error_message = NULL, retry_after = NULL, updated_at = $2
		WHERE status = $3
		  AND updated_at < $4`
	count, err := r.execCounting(ctx, query, extraction.JobStatusPending, now, extraction.JobStatusProcessing, staleBefore)
	if err != nil {
		return 0, fmt.Errorf("failed to requeue stale jobs: %w", err)
	}
	return count, nil
}

func (r *ExtractionRepository) RequeueFailedJobs(ctx context.Context, now time.Time) (int, error) {
	query := `
		UPDATE extraction_jobs ej
		SET status = $1, retry_after = NULL, updated_at = $2
		WHERE ej.status = $3
		  AND NOT ej.failed_permanently
		  AND NOT EXISTS (
			SELECT 1 FROM extraction_jobs done
			WHERE done.user_id = ej.user_id
			  AND done.input_url = ej.input_url
			  AND done.status = $4
		  )`
	count, err := r.execCounting(ctx, query, extraction.JobStatusPending, now, extraction.JobStatusFailed, extraction.JobStatusCompleted)
	if err != nil {
		return 0, fmt.Errorf("failed to requeue failed jobs: %w", err)
	}
	return count, nil
}

func (r *ExtractionRepository) SaveFeedback(ctx context.Context, feedback extraction.Feedback) error {
	query := `
		INSERT INTO extraction_feedback (job_id, user_id, rating, feedback_type, comment, created_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (job_id, user_id) DO UPDATE SET
			rating = EXCLUDED.rating,
			feedback_type = EXCLUDED.feedback_type,
			comment = EXCLUDED.comment`
	_, err := r.ExecContext(ctx, query, feedback.JobID, feedback.UserID, feedback.Rating, feedback.FeedbackType, feedback.Comment, feedback.CreatedAt)
	if err != nil {
		return fmt.Errorf("failed to save extraction feedback: %w", err)
	}
	return nil
}

const selectFeedback = `
	SELECT ef.id, ef.job_id, ef.user_id, u.username, ef.rating, ef.feedback_type, ef.comment, ef.created_at
	FROM extraction_feedback ef
	JOIN users u ON ef.user_id = u.id`

func scanFeedback(row scanner) (extraction.Feedback, error) {
	var feedback extraction.Feedback
	err := row.Scan(
		&feedback.ID, &feedback.JobID, &feedback.UserID, &feedback.Username,
		&feedback.Rating, &feedback.FeedbackType, &feedback.Comment, &feedback.CreatedAt,
	)
	return feedback, err
}

func (r *ExtractionRepository) GetFeedback(ctx context.Context, jobID int) (extraction.Feedback, error) {
	feedback, err := scanFeedback(r.QueryRowContext(ctx, selectFeedback+" WHERE ef.job_id = $1", jobID))
	if err != nil {
		return feedback, fmt.Errorf("failed to get extraction feedback: %w", notFoundOr(err))
	}
	return feedback, nil
}

func (r *ExtractionRepository) ListFeedback(ctx context.Context, limit, offset int) ([]extraction.Feedback, error) {
	return queryAll(ctx, r, "extraction feedback", scanFeedback, selectFeedback+" ORDER BY ef.created_at DESC LIMIT $1 OFFSET $2", limit, offset)
}

func (r *ExtractionRepository) CountFeedback(ctx context.Context) (int, error) {
	count, err := scanValue[int](r.QueryRowContext(ctx, "SELECT COUNT(*) FROM extraction_feedback"))
	if err != nil {
		return 0, fmt.Errorf("failed to count extraction feedback: %w", err)
	}
	return count, nil
}
