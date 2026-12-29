package extraction_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/adapters/fakes"
	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/extraction"
)

var (
	now     = time.Date(2026, 5, 6, 7, 8, 9, 0, time.UTC)
	clock   = func() time.Time { return now }
	owner   = domain.Actor{UserID: 1}
	other   = domain.Actor{UserID: 2}
	admin   = domain.Actor{UserID: 3, IsAdmin: true}
	errRepo = errors.New("repository failed")
)

func jobWithStatus(status extraction.JobStatus) func(context.Context, int) (extraction.Job, error) {
	return func(_ context.Context, id int) (extraction.Job, error) {
		return extraction.Job{ID: id, UserID: owner.UserID, JobState: extraction.JobState{Status: status, UpdatedAt: now}}, nil
	}
}

func assertInvalid(t *testing.T, err error, message string) {
	t.Helper()
	if !errors.Is(err, domain.ErrInvalid) || err.Error() != message {
		t.Errorf("expected invalid input with message %q, got %v", message, err)
	}
}

func TestSubmit_CreatesPendingJobOfActor(t *testing.T) {
	var inserted extraction.Job
	service := extraction.NewService(&fakes.ExtractionRepository{
		InsertJobFunc: func(_ context.Context, job extraction.Job) (int, error) {
			inserted = job
			return 7, nil
		},
	}, clock)
	ctx := context.Background()

	tests := []struct {
		jobType extraction.JobType
		submit  func() (int, error)
		url     string
	}{
		{extraction.JobTypeWebsite, func() (int, error) { return service.SubmitWebsite(ctx, owner, " https://example.com/pie ") }, "https://example.com/pie"},
		{extraction.JobTypeVideo, func() (int, error) { return service.SubmitVideo(ctx, owner, " https://youtu.be/dQw4w9WgXcQ ") }, "https://youtu.be/dQw4w9WgXcQ"},
		{extraction.JobTypeImage, func() (int, error) { return service.SubmitImage(ctx, owner, "image/png", []byte("image")) }, ""},
	}
	for _, tt := range tests {
		t.Run(string(tt.jobType), func(t *testing.T) {
			id, err := tt.submit()
			if err != nil || id != 7 {
				t.Fatalf("expected job 7, got %d, %v", id, err)
			}
			if inserted.JobType != tt.jobType || inserted.UserID != owner.UserID || !inserted.IsPending() || !inserted.CreatedAt.Equal(now) || !inserted.UpdatedAt.Equal(now) {
				t.Errorf("unexpected job: %+v", inserted)
			}
			if tt.url != "" && (inserted.InputURL == nil || *inserted.InputURL != tt.url) {
				t.Errorf("expected URL %q, got %v", tt.url, inserted.InputURL)
			}
			if tt.url == "" && string(inserted.InputData) != "image" {
				t.Errorf("expected the image as input, got %q", inserted.InputData)
			}
		})
	}
}

func TestSubmit_RejectsInvalidInput(t *testing.T) {
	service := extraction.NewService(&fakes.ExtractionRepository{
		InsertJobFunc: func(context.Context, extraction.Job) (int, error) {
			t.Error("no job should be created")
			return 0, nil
		},
	}, clock)
	ctx := context.Background()

	for url, message := range map[string]string{
		"  ":                  "Please enter a website URL",
		"example.com":         "Please enter a valid URL (starting with http:// or https://)",
		"ftp://example.com":   "Please enter a valid URL (starting with http:// or https://)",
		"javascript:alert(1)": "Please enter a valid URL (starting with http:// or https://)",
	} {
		_, err := service.SubmitWebsite(ctx, owner, url)
		assertInvalid(t, err, message)
	}
	for url, message := range map[string]string{
		"":                    "Please enter a YouTube URL",
		"https://example.com": "Please enter a valid YouTube URL",
		"dQw4w9WgXcQ":         "Please enter a valid YouTube URL",
	} {
		_, err := service.SubmitVideo(ctx, owner, url)
		assertInvalid(t, err, message)
	}
	_, err := service.SubmitImage(ctx, owner, "image/svg+xml", nil)
	assertInvalid(t, err, "Please upload a JPEG, PNG, GIF, or WebP image")
	_, err = service.SubmitImage(ctx, owner, "image/png", make([]byte, extraction.MaxImageSize+1))
	assertInvalid(t, err, "Image too large (max 10MB)")
}

func TestService_LetsOnlyOwnerAndAdminsUseAJob(t *testing.T) {
	service := extraction.NewService(&fakes.ExtractionRepository{
		GetJobFunc:      jobWithStatus(extraction.JobStatusFailed),
		GetFeedbackFunc: func(context.Context, int) (extraction.Feedback, error) { return extraction.Feedback{}, nil },
		SetJobStateIfUnchangedFunc: func(context.Context, int, extraction.JobState, extraction.JobState) (bool, error) {
			return true, nil
		},
	}, clock)
	ctx := context.Background()

	useCases := map[string]func(domain.Actor) error{
		"Get":         func(actor domain.Actor) error { _, err := service.Get(ctx, actor, 1); return err },
		"GetFeedback": func(actor domain.Actor) error { _, err := service.GetFeedback(ctx, actor, 1); return err },
		"Retry":       func(actor domain.Actor) error { return service.Retry(ctx, actor, 1) },
		"GiveFeedback": func(actor domain.Actor) error {
			return service.GiveFeedback(ctx, actor, 1, extraction.FeedbackDraft{Rating: 5, Type: extraction.FeedbackTypeGood})
		},
	}
	for name, run := range useCases {
		for _, actor := range []domain.Actor{owner, admin} {
			if err := run(actor); err != nil {
				t.Errorf("%s: expected %+v to be allowed, got %v", name, actor, err)
			}
		}
		for _, actor := range []domain.Actor{other, {}} {
			if err := run(actor); !errors.Is(err, domain.ErrForbidden) {
				t.Errorf("%s: expected ErrForbidden for %+v, got %v", name, actor, err)
			}
		}
	}
}

func TestListAllAndListFeedback_AreOnlyForAdmins(t *testing.T) {
	service := extraction.NewService(&fakes.ExtractionRepository{}, clock)
	_, jobsErr := service.ListAll(context.Background(), owner, 1, 10)
	_, feedbackErr := service.ListFeedback(context.Background(), owner, 1, 10)
	if !errors.Is(jobsErr, domain.ErrForbidden) || !errors.Is(feedbackErr, domain.ErrForbidden) {
		t.Errorf("expected ErrForbidden, got %v and %v", jobsErr, feedbackErr)
	}
}

func TestListForUser_ReturnsRequestedPageEvenWhenCountFails(t *testing.T) {
	service := extraction.NewService(&fakes.ExtractionRepository{
		ListJobsFunc: func(_ context.Context, filter extraction.JobFilter, limit, offset int) ([]extraction.Job, error) {
			if filter.UserID != owner.UserID || limit != 20 || offset != 40 {
				t.Errorf("unexpected query: %+v, limit %d, offset %d", filter, limit, offset)
			}
			return []extraction.Job{{ID: 7}}, nil
		},
		CountJobsFunc: func(context.Context, extraction.JobFilter) (int, error) { return 0, errRepo },
	}, clock)

	page, err := service.ListForUser(context.Background(), owner, 3, 20)
	if len(page.Jobs) != 1 || !errors.Is(err, errRepo) {
		t.Errorf("expected one job and the count error, got %+v, %v", page, err)
	}
}

func TestRetry_StartsOverOnlyIfJobIsRetryableAndUnchanged(t *testing.T) {
	const notRetryable = "Only failed, stuck, or rate-limited jobs can be retried"
	tests := []struct {
		name        string
		status      extraction.JobStatus
		isUnchanged bool
		wantUpdate  bool
		wantInvalid bool
	}{
		{"failed", extraction.JobStatusFailed, true, true, false},
		{"claimed by a worker meanwhile", extraction.JobStatusFailed, false, true, true},
		{"running", extraction.JobStatusProcessing, true, false, true},
		{"completed", extraction.JobStatusCompleted, true, false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			wasUpdated := false
			service := extraction.NewService(&fakes.ExtractionRepository{
				GetJobFunc: jobWithStatus(tt.status),
				SetJobStateIfUnchangedFunc: func(_ context.Context, _ int, expected, state extraction.JobState) (bool, error) {
					wasUpdated = true
					if expected.Status != tt.status || !expected.UpdatedAt.Equal(now) {
						t.Errorf("unexpected precondition: %+v", expected)
					}
					if want := (extraction.JobState{Status: extraction.JobStatusPending, UpdatedAt: now}); state != want {
						t.Errorf("expected %+v, got %+v", want, state)
					}
					return tt.isUnchanged, nil
				},
			}, clock)

			err := service.Retry(context.Background(), owner, 1)
			if wasUpdated != tt.wantUpdate {
				t.Errorf("wasUpdated = %v, want %v", wasUpdated, tt.wantUpdate)
			}
			if tt.wantInvalid {
				assertInvalid(t, err, notRetryable)
			} else if err != nil {
				t.Errorf("unexpected error: %v", err)
			}
		})
	}
}

func TestGiveFeedback_ValidatesAndTrims(t *testing.T) {
	var saved extraction.Feedback
	service := extraction.NewService(&fakes.ExtractionRepository{
		GetJobFunc: jobWithStatus(extraction.JobStatusCompleted),
		SaveFeedbackFunc: func(_ context.Context, feedback extraction.Feedback) error {
			saved = feedback
			return nil
		},
	}, clock)
	ctx := context.Background()

	for _, rating := range []int{0, 6, -1} {
		assertInvalid(t, service.GiveFeedback(ctx, owner, 1, extraction.FeedbackDraft{Rating: rating, Type: extraction.FeedbackTypeGood}), "Invalid rating")
	}
	assertInvalid(t, service.GiveFeedback(ctx, owner, 1, extraction.FeedbackDraft{Rating: 5, Type: "great"}), "Invalid feedback type")
	if saved.JobID != 0 {
		t.Fatalf("invalid feedback was saved: %+v", saved)
	}

	if err := service.GiveFeedback(ctx, admin, 1, extraction.FeedbackDraft{Rating: 1, Type: extraction.FeedbackTypeOther, Comment: " wrong dish "}); err != nil {
		t.Fatalf("failed to give feedback: %v", err)
	}
	if saved.JobID != 1 || saved.UserID != admin.UserID || saved.Rating != 1 || saved.Comment == nil || *saved.Comment != "wrong dish" || !saved.CreatedAt.Equal(now) {
		t.Errorf("unexpected feedback: %+v", saved)
	}

	if err := service.GiveFeedback(ctx, owner, 1, extraction.FeedbackDraft{Rating: 5, Type: extraction.FeedbackTypeGood, Comment: "  "}); err != nil {
		t.Fatalf("failed to give feedback: %v", err)
	}
	if saved.Comment != nil {
		t.Errorf("expected no comment, got %q", strings.TrimSpace(*saved.Comment))
	}
}
