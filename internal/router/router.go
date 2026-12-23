package router

import (
	"net/http"

	"github.com/permanaa/sinau-api/internal/config"
	"github.com/permanaa/sinau-api/internal/handler/calendar"
	"github.com/permanaa/sinau-api/internal/handler/google"
	"github.com/permanaa/sinau-api/internal/handler/health"
	"github.com/permanaa/sinau-api/internal/handler/summarize"
	"github.com/permanaa/sinau-api/internal/store"
	"github.com/redis/go-redis/v9"
)

func New(cfg *config.Config, rdb *redis.Client, stores *store.Stores) http.Handler {
	mux := http.NewServeMux()

	mux.Handle("GET /healthz", health.Health(cfg))

	v1 := http.NewServeMux()

	google := google.New(cfg, rdb, stores)
	v1.HandleFunc("GET /auth/google/login", google.Login)
	v1.HandleFunc("GET /auth/google/callback", google.Callback)
	v1.HandleFunc("GET /auth/google/me", google.Me)
	v1.HandleFunc("POST /auth/google/logout", google.Logout)
	v1.HandleFunc("POST /auth/refresh", google.Refresh)

	calendar := calendar.New(cfg, rdb, stores)
	v1.HandleFunc("GET /calendar/events", calendar.List)
	v1.HandleFunc("POST /calendar/events", calendar.Insert)
	v1.HandleFunc("POST /calendar/events/generate", calendar.Generate)
	v1.HandleFunc("DELETE /calendar/events/{id}", calendar.Delete)

	summary := summarize.New(cfg, stores)
	v1.HandleFunc("POST /summarize", summary.Handle)
	v1.HandleFunc("GET /summarize/list", summary.List)
	v1.HandleFunc("GET /summarize/{id}", summary.Get)
	v1.HandleFunc("DELETE /summarize/{id}", summary.Delete)

	mux.Handle("/api/v1/", http.StripPrefix("/api/v1", v1))

	return mux
}
