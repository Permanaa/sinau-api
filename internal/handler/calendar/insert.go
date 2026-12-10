package calendar

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/permanaa/sinau-api/internal/auth"
	"github.com/permanaa/sinau-api/internal/transport/response"
	"github.com/redis/go-redis/v9"
	"golang.org/x/oauth2"
	gcal "google.golang.org/api/calendar/v3"
	"google.golang.org/api/option"
)

const maxInsertEvents = 50

type insertRequest struct {
	CalendarID string       `json:"calendar_id"`
	Events     []insertItem `json:"events"`
}

type insertItem struct {
	Summary     string   `json:"summary"`
	Description string   `json:"description"`
	Location    string   `json:"location"`
	Start       string   `json:"start"`
	End         string   `json:"end"`
	TimeZone    string   `json:"time_zone"`
	Attendees   []string `json:"attendees"`
}

type insertFailure struct {
	Index int    `json:"index"`
	Error string `json:"error"`
}

func (c *Calendar) Insert(w http.ResponseWriter, r *http.Request) {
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

	var req insertRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if len(req.Events) == 0 {
		response.Error(w, http.StatusBadRequest, "events is required")
		return
	}
	if len(req.Events) > maxInsertEvents {
		response.Error(w, http.StatusBadRequest, fmt.Sprintf("events must contain at most %d items", maxInsertEvents))
		return
	}

	calendarID := strings.TrimSpace(req.CalendarID)
	if calendarID == "" {
		calendarID = "primary"
	}

	events := make([]*gcal.Event, 0, len(req.Events))

	for i, item := range req.Events {
		summary := strings.TrimSpace(item.Summary)
		if summary == "" {
			response.Error(w, http.StatusBadRequest, fmt.Sprintf("events[%d].summary is required", i))
			return
		}

		start, err := time.Parse(time.RFC3339, item.Start)
		if err != nil {
			response.Error(w, http.StatusBadRequest, fmt.Sprintf("events[%d].start must be RFC3339", i))
			return
		}

		end, err := time.Parse(time.RFC3339, item.End)
		if err != nil {
			response.Error(w, http.StatusBadRequest, fmt.Sprintf("events[%d].end must be RFC3339", i))
			return
		}

		if !end.After(start) {
			response.Error(w, http.StatusBadRequest, fmt.Sprintf("events[%d].end must be after start", i))
			return
		}

		timeZone := strings.TrimSpace(item.TimeZone)

		attendees := make([]*gcal.EventAttendee, 0, len(item.Attendees))
		seen := make(map[string]struct{}, len(item.Attendees))
		for _, email := range item.Attendees {
			email = strings.TrimSpace(email)
			if email == "" {
				continue
			}
			if _, ok := seen[email]; ok {
				continue
			}
			seen[email] = struct{}{}
			attendees = append(attendees, &gcal.EventAttendee{Email: email})
		}

		events = append(events, &gcal.Event{
			Summary:     summary,
			Description: item.Description,
			Location:    item.Location,
			Start: &gcal.EventDateTime{
				DateTime: start.Format(time.RFC3339),
				TimeZone: timeZone,
			},
			End: &gcal.EventDateTime{
				DateTime: end.Format(time.RFC3339),
				TimeZone: timeZone,
			},
			Attendees: attendees,
		})
	}

	client := oauth2.NewClient(r.Context(), oauth2.StaticTokenSource(&oauth2.Token{
		AccessToken: accessToken,
	}))

	svc, err := gcal.NewService(r.Context(), option.WithHTTPClient(client))
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "Failed to create Google Calendar client")
		return
	}

	created := make([]*gcal.Event, 0, len(events))
	failed := make([]insertFailure, 0)

	for i, event := range events {
		inserted, err := svc.Events.Insert(calendarID, event).Do()
		if err != nil {
			failed = append(failed, insertFailure{
				Index: i,
				Error: err.Error(),
			})
			continue
		}
		created = append(created, inserted)
	}

	if len(failed) > 0 {
		response.JSON(w, http.StatusBadGateway, map[string]any{
			"error":   fmt.Sprintf("Failed to insert %d of %d events", len(failed), len(events)),
			"created": created,
			"failed":  failed,
		})
		return
	}

	response.JSON(w, http.StatusCreated, map[string]any{
		"count":  len(created),
		"events": created,
	})
}
