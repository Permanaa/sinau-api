package flashcard

import (
	"github.com/permanaa/sinau-api/internal/ai"
	"github.com/permanaa/sinau-api/internal/config"
	"github.com/permanaa/sinau-api/internal/store"
)

type Flashcard struct {
	cfg    *config.Config
	stores *store.Stores
	ai     *ai.Client
}

func New(cfg *config.Config, stores *store.Stores) *Flashcard {
	return &Flashcard{
		cfg:    cfg,
		stores: stores,
		ai: ai.New(ai.Config{
			GeminiAPIKey:     cfg.GeminiAPIKey,
			GeminiModel:      cfg.GeminiModel,
			OpenRouterAPIKey: cfg.OpenRouterAPIKey,
			OpenRouterModel:  cfg.OpenRouterModel,
		}),
	}
}
