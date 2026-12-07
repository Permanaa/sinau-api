package google

import (
	"net/http"
)

func (g *GoogleOAuth) Logout(w http.ResponseWriter, r *http.Request) {
	secure := g.cfg.AppEnv == "production"

	clearCookie(w, "access_token", secure)

	w.WriteHeader(http.StatusNoContent)
}
