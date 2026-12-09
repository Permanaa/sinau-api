package calendar

import (
	"github.com/permanaa/sinau-api/internal/config"
	"github.com/redis/go-redis/v9"
)

type Calendar struct {
	cfg   *config.Config
	redis *redis.Client
}

func New(cfg *config.Config, rdb *redis.Client) *Calendar {
	return &Calendar{
		cfg:   cfg,
		redis: rdb,
	}
}
