package calendar

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/permanaa/sinau-api/internal/store"
	"github.com/permanaa/sinau-api/internal/transport/response"
	"github.com/redis/go-redis/v9"
	"golang.org/x/oauth2"
)

var errGoogleUnauthorized = errors.New("google authorization missing or revoked")

func (c *Calendar) googleTokenSource(ctx context.Context, googleID string) (oauth2.TokenSource, func(), error) {
	accessToken, ttl, err := c.cachedAccessToken(ctx, googleID)
	if err != nil {
		return nil, nil, err
	}

	refreshToken, err := c.stores.GoogleRefreshTokens.FindByGoogleID(ctx, googleID)
	if errors.Is(err, store.ErrRefreshTokenNotFound) {
		if accessToken == "" {
			return nil, nil, errGoogleUnauthorized
		}
		return oauth2.StaticTokenSource(&oauth2.Token{AccessToken: accessToken}), func() {}, nil
	}
	if err != nil {
		return nil, nil, err
	}

	base := &oauth2.Token{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		Expiry:       time.Now().Add(ttl),
	}

	var source oauth2.TokenSource
	if accessToken != "" && ttl > 0 {
		source = oauth2.ReuseTokenSource(base, c.oauth.TokenSource(ctx, base))
	} else {
		source = c.oauth.TokenSource(ctx, &oauth2.Token{RefreshToken: refreshToken})
	}

	persist := func() {
		tok, err := source.Token()
		if err != nil || tok.AccessToken == accessToken {
			return
		}
		remaining := time.Until(tok.Expiry)
		if remaining <= 0 {
			return
		}
		_ = c.redis.Set(ctx, googleID, tok.AccessToken, remaining).Err()
	}

	return source, persist, nil
}

func (c *Calendar) cachedAccessToken(ctx context.Context, googleID string) (string, time.Duration, error) {
	token, err := c.redis.Get(ctx, googleID).Result()
	if errors.Is(err, redis.Nil) {
		return "", 0, nil
	}
	if err != nil {
		return "", 0, err
	}

	ttl, err := c.redis.TTL(ctx, googleID).Result()
	if err != nil {
		return "", 0, err
	}
	if ttl < 0 {
		ttl = time.Minute
	}

	return token, ttl, nil
}

func isInvalidGrant(err error) bool {
	return err != nil && strings.Contains(err.Error(), "invalid_grant")
}

func (c *Calendar) handleGoogleError(w http.ResponseWriter, r *http.Request, googleID string, err error) bool {
	if !isInvalidGrant(err) {
		return false
	}
	_ = c.stores.GoogleRefreshTokens.DeleteByGoogleID(r.Context(), googleID)
	response.Error(w, http.StatusUnauthorized, "Google authorization expired, please login again")
	return true
}
