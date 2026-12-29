package extraction

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strings"

	"github.com/mr-flannery/go-recipe-book/src/domain"
)

const MaxImageSize = 10 * 1024 * 1024

var allowedImageTypes = []string{"image/jpeg", "image/png", "image/gif", "image/webp"}

var ErrImageTooLarge = domain.Invalid("Image too large (max 10MB)")

// Service is what users can do with extraction jobs. Processor runs the jobs.
type Service struct {
	repo Repository
	now  domain.Clock
}

func NewService(repo Repository, now domain.Clock) *Service {
	return &Service{repo: repo, now: now}
}

func (s *Service) SubmitWebsite(ctx context.Context, actor domain.Actor, websiteURL string) (int, error) {
	websiteURL = strings.TrimSpace(websiteURL)
	if websiteURL == "" {
		return 0, domain.Invalid("Please enter a website URL")
	}
	parsed, err := url.Parse(websiteURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return 0, domain.Invalid("Please enter a valid URL (starting with http:// or https://)")
	}
	return s.submit(ctx, actor, Job{JobType: JobTypeWebsite, InputURL: &websiteURL})
}

func (s *Service) SubmitVideo(ctx context.Context, actor domain.Actor, videoURL string) (int, error) {
	videoURL = strings.TrimSpace(videoURL)
	if videoURL == "" {
		return 0, domain.Invalid("Please enter a YouTube URL")
	}
	if _, err := ParseVideoID(videoURL); err != nil {
		return 0, domain.Invalid("Please enter a valid YouTube URL")
	}
	return s.submit(ctx, actor, Job{JobType: JobTypeVideo, InputURL: &videoURL})
}

func (s *Service) SubmitImage(ctx context.Context, actor domain.Actor, contentType string, image []byte) (int, error) {
	if !slices.Contains(allowedImageTypes, contentType) {
		return 0, domain.Invalid("Please upload a JPEG, PNG, GIF, or WebP image")
	}
	if len(image) > MaxImageSize {
		return 0, ErrImageTooLarge
	}
	return s.submit(ctx, actor, Job{JobType: JobTypeImage, InputData: image})
}

func (s *Service) submit(ctx context.Context, actor domain.Actor, job Job) (int, error) {
	if actor.IsAnonymous() {
		return 0, domain.ErrForbidden
	}
	now := s.now()
	job.UserID = actor.UserID
	job.CreatedAt = now
	job.JobState = JobState{Status: JobStatusPending, UpdatedAt: now}
	return s.repo.InsertJob(ctx, job)
}

func (s *Service) Get(ctx context.Context, actor domain.Actor, jobID int) (Job, error) {
	job, err := s.repo.GetJob(ctx, jobID)
	if err != nil {
		return Job{}, err
	}
	if !job.CanBeAccessedBy(actor) {
		return Job{}, domain.ErrForbidden
	}
	return job, nil
}

// GetFeedback returns domain.ErrNotFound if there is no feedback about the job.
func (s *Service) GetFeedback(ctx context.Context, actor domain.Actor, jobID int) (Feedback, error) {
	if _, err := s.Get(ctx, actor, jobID); err != nil {
		return Feedback{}, err
	}
	return s.repo.GetFeedback(ctx, jobID)
}

// getForChange tells a failed lookup apart from a failed change.
func (s *Service) getForChange(ctx context.Context, actor domain.Actor, jobID int) (Job, error) {
	job, err := s.Get(ctx, actor, jobID)
	if err != nil && !errors.Is(err, domain.ErrForbidden) {
		err = &domain.LookupError{Err: err}
	}
	return job, err
}

// GiveFeedback replaces earlier feedback of the actor about the job.
func (s *Service) GiveFeedback(ctx context.Context, actor domain.Actor, jobID int, draft FeedbackDraft) error {
	if _, err := s.getForChange(ctx, actor, jobID); err != nil {
		return err
	}
	if err := draft.validate(); err != nil {
		return err
	}
	return s.repo.SaveFeedback(ctx, draft.toFeedback(jobID, actor.UserID, s.now()))
}

// Retry starts a job over that has failed, is stuck or is waiting for a retry.
func (s *Service) Retry(ctx context.Context, actor domain.Actor, jobID int) error {
	job, err := s.getForChange(ctx, actor, jobID)
	if err != nil {
		return err
	}

	now := s.now()
	wasRetried := false
	if job.CanRetry(now) {
		wasRetried, err = s.repo.SetJobStateIfUnchanged(ctx, jobID, job.JobState, job.retried(now))
		if err != nil {
			return err
		}
	}
	if !wasRetried {
		return domain.Invalid("Only failed, stuck, or rate-limited jobs can be retried")
	}
	return nil
}

// JobPage is one page of jobs. Total counts the jobs on all pages.
type JobPage struct {
	Jobs  []Job
	Total int
}

// ListForUser returns what could be loaded, even with an error.
func (s *Service) ListForUser(ctx context.Context, actor domain.Actor, page, pageSize int) (JobPage, error) {
	if actor.IsAnonymous() {
		return JobPage{}, domain.ErrForbidden
	}
	return s.list(ctx, JobFilter{UserID: actor.UserID}, page, pageSize)
}

// ListAll returns what could be loaded, even with an error.
func (s *Service) ListAll(ctx context.Context, actor domain.Actor, page, pageSize int) (JobPage, error) {
	if !actor.IsAdmin {
		return JobPage{}, domain.ErrForbidden
	}
	return s.list(ctx, JobFilter{}, page, pageSize)
}

func (s *Service) list(ctx context.Context, filter JobFilter, page, pageSize int) (JobPage, error) {
	jobs, jobsErr := s.repo.ListJobs(ctx, filter, pageSize, (page-1)*pageSize)
	total, countErr := s.repo.CountJobs(ctx, filter)
	return JobPage{Jobs: jobs, Total: total}, errors.Join(jobsErr, countErr)
}

type FeedbackPage struct {
	Feedback []Feedback
	Total    int
}

// ListFeedback returns what could be loaded, even with an error.
func (s *Service) ListFeedback(ctx context.Context, actor domain.Actor, page, pageSize int) (FeedbackPage, error) {
	if !actor.IsAdmin {
		return FeedbackPage{}, domain.ErrForbidden
	}
	feedback, feedbackErr := s.repo.ListFeedback(ctx, pageSize, (page-1)*pageSize)
	total, countErr := s.repo.CountFeedback(ctx)
	return FeedbackPage{Feedback: feedback, Total: total}, errors.Join(feedbackErr, countErr)
}
