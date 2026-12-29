# Testing Guide

This document describes the testing strategy and how to run tests for the recipe book application.

## Test Types

### Unit Tests
Fast tests that don't require external dependencies. These test individual functions and components in isolation.

**Run unit tests:**
```bash
go test ./... -short -count=1
```

### Integration Tests
Tests that require a PostgreSQL database. These use [testcontainers-go](https://golang.testcontainers.org/) to spin up ephemeral PostgreSQL containers.

**Prerequisites:**
- Docker must be running

**Run integration tests:**
```bash
go test ./src/adapters/postgres/... -v -count=1
```

### All Tests
Run both unit and integration tests:
```bash
go test ./... -count=1
```

## Test Organization

```
src/
├── architecture_test.go    # Which packages may import what
├── recipes/, accounts/, extraction/
│   └── *_test.go           # Business rules, with fakes instead of a database
├── handlers/, auth/
│   └── *_test.go           # HTTP: parsing, status codes, rendering
├── templates/
│   └── *_test.go           # Rendered pages
├── adapters/
│   ├── postgres/           # Integration tests of the SQL
│   ├── fakes/              # Fakes of the ports, used by the tests above
│   └── .../                # Tests of the other adapters
├── db/                     # Integration tests of the connection and migrations
└── testutil/               # Test database with seed functions, test images
```

`recipes/` also has a few integration tests of use cases that depend on transactions.

## Test Utilities

### Test Database Helper (`src/testutil/database.go`)

Provides a `TestDatabase` struct with:

- `GetTestDatabase(t)` - Returns the database of the package with all tables emptied
- `TruncateTables(t, tables...)` - Clears specific tables
- `ResetAllTables(t)` - Clears all tables

All tests of a package share one PostgreSQL container. `TestMain` starts it with `SetupSharedTestDatabase()` and stops it with `TeardownSharedTestDatabase()`.

**Seed helpers:**
- `SeedUser(t, username, email, passwordHash, isAdmin)` - Creates a test user
- `SeedRecipe(t, title, ingredients, instructions, authorID)` - Creates a test recipe
- `SeedTag(t, name)` - Creates a test tag
- `SeedRecipeTag(t, recipeID, tagID)` - Associates tag with recipe
- `SeedUserTag(t, userID, recipeID, name)` - Creates a user-specific tag
- `SeedComment(t, recipeID, authorID, content)` - Creates a test comment
- `SeedSession(t, sessionID, userID, expiresAt)` - Creates a test session
- `SeedPasswordResetToken(t, userID, tokenHash, expiresAt, usedAt)` - Creates a password reset token

### Skipping Integration Tests

`testutil.GetTestDatabase(t)` skips the test when running with `-short`. Other slow tests should call `testutil.SkipIfShort(t)` at the start:

```go
func TestSomething_BehavesLikeXWhenY(t *testing.T) {
    testutil.SkipIfShort(t)
    // ... test code
}
```

## Test Naming Convention

Tests follow the pattern: `TestThingUnderTest_BehavesLikeXWhenY`

Examples:
- `TestService_Login_StoresSessionWhenCredentialsAreValid`
- `TestHashPassword_ReturnsErrorWhenPasswordIsWeak`
- `TestAccountRepository_ReturnsErrNotFoundWhenItemDoesNotExist`

## Writing Domain Tests

Business rules are tested without a database. A fake has one function field per method of the port, and only the needed ones have to be set. Lookups return `domain.ErrNotFound` by default:

```go
func TestService_ExpectedBehavior(t *testing.T) {
    now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
    service := accounts.NewService(accounts.ServiceDeps{
        Repo: &fakes.AccountRepository{
            GetSessionFunc: func(ctx context.Context, id string) (accounts.Session, error) {
                return accounts.Session{ID: id, UserID: 1, ExpiresAt: now}, nil
            },
        },
        Now: func() time.Time { return now },
    })
    // ...
}
```

Tests that use the fakes must be in an external package such as `accounts_test`, because the fakes import the domain package.

## Writing Handler Tests

Handler tests use `httptest` and a real service on top of a fake repository:

```go
func TestHandler_ExpectedBehavior(t *testing.T) {
    h := &Handler{Accounts: newAccountService(&fakes.AccountRepository{ /* ... */ })}

    req := httptest.NewRequest("GET", "/path", nil)
    w := httptest.NewRecorder()

    h.SomeHandler(w, req)

    if w.Code != http.StatusOK {
        t.Errorf("expected status 200, got %d", w.Code)
    }
}
```

`handlers/testhelpers_test.go` has helpers that create services and logged-in requests.

## Writing Integration Tests

```go
func TestAccountRepository_ExpectedBehavior(t *testing.T) {
    testDB := testutil.GetTestDatabase(t)
    userID := testDB.SeedUser(t, "testuser", "test@example.com", "hash", false)

    user, err := NewAccountRepository(testDB.DB).GetUser(context.Background(), userID)
    // ...
}
```

If a statement implements a business rule, compare it with the rule in the domain, like `TestAccountRepository_SetBasedRules_AgreeWithDomain`.

## Browser Tests

The Playwright tests in `browser-tests/` need the app running on `localhost:8080` with an admin account and relaxed rate limits as in `config.yaml.tmpl`:

```bash
make test-browser-minimal
```

They use the libraries in `src/static/npm`, so run `make assets` first if `src/frontend/package.json` has changed.

## CI/CD

Tests run automatically on push via GitHub Actions (`.github/workflows/test.yml`):

1. **Unit tests** - Run on every push
2. **Integration tests** - Run with Docker service
3. **Coverage** - Generated and uploaded as artifacts

## Makefile Targets

```bash
make test-unit        # Run unit tests only
make test-integration # Run integration tests (requires Docker)
make test-coverage    # Generate coverage report
```

## Notes

- Password validation requires strong passwords (12+ chars, mixed case, numbers, symbols)
- Test passwords should use something like `"Correct#Pass1"` not `"password123"`
