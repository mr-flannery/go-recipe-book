package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/accounts"
	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/recipes"
	"github.com/mr-flannery/go-recipe-book/src/testutil"
)

const testPassword = "ValidPassword123!"

// newAccountService uses a real repository, for rules that need the database.
func newAccountService(repo *AccountRepository) *accounts.Service {
	return accounts.NewService(accounts.ServiceDeps{Repo: repo, Now: time.Now, Notifier: silentNotifier{}})
}

type silentNotifier struct{}

func (silentNotifier) RegistrationRequested(context.Context, accounts.Contact, accounts.RegistrationRequest) error {
	return nil
}

func (silentNotifier) RegistrationApproved(context.Context, accounts.RegistrationRequest) error {
	return nil
}

func (silentNotifier) PasswordResetRequested(context.Context, accounts.User, string) error {
	return nil
}

func countRows(t *testing.T, testDB *testutil.TestDatabase, query string, args ...any) int {
	t.Helper()
	var count int
	if err := testDB.DB.QueryRow(query, args...).Scan(&count); err != nil {
		t.Fatalf("failed to count rows: %v", err)
	}
	return count
}

func TestAccountRepository_GetUser_FindsUserByIDEmailAndUsername(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	repo := NewAccountRepository(testDB.DB)
	ctx := context.Background()
	memberID := testDB.SeedUser(t, "member", "member@example.com", "hash-1", false)
	adminID := testDB.SeedUser(t, "admin", "admin@example.com", "hash-2", true)

	member, err := repo.GetUser(ctx, memberID)
	if err != nil || member.Username != "member" || member.PasswordHash != "hash-1" || member.IsAdmin || !member.IsActive || member.CreatedAt.IsZero() || member.LastLogin != nil {
		t.Errorf("unexpected user by ID: %+v (error: %v)", member, err)
	}
	if user, err := repo.GetUserByEmail(ctx, "admin@example.com"); err != nil || user.ID != adminID || !user.IsAdmin {
		t.Errorf("unexpected user by email: %+v (error: %v)", user, err)
	}
	if user, err := repo.GetUserByUsername(ctx, "member"); err != nil || user != member {
		t.Errorf("unexpected user by username: %+v (error: %v)", user, err)
	}
}

func TestAccountRepository_ReturnsErrNotFoundWhenItemDoesNotExist(t *testing.T) {
	repo := NewAccountRepository(testutil.GetTestDatabase(t).DB)
	ctx := context.Background()
	now := time.Now()

	operations := map[string]func() error{
		"GetUser":                  func() error { _, err := repo.GetUser(ctx, 1); return err },
		"GetUserByEmail":           func() error { _, err := repo.GetUserByEmail(ctx, "nobody@example.com"); return err },
		"GetUserByUsername":        func() error { _, err := repo.GetUserByUsername(ctx, "nobody"); return err },
		"SetPasswordHash":          func() error { return repo.SetPasswordHash(ctx, 1, "hash") },
		"SetLastLogin":             func() error { return repo.SetLastLogin(ctx, 1, now) },
		"DeleteUser":               func() error { return repo.DeleteUser(ctx, 1) },
		"GetSession":               func() error { _, err := repo.GetSession(ctx, ""); return err },
		"SetSessionExpiry":         func() error { return repo.SetSessionExpiry(ctx, "none", now) },
		"GetRegistrationForReview": func() error { _, err := repo.GetRegistrationForReview(ctx, 1); return err },
		"GetResetToken":            func() error { _, err := repo.GetResetToken(ctx, "none"); return err },
		"ClaimValidResetToken":     func() error { _, err := repo.ClaimValidResetToken(ctx, "none", now); return err },
		"GetAPIKeyByHash":          func() error { _, err := repo.GetAPIKeyByHash(ctx, "none"); return err },
		"DeleteAPIKey":             func() error { return repo.DeleteAPIKey(ctx, 1, 1) },
		"SetLanguage":              func() error { return repo.SetLanguage(ctx, 1, domain.German) },
		"GetPreferences":           func() error { _, err := repo.GetPreferences(ctx, 1); return err },
	}
	for name, operation := range operations {
		if err := operation(); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("%s: expected ErrNotFound, got %v", name, err)
		}
	}
}

func TestAccountRepository_InsertUser_StoresUser(t *testing.T) {
	repo := NewAccountRepository(testutil.GetTestDatabase(t).DB)
	ctx := context.Background()
	want := accounts.User{
		Username: "newuser", Email: "new@example.com", PasswordHash: "hash", IsAdmin: true, IsActive: false,
		CreatedAt: time.Now().Truncate(time.Microsecond),
	}
	if err := repo.InsertUser(ctx, want); err != nil {
		t.Fatalf("failed to insert user: %v", err)
	}

	got, err := repo.GetUserByUsername(ctx, "newuser")
	if err != nil {
		t.Fatalf("failed to get user: %v", err)
	}
	if !got.CreatedAt.Equal(want.CreatedAt) {
		t.Errorf("expected creation time %v, got %v", want.CreatedAt, got.CreatedAt)
	}
	want.ID, want.CreatedAt = got.ID, got.CreatedAt
	if got != want {
		t.Errorf("expected %+v, got %+v", want, got)
	}

	if err := repo.InsertUser(ctx, want); err == nil {
		t.Error("expected an error for a second user with the same name")
	}
}

func TestAccountRepository_ListUsers_SortsByName(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	testDB.SeedUser(t, "zoe", "zoe@example.com", "hash", false)
	testDB.SeedUser(t, "adam", "adam@example.com", "hash", true)

	users, err := NewAccountRepository(testDB.DB).ListUsers(context.Background())
	if err != nil || len(users) != 2 || users[0].Username != "adam" || !users[0].IsAdmin || users[1].Username != "zoe" {
		t.Errorf("unexpected users: %+v (error: %v)", users, err)
	}
}

func TestAccountRepository_SetLastLogin_StoresTime(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	repo := NewAccountRepository(testDB.DB)
	userID := testDB.SeedUser(t, "member", "member@example.com", "hash", false)
	at := time.Now().Truncate(time.Microsecond)

	if err := repo.SetLastLogin(context.Background(), userID, at); err != nil {
		t.Fatalf("failed to set last login: %v", err)
	}
	if user, err := repo.GetUser(context.Background(), userID); err != nil || user.LastLogin == nil || !user.LastLogin.Equal(at) {
		t.Errorf("expected last login %v, got %+v (error: %v)", at, user, err)
	}
}

func TestAccountRepository_Sessions_AreStoredChangedAndDeleted(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	repo := NewAccountRepository(testDB.DB)
	ctx := context.Background()
	userID := testDB.SeedUser(t, "member", "member@example.com", "hash", false)
	otherID := testDB.SeedUser(t, "other", "other@example.com", "hash", false)
	createdAt := time.Now().Truncate(time.Microsecond)
	for id, owner := range map[string]int{"first": userID, "second": userID, "third": userID, "others": otherID} {
		err := repo.InsertSession(ctx, accounts.Session{
			ID: id, UserID: owner, CreatedAt: createdAt, ExpiresAt: createdAt.Add(time.Hour), IPAddress: "127.0.0.1", UserAgent: "TestAgent/1.0",
		})
		if err != nil {
			t.Fatalf("failed to insert session: %v", err)
		}
	}

	extendedTo := createdAt.Add(48 * time.Hour)
	if err := repo.SetSessionExpiry(ctx, "first", extendedTo); err != nil {
		t.Fatalf("failed to extend session: %v", err)
	}
	session, err := repo.GetSession(ctx, "first")
	if err != nil || session.UserID != userID || session.IPAddress != "127.0.0.1" || session.UserAgent != "TestAgent/1.0" ||
		!session.CreatedAt.Equal(createdAt) || !session.ExpiresAt.Equal(extendedTo) {
		t.Errorf("unexpected session: %+v (error: %v)", session, err)
	}

	if err := repo.DeleteSession(ctx, "first"); err != nil {
		t.Fatalf("failed to delete session: %v", err)
	}
	if err := repo.DeleteSession(ctx, "first"); err != nil {
		t.Errorf("expected deleting a missing session to succeed, got %v", err)
	}
	if count := countRows(t, testDB, "SELECT COUNT(*) FROM sessions WHERE user_id = $1", userID); count != 2 {
		t.Errorf("expected 2 remaining sessions, got %d", count)
	}

	if err := repo.DeleteSessionsOfUser(ctx, userID); err != nil {
		t.Fatalf("failed to delete sessions of user: %v", err)
	}
	if count := countRows(t, testDB, "SELECT COUNT(*) FROM sessions"); count != 1 {
		t.Errorf("expected only the session of the other user to remain, got %d", count)
	}
}

func TestAccountRepository_SetBasedRules_AgreeWithDomain(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	repo := NewAccountRepository(testDB.DB)
	ctx := context.Background()
	userID := testDB.SeedUser(t, "member", "member@example.com", "hash", false)
	now := time.Now().Truncate(time.Microsecond)
	usedAt := now.Add(-time.Minute)

	expiries := map[string]time.Time{
		"long-ago": now.Add(-time.Hour), "just-now": now.Add(-time.Microsecond), "now": now, "soon": now.Add(time.Microsecond), "later": now.Add(time.Hour),
	}
	var sessions []accounts.Session
	var tokens []accounts.PasswordResetToken
	for name, expiresAt := range expiries {
		testDB.SeedSession(t, name, userID, expiresAt)
		testDB.SeedPasswordResetToken(t, userID, "unused-"+name, expiresAt, nil)
		testDB.SeedPasswordResetToken(t, userID, "used-"+name, expiresAt, &usedAt)
		session, err := repo.GetSession(ctx, name)
		if err != nil {
			t.Fatalf("failed to get session: %v", err)
		}
		sessions = append(sessions, session)
		for _, hash := range []string{"unused-" + name, "used-" + name} {
			token, err := repo.GetResetToken(ctx, hash)
			if err != nil {
				t.Fatalf("failed to get token: %v", err)
			}
			tokens = append(tokens, token)
		}
	}

	if _, err := repo.DeleteExpiredSessions(ctx, now); err != nil {
		t.Fatalf("failed to delete expired sessions: %v", err)
	}
	for _, session := range sessions {
		_, err := repo.GetSession(ctx, session.ID)
		if wasDeleted := errors.Is(err, domain.ErrNotFound); wasDeleted != session.IsExpired(now) {
			t.Errorf("session %q: deleted is %v, but expired is %v", session.ID, wasDeleted, session.IsExpired(now))
		}
	}

	if _, err := repo.DeleteInvalidResetTokens(ctx, now); err != nil {
		t.Fatalf("failed to delete invalid tokens: %v", err)
	}
	for _, token := range tokens {
		_, err := repo.GetResetToken(ctx, token.TokenHash)
		if wasDeleted := errors.Is(err, domain.ErrNotFound); wasDeleted == token.IsValid(now) {
			t.Errorf("token %q: deleted is %v, but valid is %v", token.TokenHash, wasDeleted, token.IsValid(now))
		}
	}

	if _, err := testDB.DB.Exec("DELETE FROM password_reset_tokens"); err != nil {
		t.Fatalf("failed to delete tokens: %v", err)
	}
	for _, token := range tokens {
		testDB.SeedPasswordResetToken(t, userID, token.TokenHash, token.ExpiresAt, token.UsedAt)
		_, err := repo.ClaimValidResetToken(ctx, token.TokenHash, now)
		if wasClaimed := err == nil; wasClaimed != token.IsValid(now) {
			t.Errorf("token %q: claimed is %v, but valid is %v (error: %v)", token.TokenHash, wasClaimed, token.IsValid(now), err)
		}
	}
}

func seedResetToken(t *testing.T, repo *AccountRepository, testDB *testutil.TestDatabase, expiresAt time.Time) (userID int, token string) {
	t.Helper()
	userID = testDB.SeedUser(t, "testuser", "test@example.com", "old-password", false)
	token = "token"
	err := repo.InsertResetToken(context.Background(), accounts.PasswordResetToken{UserID: userID, TokenHash: hashOfToken, ExpiresAt: expiresAt})
	if err != nil {
		t.Fatalf("failed to insert token: %v", err)
	}
	return userID, token
}

// hashOfToken is the SHA-256 hash of "token".
const hashOfToken = "3c469e9d6c5875d37a43f353d4f88e61fcf812c66eee3457465a40b0da4153e0"

func passwordHash(t *testing.T, repo *AccountRepository, userID int) string {
	t.Helper()
	user, err := repo.GetUser(context.Background(), userID)
	if err != nil {
		t.Fatalf("failed to get user: %v", err)
	}
	return user.PasswordHash
}

func TestAccountService_ResetPassword_SucceedsOnceWhenTokenIsUsedConcurrently(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	repo := NewAccountRepository(testDB.DB)
	service := newAccountService(repo)
	userID, token := seedResetToken(t, repo, testDB, time.Now().Add(time.Hour))
	testDB.SeedSession(t, "session", userID, time.Now().Add(time.Hour))

	passwords := []string{"FirstPassword1!", "SecondPassword1!", "ThirdPassword1!", "FourthPassword1!"}
	errs := make([]error, len(passwords))
	testutil.RunConcurrently(len(passwords), func(i int) {
		_, errs[i] = service.ResetPassword(context.Background(), token, passwords[i])
	})

	var winners []int
	for i, err := range errs {
		if err == nil {
			winners = append(winners, i)
		} else if !errors.Is(err, accounts.ErrInvalidResetToken) {
			t.Errorf("expected ErrInvalidResetToken, got: %v", err)
		}
	}
	if len(winners) != 1 {
		t.Fatalf("expected exactly one reset to succeed, got %d", len(winners))
	}
	if err := accounts.VerifyPassword(passwords[winners[0]], passwordHash(t, repo, userID)); err != nil {
		t.Errorf("expected the password of the successful reset to be set: %v", err)
	}
	if count := countRows(t, testDB, "SELECT COUNT(*) FROM sessions"); count != 0 {
		t.Errorf("expected all sessions to be deleted, got %d", count)
	}
}

func TestAccountService_ResetPassword_KeepsPasswordWhenTokenIsExpired(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	repo := NewAccountRepository(testDB.DB)
	userID, token := seedResetToken(t, repo, testDB, time.Now().Add(-time.Minute))

	_, err := newAccountService(repo).ResetPassword(context.Background(), token, testPassword)

	if !errors.Is(err, accounts.ErrInvalidResetToken) {
		t.Errorf("expected ErrInvalidResetToken, got: %v", err)
	}
	if got := passwordHash(t, repo, userID); got != "old-password" {
		t.Errorf("expected the old password to be kept, got %q", got)
	}
}

func TestAccountRepository_Atomically_KeepsTokenUsableWhenPasswordUpdateFails(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	repo := NewAccountRepository(testDB.DB)
	ctx := context.Background()
	userID, token := seedResetToken(t, repo, testDB, time.Now().Add(time.Hour))

	const rejectedByPostgres = "\x00"
	err := repo.Atomically(ctx, func(tx accounts.Repository) error {
		if _, err := tx.ClaimValidResetToken(ctx, hashOfToken, time.Now()); err != nil {
			t.Errorf("failed to claim token: %v", err)
		}
		return tx.SetPasswordHash(ctx, userID, rejectedByPostgres)
	})
	if err == nil {
		t.Fatal("expected the password update to fail")
	}

	if got, err := newAccountService(repo).ResetPassword(ctx, token, testPassword); err != nil || got != userID {
		t.Errorf("expected the token to stay usable, got user %d (error: %v)", got, err)
	}
}

func TestAccountRepository_APIKeys_AreStoredListedAndDeleted(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	repo := NewAccountRepository(testDB.DB)
	ctx := context.Background()
	userID := testDB.SeedUser(t, "member", "member@example.com", "hash", false)
	otherID := testDB.SeedUser(t, "other", "other@example.com", "hash", false)
	createdAt := time.Now().Truncate(time.Microsecond)
	for i, key := range []accounts.APIKey{
		{UserID: userID, Name: "old", KeyHash: "hash-1", KeyPrefix: "rb_1", EncryptedKey: "secret"},
		{UserID: userID, Name: "new", KeyHash: "hash-2", KeyPrefix: "rb_2"},
		{UserID: otherID, Name: "others", KeyHash: "hash-3", KeyPrefix: "rb_3"},
	} {
		key.CreatedAt = createdAt.Add(time.Duration(i) * time.Second)
		if err := repo.InsertAPIKey(ctx, key); err != nil {
			t.Fatalf("failed to insert API key: %v", err)
		}
	}

	key, err := repo.GetAPIKeyByHash(ctx, "hash-1")
	if err != nil || key.UserID != userID || key.Name != "old" || key.KeyPrefix != "rb_1" || key.EncryptedKey != "secret" || !key.CreatedAt.Equal(createdAt) || key.LastUsedAt != nil {
		t.Errorf("unexpected key: %+v (error: %v)", key, err)
	}
	if err := repo.SetAPIKeyLastUsed(ctx, key.ID, createdAt); err != nil {
		t.Fatalf("failed to set last use: %v", err)
	}
	keys, err := repo.ListAPIKeys(ctx, userID)
	if err != nil || len(keys) != 2 || keys[0].Name != "new" || keys[1].LastUsedAt == nil || !keys[1].LastUsedAt.Equal(createdAt) {
		t.Errorf("expected the newest key first, got %+v (error: %v)", keys, err)
	}

	if err := repo.DeleteAPIKey(ctx, otherID, key.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("expected ErrNotFound for the key of another user, got %v", err)
	}
	if err := repo.DeleteAPIKey(ctx, userID, key.ID); err != nil {
		t.Errorf("failed to delete API key: %v", err)
	}
	if _, err := repo.GetAPIKeyByHash(ctx, "hash-1"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("expected the key to be deleted, got %v", err)
	}
}

func TestAccountService_SavePreferences_KeepsOtherSettings(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	service := newAccountService(NewAccountRepository(testDB.DB))
	ctx := context.Background()
	actor := domain.Actor{UserID: testDB.SeedUser(t, "member", "member@example.com", "hash", false)}
	want := accounts.DefaultPreferences(actor.UserID)

	steps := []struct {
		name   string
		save   func() error
		change func()
	}{
		{"nothing", func() error { return nil }, func() {}},
		{"theme", func() error { return service.SaveTheme(ctx, actor, "bistro") }, func() { want.Theme = "bistro" }},
		{"page size", func() error { return service.SavePageSize(ctx, actor, 50) }, func() { want.PageSize = 50 }},
		{"view mode", func() error { return service.SaveViewMode(ctx, actor, "list") }, func() { want.ViewMode = "list" }},
		{"units", func() error { return service.SaveUnits(ctx, actor, recipes.UnitSystems{Imperial: true}) }, func() { want.Units.Imperial = true }},
	}
	for _, step := range steps {
		if err := step.save(); err != nil {
			t.Fatalf("failed to save %s: %v", step.name, err)
		}
		step.change()
		if got, err := service.GetPreferences(ctx, actor.UserID); err != nil || got != want {
			t.Errorf("after saving %s: expected %+v, got %+v (error: %v)", step.name, want, got, err)
		}
	}
}

func TestAccountRepository_GetPreferences_LeavesThemeEmptyWhenItWasNeverChosen(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	userID := testDB.SeedUser(t, "member", "member@example.com", "hash", false)
	if _, err := testDB.DB.Exec("INSERT INTO user_preferences (user_id, page_size, theme) VALUES ($1, 50, NULL)", userID); err != nil {
		t.Fatalf("failed to insert preferences: %v", err)
	}
	got, err := NewAccountRepository(testDB.DB).GetPreferences(context.Background(), userID)
	if want := (accounts.Preferences{UserID: userID, PageSize: 50, ViewMode: "grid"}); err != nil || got != want {
		t.Errorf("expected %+v, got %+v (error: %v)", want, got, err)
	}
}

func TestAccountRepository_StoresLanguage(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	repo := NewAccountRepository(testDB.DB)
	ctx := context.Background()

	userID := testDB.SeedUser(t, "member", "member@example.com", "hash", false)
	if user, err := repo.GetUser(ctx, userID); err != nil || user.Language != "" {
		t.Errorf("expected no language, got %q (error: %v)", user.Language, err)
	}
	if err := repo.SetLanguage(ctx, userID, domain.German); err != nil {
		t.Fatalf("failed to set language: %v", err)
	}
	if user, err := repo.GetUser(ctx, userID); err != nil || user.Language != domain.German {
		t.Errorf("expected German, got %q (error: %v)", user.Language, err)
	}

	for name, language := range map[string]domain.Language{"german": domain.German, "undecided": ""} {
		request := accounts.RegistrationRequest{Username: name, Email: name + "@example.com", PasswordHash: "hash", Status: accounts.RegistrationPending, RequestedAt: time.Now(), Language: language}
		if err := repo.InsertRegistration(ctx, request); err != nil {
			t.Fatalf("failed to insert registration: %v", err)
		}
		if err := repo.InsertUser(ctx, accounts.User{Username: name + "2", Email: name + "2@example.com", PasswordHash: "hash", CreatedAt: time.Now(), Language: language}); err != nil {
			t.Fatalf("failed to insert user: %v", err)
		}
		if user, err := repo.GetUserByUsername(ctx, name+"2"); err != nil || user.Language != language {
			t.Errorf("expected user with language %q, got %q (error: %v)", language, user.Language, err)
		}
	}
	requests, err := repo.ListRegistrations(ctx, 10, 0)
	if err != nil {
		t.Fatalf("failed to list registrations: %v", err)
	}
	for _, request := range requests {
		if want := map[string]domain.Language{"german": domain.German}[request.Username]; request.Language != want {
			t.Errorf("expected language %q for %s, got %q", want, request.Username, request.Language)
		}
	}
}
