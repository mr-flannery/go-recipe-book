package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"

	"github.com/mr-flannery/go-recipe-book/src/store"
	"github.com/mr-flannery/go-recipe-book/src/testutil"
)

const pendingRegistrationsMigration = "../../db/migrations/20261229151714_unique_pending_registrations"

func TestAuthStore_CreateRegistrationRequest_CreatesOneRequestWhenSubmittedConcurrently(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	authStore := NewAuthStore(testDB.DB)

	// The first round may not overlap, because most connections are still being opened.
	for round := range 10 {
		username := fmt.Sprintf("user-%d", round)
		errs := make([]error, 8)
		var wg sync.WaitGroup
		for i := range errs {
			wg.Go(func() {
				errs[i] = authStore.CreateRegistrationRequest(context.Background(), username, username+"@example.com", "hash")
			})
		}
		wg.Wait()

		created := 0
		for _, err := range errs {
			if err == nil {
				created++
			} else if !errors.Is(err, store.ErrRegistrationPending) {
				t.Errorf("expected ErrRegistrationPending, got %v", err)
			}
		}
		if created != 1 {
			t.Errorf("expected 1 successful request, got %d", created)
		}

		requests, err := authStore.GetPendingRegistrations(context.Background())
		if err != nil {
			t.Fatalf("failed to get pending registrations: %v", err)
		}
		if len(requests) != round+1 {
			t.Errorf("expected %d pending requests, got %d", round+1, len(requests))
		}
	}
}

func TestRegistrationRequests_RefuseSecondPendingRequestWhenUsernameOrEmailMatches(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	insert := "INSERT INTO registration_requests (username, email, password_hash) VALUES ($1, $2, 'hash')"
	if _, err := testDB.DB.Exec(insert, "newuser", "new@example.com"); err != nil {
		t.Fatalf("failed to insert request: %v", err)
	}

	if _, err := testDB.DB.Exec(insert, "newuser", "other@example.com"); err == nil {
		t.Error("expected a second pending request with the same username to be refused")
	}
	if _, err := testDB.DB.Exec(insert, "otheruser", "new@example.com"); err == nil {
		t.Error("expected a second pending request with the same email to be refused")
	}
}

func TestAuthStore_CreateRegistrationRequest_CreatesRequestWhenPreviousOneWasRejected(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	adminID := testDB.SeedUser(t, "admin", "admin@example.com", "hash", true)
	authStore := NewAuthStore(testDB.DB)

	for range 3 {
		if err := authStore.CreateRegistrationRequest(context.Background(), "newuser", "new@example.com", "hash"); err != nil {
			t.Fatalf("failed to create registration request: %v", err)
		}
		requests, err := authStore.GetPendingRegistrations(context.Background())
		if err != nil || len(requests) != 1 {
			t.Fatalf("expected 1 pending request, got %d (error: %v)", len(requests), err)
		}
		if err := authStore.RejectRegistration(context.Background(), requests[0].ID, adminID); err != nil {
			t.Fatalf("failed to reject registration: %v", err)
		}
	}
}

func TestPendingRegistrationsMigration_KeepsOldestRequestWhenDuplicatesExist(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	execFile(t, testDB.DB, pendingRegistrationsMigration+".down.sql")

	_, err := testDB.DB.Exec(`
		INSERT INTO registration_requests (id, username, email, password_hash, status, requested_at) VALUES
			(1, 'chain', 'a@example.com', 'hash', 'pending', '2026-01-01'),
			(2, 'chain', 'b@example.com', 'hash', 'pending', '2026-01-02'),
			(3, 'chain-end', 'b@example.com', 'hash', 'pending', '2026-01-03'),
			(4, 'newer-first', 'd@example.com', 'hash', 'pending', '2026-01-02'),
			(5, 'newer-first', 'd@example.com', 'hash', 'pending', '2026-01-01'),
			(6, 'same-time', 'e@example.com', 'hash', 'pending', '2026-01-01'),
			(7, 'same-time', 'e@example.com', 'hash', 'pending', '2026-01-01'),
			(8, 'no-time', 'f@example.com', 'hash', 'pending', NULL),
			(9, 'no-time', 'f@example.com', 'hash', 'pending', '2026-01-01'),
			(10, 'reviewed', 'g@example.com', 'hash', 'approved', '2026-01-01'),
			(11, 'reviewed', 'g@example.com', 'hash', 'rejected', '2026-01-01'),
			(12, 'reviewed', 'g@example.com', 'hash', 'pending', '2026-01-02')`)
	if err != nil {
		t.Fatalf("failed to insert requests: %v", err)
	}

	execFile(t, testDB.DB, pendingRegistrationsMigration+".up.sql")

	want := map[int]string{
		1: "pending", 2: "rejected", 3: "pending",
		4: "rejected", 5: "pending",
		6: "pending", 7: "rejected",
		8: "rejected", 9: "pending",
		10: "approved", 11: "rejected", 12: "pending",
	}
	for id, wantStatus := range want {
		var status string
		if err := testDB.DB.QueryRow("SELECT status FROM registration_requests WHERE id = $1", id).Scan(&status); err != nil {
			t.Fatalf("failed to get request %d: %v", id, err)
		}
		if status != wantStatus {
			t.Errorf("request %d: expected status %q, got %q", id, wantStatus, status)
		}
	}
}

func execFile(t *testing.T, db *sql.DB, path string) {
	t.Helper()
	query, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read %s: %v", path, err)
	}
	if _, err := db.Exec(string(query)); err != nil {
		t.Fatalf("failed to execute %s: %v", path, err)
	}
}
