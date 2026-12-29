package postgres

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/store"
	"github.com/mr-flannery/go-recipe-book/src/testutil"
)

func setJobState(t *testing.T, testDB *testutil.TestDatabase, jobID int, status string, silentFor time.Duration, retryIn *time.Duration) {
	t.Helper()
	var retryAfter *time.Time
	if retryIn != nil {
		at := time.Now().Add(*retryIn)
		retryAfter = &at
	}
	_, err := testDB.DB.Exec("UPDATE extraction_jobs SET status = $2, updated_at = NOW() - make_interval(secs => $3), retry_after = $4 WHERE id = $1",
		jobID, status, silentFor.Seconds(), retryAfter)
	if err != nil {
		t.Fatalf("failed to set job state: %v", err)
	}
}

func TestExtractionJobStore_ResetIfRetryable_OnlyResetsFailedStuckOrWaitingJobs(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hash", false)
	jobStore := NewExtractionJobStore(testDB.DB)
	inTenMinutes, tenMinutesAgo := 10*time.Minute, -10*time.Minute

	tests := []struct {
		name      string
		status    string
		silentFor time.Duration
		retryIn   *time.Duration
		want      bool
	}{
		{"failed", "failed", 0, nil, true},
		{"waiting for retry", "pending", 0, &inTenMinutes, true},
		{"stuck", "processing", store.StaleJobThreshold + time.Minute, nil, true},
		{"running", "processing", store.StaleJobThreshold - time.Minute, nil, false},
		{"running after a scheduled retry", "processing", 0, &tenMinutesAgo, false},
		{"pending", "pending", 10 * time.Minute, nil, false},
		{"pending and due", "pending", 0, &tenMinutesAgo, false},
		{"completed", "completed", 10 * time.Minute, nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			jobID := createExtractionJob(t, testDB, userID)
			setJobState(t, testDB, jobID, tt.status, tt.silentFor, tt.retryIn)

			wasReset, err := jobStore.ResetIfRetryable(context.Background(), jobID)
			if err != nil {
				t.Fatalf("failed to reset job: %v", err)
			}
			if wasReset != tt.want {
				t.Errorf("wasReset = %v, want %v", wasReset, tt.want)
			}

			job, err := jobStore.GetByID(context.Background(), jobID)
			if err != nil {
				t.Fatalf("failed to get job: %v", err)
			}
			if tt.want && (job.Status != "pending" || job.RetryAfter != nil) {
				t.Errorf("expected a pending job without a waiting time, got %s, %v", job.Status, job.RetryAfter)
			}
			if !tt.want && job.Status != tt.status {
				t.Errorf("expected status %s to stay unchanged, got %s", tt.status, job.Status)
			}
		})
	}
}

func TestExtractionJobStore_ResetIfRetryable_KeepsJobRunningWhenWorkerClaimsItFirst(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hash", false)
	jobStore := NewExtractionJobStore(testDB.DB)
	jobID := createExtractionJob(t, testDB, userID)
	retryIn := 10 * time.Minute
	setJobState(t, testDB, jobID, "pending", 0, &retryIn)

	claim, err := testDB.DB.Begin()
	if err != nil {
		t.Fatalf("failed to begin transaction: %v", err)
	}
	defer claim.Rollback()
	if _, err := claim.Exec("UPDATE extraction_jobs SET status = 'processing', updated_at = NOW() WHERE id = $1", jobID); err != nil {
		t.Fatalf("failed to claim job: %v", err)
	}

	type result struct {
		wasReset bool
		err      error
	}
	results := make(chan result, 1)
	go func() {
		wasReset, err := jobStore.ResetIfRetryable(context.Background(), jobID)
		results <- result{wasReset, err}
	}()

	waitForBlockedQuery(t, testDB)
	if err := claim.Commit(); err != nil {
		t.Fatalf("failed to commit claim: %v", err)
	}

	got := <-results
	if got.err != nil {
		t.Fatalf("failed to reset job: %v", got.err)
	}
	if got.wasReset {
		t.Error("expected the running job not to be reset")
	}
	job, err := jobStore.GetByID(context.Background(), jobID)
	if err != nil {
		t.Fatalf("failed to get job: %v", err)
	}
	if job.Status != "processing" {
		t.Errorf("expected the job to keep running, got status %s", job.Status)
	}
}

func waitForBlockedQuery(t *testing.T, testDB *testutil.TestDatabase) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		var isBlocked bool
		err := testDB.DB.QueryRow("SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock')").Scan(&isBlocked)
		if err != nil {
			t.Fatalf("failed to check for blocked queries: %v", err)
		}
		if isBlocked {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("no query was blocked")
}

func TestExtractionJobStore_ResetIfRetryable_LetsOnlyOneWorkerClaimTheJob(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hash", false)
	jobStore := NewExtractionJobStore(testDB.DB)
	jobID := createExtractionJob(t, testDB, userID)
	setJobState(t, testDB, jobID, "failed", 0, nil)

	if wasReset, err := jobStore.ResetIfRetryable(context.Background(), jobID); err != nil || !wasReset {
		t.Fatalf("expected the job to be reset, got %v, %v", wasReset, err)
	}

	var claims atomic.Int32
	testutil.RunConcurrently(8, func(int) {
		job, err := jobStore.ClaimPendingJob(context.Background())
		if err != nil {
			t.Errorf("failed to claim job: %v", err)
		}
		if job != nil {
			claims.Add(1)
		}
	})
	if claims.Load() != 1 {
		t.Errorf("expected the job to be claimed once, got %d", claims.Load())
	}
}

func TestExtractionJobStore_ResetIfRetryable_ResetsOnceWhenCalledConcurrently(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hash", false)
	jobStore := NewExtractionJobStore(testDB.DB)
	retryIn := 10 * time.Minute

	for range 5 {
		jobID := createExtractionJob(t, testDB, userID)
		setJobState(t, testDB, jobID, "pending", 0, &retryIn)

		var resets atomic.Int32
		testutil.RunConcurrently(8, func(int) {
			wasReset, err := jobStore.ResetIfRetryable(context.Background(), jobID)
			if err != nil {
				t.Errorf("failed to reset job: %v", err)
			}
			if wasReset {
				resets.Add(1)
			}
		})
		if resets.Load() != 1 {
			t.Errorf("expected one reset, got %d", resets.Load())
		}
	}
}
