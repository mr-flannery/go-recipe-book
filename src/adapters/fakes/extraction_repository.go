package fakes

import (
	"context"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/extraction"
)

// ExtractionRepository implements extraction.Repository. Methods without a function return
// zero values, or domain.ErrNotFound if they look up a single item.
type ExtractionRepository struct {
	InsertJobFunc              func(ctx context.Context, job extraction.Job) (int, error)
	GetJobFunc                 func(ctx context.Context, id int) (extraction.Job, error)
	ListJobsFunc               func(ctx context.Context, filter extraction.JobFilter, limit, offset int) ([]extraction.Job, error)
	CountJobsFunc              func(ctx context.Context, filter extraction.JobFilter) (int, error)
	ClaimPendingJobFunc        func(ctx context.Context, now time.Time) (extraction.Job, error)
	SetJobStateFunc            func(ctx context.Context, id int, state extraction.JobState) error
	SetJobStateIfUnchangedFunc func(ctx context.Context, id int, expected, state extraction.JobState) (bool, error)
	SetFailureNotifiedAtFunc   func(ctx context.Context, id int, at time.Time) error
	IncrementAttemptCountFunc  func(ctx context.Context, id int, now time.Time) error
	SetLLMDataFunc             func(ctx context.Context, id int, llmInput, llmOutput string, now time.Time) error
	HeartbeatFunc              func(ctx context.Context, id int, now time.Time) error
	RequeueStaleJobsFunc       func(ctx context.Context, staleBefore, now time.Time) (int, error)
	RequeueFailedJobsFunc      func(ctx context.Context, now time.Time) (int, error)
	SaveFeedbackFunc           func(ctx context.Context, feedback extraction.Feedback) error
	GetFeedbackFunc            func(ctx context.Context, jobID int) (extraction.Feedback, error)
	ListFeedbackFunc           func(ctx context.Context, limit, offset int) ([]extraction.Feedback, error)
	CountFeedbackFunc          func(ctx context.Context) (int, error)
}

func (f *ExtractionRepository) InsertJob(ctx context.Context, job extraction.Job) (int, error) {
	if f.InsertJobFunc != nil {
		return f.InsertJobFunc(ctx, job)
	}
	return 0, nil
}

func (f *ExtractionRepository) GetJob(ctx context.Context, id int) (extraction.Job, error) {
	if f.GetJobFunc != nil {
		return f.GetJobFunc(ctx, id)
	}
	return extraction.Job{}, domain.ErrNotFound
}

func (f *ExtractionRepository) ListJobs(ctx context.Context, filter extraction.JobFilter, limit, offset int) ([]extraction.Job, error) {
	if f.ListJobsFunc != nil {
		return f.ListJobsFunc(ctx, filter, limit, offset)
	}
	return nil, nil
}

func (f *ExtractionRepository) CountJobs(ctx context.Context, filter extraction.JobFilter) (int, error) {
	if f.CountJobsFunc != nil {
		return f.CountJobsFunc(ctx, filter)
	}
	return 0, nil
}

func (f *ExtractionRepository) ClaimPendingJob(ctx context.Context, now time.Time) (extraction.Job, error) {
	if f.ClaimPendingJobFunc != nil {
		return f.ClaimPendingJobFunc(ctx, now)
	}
	return extraction.Job{}, domain.ErrNotFound
}

func (f *ExtractionRepository) SetJobState(ctx context.Context, id int, state extraction.JobState) error {
	if f.SetJobStateFunc != nil {
		return f.SetJobStateFunc(ctx, id, state)
	}
	return nil
}

func (f *ExtractionRepository) SetJobStateIfUnchanged(ctx context.Context, id int, expected, state extraction.JobState) (bool, error) {
	if f.SetJobStateIfUnchangedFunc != nil {
		return f.SetJobStateIfUnchangedFunc(ctx, id, expected, state)
	}
	return false, nil
}

func (f *ExtractionRepository) SetFailureNotifiedAt(ctx context.Context, id int, at time.Time) error {
	if f.SetFailureNotifiedAtFunc != nil {
		return f.SetFailureNotifiedAtFunc(ctx, id, at)
	}
	return nil
}

func (f *ExtractionRepository) IncrementAttemptCount(ctx context.Context, id int, now time.Time) error {
	if f.IncrementAttemptCountFunc != nil {
		return f.IncrementAttemptCountFunc(ctx, id, now)
	}
	return nil
}

func (f *ExtractionRepository) SetLLMData(ctx context.Context, id int, llmInput, llmOutput string, now time.Time) error {
	if f.SetLLMDataFunc != nil {
		return f.SetLLMDataFunc(ctx, id, llmInput, llmOutput, now)
	}
	return nil
}

func (f *ExtractionRepository) Heartbeat(ctx context.Context, id int, now time.Time) error {
	if f.HeartbeatFunc != nil {
		return f.HeartbeatFunc(ctx, id, now)
	}
	return nil
}

func (f *ExtractionRepository) RequeueStaleJobs(ctx context.Context, staleBefore, now time.Time) (int, error) {
	if f.RequeueStaleJobsFunc != nil {
		return f.RequeueStaleJobsFunc(ctx, staleBefore, now)
	}
	return 0, nil
}

func (f *ExtractionRepository) RequeueFailedJobs(ctx context.Context, now time.Time) (int, error) {
	if f.RequeueFailedJobsFunc != nil {
		return f.RequeueFailedJobsFunc(ctx, now)
	}
	return 0, nil
}

func (f *ExtractionRepository) SaveFeedback(ctx context.Context, feedback extraction.Feedback) error {
	if f.SaveFeedbackFunc != nil {
		return f.SaveFeedbackFunc(ctx, feedback)
	}
	return nil
}

func (f *ExtractionRepository) GetFeedback(ctx context.Context, jobID int) (extraction.Feedback, error) {
	if f.GetFeedbackFunc != nil {
		return f.GetFeedbackFunc(ctx, jobID)
	}
	return extraction.Feedback{}, domain.ErrNotFound
}

func (f *ExtractionRepository) ListFeedback(ctx context.Context, limit, offset int) ([]extraction.Feedback, error) {
	if f.ListFeedbackFunc != nil {
		return f.ListFeedbackFunc(ctx, limit, offset)
	}
	return nil, nil
}

func (f *ExtractionRepository) CountFeedback(ctx context.Context) (int, error) {
	if f.CountFeedbackFunc != nil {
		return f.CountFeedbackFunc(ctx)
	}
	return 0, nil
}
