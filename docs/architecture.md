# Architecture: ports and adapters

Business rules live in domain packages that know nothing about HTTP, Postgres or any external service. Everything else is an adapter around them.

```
 browser, scripts            clock, main.go
        │                          │
        ▼                          ▼
┌───────────────┐          ┌────────────────┐
│ handlers/     │          │ adapters/      │   driving adapters:
│ auth/         │          │   worker/      │   call the domain
└───────┬───────┘          └───────┬────────┘
        ▼                          ▼
┌───────────────────────────────────────────┐
│ recipes/      accounts/      extraction/  │   domain: entities, rules,
│                  domain/                  │   services and ports
└───────────────────────────────────────────┘
        ▲ implement the ports
┌───────┴───────────────────────────────────┐
│ adapters/postgres  imaging  mail          │   driven adapters:
│          llm  web  youtube                │   called by the domain
└───────────────────────────────────────────┘
```

## Packages

| Package in `src/` | Content |
|---|---|
| `domain` | What the domain packages share: `Actor`, `Clock` and the errors `ErrNotFound`, `ErrForbidden`, `ErrInvalid` |
| `recipes` | Recipes, tags, comments, images, filters |
| `accounts` | Users, sessions, registrations, passwords, API keys, preferences, data export |
| `extraction` | Extraction jobs: states, retries, feedback, turning input into a recipe |
| `adapters/postgres` | One repository per domain package |
| `adapters/imaging`, `mail`, `llm`, `web`, `youtube` | Thumbnails, emails, OpenRouter, websites, videos |
| `adapters/worker` | Polls for extraction jobs and runs them |
| `adapters/fakes` | Fakes of the ports for tests |
| `handlers`, `auth`, `templates`, `middleware` | HTTP: parse the request, call a service, render the result |
| `main.go` | Reads the configuration, creates the adapters and passes them to the services |

## Dependency rule

The domain packages import only each other, the standard library and `golang.org/x/crypto`. From the standard library, `database/sql`, `net/http`, `html/template` and `os` are off limits. Among each other, `extraction` may use `accounts` and `recipes`, and `accounts` may use `recipes`.

`src/architecture_test.go` enforces the first two sentences. It also makes sure that only Postgres code imports `database/sql`.

## Where things belong

**Domain.** Anything a user would call a rule: who may do what, what valid input is, defaults, limits, state changes, retry delays. A service method is one use case. It takes the `Actor` on whose behalf it runs and returns `domain.ErrForbidden` itself, so no caller can forget the check. Time comes from an injected `Clock`.

**Ports.** An interface is defined in the domain package that uses it, in `ports.go`. Repositories return `domain.ErrNotFound`, never `sql.ErrNoRows`.

**Postgres.** Loads, stores and queries. It decides nothing: statuses, limits and the current time are parameters. Use cases that write more than once use `repo.Atomically`.

Some rules need a set-based statement for speed or to be safe under concurrency, for example claiming the next job or deleting expired sessions. Such a method is named after its rule, takes thresholds and time as parameters, and has an integration test that compares it with the rule in the domain:

```go
// accounts/accounts.go
func (s Session) IsExpired(now time.Time) bool

// accounts/ports.go
DeleteExpiredSessions(ctx context.Context, now time.Time) (int, error)
```

**Handlers.** Parse the input, call a service, map the result. `errorMessages` in `handlers/errors.go` is the only place that turns domain errors into status codes, for pages, htmx fragments and JSON. An `InvalidError` carries a message for the user, everything else gets the text that the handler chose.

**Templates.** Ask the entity (`{{if .IsPending}}`) instead of comparing statuses.

## Adding a use case

Example: archiving a recipe.

1. Write the rule on the entity in `recipes/recipe.go`, with a unit test.
2. If data has to be stored that isn't yet, add a method to `Repository` in `recipes/ports.go`, implement it in `adapters/postgres/recipe.go` with an integration test, and add it to `adapters/fakes`.
3. Add the use case to `recipes.Service`:

   ```go
   func (s *Service) Archive(ctx context.Context, actor domain.Actor, recipeID int) error
   ```

   It loads the recipe, checks `CanBeEditedBy(actor)`, applies the change and saves it. Test it with `fakes.RecipeRepository`.
4. Add a handler that parses the ID, calls `h.Recipes.Archive` and passes errors to one of the helpers in `handlers/errors.go`. Register the route in `main.go`.

A new external service gets a port in the domain package that needs it, an adapter in its own package below `adapters/`, and is created in `main.go`.

## Testing

See [TESTING.md](../TESTING.md).
