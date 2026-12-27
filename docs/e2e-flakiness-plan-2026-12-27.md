# Browser test flakiness: findings and plan, 2026-12-27

Scope: all specs in `browser-tests/`, the Playwright config, global setup and the CI workflow were read. The suite was run in minimal mode against a throwaway copy of the app (70/70 passed on a populated database; one failure on an empty one, see cause 1).

## What makes the tests flaky

Ordered by how likely each is to bite.

1. **Pagination setup creates 65 recipes through the UI inside a 30s `beforeAll`.** On an empty database (every CI run) this timed out at recipe 47 in one run and passed in the next, taking most of the 30s. In `full` mode five browser projects each do this at the same time. (`pagination.spec.ts`, `ensureMinimumRecipes`)
2. **Filter tests can read the list before the right response has arrived.** The filter form fires on `input delay:300ms` and on `change` (`src/templates/recipes/list.gohtml:47`), so one action often sends two requests. `triggerFilterAndWait` accepts any `/recipes/filter` response, so a leftover delayed request from the previous step can satisfy it. The assertions that follow are one-shot snapshots (`allTextContents`, `count()`, `textContent()`) and do not retry. Traced through the code, not observed failing.
3. **All tests share one database and assert on global state.**
   - Positive assertions need the test's recipe to be on page 1 of 20, newest first, while other workers keep creating recipes that match the same filter (`vegetarian`, calories < 300, prep time >= 15).
   - "Last page button" reads the total count, then clicks, while other tests add and delete recipes.
   - Pagination clicks use `hasText: '2'`, which also matches page 12 or 20 once a local database has grown.
4. **`Date.now()` is the only uniqueness source in most specs.** Workers for different browser projects load the same file in the same millisecond. Commit a0effa5 fixed exactly this in the registration test; the other specs still have it.
5. **Every page load depends on third-party servers.** htmx comes from unpkg (with a redirect), fonts from Google, and EasyMDE (unpinned) and cropper from CDNs. A slow CDN turns into a test timeout.
6. **Every test logs in through the UI.** Roughly 350 Argon2 hashes (64 MB, 4 threads each) per full run, competing with the tests for CPU on a 4-core runner. Unloaded it is only 60-90 ms per login, so this is a load amplifier rather than a root cause.
7. **Smaller items.**
   - Three `waitForTimeout` calls and two `networkidle` waits (`recipe-filtering.spec.ts`, `tag-input-ux.spec.ts`).
   - `if (count > 1)` / `if (count > 4)` branches in `tag-input-ux.spec.ts` that silently skip assertions.
   - The CI health check used `--retry-connrefused`, which does not cover a connection reset during startup (already changed to `--retry-all-errors`).

Traces were configured as `on-first-retry` with `retries: 0`, so no trace was ever recorded. That is why past flakes were hard to diagnose (already changed, see below).

## Plan

Steps 1-3 should remove most of the flakiness; 4-6 are hardening.

**Status: all seven steps are implemented.** Where the implementation differs from the plan:

- **Step 1** posts the create form over HTTP with a logged-in session (`browser-tests/api.ts`) instead of using the API key. The upload API cannot set tags, always creates recipes as the admin, and has no key configured in a local dev setup.
- **Step 2**: the page-size tests also saved page size 50 to the shared test user, which changed the page count for pagination tests running in other projects. They no longer persist it, and global setup resets the list preferences.
- **Step 5** covers the editorial theme only; the other themes still load Google Fonts. EasyMDE also fetched Font Awesome from a CDN at runtime, so that is vendored too.
- **Step 7**: `retries` is 1 in CI and 0 locally.

1. **Seed data through the API, not the UI.** Use the existing API key (`API_KEYS` in `docker-compose.yml`) to create recipes in setup, and move the 65-recipe seed into global setup so it runs once per run instead of once per project. Removes cause 1 and most of the run time.
2. **Make list assertions deterministic.**
   - Scope every filter test to its own data by searching for the run id first, so the result set is exactly the test's recipes.
   - Replace snapshots with retrying assertions (`expect(cards).toHaveText([...])`, `toHaveCount`).
   - Have `triggerFilterAndWait` match the request body it expects rather than any response.
3. **One shared helper for unique ids** (project name, worker index, random suffix) in place of `Date.now()`.
4. **Centralise fixtures.** `user1Page`/`user2Page` and `createRecipe` are copy-pasted across six specs; move them into `fixtures.ts`. Log in once per worker and reuse the session via `storageState`.
5. **Vendor htmx, EasyMDE, cropper and the fonts into `/static`.** Also item 10 in `docs/review-2026-12-27.md`.
6. **Clean up the small items**: exact-text page locators, remove the fixed waits, turn the conditional assertions into real ones.
7. **Decide on retries.** Set `retries: 1` in CI only after steps 1-3, so flakes show up as "flaky" in the report rather than being hidden.

## Diagnostics already in place

- **`browser-tests/diagnostics.ts`**: records a timeline for every browser context, including ones from `beforeAll` and custom fixtures: requests with status, duration and POST body (passwords redacted), cancelled or failed requests, console errors and uncaught exceptions. On failure it is attached to the report as `diagnostics`, with load average, free memory and worker count. For a failing hook it is written to `test-results/unclaimed-diagnostics/` instead.
- **All specs import `test` via `fixtures.ts`** so the recording applies everywhere.
- **`playwright.config.ts`**: trace and screenshot are kept on failure. Reporters are list, HTML (never auto-opens) and JSON at `test-results/results.json` for per-test durations. `--reporter=list` on the command line overrides this and drops the JSON file.
- **`.github/workflows/ci.yml`**: after the tests, the app and database logs and a runner load snapshot are saved and uploaded with the Playwright report as the `browser-test-results` artifact (30 days), on every run. Not yet exercised in CI.

## When a test flakes

1. Download `browser-test-results` from the run (or look in `browser-tests/test-results/` locally).
2. Read the `diagnostics` attachment of the failed test: look for `[SLOW]`, `[ERROR]`, `request-failed` lines and for more `/recipes/filter` requests than the test triggered.
3. Open the trace: `npx playwright show-trace <path>/trace.zip`.
4. Match timestamps against `docker-compose.log` (`duration_ms` per request) and check `runner-load.txt` for CPU or memory starvation.
