package google

import (
	"net/http"

	"github.com/permanaa/sinau-api/internal/auth"
)

func (g *GoogleOAuth) Logout(w http.ResponseWriter, r *http.Request) {
	secure := g.cfg.AppEnv == "production"

	if cookie, err := r.Cookie("refresh_token"); err == nil && cookie.Value != "" {
		_ = g.stores.RefreshTokens.DeleteByHash(r.Context(), auth.HashRefreshToken(cookie.Value))
	}

	clearCookie(w, "access_token", secure)
	clearCookie(w, "refresh_token", secure)

	w.WriteHeader(http.StatusNoContent)
}
