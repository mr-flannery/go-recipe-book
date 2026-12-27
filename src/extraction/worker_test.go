package extraction

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/mail"
	"github.com/mr-flannery/go-recipe-book/src/store/postgres"
	"github.com/mr-flannery/go-recipe-book/src/testutil"
)

func TestMain(m *testing.M) {
	if testutil.IsShortMode() {
		os.Exit(m.Run())
	}
	testutil.SetupSharedTestDatabase()
	code := m.Run()
	testutil.TeardownSharedTestDatabase()
	os.Exit(code)
}

func newTestWorker(t *testing.T) (*Worker, *postgres.ExtractionJobStore, int) {
	t.Helper()
	testDB := testutil.GetTestDatabase(t)
	userID := testDB.SeedUser(t, "worker", "worker@example.com", "hash", false)

	jobStore := postgres.NewExtractionJobStore(testDB.DB)
	worker := NewWorker(
		WorkerConfig{Concurrency: 1, PollInterval: time.Hour, OpenRouterAPIKey: "unused"},
		jobStore,
		postgres.NewRecipeStore(testDB.DB),
		postgres.NewTagStore(testDB.DB),
		postgres.NewAuthStore(testDB.DB),
		mail.NewLoggingMailClient(),
	)
	return worker, jobStore, userID
}

func fakeYouTube(t *testing.T, status int) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
	}))
	t.Cleanup(server.Close)

	original := youtubeBaseURL
	youtubeBaseURL = server.URL
	t.Cleanup(func() { youtubeBaseURL = original })
}

func TestProcessNextJob_SchedulesShortRetryAndKeepsErrorWhenYouTubeRateLimits(t *testing.T) {
	testutil.SkipIfShort(t)
	fakeYouTube(t, http.StatusTooManyRequests)
	worker, jobStore, userID := newTestWorker(t)
	ctx := context.Background()

	url := "https://www.youtube.com/watch?v=dQw4w9WgXcQ"
	jobID, err := jobStore.Create(ctx, userID, "video", &url, nil)
	if err != nil {
		t.Fatalf("failed to create job: %v", err)
	}

	before := time.Now()
	worker.processNextJob(0)

	job, err := jobStore.GetByID(ctx, jobID)
	if err != nil || job == nil {
		t.Fatalf("failed to load job: %v", err)
	}

	if job.Status != "pending" {
		t.Errorf("expected status pending, got %q", job.Status)
	}
	if job.RetryAfter == nil {
		t.Fatal("expected retry_after to be set")
	}
	if delay := job.RetryAfter.Sub(before); delay > 2*time.Minute {
		t.Errorf("expected first retry within 2 minutes, got %s", delay)
	}
	if job.ErrorMessage == nil || !strings.Contains(*job.ErrorMessage, "429") {
		t.Errorf("expected error message mentioning 429 to be kept, got %v", job.ErrorMessage)
	}
	if !job.IsWaitingForRetry() {
		t.Error("expected job to report waiting for retry")
	}
}

func TestProcessNextJob_DoesNotClaimJobBeforeRetryAfter(t *testing.T) {
	testutil.SkipIfShort(t)
	fakeYouTube(t, http.StatusTooManyRequests)
	worker, jobStore, userID := newTestWorker(t)
	ctx := context.Background()

	url := "https://www.youtube.com/watch?v=dQw4w9WgXcQ"
	jobID, err := jobStore.Create(ctx, userID, "video", &url, nil)
	if err != nil {
		t.Fatalf("failed to create job: %v", err)
	}

	worker.processNextJob(0)
	worker.processNextJob(0)

	job, err := jobStore.GetByID(ctx, jobID)
	if err != nil || job == nil {
		t.Fatalf("failed to load job: %v", err)
	}
	if job.AttemptCount != 1 {
		t.Errorf("expected 1 attempt while waiting for retry, got %d", job.AttemptCount)
	}
}

func TestTechnicalRetryDelay_GrowsAndCapsAtOneHour(t *testing.T) {
	cases := []struct {
		attempt int
		want    time.Duration
	}{
		{1, time.Minute},
		{2, 5 * time.Minute},
		{3, 15 * time.Minute},
		{4, time.Hour},
		{10, time.Hour},
	}
	for _, c := range cases {
		if got := technicalRetryDelay(c.attempt); got != c.want {
			t.Errorf("attempt %d: expected %s, got %s", c.attempt, c.want, got)
		}
	}
}
