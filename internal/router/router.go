package router

import (
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/permanaa/sinau-api/internal/auth"
	"github.com/permanaa/sinau-api/internal/config"
	"github.com/permanaa/sinau-api/internal/handler/calendar"
	"github.com/permanaa/sinau-api/internal/handler/google"
	"github.com/permanaa/sinau-api/internal/handler/health"
	"github.com/permanaa/sinau-api/internal/store"
	"github.com/redis/go-redis/v9"
)

func New(cfg *config.Config, rdb *redis.Client, pool *pgxpool.Pool) (http.Handler, error) {
	cipher, err := auth.NewCipher(cfg.TokenEncryptionKey)
	if err != nil {
		return nil, err
	}

	mux := http.NewServeMux()

	mux.Handle("GET /healthz", health.Health(cfg))

	v1 := http.NewServeMux()

	tokens := store.NewGoogleRefreshTokenStore(pool, cipher)

	google := google.New(cfg, rdb, store.NewUserStore(pool), tokens)
	v1.HandleFunc("GET /auth/google/login", google.Login)
	v1.HandleFunc("GET /auth/google/callback", google.Callback)
	v1.HandleFunc("GET /auth/google/me", google.Me)
	v1.HandleFunc("POST /auth/google/logout", google.Logout)

	calendar := calendar.New(cfg, rdb, tokens)
	v1.HandleFunc("GET /calendar/events", calendar.List)
	v1.HandleFunc("POST /calendar/events", calendar.Insert)
	v1.HandleFunc("POST /calendar/events/generate", calendar.Generate)
	v1.HandleFunc("DELETE /calendar/events/{id}", calendar.Delete)

	mux.Handle("/api/v1/", http.StripPrefix("/api/v1", v1))

	return mux, nil
}
