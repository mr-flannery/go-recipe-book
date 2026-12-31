# agent-coding-recipe-book

## Setup

1. Copy `db/schema.sql` to your Postgres instance and run it to create the tables.
2. Build and run the app with Docker Compose:

```sh
docker-compose up --build
```

The app will be available at http://localhost:8080

## Environment Variables
- `DB_HOST` (default: db)
- `DB_PORT` (default: 5432)
- `DB_USER` (default: recipeuser)
- `DB_PASSWORD` (default: recipepass)
- `DB_NAME` (default: recipebook)
- `PORT` (default: 8080)

Rate limits on the auth endpoints, written as `<requests>/<window>`:
- `RATE_LIMIT_LOGIN` (default: 10/15m per client IP)
- `RATE_LIMIT_REGISTER` (default: 10/1h per client IP)
- `RATE_LIMIT_FORGOT_PASSWORD` (default: 5/1h per client IP)
- `RATE_LIMIT_FORGOT_PASSWORD_EMAIL` (default: 3/1h per target email address)
- `RATE_LIMIT_RESET_PASSWORD` (default: 10/1h per client IP)

The browser tests exceed the defaults. `docker-compose.yml` and `config.yaml.tmpl` set higher limits; a `config.yaml` created earlier needs the `rate_limits` section copied from the template.

## Database Backups

`.github/workflows/db-backup.yml` dumps the production database daily at 03:00 UTC and uploads it to `s3://<BACKUP_S3_BUCKET>/db-backups/backup-<timestamp>.sql.gz`. It can also be started manually from the Actions tab. The workflow does not delete old backups.

Required repository settings in GitHub:
- Secrets: `DATABASE_URL` (the public Railway connection URL, because `*.railway.internal` is not reachable from GitHub), `BACKUP_AWS_ACCESS_KEY_ID`, `BACKUP_AWS_SECRET_ACCESS_KEY` (needs `s3:PutObject`, `s3:GetObject` and `s3:ListBucket`)
- Variables: `BACKUP_S3_BUCKET`, `BACKUP_AWS_REGION` (default: `eu-central-1`)

`PG_IMAGE` in the workflow must have the major version of the production server, otherwise the run fails.

`.github/workflows/db-restore-test.yml` restores the latest backup into a temporary database every week and starts the app against it.

### Restore
Restore into an empty database before starting the app against it, because the app creates the tables on startup.

```sh
aws s3 cp "s3://$BACKUP_S3_BUCKET/db-backups/$FILENAME" .
gunzip -c "$FILENAME" | sed '/^SET transaction_timeout/d' | psql --single-transaction -v ON_ERROR_STOP=1 "$TARGET_DATABASE_URL"
```

The dump sets `transaction_timeout`, which Postgres 16 and older reject, so `sed` removes it. If `psql` reports `invalid command \restrict`, update it to a current minor release.

## Deployment

Railway deploys every commit on `main` through its GitHub integration, after CI has passed. This depends on settings that only exist in the Railway dashboard, in the `recipe-book` service of the `production` environment:
- Source: this repository, branch `main`, with autodeploy enabled.
- "Wait for CI" enabled. Railway then waits for all GitHub Actions workflows on the commit and skips the deploy if one fails. That includes the vulnerability scan. To deploy anyway, use "Deploy Latest Commit" in Railway's command palette.

`/api/health` shows the deployed commit. If CI or the Railway deploy fails on `main`, `.github/workflows/report-failed-deploy.yml` creates an issue. For Railway deploys, this relies on the deployment status that Railway's GitHub app sends to GitHub.

### Variables

Variables are maintained in the Railway dashboard:
- `DATABASE_URL`: must be the reference `${{Postgres.DATABASE_URL}}`, not a copied URL, see below. It uses Railway's private network. The GitHub secret of the same name for the backups needs the public URL instead.
- `MAIL_API_KEY`, `MAIL_DOMAIN`
- `DB_ADMIN_USERNAME`, `DB_ADMIN_EMAIL`, `DB_ADMIN_PASSWORD`: only used to create the first admin.
- `API_ENCRYPTION_KEY`: exactly 32 bytes. Changing it makes stored API keys unreadable.
- `OPENROUTER_API_KEY`, `YOUTUBE_API_KEY` (optional)
- `OTEL_SERVICE_NAME`, `OTEL_EXPORTER_OTLP_PROTOCOL`, `OTEL_EXPORTER_OTLP_ENDPOINT`
- `OTEL_EXPORTER_OTLP_HEADERS`: `x-honeycomb-team=<ingest key>`. The key decides which Honeycomb environment receives the data. Production uses `prod`, staging and pull requests share `staging`, where `deployment.environment.name` tells them apart.
- `RAILWAY_DEPLOYMENT_DRAINING_SECONDS`: must be higher than the shutdown timeout in `src/main.go`.

### Tester account

Staging and pull request environments have an account named `tester`, without admin rights, for automated testing. The app creates it at startup from these variables:
- `TESTER_PASSWORD`: must meet the password rules.
- `TESTER_API_KEY`: must start with `rb_` and have at least 40 characters. Requests send it as `Authorization: Bearer <key>`.

Set them only in the `staging` environment, and don't seal them. New pull request environments then get copies, provided that staging is their base environment. The values must be random, because the deployments are public.

The app ignores the variables unless the environment is named `staging` or ends in `-pr-<number>`. It also doesn't create the account if the database has users other than the admin, because it could then be the production database. Changed values have no effect while the account exists. Delete it and restart the app to use them.

These environments must never get production's secrets. Use separate ones, for example an `OPENROUTER_API_KEY` with a low credit limit. Without that key, recipes can neither be extracted nor translated there.

### Pull request environments

If PR environments are enabled in the Railway project settings, each pull request gets a temporary environment, which Railway deletes when the pull request is merged or closed.

- **The app runs its migrations on startup.** If `DATABASE_URL` is a plain URL instead of the reference `${{Postgres.DATABASE_URL}}`, a pull request environment could migrate and change the production database. The app can't detect this.
- Emails are only sent in the environment named `production`. Everywhere else they are written to the log, including password reset links. Renaming that environment stops all emails.
- Railway doesn't copy [sealed variables](https://docs.railway.com/variables#sealed-variables) to these environments.
- Keep "Enable Bot PR Environments" disabled. Otherwise, dependency versions that nobody has reviewed run with any secrets that were copied.
- Changes to `.railway/railway.go` are not applied to them.

## Railway Configuration

`.railway/railway.go` defines the build, health check and restart settings of the `recipe-book` service. Railway does not read it during deploys. Instead:
- Pull requests that change `.railway/` run `railway config plan`, which shows the changes in the summary of the "Railway plan" workflow.
- On `main`, the last job in `ci.yml` runs `railway config apply`. Because Railway waits for CI, this happens before the deploy. It also reverts dashboard changes to these settings.

The file does not manage the database, any variables or the GitHub source.

To preview changes locally, install the [Railway CLI](https://docs.railway.com/cli), then run `railway login`, `railway link` and `railway config plan`.

## Dependency Updates

Dependabot (`.github/dependabot.yml`) opens weekly pull requests for releases that are at least a week old. `.github/workflows/dependabot-merge.yml` merges them once CI passes, and Railway deploys them like any other commit.

Merging requires the repository secret `DEPENDABOT_MERGE_TOKEN`, a fine-grained personal access token for this repository with write access to "Contents". Merges made with the default `GITHUB_TOKEN` don't start CI on `main`, and it is not documented what "Wait for CI" does then. If the token is missing or expired, pull requests are assigned instead of merged.

These pull requests are assigned to the repository owner instead, which sends a notification:

- Security updates. Dependabot opens them as soon as a fixed version exists, even if it is less than a week old. Left alone, the weekly update includes the fix once it is old enough.
- GitHub Actions updates, because CI on pull requests doesn't run the job that applies the Railway configuration. Actions must be pinned to a full commit SHA.
- Updates that fail CI, which includes a vulnerability scan (`govulncheck` and `npm audit`). The scan blocks every pull request until the affected dependency is updated.

Failures on `main` after a merge matter most for the Railway CLI (`railway-cli/`) and SDK (`.railway/go.mod`), because CI only checks that they install and compile.

The browser libraries are npm packages in `src/frontend`. The Docker build copies the files listed there to `src/static/npm`, and `make dev` and `make run` do the same locally, which requires Node.js.

Postgres is not covered, see [docs/postgres-upgrade.md](docs/postgres-upgrade.md).

If YouTube downloads break and a newer yt-dlp fixes them, set the version in `yt-dlp/requirements.in` and run this in `yt-dlp/` instead of waiting:

```sh
pip-compile --generate-hashes --strip-extras requirements.in
```

## Development

### Live Reloading with Air
For development with automatic server restarts on file changes:

```sh
make dev
```

This uses [Air](https://github.com/air-verse/air) for live reloading. Configuration is in `.air.toml`.

### Project Structure
- Go code is in `src/` directory
- Business rules in `src/recipes/`, `src/accounts/` and `src/extraction/`
- Postgres, email, LLM and other external services in `src/adapters/`
- Templates in `src/templates/`
- Database migrations in `src/db/migrations/`

### Architecture
See [docs/architecture.md](docs/architecture.md) for how the domain packages and adapters fit together, and how to add a use case.

Two tools draw the current structure into `bin/graphs/`:

```sh
make graph                  # which packages import each other, requires Node.js
make callgraph PKG=recipes  # calls from and to one package below src/, requires a C compiler
```

In the first one, red arrows lead from business logic to the outside, which must not happen. The tools themselves need no installation, their versions are in `go.mod` and `graph/package.json`.

### Manual Development
For development without live reloading:
```sh
cd src
go run main.go
```
