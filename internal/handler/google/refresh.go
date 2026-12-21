package google

import (
	"errors"
	"net/http"
	"time"

	"github.com/permanaa/sinau-api/internal/auth"
	"github.com/permanaa/sinau-api/internal/store"
	"github.com/permanaa/sinau-api/internal/transport/response"
)

const refreshTokenTTL = 30 * 24 * time.Hour

func (g *GoogleOAuth) Refresh(w http.ResponseWriter, r *http.Request) {
	secure := g.cfg.AppEnv == "production"

	cookie, err := r.Cookie("refresh_token")
	if err != nil || cookie.Value == "" {
		clearCookie(w, "access_token", secure)
		clearCookie(w, "refresh_token", secure)
		response.Error(w, http.StatusUnauthorized, "Refresh token is missing")
		return
	}

	hash := auth.HashRefreshToken(cookie.Value)

	stored, err := g.stores.RefreshTokens.FindByHash(r.Context(), hash)
	if errors.Is(err, store.ErrAPIRefreshTokenNotFound) {
		clearCookie(w, "access_token", secure)
		clearCookie(w, "refresh_token", secure)
		response.Error(w, http.StatusUnauthorized, "Invalid refresh token")
		return
	}
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "Failed to get refresh token")
		return
	}

	if time.Now().After(stored.ExpiresAt) {
		_ = g.stores.RefreshTokens.DeleteByHash(r.Context(), hash)
		clearCookie(w, "access_token", secure)
		clearCookie(w, "refresh_token", secure)
		response.Error(w, http.StatusUnauthorized, "Refresh token expired")
		return
	}

	if err := g.stores.RefreshTokens.DeleteByHash(r.Context(), hash); err != nil {
		response.Error(w, http.StatusInternalServerError, "Failed to rotate refresh token")
		return
	}

	newRefreshToken, err := auth.GenerateRefreshToken()
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "Failed to generate refresh token")
		return
	}

	if err := g.stores.RefreshTokens.Create(
		r.Context(),
		stored.UserID,
		auth.HashRefreshToken(newRefreshToken),
		time.Now().Add(refreshTokenTTL),
	); err != nil {
		response.Error(w, http.StatusInternalServerError, "Failed to store refresh token")
		return
	}

	jwtToken, err := auth.GenerateToken(
		g.cfg.JWTSecret,
		auth.Claims{
			GoogleID: stored.GoogleID,
			Email:    stored.Email,
			Name:     stored.Name,
		},
		time.Hour,
	)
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

	setRefreshCookie(w, newRefreshToken, secure)

	w.WriteHeader(http.StatusNoContent)
}

func setRefreshCookie(w http.ResponseWriter, token string, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     "refresh_token",
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(refreshTokenTTL.Seconds()),
	})
}
