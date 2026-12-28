package quiz

import (
	"github.com/permanaa/sinau-api/internal/ai"
	"github.com/permanaa/sinau-api/internal/config"
	"github.com/permanaa/sinau-api/internal/store"
)

type Quiz struct {
	cfg    *config.Config
	stores *store.Stores
	ai     *ai.Client
}

func New(cfg *config.Config, stores *store.Stores, aiClient *ai.Client) *Quiz {
	return &Quiz{
		cfg:    cfg,
		stores: stores,
		ai:     aiClient,
	}
}
