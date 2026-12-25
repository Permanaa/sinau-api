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

func New(cfg *config.Config, stores *store.Stores, aiClient *ai.Client) *Flashcard {
	return &Flashcard{
		cfg:    cfg,
		stores: stores,
		ai:     aiClient,
	}
}
