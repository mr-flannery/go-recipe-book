package handlers

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/adapters/fakes"
	"github.com/mr-flannery/go-recipe-book/src/auth"
	"github.com/mr-flannery/go-recipe-book/src/extraction"
	tmocks "github.com/mr-flannery/go-recipe-book/src/templates/mocks"
)

func getJobOf(userID int, status extraction.JobStatus) func(context.Context, int) (extraction.Job, error) {
	return func(_ context.Context, id int) (extraction.Job, error) {
		return extraction.Job{ID: id, UserID: userID, JobState: extraction.JobState{Status: status, UpdatedAt: time.Now()}}, nil
	}
}

func TestPostJobRetryHandler_RedirectsAccordingToRetryResult(t *testing.T) {
	tests := []struct {
		name         string
		jobOwnerID   int
		isRetryable  bool
		wantResets   int
		wantLocation string
	}{
		{"job is reset", 1, true, 1, "/account/jobs/1?success=Job queued for retry"},
		{"job is not retryable", 1, false, 1, "/account/jobs/1?error=Only failed, stuck, or rate-limited jobs can be retried"},
		{"job belongs to another user", 2, true, 0, "/account/jobs"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resets := 0
			h := &Handler{Extraction: extraction.NewService(&fakes.ExtractionRepository{
				GetJobFunc: getJobOf(tt.jobOwnerID, extraction.JobStatusFailed),
				SetJobStateIfUnchangedFunc: func(context.Context, int, extraction.JobState, extraction.JobState) (bool, error) {
					resets++
					return tt.isRetryable, nil
				},
			}, time.Now)}

			req := httptest.NewRequest(http.MethodPost, "/account/jobs/1/retry", nil)
			req.SetPathValue("id", "1")
			req = req.WithContext(auth.ContextWithUserInfo(req.Context(), &auth.UserInfo{IsLoggedIn: true, UserID: 1}))
			rec := httptest.NewRecorder()

			h.PostJobRetryHandler(rec, req)

			if resets != tt.wantResets {
				t.Errorf("expected %d reset calls, got %d", tt.wantResets, resets)
			}
			if location := rec.Header().Get("Location"); location != tt.wantLocation {
				t.Errorf("redirect location = %q, want %q", location, tt.wantLocation)
			}
		})
	}
}

func TestGetJobStatusSSEHandler_ClosesStreamWhenServerShutsDown(t *testing.T) {
	shuttingDown := make(chan struct{})
	h := &Handler{
		Extraction:   extraction.NewService(&fakes.ExtractionRepository{GetJobFunc: getJobOf(1, extraction.JobStatusProcessing)}, time.Now),
		Renderer:     &tmocks.MockRenderer{},
		ShuttingDown: shuttingDown,
	}

	req := httptest.NewRequest(http.MethodGet, "/account/jobs/1/ws", nil)
	req.SetPathValue("id", "1")
	req = req.WithContext(auth.ContextWithUserInfo(req.Context(), &auth.UserInfo{IsLoggedIn: true, UserID: 1}))

	done := make(chan struct{})
	go func() {
		h.GetJobStatusSSEHandler(httptest.NewRecorder(), req)
		close(done)
	}()

	select {
	case <-done:
		t.Fatal("stream ended before shutdown")
	case <-time.After(50 * time.Millisecond):
	}
	close(shuttingDown)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("stream still open after shutdown")
	}
}

func TestExtractionHandlers_ShowWhyInputWasRejected(t *testing.T) {
	h := &Handler{Extraction: extraction.NewService(&fakes.ExtractionRepository{
		GetJobFunc: getJobOf(1, extraction.JobStatusCompleted),
	}, time.Now)}
	tests := []struct {
		name         string
		handler      http.HandlerFunc
		form         string
		wantLocation string
	}{
		{"website", h.PostExtractWebsiteHandler, "url=example.com", "/extract?error=Please enter a valid URL (starting with http:// or https://)"},
		{"video", h.PostExtractVideoHandler, "url=https://example.com", "/extract?error=Please enter a valid YouTube URL"},
		{"rating", h.PostJobFeedbackHandler, "rating=x&feedback_type=good", "/account/jobs/1?error=Invalid rating"},
		{"feedback type", h.PostJobFeedbackHandler, "rating=5&feedback_type=x", "/account/jobs/1?error=Invalid feedback type"},
		{"valid feedback", h.PostJobFeedbackHandler, "rating=5&feedback_type=good", "/account/jobs/1?success=Feedback submitted"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tt.form))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req.SetPathValue("id", "1")
			rec := httptest.NewRecorder()

			tt.handler(rec, withUser(req, 1, "testuser"))

			if location := rec.Header().Get("Location"); location != tt.wantLocation {
				t.Errorf("redirect location = %q, want %q", location, tt.wantLocation)
			}
		})
	}
}

func TestGetAccountJobDetailHandler_MapsErrorsToStatusCodes(t *testing.T) {
	tests := []struct {
		name   string
		getJob func(context.Context, int) (extraction.Job, error)
		want   int
	}{
		{"own job", getJobOf(1, extraction.JobStatusFailed), http.StatusOK},
		{"job of another user", getJobOf(2, extraction.JobStatusFailed), http.StatusForbidden},
		{"missing job", nil, http.StatusNotFound},
		{"database failure", func(context.Context, int) (extraction.Job, error) {
			return extraction.Job{}, errors.New("connection lost")
		}, http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := http.StatusOK
			h := &Handler{
				Extraction: extraction.NewService(&fakes.ExtractionRepository{GetJobFunc: tt.getJob}, time.Now),
				Renderer: &tmocks.MockRenderer{RenderErrorFunc: func(_ http.ResponseWriter, _ *http.Request, statusCode int, _ string) {
					got = statusCode
				}},
			}
			req := httptest.NewRequest(http.MethodGet, "/account/jobs/1", nil)
			req.SetPathValue("id", "1")
			h.GetAccountJobDetailHandler(httptest.NewRecorder(), withUser(req, 1, "testuser"))
			if got != tt.want {
				t.Errorf("expected status %d, got %d", tt.want, got)
			}
		})
	}
}
