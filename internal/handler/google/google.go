package google

import (
	"github.com/permanaa/sinau-api/internal/config"
	"github.com/permanaa/sinau-api/internal/store"
	"github.com/redis/go-redis/v9"
	"golang.org/x/oauth2"
)

type GoogleOAuth struct {
	cfg    *config.Config
	redis  *redis.Client
	stores *store.Stores
	oauth  *oauth2.Config
}

func New(cfg *config.Config, rdb *redis.Client, stores *store.Stores) *GoogleOAuth {
	return &GoogleOAuth{
		cfg:    cfg,
		redis:  rdb,
		stores: stores,
		oauth:  cfg.GoogleOAuth,
	}
}
