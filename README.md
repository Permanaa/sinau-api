# sinau-api

Minimal production-shaped Go HTTP API built on the standard library `net/http`.

## Layout

```
cmd/api/                 entrypoint (config, server lifecycle, graceful shutdown)
internal/config/         environment-based configuration
internal/server/         http.Server wiring, timeouts, shutdown
internal/router/         route registration (http.ServeMux)
internal/handler/        HTTP handlers
internal/transport/      middleware and response helpers
```

## Run

```
cp .env.example .env
make run        # go run ./cmd/api
make build      # binary at bin/api
```

The `.env` file is loaded automatically at startup via `godotenv`; variables
already set in the real environment win over values in the file.

Endpoints:

- `GET /healthz` — liveness check

## Adding routes

Register them in `internal/router/router.go`. Group versioned endpoints under
`/api/v1` using a sub-mux and `http.StripPrefix`.
