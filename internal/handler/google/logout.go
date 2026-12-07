package google

import (
	"net/http"

	"github.com/permanaa/sinau-api/internal/config"
)

func Logout(cfg config.Config) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		secure := cfg.AppEnv == "production"

		clearCookie(w, "access_token", secure)

		w.WriteHeader(http.StatusNoContent)
	})
}
