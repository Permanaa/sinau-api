package google

import (
	"crypto/rand"
	"encoding/base64"
	"net/http"

	"github.com/permanaa/sinau-api/internal/config"
	"github.com/permanaa/sinau-api/internal/transport/response"
	"golang.org/x/oauth2"
)

func Login(cfg config.Config) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		state, err := randomString(32)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "Failed to generate state")
			return
		}

		verifier := oauth2.GenerateVerifier()
		secure := cfg.AppEnv == "production"

		http.SetCookie(w, &http.Cookie{
			Name:     "oauth_state",
			Value:    state,
			Path:     "/",
			HttpOnly: true,
			Secure:   secure,
			SameSite: http.SameSiteLaxMode,
			MaxAge:   300,
		})

		http.SetCookie(w, &http.Cookie{
			Name:     "oauth_verifier",
			Value:    verifier,
			Path:     "/",
			HttpOnly: true,
			Secure:   secure,
			SameSite: http.SameSiteLaxMode,
			MaxAge:   300,
		})

		url := cfg.Google.AuthCodeURL(state, oauth2.S256ChallengeOption(verifier))

		http.Redirect(w, r, url, http.StatusTemporaryRedirect)
	})
}

func randomString(length int) (string, error) {
	b := make([]byte, length)

	if _, err := rand.Read(b); err != nil {
		return "", err
	}

	return base64.RawURLEncoding.EncodeToString(b), nil
}
