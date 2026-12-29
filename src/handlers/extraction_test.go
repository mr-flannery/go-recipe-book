package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/auth"
	"github.com/mr-flannery/go-recipe-book/src/store"
	tmocks "github.com/mr-flannery/go-recipe-book/src/templates/mocks"
)

type mockExtractionJobStore struct {
	getByIDFunc    func(ctx context.Context, id int) (*store.ExtractionJob, error)
	isRetryable    bool
	resetCallCount int
}

func (m *mockExtractionJobStore) GetByID(ctx context.Context, id int) (*store.ExtractionJob, error) {
	return m.getByIDFunc(ctx, id)
}
func (m *mockExtractionJobStore) ResetForRetry(ctx context.Context, id int) error { return nil }
func (m *mockExtractionJobStore) ResetIfRetryable(ctx context.Context, id int) (bool, error) {
	m.resetCallCount++
	return m.isRetryable, nil
}
func (m *mockExtractionJobStore) Create(ctx context.Context, userID int, jobType string, inputURL *string, inputData []byte) (int, error) {
	return 0, nil
}
func (m *mockExtractionJobStore) GetByUserID(ctx context.Context, userID int, limit, offset int) ([]store.ExtractionJob, error) {
	return nil, nil
}
func (m *mockExtractionJobStore) CountByUserID(ctx context.Context, userID int) (int, error) {
	return 0, nil
}
func (m *mockExtractionJobStore) GetAll(ctx context.Context, limit, offset int) ([]store.ExtractionJob, error) {
	return nil, nil
}
func (m *mockExtractionJobStore) CountAll(ctx context.Context) (int, error) { return 0, nil }
func (m *mockExtractionJobStore) ClaimPendingJob(ctx context.Context) (*store.ExtractionJob, error) {
	return nil, nil
}
func (m *mockExtractionJobStore) UpdateStatus(ctx context.Context, id int, status string, errorMessage *string) error {
	return nil
}
func (m *mockExtractionJobStore) UpdateLLMData(ctx context.Context, id int, llmInput, llmOutput string) error {
	return nil
}
func (m *mockExtractionJobStore) MarkCompleted(ctx context.Context, id int) error { return nil }
func (m *mockExtractionJobStore) IncrementAttemptCount(ctx context.Context, id int) error {
	return nil
}
func (m *mockExtractionJobStore) ScheduleRetry(ctx context.Context, id int, retryAfter time.Time, errorMessage string) error {
	return nil
}
func (m *mockExtractionJobStore) MarkFailed(ctx context.Context, id int, errorMessage string, permanent bool) error {
	return nil
}
func (m *mockExtractionJobStore) RequeueFailed(ctx context.Context) (int, error) { return 0, nil }
func (m *mockExtractionJobStore) Heartbeat(ctx context.Context, id int) error    { return nil }
func (m *mockExtractionJobStore) RequeueStale(ctx context.Context) (int, error)  { return 0, nil }
func (m *mockExtractionJobStore) MarkFailureNotified(ctx context.Context, id int) error {
	return nil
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
			jobStore := &mockExtractionJobStore{
				getByIDFunc: func(_ context.Context, _ int) (*store.ExtractionJob, error) {
					return &store.ExtractionJob{ID: 1, UserID: tt.jobOwnerID, Status: "failed"}, nil
				},
				isRetryable: tt.isRetryable,
			}
			h := &Handler{ExtractionJobStore: jobStore}

			req := httptest.NewRequest(http.MethodPost, "/account/jobs/1/retry", nil)
			req.SetPathValue("id", "1")
			req = req.WithContext(auth.ContextWithUserInfo(req.Context(), &auth.UserInfo{IsLoggedIn: true, UserID: 1}))
			rec := httptest.NewRecorder()

			h.PostJobRetryHandler(rec, req)

			if jobStore.resetCallCount != tt.wantResets {
				t.Errorf("expected %d reset calls, got %d", tt.wantResets, jobStore.resetCallCount)
			}
			if location := rec.Header().Get("Location"); location != tt.wantLocation {
				t.Errorf("redirect location = %q, want %q", location, tt.wantLocation)
			}
		})
	}
}

func TestGetJobStatusSSEHandler_ClosesStreamWhenServerShutsDown(t *testing.T) {
	jobStore := &mockExtractionJobStore{
		getByIDFunc: func(ctx context.Context, id int) (*store.ExtractionJob, error) {
			return &store.ExtractionJob{ID: 1, UserID: 1, Status: "processing", UpdatedAt: time.Now()}, nil
		},
	}
	shuttingDown := make(chan struct{})
	h := &Handler{
		ExtractionJobStore:      jobStore,
		ExtractionFeedbackStore: &mockExtractionFeedbackStore{},
		Renderer:                &tmocks.MockRenderer{},
		ShuttingDown:            shuttingDown,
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

type mockExtractionFeedbackStore struct{ store.ExtractionFeedbackStore }

func (m *mockExtractionFeedbackStore) GetByJobID(ctx context.Context, jobID int) (*store.ExtractionFeedback, error) {
	return nil, nil
}
