package summarize

import (
	"github.com/permanaa/sinau-api/internal/ai"
	"github.com/permanaa/sinau-api/internal/config"
	"github.com/permanaa/sinau-api/internal/store"
)

const (
	summarizeRetention = 50
)

type Summarize struct {
	cfg    *config.Config
	stores *store.Stores
	ai     *ai.Client
}

func New(cfg *config.Config, stores *store.Stores, aiClient *ai.Client) *Summarize {
	return &Summarize{
		cfg:    cfg,
		stores: stores,
		ai:     aiClient,
	}
}
