package google

import (
	"net/http"

	"github.com/permanaa/sinau-api/internal/auth"
	"github.com/permanaa/sinau-api/internal/transport/response"
)

func (g *GoogleOAuth) Me(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())

	response.JSON(w, http.StatusOK, map[string]any{
		"id":    claims.GoogleID,
		"email": claims.Email,
		"name":  claims.Name,
	})
}
