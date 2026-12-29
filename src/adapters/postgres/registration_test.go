package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/accounts"
	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/testutil"
)

const pendingRegistrationsMigration = "../../db/migrations/20261229151714_unique_pending_registrations"

func pendingRequest(username, email string) accounts.RegistrationRequest {
	return accounts.RegistrationRequest{
		Username: username, Email: email, PasswordHash: "hash",
		RequestedAt: time.Now().Truncate(time.Microsecond), Status: accounts.RegistrationPending,
	}
}

func listRegistrations(t *testing.T, repo *AccountRepository) []accounts.RegistrationRequest {
	t.Helper()
	requests, err := repo.ListRegistrations(context.Background(), 100, 0)
	if err != nil {
		t.Fatalf("failed to list registrations: %v", err)
	}
	return requests
}

func TestAccountRepository_InsertRegistration_CreatesOneRequestWhenSubmittedConcurrently(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	repo := NewAccountRepository(testDB.DB)

	// The first round may not overlap, because most connections are still being opened.
	for round := range 10 {
		username := fmt.Sprintf("user-%d", round)
		errs := make([]error, 8)
		testutil.RunConcurrently(len(errs), func(i int) {
			errs[i] = repo.InsertRegistration(context.Background(), pendingRequest(username, username+"@example.com"))
		})

		created := 0
		for _, err := range errs {
			if err == nil {
				created++
			} else if !errors.Is(err, accounts.ErrRegistrationPending) {
				t.Errorf("expected ErrRegistrationPending, got %v", err)
			}
		}
		if created != 1 {
			t.Errorf("expected 1 successful request, got %d", created)
		}
		if requests := listRegistrations(t, repo); len(requests) != round+1 {
			t.Errorf("expected %d requests, got %d", round+1, len(requests))
		}
	}
}

func TestAccountRepository_InsertRegistration_RefusesTakenNamesAndEmails(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	repo := NewAccountRepository(testDB.DB)
	testDB.SeedUser(t, "existing", "existing@example.com", "hash", false)
	if err := repo.InsertRegistration(context.Background(), pendingRequest("pending", "pending@example.com")); err != nil {
		t.Fatalf("failed to insert request: %v", err)
	}

	tests := []struct {
		username, email string
		want            error
	}{
		{"existing", "new@example.com", accounts.ErrUserExists},
		{"new", "existing@example.com", accounts.ErrUserExists},
		{"pending", "new@example.com", accounts.ErrRegistrationPending},
		{"new", "pending@example.com", accounts.ErrRegistrationPending},
		{"new", "new@example.com", nil},
	}
	for _, tt := range tests {
		if err := repo.InsertRegistration(context.Background(), pendingRequest(tt.username, tt.email)); !errors.Is(err, tt.want) {
			t.Errorf("%s, %s: expected %v, got %v", tt.username, tt.email, tt.want, err)
		}
	}
}

func TestAccountRepository_ListRegistrations_ReturnsNewestFirst(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	repo := NewAccountRepository(testDB.DB)
	ctx := context.Background()
	want := pendingRequest("user-0", "user-0@example.com")
	for i := range 3 {
		request := pendingRequest(fmt.Sprintf("user-%d", i), fmt.Sprintf("user-%d@example.com", i))
		request.RequestedAt = want.RequestedAt.Add(time.Duration(i) * time.Second)
		if err := repo.InsertRegistration(ctx, request); err != nil {
			t.Fatalf("failed to insert request: %v", err)
		}
	}

	if count, err := repo.CountRegistrations(ctx); err != nil || count != 3 {
		t.Errorf("expected 3 requests, got %d (error: %v)", count, err)
	}
	requests, err := repo.ListRegistrations(ctx, 1, 2)
	if err != nil || len(requests) != 1 {
		t.Fatalf("expected 1 request, got %+v (error: %v)", requests, err)
	}
	got := requests[0]
	if !got.RequestedAt.Equal(want.RequestedAt) {
		t.Errorf("expected request time %v, got %v", want.RequestedAt, got.RequestedAt)
	}
	want.ID, want.RequestedAt = got.ID, got.RequestedAt
	if got != want {
		t.Errorf("expected %+v, got %+v", want, got)
	}
}

func seedPendingRegistration(t *testing.T, testDB *testutil.TestDatabase, repo *AccountRepository) (admin domain.Actor, requestID int) {
	t.Helper()
	admin = domain.Actor{UserID: testDB.SeedUser(t, "admin", "admin@example.com", "hash", true), IsAdmin: true}
	if err := repo.InsertRegistration(context.Background(), pendingRequest("newuser", "new@example.com")); err != nil {
		t.Fatalf("failed to insert request: %v", err)
	}
	return admin, listRegistrations(t, repo)[0].ID
}

func assertReviewedBy(t *testing.T, repo *AccountRepository, adminID int, status accounts.RegistrationStatus) {
	t.Helper()
	request := listRegistrations(t, repo)[0]
	if request.Status != status || request.ReviewedBy == nil || *request.ReviewedBy != adminID || request.ReviewedAt == nil {
		t.Errorf("expected request to be %s by user %d, got %+v", status, adminID, request)
	}
}

func TestAccountService_Approve_CreatesUserAndRecordsReview(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	repo := NewAccountRepository(testDB.DB)
	admin, requestID := seedPendingRegistration(t, testDB, repo)

	if _, err := newAccountService(repo).Approve(context.Background(), admin, requestID); err != nil {
		t.Fatalf("failed to approve registration: %v", err)
	}

	user, err := repo.GetUserByEmail(context.Background(), "new@example.com")
	if err != nil || user.Username != "newuser" || user.PasswordHash != "hash" || !user.IsActive || user.IsAdmin {
		t.Errorf("unexpected user: %+v (error: %v)", user, err)
	}
	assertReviewedBy(t, repo, admin.UserID, accounts.RegistrationApproved)
}

func TestAccountService_Approve_KeepsRequestPendingWhenUserCanNotBeCreated(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	repo := NewAccountRepository(testDB.DB)
	admin, requestID := seedPendingRegistration(t, testDB, repo)
	testDB.SeedUser(t, "newuser", "someone@example.com", "hash", false)

	if _, err := newAccountService(repo).Approve(context.Background(), admin, requestID); err == nil {
		t.Error("expected an error because the username is taken")
	}
	if request := listRegistrations(t, repo)[0]; !request.IsPending() {
		t.Errorf("expected request to stay pending, got %+v", request)
	}
}

func TestAccountService_Review_SucceedsOnceWhenAdminsReviewConcurrently(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	repo := NewAccountRepository(testDB.DB)
	service := newAccountService(repo)
	admin, requestID := seedPendingRegistration(t, testDB, repo)

	errs := make([]error, 8)
	testutil.RunConcurrently(len(errs), func(i int) {
		review := service.Approve
		if i%2 == 0 {
			review = service.Reject
		}
		_, errs[i] = review(context.Background(), admin, requestID)
	})

	winner := -1
	for i, err := range errs {
		if err == nil {
			if winner >= 0 {
				t.Errorf("reviews %d and %d both succeeded", winner, i)
			}
			winner = i
		} else if !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("expected ErrNotFound, got %v", err)
		}
	}
	if winner < 0 {
		t.Fatal("expected one review to succeed")
	}
	wantStatus, wantUsers := accounts.RegistrationApproved, 1
	if winner%2 == 0 {
		wantStatus, wantUsers = accounts.RegistrationRejected, 0
	}
	assertReviewedBy(t, repo, admin.UserID, wantStatus)
	if count := countRows(t, testDB, "SELECT COUNT(*) FROM users WHERE username = 'newuser'"); count != wantUsers {
		t.Errorf("expected %d new users, got %d", wantUsers, count)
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

func TestAccountService_Reject_AllowsAnotherRequest(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	repo := NewAccountRepository(testDB.DB)
	service := newAccountService(repo)
	admin, requestID := seedPendingRegistration(t, testDB, repo)

	for range 3 {
		if _, err := service.Reject(context.Background(), admin, requestID); err != nil {
			t.Fatalf("failed to reject registration: %v", err)
		}
		assertReviewedBy(t, repo, admin.UserID, accounts.RegistrationRejected)
		if err := repo.InsertRegistration(context.Background(), pendingRequest("newuser", "new@example.com")); err != nil {
			t.Fatalf("failed to insert request: %v", err)
		}
		requestID = listRegistrations(t, repo)[0].ID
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
