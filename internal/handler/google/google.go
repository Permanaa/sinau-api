package google

import (
	"os"

	"github.com/permanaa/sinau-api/internal/config"
	"github.com/permanaa/sinau-api/internal/store"
	"github.com/redis/go-redis/v9"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
)

type GoogleOAuth struct {
	cfg   *config.Config
	redis *redis.Client
	users *store.UserStore
	oauth *oauth2.Config
}

func New(cfg *config.Config, rdb *redis.Client, users *store.UserStore) *GoogleOAuth {
	return &GoogleOAuth{
		cfg:   cfg,
		redis: rdb,
		users: users,
		oauth: &oauth2.Config{
			ClientID:     os.Getenv("GOOGLE_CLIENT_ID"),
			ClientSecret: os.Getenv("GOOGLE_CLIENT_SECRET"),
			RedirectURL:  os.Getenv("GOOGLE_REDIRECT_URL"),
			Scopes: []string{
				"openid",
				"email",
				"profile",
				"https://www.googleapis.com/auth/calendar.events",
			},
			Endpoint: google.Endpoint,
		},
	}
}
