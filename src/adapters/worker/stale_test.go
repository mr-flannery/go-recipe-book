package worker

import (
	"context"
	"testing"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/extraction"
	"github.com/mr-flannery/go-recipe-book/src/testutil"
)

func TestRequeueStaleJobs_OnlyRequeuesInterruptedJobs(t *testing.T) {
	// Every GetTestDatabase call resets the data, so this must precede newTestWorker.
	db := testutil.GetTestDatabase(t).DB
	worker, userID := newTestWorker(t)
	ctx := context.Background()

	createProcessing := func(age time.Duration) int {
		id, err := extraction.NewService(worker.jobs, time.Now).SubmitWebsite(ctx, domain.Actor{UserID: userID}, "https://example.com")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec("UPDATE extraction_jobs SET status = 'processing', updated_at = NOW() - make_interval(secs => $2) WHERE id = $1", id, age.Seconds()); err != nil {
			t.Fatal(err)
		}
		return id
	}
	interrupted := createProcessing(10 * time.Minute)
	running := createProcessing(time.Minute)
	longRunning := createProcessing(10 * time.Minute)
	if err := worker.jobs.Heartbeat(ctx, longRunning, time.Now()); err != nil {
		t.Fatal(err)
	}

	worker.requeueStaleJobs()

	for id, want := range map[int]extraction.JobStatus{
		interrupted: "pending",
		running:     "processing",
		longRunning: "processing",
	} {
		if got := jobStatus(t, worker, id); got != want {
			t.Errorf("job %d: status %q, want %q", id, got, want)
		}
	}
}

func TestWorkerStop_ReturnsWhenContextEndsWhileJobIsRunning(t *testing.T) {
	worker := New(Config{}, nil, nil)
	worker.wg.Add(1)
	defer worker.wg.Done()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()

	done := make(chan struct{})
	go func() {
		worker.Stop(ctx)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Stop did not return")
	}
}
