package google

import (
	"fmt"
	"net/http"

	"github.com/golang-jwt/jwt/v5"
	"github.com/permanaa/sinau-api/internal/config"
	"github.com/permanaa/sinau-api/internal/transport/response"
)

func Me(cfg config.Config) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie("access_token")
		if err != nil {
			response.Error(w, http.StatusUnauthorized, "Unauthorized")
			return
		}

		token, err := jwt.Parse(
			cookie.Value,
			func(token *jwt.Token) (interface{}, error) {
				if token.Method != jwt.SigningMethodHS256 {
					return nil, fmt.Errorf("unexpected signing method")
				}

				return []byte(cfg.JWTSecret), nil
			},
		)

		if err != nil || !token.Valid {
			response.Error(w, http.StatusUnauthorized, "Invalid token")
			return
		}

		claims, ok := token.Claims.(jwt.MapClaims)
		if !ok {
			response.Error(w, http.StatusUnauthorized, "Invalid claims")
			return
		}

		response.JSON(w, http.StatusOK, map[string]any{
			"id":    claims["sub"],
			"email": claims["email"],
			"name":  claims["name"],
		})
	})
}
