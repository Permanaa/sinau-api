package router

import (
	"net/http"

	"github.com/permanaa/sinau-api/internal/ai"
	"github.com/permanaa/sinau-api/internal/config"
	"github.com/permanaa/sinau-api/internal/handler/calendar"
	"github.com/permanaa/sinau-api/internal/handler/flashcard"
	"github.com/permanaa/sinau-api/internal/handler/google"
	"github.com/permanaa/sinau-api/internal/handler/health"
	"github.com/permanaa/sinau-api/internal/handler/quiz"
	"github.com/permanaa/sinau-api/internal/handler/summarize"
	"github.com/permanaa/sinau-api/internal/store"
	"github.com/permanaa/sinau-api/internal/transport/middleware"
	"github.com/redis/go-redis/v9"
)

func New(cfg *config.Config, rdb *redis.Client, stores *store.Stores, aiClient *ai.Client) http.Handler {
	mux := http.NewServeMux()

	mux.Handle("GET /healthz", health.Health(cfg))

	v1 := http.NewServeMux()

	requireAuth := middleware.Auth(cfg.JWTSecret)
	protected := func(h http.HandlerFunc) http.Handler {
		return requireAuth(h)
	}

	google := google.New(cfg, rdb, stores)
	v1.HandleFunc("GET /auth/google/login", google.Login)
	v1.HandleFunc("GET /auth/google/callback", google.Callback)
	v1.Handle("GET /auth/google/me", protected(google.Me))
	v1.HandleFunc("POST /auth/google/logout", google.Logout)
	v1.HandleFunc("POST /auth/refresh", google.Refresh)

	calendar := calendar.New(cfg, rdb, stores, aiClient)
	v1.Handle("GET /calendar/events", protected(calendar.List))
	v1.Handle("POST /calendar/events", protected(calendar.Insert))
	v1.Handle("POST /calendar/events/generate", protected(calendar.Generate))
	v1.Handle("DELETE /calendar/events/{id}", protected(calendar.Delete))

	summary := summarize.New(cfg, stores, aiClient)
	v1.Handle("POST /summarize", protected(summary.Handle))
	v1.Handle("GET /summarize/list", protected(summary.List))
	v1.Handle("GET /summarize/{id}", protected(summary.Get))
	v1.Handle("DELETE /summarize/{id}", protected(summary.Delete))

	flashcard := flashcard.New(cfg, stores, aiClient)
	v1.Handle("POST /flashcard/generate", protected(flashcard.Generate))
	v1.Handle("GET /flashcard/list", protected(flashcard.List))
	v1.Handle("GET /flashcard/{summary_id}", protected(flashcard.Detail))
	v1.Handle("DELETE /flashcard/{summary_id}", protected(flashcard.Delete))

	quiz := quiz.New(cfg, stores, aiClient)
	v1.Handle("POST /quiz/generate", protected(quiz.Generate))

	mux.Handle("/api/v1/", http.StripPrefix("/api/v1", v1))

	return mux
}
