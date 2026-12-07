package router

import (
	"net/http"

	"github.com/permanaa/sinau-api/internal/config"
	"github.com/permanaa/sinau-api/internal/handler/google"
	"github.com/permanaa/sinau-api/internal/handler/health"
)

func New(cfg config.Config) http.Handler {
	mux := http.NewServeMux()

	mux.Handle("GET /healthz", health.Health(cfg))

	v1 := http.NewServeMux()

	v1.Handle("GET /auth/google/login", google.Login(cfg))
	v1.Handle("GET /auth/google/callback", google.Callback(cfg))
	v1.Handle("GET /auth/google/me", google.Me(cfg))
	v1.Handle("POST /auth/google/logout", google.Logout(cfg))

	mux.Handle("/api/v1/", http.StripPrefix("/api/v1", v1))

	return mux
}
