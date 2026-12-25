package calendar

import (
	"github.com/permanaa/sinau-api/internal/ai"
	"github.com/permanaa/sinau-api/internal/config"
	"github.com/permanaa/sinau-api/internal/store"
	"github.com/redis/go-redis/v9"
	"golang.org/x/oauth2"
)

type Calendar struct {
	cfg   *config.Config
	redis *redis.Client
	// tokens *store.GoogleRefreshTokenStore
	stores *store.Stores
	oauth  *oauth2.Config
	ai     *ai.Client
}

func New(cfg *config.Config, rdb *redis.Client, stores *store.Stores, aiClient *ai.Client) *Calendar {
	return &Calendar{
		cfg:    cfg,
		redis:  rdb,
		stores: stores,
		oauth:  cfg.GoogleOAuth,
		ai:     aiClient,
	}
}
