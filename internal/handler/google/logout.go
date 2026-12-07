package google

import (
	"net/http"
)

func (g *GoogleOAuth) Logout() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		secure := g.cfg.AppEnv == "production"

		clearCookie(w, "access_token", secure)

		w.WriteHeader(http.StatusNoContent)
	})
}
