# Ports and adapters refactoring plan, 2026-12-29

Based on a read-through of `main` at `a3ce8b0`. The findings behind each step are listed in the step itself, with file references from that commit.

## Goal

Every business rule is expressed in domain code. The Postgres adapter only persists and queries, the HTTP adapter only parses requests and renders responses, and the domain depends on neither.

## Ground rules

- **Behaviour stays the same**, except for the changes listed under "Intended behaviour changes". If a step would change anything else a user can observe, keep the old behaviour and note it under "Open questions" at the end of this file.
- **No schema changes** unless a step says so. If one becomes necessary, follow the migration naming rule in `AGENTS.md`.
- **Follow `AGENTS.md`**: no duplicated structs or helpers, comments only where they add information, test names like `TestThing_BehavesLikeXWhenY`, editorial templates only.
- **Tests move with the code.** Rules that move into the domain get unit tests there, without a database. Store tests keep covering SQL behaviour. Do not delete a test without replacing what it covered.
- **Keep it building.** After every phase: `go build ./... && go vet ./... && go test ./...` (Docker is available for the testcontainers tests). `scripts/import_recipes.go` and `cmd/qr` must keep compiling.
- **Git:** work on a new branch `refactor/ports-and-adapters` from `main`. Do not commit, push or open a pull request; leave the changes in the working tree.

## Target structure

```
src/
  recipes/      domain: Recipe, RecipeListItem, Tag, UserTag, Comment, Filter, rules, ports, Service
  extraction/   domain: Job, statuses, state machine, retry policy, Feedback, ports, Service, Processor
  accounts/     domain: User, Session, Registration, password policy, reset tokens, API keys,
                Preferences, ports, Service
  adapters/
    postgres/   repositories (moved from src/store/postgres)
    llm/        OpenRouter client (from src/extraction/llm.go)
    web/        website fetching, Wayback fallback, public-address check
                (from src/extraction/website.go, publicnet.go)
    youtube/    video id, metadata, transcript, audio (from src/extraction/transcript.go, audio.go)
    imaging/    thumbnail generation, content type detection (from src/utils/image.go)
    mail/       mail client and message texts (from src/mail)
  handlers/, middleware/, templates/    HTTP adapter (stay where they are)
  auth/         HTTP only: cookies, session middleware, API key middleware, request context
  main.go       the only place that builds adapters and wires them into services
```

`src/store` and `src/models` disappear. Test doubles for the ports live in one place (`src/adapters/fakes`, replacing `src/store/mocks`, `src/mail/mocks`).

### Dependency rule

The domain packages `src/recipes`, `src/extraction`, `src/accounts` may import the standard library, `golang.org/x/crypto`, and each other. They must not import `database/sql`, `net/http`, `html/template`, `os`, OpenTelemetry, or any of `src/adapters/...`, `src/handlers`, `src/middleware`, `src/templates`, `src/auth`, `src/config`, `src/db`. `log/slog` is allowed. `src/logging` may be imported only if it has no forbidden imports itself; otherwise wide-event fields are added by the adapters.

Add `src/architecture_test.go` that parses the imports of the three domain packages (non-test files) and fails on a forbidden one. Add it in phase 1 and keep it green.

### Conventions for ports

- Ports are interfaces declared in the domain package that uses them. Adapters implement them; `main.go` wires them.
- Domain errors are sentinels in the domain package: `ErrNotFound`, `ErrForbidden`, `ErrInvalid` (wrapping a user-facing message), plus the existing `ErrJobHasRecipe`, `ErrUserExists`, `ErrRegistrationPending`, `ErrInvalidResetToken`. Repositories translate `sql.ErrNoRows` to `ErrNotFound`. Nothing outside `src/adapters/postgres` and `src/db` may mention `database/sql`.
- Time comes from a `Clock func() time.Time` injected into each service. Repositories take times and thresholds as parameters; SQL uses no `NOW()` for anything a rule depends on.
- Multi-step writes are orchestrated by the service inside `repo.Atomically(ctx, func(tx Repository) error) error`. In the Postgres adapter the repositories run their queries through a small interface satisfied by both `*sql.DB` and `*sql.Tx`.
- Where a rule has to be a single set-based or conditional SQL statement to be safe under concurrency, the port method is named after the rule, its doc comment states the rule, every threshold, status and time is passed in from the domain, and an integration test checks that the SQL agrees with the domain predicate.
- Services take an `Actor{UserID int, IsAdmin bool}` for anything that needs permission, and return `ErrForbidden`. Handlers map domain errors to status codes in one shared helper.
- Configuration (base URL, cookie mode, legacy API keys, admin contact) is passed in by `main.go`. No `config.GetConfig()` or `os.Getenv` outside `main.go`, `src/config`, `src/db`, `src/logging`, `src/utils`.

## Phases

Do them in order. Each ends with the build and test command above.

### Phase 0: baseline

Run `go test ./...` and note the result. If something already fails on `main`, record it under "Open questions" and do not try to fix it.

### Phase 1: foundations

1. Create the three domain packages with the entities and typed constants, each defined once:
   - `recipes`: everything from `src/models/models.go` that is about recipes, tags, comments and filters. Delete `ProposedChange` and `models.User` (unused).
   - `extraction`: one `Job` type (merge `store.ExtractionJob` and the unused `extraction.Job`), `Feedback`, and the typed `JobStatus`, `JobType`, `FeedbackType` from `src/extraction/types.go`. Use the constants everywhere instead of string literals, including handlers and the worker.
   - `accounts`: one `User` (merge `store.AuthUser`, `store.FullAuthUser`, `auth.User`), one `Session`, one `RegistrationRequest` (removes the four copy loops in `src/auth/registration.go:36-130`), `APIKey`, `PasswordResetToken`, `Preferences` with the defaults and the theme list (`AvailableThemes` from `src/handlers/account.go:425`).
2. Move the port interfaces out of `src/store/interfaces.go` into the domain package that owns them. Move `src/store/postgres` to `src/adapters/postgres`.
3. Introduce the domain errors and replace the `sql.ErrNoRows` contract (`src/store/interfaces.go:27,41`, `src/extraction/worker.go:358`, `src/handlers/recipe_image.go:71`, mocks). Make "not found" consistent: no more `nil, nil` or `fmt.Errorf("user not found")`.
4. Remove `Handler.DB` (`src/handlers/handler.go:12`). Replace the 15-argument `NewHandler` with a dependencies struct.
5. Move presentation out of the entities: `ImageURL`, `ThumbnailURL`, `ImageVersion` and ETag building go to the HTTP adapter (template functions or view models).
6. Delete dead code: `auth.ValidateSessionWithContext`, `auth.ValidateAndUseResetToken`, `auth.ResetPassword`, `auth.IsSessionValid`, `GetPendingRegistrations`/`GetAllRegistrations` wrappers if unused after the merge, `ExtractionJobStore.UpdateStatus`, `IngredientStore.GetOrCreate` if unused. Check each with a search before deleting.
7. Add the architecture test.

### Phase 2: recipes

Introduce `recipes.Service` and route the web form, the API and the extraction path through it.

1. **One create and one update path.** `Service.Create`, `Service.Update` and `Service.CreateFromExtraction` replace the free functions in `src/recipes/recipes.go` and the direct `RecipeStore.Save` in `src/handlers/api.go:155`. Shared validation (moved from `validateRecipeRequest`, `src/handlers/api.go:42-68`): title required, prep time, cook time and calories not negative, text fields trimmed. Ingredients and instructions are required for recipes a user writes, not for extracted ones (extraction only guarantees a title today).
2. **Images.** A port `ImageProcessor` (thumbnail, content type) implemented by `adapters/imaging`, which also owns the one-at-a-time limit. The service decides: an uploaded image must be a supported type; a thumbnail is generated on save; if generation fails or the thumbnail is not smaller, the original is served; missing thumbnails of old images are generated on first request and stored only if the image has not changed meanwhile. The repository just stores and loads bytes and versions (`src/store/postgres/recipe.go:54-61,110-117,514-605`). Decoding the form's data URL or base64 stays in the handlers, once, in a shared helper.
3. **Timestamps** (`created_at`, `updated_at`, `image_updated_at`) are set by the service from the clock.
4. **Tags.** `recipes.NormalizeTagName` (trim, lowercase) is the only place that normalises. Remove the copies in `tag.go:20`, `user_tag.go:20`, `ingredient.go:43`, `recipe.go:231,242`. Adding and removing a tag or a personal tag on a recipe become service methods, including "only the author may change shared tags" (`src/handlers/tags.go:115,215`). Search limits are passed in by the domain.
5. **Filter.** `recipes.Filter` holds validated values: typed comparison operators parsed by `recipes.ParseComparison`, normalised tag names, author, personal-tag owner, page. `Service.List` returns items and total. In the repository, build the WHERE clause once and use it for both the page and the count (`GetFiltered` and `CountFiltered` are duplicated today).
6. **List summary and ingredient count.** Define `recipes.Summarize` and `recipes.CountIngredients` in the domain. The list query returns the start of the instructions (leading whitespace removed, first 500 characters) and the ingredients text; the regex in `src/store/postgres/recipe.go:194-197` goes away. Images must still not be loaded for the list.
7. **Permissions.** `Recipe.CanBeEditedBy(actor)` and `Comment.CanBeEditedBy(actor)` replace the checks in `src/handlers/recipe.go:316,363,683,751,813`.
8. **Comments.** Content must not be blank. `Save` returns the stored comment, so the handler no longer reads back "latest by user and recipe" (`src/handlers/recipe.go:621`); remove `GetLatestByUserAndRecipe`.
9. **Page assembly.** `Service.List` attaches tags and the actor's personal tags. `Service.View` returns recipe, tags, personal tags and comments (keep the parallel loading). `ListRecipesHandler` and `FilterRecipesHTMXHandler` share one function that parses the filter from request values.

### Phase 3: extraction

1. **Job state machine in the domain.** On `Job`: `IsTerminal()`, `IsStuck(now)`, `IsWaitingForRetry(now)`, `CanRetry(now)`, `CanBeAccessedBy(actor)`. The retry policy that is already Go code in `src/extraction/worker.go` (delays, attempt caps, permanent errors, daily requeue time) stays in the domain package as pure functions: given a job, an error and the time, return the outcome (retry at a time, retry now, fail permanently or not, notify or not).
2. **Repository primitives.** The repository applies transitions it is told to apply:
   - claim the oldest pending job whose retry time has passed (`now` passed in);
   - conditional update from an expected status and `updated_at` to a new state, returning whether it applied. `Service.Retry` loads the job, checks `CanRetry(now)` and uses this; `ResetIfRetryable` and its SQL copy of the rule go away (`src/store/postgres/extraction_job.go:201-216`);
   - requeue stale jobs (`staleBefore` passed in) and requeue failed jobs. The second keeps its rule "not permanent, and the same user has no completed job for the same URL" as one statement, named and documented on the port.
3. **`extraction.Service`** for the inbound side: `SubmitWebsite`, `SubmitVideo`, `SubmitImage`, `Retry`, `GiveFeedback`, `Get`, `ListForUser`, `ListAll`. It owns URL validation, the image type and size limits, feedback validation (rating 1 to 5, allowed types, one per user and job, a new one replaces the old), and access checks (`src/handlers/extraction.go:33-153,237,271-292,333`). Video URLs are validated with the same function the processor uses to find the video id; delete `isYouTubeURL`.
4. **Outbound ports** for the processor: `RecipeExtractor` (text, image, audio, video link), `WebsiteFetcher`, `VideoSource` (video id, metadata, transcript, audio), `Notifier` (success, failure), plus the job repository and `recipes.Service`. Move the implementations to `adapters/llm`, `adapters/web`, `adapters/youtube`, `adapters/mail`. The fallback order (captions, then audio, then video link after the configured number of retries) stays in the domain and becomes unit-testable with fakes.
5. **Worker loop.** Polling, concurrency, heartbeat, graceful stop and the process-job trace span are runtime concerns: keep them in a small runner outside the domain rule check (for example `src/adapters/worker`) that calls `Processor.ProcessNext`. Spans for individual fetches move into the adapters that do them.
6. **Templates** call `Job` methods instead of comparing status strings and repeating the retry rule (`account-job-detail.gohtml`, `account-jobs.gohtml`, `admin/jobs.gohtml`). `extraction_ws.go` uses `IsTerminal()`.
7. Leave the `copy_job_recipe_link` trigger alone; it is a documented, temporary deploy shim.

### Phase 4: accounts

Introduce `accounts.Service`. `src/auth` keeps only the HTTP parts and calls the service.

1. **Sessions.** One `SessionDuration`. The service sets `ExpiresAt`, checks expiry against the clock, extends, and cleans up (`DeleteSessionsExpiredBefore(t)`). Remove the second constant in `src/store/postgres/auth.go:12` and the `expires_at > NOW()` filters.
2. **Login.** `Service.Login` distinguishes wrong credentials from a failing repository. The user still sees the same message for wrong email and wrong password; a repository failure becomes an error page and is logged. "Only active users can log in or use API keys" is checked in the domain on the loaded `User`; remove the `is_active = true` filters (`auth.go:28,56,78`, `api_key.go:40`).
3. **Registration.** `Service.Register` (password policy, hashing, create request, notify the admin) and `Service.Approve` / `Service.Reject` (load by id, must be pending, new user is active and not an admin, record reviewer and time, notify the user), each atomic. Uniqueness of username and email among users and pending requests stays enforced by the repository within the transaction and is reported with the existing sentinel errors. Add `GetRegistration(id)`; remove the load-all-and-loop in `src/auth/registration.go:108`.
4. **Password reset.** `Service.RequestPasswordReset` (always the same outward result), `Service.CheckResetToken`, `Service.ResetPassword`. The last runs atomically: claim the token if unused and not expired at `now` (one conditional update), set the password, delete the user's sessions. One definition of "valid token", on the token type.
5. **Deleting users.** `Service.DeleteOwnAccount` (not for admins, password required) and `Service.DeleteUser` (admin only, not yourself, not another admin), atomic. Rules move from `src/handlers/account.go:241-266` and `src/handlers/auth.go:328-340`. See the open question about recipes below; do not change what gets deleted.
6. **API keys.** `Service.CreateAPIKey` (name required, at most 100 characters, generate, hash, prefix, optional encryption), `ListAPIKeys` (with decryption), `DeleteAPIKey`, `AuthenticateAPIKey` (including the legacy configured keys, passed in from config). Encryption is a small port implemented with `src/utils/crypto.go`.
7. **Preferences.** Defaults and validation in the domain: one page-size range (10 to 100 for the saved preference; the per-request `page_size` parameter keeps accepting 1 to 100), view modes, themes. The repository returns `ErrNotFound` for a missing row and the service applies defaults; remove the defaults from `src/store/postgres/user_preferences.go`.
8. **Data export.** `Service.ExportData` (or a small use case that takes the recipes service too) returns a domain struct; the handler only serialises it.
9. **Config.** Cookie name and secure flag, base URL for links, legacy API keys and the admin contact are passed in by `main.go` (`src/auth/session.go:23`, `src/auth/api.go:73,102`, `src/auth/password_reset.go:131`, `src/handlers/auth.go:124-125,242`).

### Phase 5: HTTP adapter clean-up and docs

1. Read every handler once more. A handler may parse and decode input, call one service method, map the result or error, and render. Anything else moves to a service.
2. One helper maps domain errors to responses (HTML page, HTMX fragment, JSON), replacing the repeated blocks, especially in `src/handlers/tags.go`.
3. Rewrite `docs/architecture.md` to describe the new structure, the dependency rule and how to add a use case. Update `TESTING.md` and `README.md` where they name moved packages.
4. Final check: `go build ./... && go vet ./... && go test ./...`, then the minimal browser suite (`make test-browser-minimal`; read `TESTING.md` for what it needs). If the browser suite cannot run in this environment, say so in the report instead of skipping silently.

## Intended behaviour changes

These are the only ones. Each needs a test.

1. Recipes created or edited through the web form get the same validation as the API (title, ingredients and instructions required, numbers not negative). Show the message on the form, keeping the entered values.
2. An unknown filter operator (for example `calories_op=foo`) is ignored instead of reaching the SQL builder with an unused argument.
3. The data export includes each recipe's tags (they are always empty today because `GetByAuthorID` does not load them), plus description and source.
4. A database failure during login is no longer reported as "invalid email or password".

## Open questions

Do not decide these; record what you find.

1. `recipes.author_id` and `comments.author_id` have no `ON DELETE` rule in any migration, so deleting a user who has recipes or comments probably fails. Write an integration test that shows the current behaviour and report it. What should happen to those recipes is a product decision.
2. Recipe images cannot be removed, only replaced ("empty image keeps the stored one"). Keep that, but express it in the service rather than in SQL.

(Add anything else found during the work below this line.)

### Answers to the questions above

1. Confirmed: the deletion failed with a foreign key error. Decided and implemented afterwards: the user's recipes and comments are kept without an author, and admins own them (`TestAccountService_DeleteUser_OrphansRecipesAndComments`).
2. The rule is now in `recipes.Service.Update`: a draft without an image keeps the stored one. Decided and implemented afterwards: the edit form has a "Remove image" checkbox (`Draft.RemoveImage`).

### Product decisions

3. Deleting a recipe that has comments failed as well. Decided and implemented afterwards: the comments are deleted with it (`TestRecipeService_Delete_DeletesOnlyCommentsOnTheRecipe`).
4. Fixed afterwards: uploads were not checked to be images. Recipes with an unsupported file are now rejected with a message.
5. Fixed afterwards: a comment of only spaces was accepted.
6. A recipe extracted by the LLM could have negative times or calories. Fixed afterwards: they are treated as missing. An extracted title of only spaces is now rejected.
7. Fixed afterwards: YouTube links were rejected if `v` was not the first parameter or the host had uppercase letters. All common link formats are accepted now, including shorts and live videos.
8. Fixed afterwards: the forgot password page revealed whether an account exists, by an error if the token could not be stored and by the response time. The work is now done in the background, and failures are only logged.
9. The data export left out recipes, comments or tags that could not be loaded without telling the user. Decided and implemented afterwards: the export fails instead.

### Existing problems that were not fixed

10. Fixed afterwards: `detectMimeType` in `src/adapters/llm/llm.go` panicked for an uploaded image of 8 to 11 bytes that starts with `RIFF`.
11. Fixed afterwards: several pages showed "not found" when the database failed, API key authentication answered 401, and users appeared to be logged out. Now all of them answer 500.
12. Fixed afterwards: the registration and password reset pages said that 8 characters are enough, but the policy requires 12.
13. Fixed afterwards: links in extraction emails used `BASE_URL`, links in account emails `RAILWAY_PUBLIC_DOMAIN`. Now both use the latter.
14. Fixed afterwards: the recipe search only found personal tags while a personal tag filter was set.
15. Fixed afterwards: `src/handlers/designs.go` and the table `proposed_changes` were not used and are deleted. The migration keeps the table if it has rows.

## Package imports before and after

An arrow means "imports". Red arrows lead from business logic to the outside. `main`, small helper packages and test doubles are left out.

![Before](images/structure-before.png)

![After](images/structure-after.png)

## Done when

- The architecture test passes and covers all three domain packages.
- `src/store` and `src/models` are gone; `database/sql` appears only in `src/adapters/postgres`, `src/db`, `src/testutil` and `main.go`.
- No SQL statement contains a business threshold, status decision or default that is not passed in from the domain, except the named set-based rules described under "Conventions for ports".
- Handlers and templates contain no status string comparisons, permission checks or validation rules.
- `go build ./... && go vet ./... && go test ./...` pass, and the browser suite result is reported.
