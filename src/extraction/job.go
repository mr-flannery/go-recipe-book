package extraction

import (
	"time"

	"github.com/mr-flannery/go-recipe-book/src/domain"
)

type JobType string

const (
	JobTypeWebsite JobType = "website"
	JobTypeVideo   JobType = "video"
	JobTypeImage   JobType = "image"
)

type JobStatus string

const (
	JobStatusPending    JobStatus = "pending"
	JobStatusProcessing JobStatus = "processing"
	JobStatusCompleted  JobStatus = "completed"
	JobStatusFailed     JobStatus = "failed"
)

// Running jobs update their heartbeat every minute, so a job that has been silent
// for this long was interrupted, e.g. by a deploy.
const StaleJobThreshold = 5 * time.Minute

type Job struct {
	ID       int
	UserID   int
	Username string
	JobType  JobType
	InputURL *string
	// The recipe is not populated by ClaimPendingJob. It is missing if it was deleted.
	RecipeID    *int
	RecipeTitle *string
	// AttemptCount doesn't include the attempt of a job that was just claimed.
	AttemptCount int
	CreatedAt    time.Time
	JobState
	// Only populated by ClaimPendingJob, because it can be large.
	InputData []byte
}

// JobState changes while a job is processed.
type JobState struct {
	Status       JobStatus
	ErrorMessage *string
	RetryAfter   *time.Time
	CompletedAt  *time.Time
	// FailedPermanently excludes a failed job from the daily retry.
	FailedPermanently bool
	FailureNotifiedAt *time.Time
	// UpdatedAt is also the heartbeat of running jobs.
	UpdatedAt time.Time
}

func (s JobState) IsPending() bool    { return s.Status == JobStatusPending }
func (s JobState) IsProcessing() bool { return s.Status == JobStatusProcessing }
func (s JobState) IsCompleted() bool  { return s.Status == JobStatusCompleted }
func (s JobState) IsFailed() bool     { return s.Status == JobStatusFailed }

func (s JobState) IsTerminal() bool {
	return s.IsCompleted() || s.IsFailed()
}

// IsStuck must agree with Repository.RequeueStaleJobs.
func (s JobState) IsStuck(now time.Time) bool {
	return s.IsProcessing() && s.UpdatedAt.Before(staleBefore(now))
}

// IsWaitingForRetry must agree with Repository.ClaimPendingJob.
func (s JobState) IsWaitingForRetry(now time.Time) bool {
	return s.IsPending() && s.RetryAfter != nil && s.RetryAfter.After(now)
}

func (s JobState) CanRetry(now time.Time) bool {
	return s.IsFailed() || s.IsStuck(now) || s.IsWaitingForRetry(now)
}

func (j Job) CanBeAccessedBy(actor domain.Actor) bool {
	return actor.IsAdmin || actor.Is(j.UserID)
}

func staleBefore(now time.Time) time.Time {
	return now.Add(-StaleJobThreshold)
}

// retried starts over, so the user is notified again if the job fails again.
func (s JobState) retried(now time.Time) JobState {
	s.Status = JobStatusPending
	s.ErrorMessage = nil
	s.RetryAfter = nil
	s.FailedPermanently = false
	s.FailureNotifiedAt = nil
	s.UpdatedAt = now
	return s
}

func (s JobState) completed(now time.Time) JobState {
	s.Status = JobStatusCompleted
	s.ErrorMessage = nil
	s.CompletedAt = &now
	s.UpdatedAt = now
	return s
}

func (s JobState) scheduledForRetry(retryAt time.Time, errorMessage string, now time.Time) JobState {
	s.Status = JobStatusPending
	s.ErrorMessage = &errorMessage
	s.RetryAfter = &retryAt
	s.UpdatedAt = now
	return s
}

func (s JobState) failed(errorMessage string, isPermanent bool, now time.Time) JobState {
	s.Status = JobStatusFailed
	s.ErrorMessage = &errorMessage
	s.FailedPermanently = isPermanent
	s.UpdatedAt = now
	return s
}
