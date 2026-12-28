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

## Railway Configuration

`.railway/railway.go` defines the build, health check and restart settings of the `recipe-book` service. Railway does not read it during deploys. Instead:
- Pull requests that change `.railway/` run `railway config plan`, which shows the changes in the summary of the "Railway plan" workflow.
- The deploy job in `ci.yml` runs `railway config apply` before `railway up`. This also reverts dashboard changes to these settings.

The file does not manage the database or any variables. Secrets are still set by the deploy job.

To preview changes locally, install the [Railway CLI](https://docs.railway.com/cli), then run `railway login`, `railway link` and `railway config plan`.

### Staging

Adding the `staging` label to a pull request deploys it to the `staging` environment of the Railway project, and so does every push while it has the label. There is only one staging environment, so the last deploy wins. Emails are written to the log instead of being sent.

Setup:
1. In Railway, create an environment called `staging` by duplicating `production`. Don't deploy the staged changes before step 2 is done.
2. In `staging`, check that `DATABASE_PUBLIC_URL` of `recipe-book` is a reference (`${{Postgres.DATABASE_PUBLIC_URL}}`). A copied plain value would point at the production database. The workflow refuses to deploy in that case.
3. Remove `BASE_URL` in `staging` if it is set to the production address, and generate a Railway domain for `recipe-book`.
4. Create a project token for `staging` in the Railway project settings, and save it as the GitHub secret `RAILWAY_STAGING_TOKEN`.
5. If the database service is not called `Postgres`, set the GitHub variable `RAILWAY_DATABASE_SERVICE_NAME`.

## Dependency Updates

Dependabot (`.github/dependabot.yml`) opens weekly pull requests for releases that are at least a week old. `.github/workflows/dependabot-merge.yml` merges them once CI passes, and starts the CI run on `main` that deploys them.

These pull requests are assigned to the repository owner instead, which sends a notification:

- Security updates. Dependabot opens them as soon as a fixed version exists, even if it is less than a week old. Left alone, the weekly update includes the fix once it is old enough.
- GitHub Actions updates, because CI doesn't test the deploy job. Actions must be pinned to a full commit SHA.
- Updates that fail CI, which includes a vulnerability scan (`govulncheck` and `npm audit`). The scan blocks every pull request until the affected dependency is updated.

If the CI run or deploy on `main` fails after a merge, an issue is created. This matters most for the Railway CLI (`railway-cli/`) and SDK (`.railway/go.mod`), because CI only checks that they install and compile.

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
- Templates in `src/templates/`
- Database migrations in `src/db/migrations/`

### Architecture
See [docs/architecture.md](docs/architecture.md) for details on the store/repository pattern used for data access.

### Manual Development
For development without live reloading:
```sh
cd src
go run main.go
```
