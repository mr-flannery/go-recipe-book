package postgres

import (
	"context"
	"testing"

	"github.com/mr-flannery/go-recipe-book/src/testutil"
)

func TestExtractionJobStore_GetByID_ReturnsJobWithoutInputData(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	ctx := context.Background()

	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hashedpassword", false)
	store := NewExtractionJobStore(testDB.DB)
	jobID, err := store.Create(ctx, userID, "image", nil, []byte("image bytes"))
	if err != nil {
		t.Fatalf("failed to create job: %v", err)
	}

	job, err := store.GetByID(ctx, jobID)
	if err != nil || job == nil {
		t.Fatalf("failed to get job: %v, %v", job, err)
	}
	if job.UserID != userID || job.Username != "testuser" || job.Status != "pending" {
		t.Errorf("unexpected job: %+v", job)
	}
	if job.InputData != nil {
		t.Error("expected input data to be left out")
	}

	claimed, err := store.ClaimPendingJob(ctx)
	if err != nil || claimed == nil {
		t.Fatalf("failed to claim job: %v, %v", claimed, err)
	}
	if string(claimed.InputData) != "image bytes" {
		t.Errorf("expected the claimed job to contain the input data, got %q", claimed.InputData)
	}
}
