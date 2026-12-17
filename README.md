# sinau-api

Minimal production-shaped Go HTTP API built on the standard library `net/http`.

## Layout

```
cmd/api/                 entrypoint (config, server lifecycle, graceful shutdown)
internal/config/         environment-based configuration
internal/server/         http.Server wiring, timeouts, shutdown
internal/router/         route registration (http.ServeMux)
internal/handler/        HTTP handlers
internal/database/       PostgreSQL connection pool (pgx)
internal/store/          database queries
internal/transport/      middleware and response helpers
migrations/              Goose SQL migrations
```

## Run

```
cp .env.example .env
docker compose up -d   # start Redis and PostgreSQL
make migrate           # apply database migrations
make run        # go run ./cmd/api
make build      # binary at bin/api
```

`make migrate` uses Goose through `go tool` (pinned in `go.mod`), so no global
install is needed. Set `DATABASE_URL` or pass it to the target to override the
default local connection string.

## Database

PostgreSQL runs from `docker-compose.yml` (`postgres:17-alpine`, volume
`postgres-data`, host port 5433). The API connects with `pgx/v5` using `DATABASE_URL`.
Migrations live in `migrations/` and use Goose SQL annotations.

Google logins are saved in the `users` table (`google_id` unique, plus `email`,
`name`, and `picture`) on first login and updated when the profile changes.

The `.env` file is loaded automatically at startup via `godotenv`; variables
already set in the real environment win over values in the file.

Endpoints:

- `GET /healthz` — liveness check

## Adding routes

Register them in `internal/router/router.go`. Group versioned endpoints under
`/api/v1` using a sub-mux and `http.StripPrefix`.
