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
