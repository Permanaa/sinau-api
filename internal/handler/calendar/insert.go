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
	"golang.org/x/oauth2"
	gcal "google.golang.org/api/calendar/v3"
	"google.golang.org/api/option"
)

const (
	maxInsertEvents   = 50
	maxEventReminders = 5
)

type insertRequest struct {
	CalendarID string       `json:"calendar_id"`
	Events     []insertItem `json:"events"`
}

type insertItem struct {
	Summary     string          `json:"summary"`
	Description string          `json:"description"`
	Location    string          `json:"location"`
	Start       string          `json:"start"`
	End         string          `json:"end"`
	TimeZone    string          `json:"time_zone"`
	Attendees   []string        `json:"attendees"`
	Reminders   *eventReminders `json:"reminders,omitempty"`
}

type eventReminders struct {
	UseDefault bool               `json:"use_default"`
	Overrides  []reminderOverride `json:"overrides,omitempty"`
}

type reminderOverride struct {
	Method  string `json:"method"`
	Minutes int    `json:"minutes"`
}

// validateReminders checks reminder values against the Google Calendar rules.
// It returns the cleaned reminders and a list of problems for invalid entries.
// When reminders is nil or has no valid overrides, it returns nil so Google
// Calendar applies the user's default reminders.
func validateReminders(reminders *eventReminders) (*eventReminders, []string) {
	if reminders == nil {
		return nil, nil
	}
	if reminders.UseDefault {
		return &eventReminders{UseDefault: true}, nil
	}

	clean := &eventReminders{UseDefault: false}
	problems := make([]string, 0)
	seen := make(map[string]struct{}, len(reminders.Overrides))

	for i, override := range reminders.Overrides {
		method := strings.ToLower(strings.TrimSpace(override.Method))
		if method != "popup" && method != "email" {
			problems = append(problems, fmt.Sprintf("reminders[%d].method must be popup or email", i))
			continue
		}
		if override.Minutes < 0 {
			problems = append(problems, fmt.Sprintf("reminders[%d].minutes must be 0 or more", i))
			continue
		}

		key := fmt.Sprintf("%s:%d", method, override.Minutes)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}

		clean.Overrides = append(clean.Overrides, reminderOverride{
			Method:  method,
			Minutes: override.Minutes,
		})
	}

	if len(clean.Overrides) > maxEventReminders {
		problems = append(problems, fmt.Sprintf("reminders supports at most %d overrides", maxEventReminders))
		clean.Overrides = clean.Overrides[:maxEventReminders]
	}

	if len(clean.Overrides) == 0 {
		return nil, problems
	}
	return clean, problems
}

func toGoogleReminders(reminders *eventReminders) *gcal.EventReminders {
	if reminders == nil {
		return nil
	}
	if reminders.UseDefault {
		return &gcal.EventReminders{UseDefault: true}
	}

	overrides := make([]*gcal.EventReminder, 0, len(reminders.Overrides))
	for _, override := range reminders.Overrides {
		overrides = append(overrides, &gcal.EventReminder{
			Method:  override.Method,
			Minutes: int64(override.Minutes),
		})
	}
	return &gcal.EventReminders{
		UseDefault:      false,
		Overrides:       overrides,
		ForceSendFields: []string{"UseDefault"},
	}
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

		reminders, problems := validateReminders(item.Reminders)
		if len(problems) > 0 {
			response.Error(w, http.StatusBadRequest, fmt.Sprintf("events[%d].%s", i, problems[0]))
			return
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
			Reminders: toGoogleReminders(reminders),
		})
	}

	client := oauth2.NewClient(r.Context(), tokenSource)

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
			if c.handleGoogleError(w, r, claims.GoogleID, err) {
				return
			}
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
