package calendar

import (
	"errors"
	"net/http"
	"strings"

	"github.com/permanaa/sinau-api/internal/auth"
	"github.com/permanaa/sinau-api/internal/transport/response"
	"github.com/redis/go-redis/v9"
	"golang.org/x/oauth2"
	gcal "google.golang.org/api/calendar/v3"
	"google.golang.org/api/googleapi"
	"google.golang.org/api/option"
)

func (c *Calendar) Delete(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie("access_token")
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	claims, err := auth.ParseToken(c.cfg.JWTSecret, cookie.Value)
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "Invalid token")
		return
	}

	accessToken, err := c.redis.Get(r.Context(), claims.GoogleID).Result()
	if errors.Is(err, redis.Nil) {
		response.Error(w, http.StatusUnauthorized, "Google access token not found")
		return
	}
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "Failed to get Google access token")
		return
	}

	eventID := strings.TrimSpace(r.PathValue("id"))
	if eventID == "" {
		response.Error(w, http.StatusBadRequest, "event id is required")
		return
	}

	calendarID := strings.TrimSpace(r.URL.Query().Get("calendar_id"))
	if calendarID == "" {
		calendarID = "primary"
	}

	client := oauth2.NewClient(r.Context(), oauth2.StaticTokenSource(&oauth2.Token{
		AccessToken: accessToken,
	}))

	svc, err := gcal.NewService(r.Context(), option.WithHTTPClient(client))
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "Failed to create Google Calendar client")
		return
	}

	err = svc.Events.Delete(calendarID, eventID).Do()
	if err != nil {
		var apiErr *googleapi.Error
		if errors.As(err, &apiErr) && (apiErr.Code == http.StatusNotFound || apiErr.Code == http.StatusGone) {
			response.Error(w, http.StatusNotFound, "Event not found")
			return
		}
		response.Error(w, http.StatusBadGateway, "Failed to delete Google Calendar event")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
