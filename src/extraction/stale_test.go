package extraction

import (
	"context"
	"testing"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/testutil"
)

func TestRequeueStaleJobs_OnlyRequeuesInterruptedJobs(t *testing.T) {
	// Every GetTestDatabase call resets the data, so this must precede newTestWorker.
	db := testutil.GetTestDatabase(t).DB
	worker, jobStore, userID := newTestWorker(t)
	ctx := context.Background()

	createProcessing := func(age time.Duration) int {
		url := "https://example.com"
		id, err := jobStore.Create(ctx, userID, "website", &url, nil)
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
	if err := jobStore.Heartbeat(ctx, longRunning); err != nil {
		t.Fatal(err)
	}

	worker.requeueStaleJobs()

	for id, want := range map[int]string{
		interrupted: "pending",
		running:     "processing",
		longRunning: "processing",
	} {
		if got := jobStatus(t, jobStore, id); got != want {
			t.Errorf("job %d: status %q, want %q", id, got, want)
		}
	}
}

func TestWorkerStop_ReturnsWhenContextEndsWhileJobIsRunning(t *testing.T) {
	worker := &Worker{stopCh: make(chan struct{})}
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
