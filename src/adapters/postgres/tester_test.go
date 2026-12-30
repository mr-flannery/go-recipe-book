package postgres

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/mr-flannery/go-recipe-book/src/accounts"
	"github.com/mr-flannery/go-recipe-book/src/testutil"
)

func TestAccountService_EnsureTesterExists_CreatesMemberWithAPIKeyOnce(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	ctx := context.Background()
	service := newAccountService(NewAccountRepository(testDB.DB))
	service.Admin = accounts.Contact{Username: "admin", Email: "admin@example.com"}
	testDB.SeedUser(t, "admin", "admin@example.com", "hash", true)
	apiKey := "rb_" + strings.Repeat("a", 64)

	for range 2 {
		if err := service.EnsureTesterExists(ctx, testPassword, apiKey); err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
	}

	_, tester, err := service.AuthenticateAPIKey(ctx, apiKey)
	if err != nil || tester.Username != "tester" || tester.IsAdmin || !tester.IsActive {
		t.Errorf("unexpected user of the API key: %+v (error: %v)", tester, err)
	}
	if err := accounts.VerifyPassword(testPassword, tester.PasswordHash); err != nil {
		t.Errorf("expected the password to be valid, got %v", err)
	}
	if count := countRows(t, testDB, "SELECT COUNT(*) FROM users"); count != 2 {
		t.Errorf("expected 2 users, got %d", count)
	}
}

func TestAccountService_EnsureTesterExists_CreatesNothingWhenDatabaseIsInUse(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	service := newAccountService(NewAccountRepository(testDB.DB))
	service.Admin = accounts.Contact{Username: "admin", Email: "admin@example.com"}
	testDB.SeedUser(t, "admin", "admin@example.com", "hash", true)
	testDB.SeedUser(t, "anna", "anna@example.com", "hash", false)

	err := service.EnsureTesterExists(context.Background(), testPassword, "rb_"+strings.Repeat("a", 64))
	if !errors.Is(err, accounts.ErrNotTestDatabase) {
		t.Errorf("expected ErrNotTestDatabase, got %v", err)
	}
	if count := countRows(t, testDB, "SELECT COUNT(*) FROM api_keys"); count != 0 {
		t.Errorf("expected no API key, got %d", count)
	}
}
