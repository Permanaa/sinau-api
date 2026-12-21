package calendar

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/permanaa/sinau-api/internal/auth"
	"github.com/permanaa/sinau-api/internal/transport/response"
	"golang.org/x/oauth2"
	"google.golang.org/api/calendar/v3"
	"google.golang.org/api/option"
)

const defaultMaxResults = 50

func (c *Calendar) List(w http.ResponseWriter, r *http.Request) {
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

	tokenSource, persistToken, err := c.googleTokenSource(r.Context(), claims.GoogleID)
	if errors.Is(err, errGoogleUnauthorized) {
		response.Error(w, http.StatusUnauthorized, "Google authorization expired, please login again")
		return
	}
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "Failed to get Google access token")
		return
	}
	defer persistToken()

	now := time.Now()

	start := now
	if v := r.URL.Query().Get("start"); v != "" {
		start, err = time.Parse(time.RFC3339, v)
		if err != nil {
			response.Error(w, http.StatusBadRequest, "Invalid start, expected RFC3339")
			return
		}
	}

	end := start.AddDate(0, 1, 0)
	if v := r.URL.Query().Get("end"); v != "" {
		end, err = time.Parse(time.RFC3339, v)
		if err != nil {
			response.Error(w, http.StatusBadRequest, "Invalid end, expected RFC3339")
			return
		}
	}

	maxResults := int64(defaultMaxResults)
	if v := r.URL.Query().Get("max_results"); v != "" {
		maxResults, err = strconv.ParseInt(v, 10, 64)
		if err != nil || maxResults <= 0 || maxResults > 2500 {
			response.Error(w, http.StatusBadRequest, "Invalid max_results, expected 1-2500")
			return
		}
	}

	client := oauth2.NewClient(r.Context(), tokenSource)

	svc, err := calendar.NewService(r.Context(), option.WithHTTPClient(client))
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "Failed to create Google Calendar client")
		return
	}

	events, err := svc.Events.
		List("primary").
		TimeMin(start.Format(time.RFC3339)).
		TimeMax(end.Format(time.RFC3339)).
		MaxResults(maxResults).
		SingleEvents(true).
		OrderBy("startTime").
		Do()

	if err != nil {
		if c.handleGoogleError(w, r, claims.GoogleID, err) {
			return
		}
		response.Error(w, http.StatusBadGateway, "Failed to fetch Google Calendar events")
		return
	}

	response.JSON(w, http.StatusOK, map[string]any{
		"start":  start.Format(time.RFC3339),
		"end":    end.Format(time.RFC3339),
		"count":  len(events.Items),
		"events": events.Items,
	})
}
