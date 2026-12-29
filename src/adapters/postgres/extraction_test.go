package postgres

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/extraction"
	"github.com/mr-flannery/go-recipe-book/src/testutil"
)

func setJobStateForTest(t *testing.T, repo *ExtractionRepository, jobID int, state extraction.JobState) {
	t.Helper()
	if err := repo.SetJobState(context.Background(), jobID, state); err != nil {
		t.Fatalf("failed to set job state: %v", err)
	}
}

func getJob(t *testing.T, repo *ExtractionRepository, jobID int) extraction.Job {
	t.Helper()
	job, err := repo.GetJob(context.Background(), jobID)
	if err != nil {
		t.Fatalf("failed to get job: %v", err)
	}
	return job
}

func TestExtractionRepository_GetJob_ReturnsJobWithoutInputData(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	ctx := context.Background()
	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hashedpassword", false)
	repo := NewExtractionRepository(testDB.DB)
	now := time.Now().Truncate(time.Microsecond)

	jobID, err := repo.InsertJob(ctx, extraction.Job{
		UserID: userID, JobType: extraction.JobTypeImage, InputData: []byte("image bytes"), CreatedAt: now,
		JobState: extraction.JobState{Status: extraction.JobStatusPending, UpdatedAt: now},
	})
	if err != nil {
		t.Fatalf("failed to insert job: %v", err)
	}

	job := getJob(t, repo, jobID)
	if job.UserID != userID || job.Username != "testuser" || !job.IsPending() || !job.CreatedAt.Equal(now) || !job.UpdatedAt.Equal(now) {
		t.Errorf("unexpected job: %+v", job)
	}
	if job.InputData != nil {
		t.Error("expected input data to be left out")
	}

	claimed, err := repo.ClaimPendingJob(ctx, now)
	if err != nil {
		t.Fatalf("failed to claim job: %v", err)
	}
	if string(claimed.InputData) != "image bytes" || !claimed.IsProcessing() {
		t.Errorf("expected a processing job with input data, got %s, %q", claimed.Status, claimed.InputData)
	}
}

func TestExtractionRepository_GetJob_ReturnsErrNotFoundWhenJobDoesNotExist(t *testing.T) {
	repo := NewExtractionRepository(testutil.GetTestDatabase(t).DB)
	if _, err := repo.GetJob(context.Background(), 1); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
	if _, err := repo.GetFeedback(context.Background(), 1); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

func TestExtractionRepository_SetBasedRules_AgreeWithDomain(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hash", false)
	repo := NewExtractionRepository(testDB.DB)
	ctx := context.Background()
	now := time.Now().Truncate(time.Microsecond)
	staleBefore := now.Add(-extraction.StaleJobThreshold)

	for _, status := range []extraction.JobStatus{extraction.JobStatusPending, extraction.JobStatusProcessing, extraction.JobStatusCompleted, extraction.JobStatusFailed} {
		for _, updatedAt := range []time.Time{now, staleBefore, staleBefore.Add(-time.Microsecond)} {
			for _, retryIn := range []time.Duration{-time.Minute, 0, time.Microsecond, time.Hour} {
				retryAfter := now.Add(retryIn)
				state := extraction.JobState{Status: status, UpdatedAt: updatedAt, RetryAfter: &retryAfter}
				if _, err := testDB.DB.Exec("DELETE FROM extraction_jobs"); err != nil {
					t.Fatal(err)
				}
				jobID := createExtractionJob(t, testDB, userID)

				setJobStateForTest(t, repo, jobID, state)
				count, err := repo.RequeueStaleJobs(ctx, staleBefore, now)
				if err != nil {
					t.Fatalf("failed to requeue stale jobs: %v", err)
				}
				if isStuck := state.IsStuck(now); (count == 1) != isStuck {
					t.Errorf("%+v: IsStuck = %v, but %d jobs were requeued", state, isStuck, count)
				}

				setJobStateForTest(t, repo, jobID, state)
				_, err = repo.ClaimPendingJob(ctx, now)
				if err != nil && !errors.Is(err, domain.ErrNotFound) {
					t.Fatalf("failed to claim job: %v", err)
				}
				if canStart := state.IsPending() && !state.IsWaitingForRetry(now); (err == nil) != canStart {
					t.Errorf("%+v: can start = %v, but claiming returned %v", state, canStart, err)
				}
			}
		}
	}
}

func TestExtractionRepository_RequeueFailedJobs_SkipsPermanentFailuresAndURLsExtractedByAnotherJob(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hash", false)
	otherUserID := testDB.SeedUser(t, "other", "other@example.com", "hash", false)
	repo := NewExtractionRepository(testDB.DB)
	now := time.Now().Truncate(time.Microsecond)

	insert := func(userID int, url string, state extraction.JobState) int {
		state.UpdatedAt = now
		id, err := repo.InsertJob(context.Background(), extraction.Job{UserID: userID, JobType: extraction.JobTypeWebsite, InputURL: &url, CreatedAt: now, JobState: state})
		if err != nil {
			t.Fatalf("failed to insert job: %v", err)
		}
		setJobStateForTest(t, repo, id, state)
		return id
	}
	failed := extraction.JobState{Status: extraction.JobStatusFailed}
	completed := extraction.JobState{Status: extraction.JobStatusCompleted}

	requeued := insert(userID, "https://example.com/a", failed)
	permanent := insert(userID, "https://example.com/b", extraction.JobState{Status: extraction.JobStatusFailed, FailedPermanently: true})
	extractedByOtherJob := insert(userID, "https://example.com/c", failed)
	insert(userID, "https://example.com/c", completed)
	extractedByOtherUser := insert(userID, "https://example.com/d", failed)
	insert(otherUserID, "https://example.com/d", completed)

	count, err := repo.RequeueFailedJobs(context.Background(), now.Add(time.Minute))
	if err != nil || count != 2 {
		t.Errorf("expected 2 requeued jobs, got %d, %v", count, err)
	}
	for id, want := range map[int]extraction.JobStatus{
		requeued:             extraction.JobStatusPending,
		permanent:            extraction.JobStatusFailed,
		extractedByOtherJob:  extraction.JobStatusFailed,
		extractedByOtherUser: extraction.JobStatusPending,
	} {
		if got := getJob(t, repo, id).Status; got != want {
			t.Errorf("job %d: expected status %s, got %s", id, want, got)
		}
	}
}

func TestExtractionRepository_SetJobState_StoresEveryField(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	repo := NewExtractionRepository(testDB.DB)
	jobID := createExtractionJob(t, testDB, testDB.SeedUser(t, "testuser", "test@example.com", "hash", false))
	at := time.Now().Truncate(time.Microsecond)
	message := "rate limited"

	want := extraction.JobState{Status: extraction.JobStatusFailed, ErrorMessage: &message, RetryAfter: &at, CompletedAt: &at, FailedPermanently: true, FailureNotifiedAt: &at, UpdatedAt: at}
	setJobStateForTest(t, repo, jobID, want)
	got := getJob(t, repo, jobID)
	if got.Status != want.Status || *got.ErrorMessage != message || !got.RetryAfter.Equal(at) || !got.CompletedAt.Equal(at) || !got.FailedPermanently || !got.FailureNotifiedAt.Equal(at) || !got.UpdatedAt.Equal(at) {
		t.Errorf("expected %+v, got %+v", want, got.JobState)
	}

	setJobStateForTest(t, repo, jobID, extraction.JobState{Status: extraction.JobStatusPending, UpdatedAt: at})
	if got := getJob(t, repo, jobID); got.ErrorMessage != nil || got.RetryAfter != nil || got.CompletedAt != nil || got.FailedPermanently || got.FailureNotifiedAt != nil {
		t.Errorf("expected the fields to be cleared, got %+v", got.JobState)
	}
}

func TestExtractionRepository_Heartbeat_OnlyTouchesProcessingJobs(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	repo := NewExtractionRepository(testDB.DB)
	jobID := createExtractionJob(t, testDB, testDB.SeedUser(t, "testuser", "test@example.com", "hash", false))
	before := time.Now().Truncate(time.Microsecond)
	after := before.Add(time.Minute)

	for status, want := range map[extraction.JobStatus]time.Time{extraction.JobStatusProcessing: after, extraction.JobStatusFailed: before} {
		setJobStateForTest(t, repo, jobID, extraction.JobState{Status: status, UpdatedAt: before})
		if err := repo.Heartbeat(context.Background(), jobID, after); err != nil {
			t.Fatalf("failed to update heartbeat: %v", err)
		}
		if got := getJob(t, repo, jobID).UpdatedAt; !got.Equal(want) {
			t.Errorf("%s: expected update time %v, got %v", status, want, got)
		}
	}
}

func TestExtractionRepository_SaveFeedback_ReplacesFeedbackOfSameUser(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	repo := NewExtractionRepository(testDB.DB)
	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hash", false)
	jobID := createExtractionJob(t, testDB, userID)
	ctx := context.Background()

	for _, rating := range []int{2, 5} {
		feedback := extraction.Feedback{JobID: jobID, UserID: userID, Rating: rating, FeedbackType: extraction.FeedbackTypeOther, CreatedAt: time.Now()}
		if err := repo.SaveFeedback(ctx, feedback); err != nil {
			t.Fatalf("failed to save feedback: %v", err)
		}
	}

	feedback, err := repo.GetFeedback(ctx, jobID)
	if err != nil || feedback.Rating != 5 || feedback.Username != "testuser" {
		t.Errorf("expected the later feedback, got %+v, %v", feedback, err)
	}
	if count, err := repo.CountFeedback(ctx); err != nil || count != 1 {
		t.Errorf("expected 1 feedback, got %d, %v", count, err)
	}
}

func TestExtractionRepository_ListJobs_ReturnsOnlyJobsOfUserUnlessNoneIsGiven(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	repo := NewExtractionRepository(testDB.DB)
	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hash", false)
	createExtractionJob(t, testDB, userID)
	createExtractionJob(t, testDB, testDB.SeedUser(t, "other", "other@example.com", "hash", false))

	for filter, want := range map[extraction.JobFilter]int{{UserID: userID}: 1, {}: 2} {
		jobs, err := repo.ListJobs(context.Background(), filter, 10, 0)
		if err != nil || len(jobs) != want {
			t.Errorf("%+v: expected %d jobs, got %d, %v", filter, want, len(jobs), err)
		}
		if count, err := repo.CountJobs(context.Background(), filter); err != nil || count != want {
			t.Errorf("%+v: expected count %d, got %d, %v", filter, want, count, err)
		}
	}
}

func newExtractionService(repo *ExtractionRepository) *extraction.Service {
	return extraction.NewService(repo, time.Now)
}

func TestRetry_KeepsJobRunningWhenWorkerClaimsItFirst(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	actor := domain.Actor{UserID: testDB.SeedUser(t, "testuser", "test@example.com", "hash", false)}
	repo := NewExtractionRepository(testDB.DB)
	jobID := createExtractionJob(t, testDB, actor.UserID)
	retryAfter := time.Now().Add(10 * time.Minute)
	setJobStateForTest(t, repo, jobID, extraction.JobState{Status: extraction.JobStatusPending, RetryAfter: &retryAfter, UpdatedAt: time.Now()})

	claim, err := testDB.DB.Begin()
	if err != nil {
		t.Fatalf("failed to begin transaction: %v", err)
	}
	defer claim.Rollback()
	if _, err := claim.Exec("UPDATE extraction_jobs SET status = 'processing', updated_at = NOW() WHERE id = $1", jobID); err != nil {
		t.Fatalf("failed to claim job: %v", err)
	}

	result := make(chan error, 1)
	go func() { result <- newExtractionService(repo).Retry(context.Background(), actor, jobID) }()

	waitForBlockedQuery(t, testDB)
	if err := claim.Commit(); err != nil {
		t.Fatalf("failed to commit claim: %v", err)
	}

	if err := <-result; !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("expected the running job not to be retryable, got %v", err)
	}
	if job := getJob(t, repo, jobID); !job.IsProcessing() {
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

func TestRetry_LetsOnlyOneWorkerClaimTheJob(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	actor := domain.Actor{UserID: testDB.SeedUser(t, "testuser", "test@example.com", "hash", false)}
	repo := NewExtractionRepository(testDB.DB)
	jobID := createExtractionJob(t, testDB, actor.UserID)
	setJobStateForTest(t, repo, jobID, extraction.JobState{Status: extraction.JobStatusFailed, UpdatedAt: time.Now()})

	if err := newExtractionService(repo).Retry(context.Background(), actor, jobID); err != nil {
		t.Fatalf("expected the job to be reset, got %v", err)
	}

	var claims atomic.Int32
	testutil.RunConcurrently(8, func(int) {
		job, err := repo.ClaimPendingJob(context.Background(), time.Now())
		if errors.Is(err, domain.ErrNotFound) {
			return
		}
		if err != nil {
			t.Errorf("failed to claim job: %v", err)
			return
		}
		if job.ID == jobID {
			claims.Add(1)
		}
	})
	if claims.Load() != 1 {
		t.Errorf("expected the job to be claimed once, got %d", claims.Load())
	}
}

func TestRetry_ResetsOnceWhenCalledConcurrently(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	actor := domain.Actor{UserID: testDB.SeedUser(t, "testuser", "test@example.com", "hash", false)}
	repo := NewExtractionRepository(testDB.DB)
	retryAfter := time.Now().Add(10 * time.Minute)

	for range 5 {
		jobID := createExtractionJob(t, testDB, actor.UserID)
		setJobStateForTest(t, repo, jobID, extraction.JobState{Status: extraction.JobStatusPending, RetryAfter: &retryAfter, UpdatedAt: time.Now()})

		var resets atomic.Int32
		testutil.RunConcurrently(8, func(int) {
			err := newExtractionService(repo).Retry(context.Background(), actor, jobID)
			if err == nil {
				resets.Add(1)
			} else if !errors.Is(err, domain.ErrInvalid) {
				t.Errorf("failed to retry job: %v", err)
			}
		})
		if resets.Load() != 1 {
			t.Errorf("expected one reset, got %d", resets.Load())
		}
	}
}
