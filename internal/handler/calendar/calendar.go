package calendar

import (
	"github.com/permanaa/sinau-api/internal/config"
	"github.com/permanaa/sinau-api/internal/handler/calendar/ai"
	"github.com/redis/go-redis/v9"
)

type Calendar struct {
	cfg   *config.Config
	redis *redis.Client
	ai    *ai.Client
}

func New(cfg *config.Config, rdb *redis.Client) *Calendar {
	return &Calendar{
		cfg:   cfg,
		redis: rdb,
		ai: ai.New(ai.Config{
			GeminiAPIKey:     cfg.GeminiAPIKey,
			GeminiModel:      cfg.GeminiModel,
			OpenRouterAPIKey: cfg.OpenRouterAPIKey,
			OpenRouterModel:  cfg.OpenRouterModel,
		}),
	}
}
