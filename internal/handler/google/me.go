package google

import (
	"net/http"

	"github.com/permanaa/sinau-api/internal/auth"
	"github.com/permanaa/sinau-api/internal/transport/response"
)

func (g *GoogleOAuth) Me(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie("access_token")
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	claims, err := auth.ParseToken(g.cfg.JWTSecret, cookie.Value)
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "Invalid token")
		return
	}

	response.JSON(w, http.StatusOK, map[string]any{
		"id":    claims.GoogleID,
		"email": claims.Email,
		"name":  claims.Name,
	})
}
