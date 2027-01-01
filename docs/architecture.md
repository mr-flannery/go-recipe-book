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
| `recipes` | Recipes, tags, comments, images, filters, translations, proposals |
| `accounts` | Users, sessions, registrations, passwords, API keys, preferences, data export |
| `extraction` | Extraction jobs: states, retries, feedback, turning input into a recipe |
| `adapters/postgres` | One repository per domain package |
| `adapters/imaging`, `mail`, `llm`, `web`, `youtube` | Thumbnails, emails, OpenRouter, websites, videos |
| `adapters/worker` | Polls for extraction and translation jobs and runs them |
| `adapters/fakes` | Fakes of the ports for tests |
| `i18n` | Translations and the language of a request |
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

## Localization

The site is available in English and German. The English text is the key of its translation in `i18n/german.go`, so the code stays readable and a missing translation falls back to English.

| Where | How |
|---|---|
| Templates | `{{t "Sign In"}}`, `{{t "Page %d of %d" .Page .TotalPages}}` |
| Dates | `{{.CreatedAt.Format (t "Jan 2, 2006")}}`, the layout is translated |
| Inline scripts | `alert({{t "Failed to delete recipe:"}})` without quotes, `html/template` adds them |
| Files in `static/js` | Get their texts from a template, like `shared/form-validation.gohtml` |
| Handlers, emails | `i18n.T(ctx, "Theme updated.")` |
| Domain errors, `errorMessages` | Plain English, `errorMessages.resolve` translates them |
| Long texts | One template per language, like `privacy-text.gohtml` |

The language of a request is the first of these: the one saved in the account, the `language` cookie, the browser's `Accept-Language`, English. Users choose theirs on the account page, which sets the first two. Emails use the language of the recipient, or that of the request if the recipient hasn't chosen one.

`src/translations_test.go` finds all texts in the code and fails if a translation is missing, unused or has different placeholders. Texts that are computed, like statuses, are listed there.

To add a language, add it to `domain.Languages`, `i18n.Translations`, the matcher in `i18n/request.go`, the options in `account-settings.gohtml`, `privacy-text.gohtml` and `typicalWords` in `recipes/language.go`.

## Ingredients

Ingredients are written as plain text, one per line: `250 g flour`. There is no special syntax, so that they are easy to type on a phone and to paste from elsewhere. `recipes/ingredients.go` is the only place that interprets them.

- **Lines.** `ParseIngredientLines` treats each line as an ingredient. List markers are optional. Exceptions are groups, which are bold or end with a colon (`For the dough:`), indented notes below a list item, and other markdown like headings and tables.
- **Quantities.** `ParseIngredient` separates the amount, the unit and the name. Units are only recognized if they are in the list `units`, in English or German. If there is no quantity at the beginning, the whole line is the name and is shown as written.
- **Storage.** Only the text is stored. It is parsed whenever it is needed, so a better parser improves all recipes.
- **Display.** `markdown.RenderIngredients` makes quantities bold, on the recipe page and in the preview below the input field. That's how authors see if a line was understood.
- **Suggestions.** The editor sends the line up to the cursor. The server finds the name in it, so the browser doesn't need to know about units.

## Amounts in the instructions

Readers don't have to look up amounts, because they are added to the instructions: "half of the flour (250 g)". `recipes.Conversion.InlineAmounts` does this whenever a recipe is shown, so nothing is stored and translations work the same way.

- **Principle.** A wrong amount is worse than none. If it's unclear which ingredient or how much of it is meant, nothing is added.
- **Finding ingredients.** There is no grammar. `recipes/inline_ingredients.go` compares the words of the instructions with the names in the ingredients, and ignores plural and case. Lists of words decide when something else is meant, like in "flour mixture", "coconut milk" or "butter the pan". The lists were tuned with the recipes in production. Wrong matches should become a new line in `inline_amounts_test.go`.
- **Groups.** Amounts of several lines are never added up. If an ingredient is listed more than once, the label decides, like "Filling: ..." or a heading, or else "for the filling" in the same sentence. A label applies until the next one.
- **Shares.** "The remaining flour" only gets an amount if all uses before it were shares. If a part is used without a known share, like "a little flour", then "the flour" gets none anywhere, because it's unclear how much is left.
- **Repetition.** The amount is added once per line, which is usually a step.
- **References.** Authors can write `{flour|dough}` to choose the line. The second part are words from the line or the title of its group, not a line number, so that they survive changes of the order. `{flour|-}` adds no amount. The preview in the editor offers these references if an ingredient is unclear. A reference that fits to no line, or to several, is shown as normal text.
- **Translations.** The LLM translates both parts of a reference. `Texts.findMistakes` checks that each one still fits.

## Units

Readers can have quantities converted to metric units, imperial units or both. What the author has written is never replaced, only extended: `2 cups (240 g / 8.5 oz) flour`.

- **Where.** `recipes.Conversion` adds the quantities to the text of the ingredients and the instructions before it is rendered. They are not stored.
- **Systems.** `units` in `recipes/units.go` assigns each unit to a system. Nothing is added for a system that the author already uses. Cups and spoons belong to neither, so they are converted to both.
- **Weight or volume.** Cups and spoons become a weight if the ingredient is in `recipes/ingredient_weights.go`. All others, like liquids, become ml and fl oz. The last word of the name decides, because "rice vinegar" is not rice.
- **Several quantities.** A conversion by the author, like `1 cup (120 g) flour`, is kept and is the source for the other system. Sums like `1 cup plus 2 tbsp` are added up, and alternatives like `300 g / 450 g` are converted one by one.
- **Small quantities.** Nothing is added below 1 g, 4 ml or a quarter of an ounce, because that can't be measured.
- **Temperatures.** `200°` without a scale is only read as Celsius if the original is German.
- **Preference.** It applies to all recipes and is saved in the account, or in the cookie `units` for visitors.

## Translated recipes

Recipes are shown in the language of the request if there is a translation, or else in the original. `?lang=` chooses another language for a single recipe, without affecting the rest of the page. The recipe list uses translations as well, and the search looks at all of them.

- **Original language.** Detected from typical words whenever it is needed, see `Recipe.OriginalLanguage`. `recipes.language` is only set if the author has chosen it, or if the LLM found out that the detection was wrong.
- **Requests.** Every user can request a missing translation. That creates a row in `translation_jobs`, which `recipes.TranslationProcessor` turns into one in `recipe_translations`. The worker polls for jobs. After four failed attempts, the translation has to be requested again.
- **Progress.** `translation_jobs` keeps the latest job for each recipe and language, also after it has finished. Admins see them at `/admin/translations`, including the last error. Each attempt is traced as `translation.process_job`.
- **Checks.** `Texts.findMistakes` compares the numbers of each line with the original. Times of day are compared as such, see `compareClockTimes`. If some differ, the LLM gets one chance to correct them. It is told that the check can be wrong, because otherwise it might write something wrong just to match the numbers. Only parts that had mistakes and now have fewer are replaced. Mistakes that are left are saved with the translation, and the recipe page shows them.
- **Tries.** `translation_tries` records every answer with the original at that time, the mistakes and which parts were saved. Admins see them at `/admin/translations/{id}/{language}`. They are deleted with the recipe.
- **Errors.** If the LLM can't be reached, or if its answer is unusable, the attempt has failed and is repeated after a delay.
- **Changes of the original.** A translation stores the fingerprint of the texts that it was made from. If it differs from that of the original, the translation is outdated. Saving changed texts requests a new translation.
- **Changes of the translation.** The author can edit it. From then on, it is only marked as outdated and never replaced.
- **Concurrency.** Editing the original or the translation replaces or deletes the unfinished job. A running translation only saves its result if its job is still the one that it claimed.

## Proposed changes

Every user can propose changes to the recipes of others, or to one of their translations. The author gets the edit form with the proposed version, can adjust it, and accepts or rejects the proposal as a whole. Admins decide on proposals for recipes without an author.

- **Contents.** `recipe_proposals` stores the version that the proposer started from and the one that they made of it. A proposed image is stored next to them. Proposals for translations only consist of texts.
- **One at a time.** Users can only have one open proposal for each recipe, and one for each of its translations. Until it is closed, the button for proposing changes leads to it. A unique index enforces this.
- **Later changes of the recipe.** `Proposal.mergedInto` applies only what the proposer has changed, so everything else keeps the author's later changes. If both have changed the same field, the proposal wins, but the author is warned, see `Proposal.conflictsWith`. Tags are merged one by one.
- **Outdated forms.** The forms contain the version of the recipe that they were filled with. If it has changed when the form is submitted, the user has to submit it again. Otherwise, accepting two proposals in two tabs would undo the first one.
- **Decisions.** `CloseOpenProposal` runs in the same transaction as the change of the recipe, so only the first decision counts. An accepted change of a translation counts as an edit by the author, so the translation is no longer replaced automatically.
- **Visibility.** Only the proposer and those who may edit the recipe see a proposal.
- **Notifications.** `recipes.Notifier` sends emails for new proposals and for decisions. The navigation shows the number of open proposals, which is only queried when a page is rendered, see `UserInfo.ProposalsToReview`.
- **Deletion.** Proposals are deleted with the recipe or with the account of the proposer.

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
