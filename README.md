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
- Secrets: `DATABASE_URL` (the public Railway connection URL, because `*.railway.internal` is not reachable from GitHub), `BACKUP_AWS_ACCESS_KEY_ID`, `BACKUP_AWS_SECRET_ACCESS_KEY`
- Variables: `BACKUP_S3_BUCKET`, `BACKUP_AWS_REGION` (default: `eu-central-1`)

`PG_IMAGE` in the workflow must have at least the major version of the production server, otherwise `pg_dump` aborts and the run fails.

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
