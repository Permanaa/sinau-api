package router

import (
	"net/http"

	"github.com/permanaa/sinau-api/internal/config"
	"github.com/permanaa/sinau-api/internal/handler/health"
)

func New(cfg config.Config) http.Handler {
	mux := http.NewServeMux()

	mux.Handle("GET /healthz", health.Health(cfg))

	// Register /api/v1 routes here, e.g.:
	// v1 := http.NewServeMux()
	// v1.Handle("GET /users", users.List())
	// mux.Handle("/api/v1/", http.StripPrefix("/api/v1", v1))

	return mux
}
