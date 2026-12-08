package google

import (
	"encoding/json"
	"net/http"
	"os"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/permanaa/sinau-api/internal/transport/response"
	"golang.org/x/oauth2"
)

type GoogleUser struct {
	ID            string `json:"id"`
	Email         string `json:"email"`
	VerifiedEmail bool   `json:"verified_email"`
	Name          string `json:"name"`
	Picture       string `json:"picture"`
}

func (g *GoogleOAuth) Callback(w http.ResponseWriter, r *http.Request) {
	stateCookie, err := r.Cookie("oauth_state")
	if err != nil {
		response.Error(w, http.StatusBadRequest, "Invalid OAuth state")
		return
	}

	verifierCookie, err := r.Cookie("oauth_verifier")
	if err != nil {
		response.Error(w, http.StatusBadRequest, "Missing PKCE verifier")
		return
	}

	// Validate state
	receivedState := r.URL.Query().Get("state")
	if receivedState == "" || receivedState != stateCookie.Value {
		response.Error(w, http.StatusBadRequest, "Invalid OAuth state")
		return
	}

	// Clear temporary cookies
	secure := g.cfg.AppEnv == "production"

	clearCookie(w, "oauth_state", secure)
	clearCookie(w, "oauth_verifier", secure)

	if r.URL.Query().Get("error") != "" {
		response.Error(w, http.StatusUnauthorized, "Google authentication denied")
		return
	}

	code := r.URL.Query().Get("code")
	if code == "" {
		response.Error(w, http.StatusBadRequest, "Authorization code is missing")
		return
	}

	// Exchange authorization code
	token, err := g.oauth.Exchange(
		r.Context(),
		code,
		oauth2.VerifierOption(verifierCookie.Value),
	)

	if err != nil {
		response.Error(w, http.StatusUnauthorized, "Failed to exchange token")
		return
	}

	// Get Google user profile
	client := g.oauth.Client(r.Context(), token)

	resp, err := client.Get(
		"https://www.googleapis.com/oauth2/v2/userinfo",
	)

	if err != nil {
		response.Error(w, http.StatusInternalServerError, "Failed to get Google profile")
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		response.Error(w, http.StatusUnauthorized, "Invalid Google user response")
		return
	}

	var googleUser GoogleUser

	if err := json.NewDecoder(resp.Body).Decode(&googleUser); err != nil {
		response.Error(w, http.StatusInternalServerError, "Failed to parse Google profile")
		return
	}

	if googleUser.ID == "" ||
		googleUser.Email == "" ||
		!googleUser.VerifiedEmail {
		response.Error(w, http.StatusUnauthorized, "Google account is not verified")
		return
	}

	// TODO:
	// Find existing user in database using GoogleUser.ID.
	// If not found, create a new user.

	ttl := time.Until(token.Expiry)
	if ttl <= 0 {
		response.Error(w, http.StatusInternalServerError, "Google token has no valid expiry")
		return
	}

	if err := g.redis.Set(r.Context(), googleUser.ID, token.AccessToken, ttl).Err(); err != nil {
		response.Error(w, http.StatusInternalServerError, "Failed to store Google token")
		return
	}

	jwtToken, err := generateJWT(googleUser)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "Failed to generate JWT")
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     "access_token",
		Value:    jwtToken,
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   3600,
	})

	frontendURL := g.cfg.FrontendURL

	http.Redirect(
		w,
		r,
		frontendURL+"/dashboard",
		http.StatusSeeOther,
	)
}

func clearCookie(w http.ResponseWriter, name string, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

func generateJWT(user GoogleUser) (string, error) {
	claims := jwt.MapClaims{
		"sub":   user.ID,
		"email": user.Email,
		"name":  user.Name,
		"exp":   time.Now().Add(time.Hour).Unix(),
		"iat":   time.Now().Unix(),
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)

	return token.SignedString([]byte(os.Getenv("JWT_SECRET")))
}
