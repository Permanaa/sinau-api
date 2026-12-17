package calendar

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/permanaa/sinau-api/internal/auth"
	"github.com/permanaa/sinau-api/internal/handler/calendar/ai"
	"github.com/permanaa/sinau-api/internal/transport/response"
)

const (
	maxGenerateBody = 25 << 20
	maxImageBytes   = 10 << 20
)

const defaultGenerateSchema = `{
  "type": "object",
  "properties": {
    "document_type": {
      "type": ["string", "null"],
      "description": "Kind of source document, e.g. invitation, email, screenshot, meeting notes, flyer."
    },
    "title": {
      "type": ["string", "null"],
      "description": "Human readable title of the document or message."
    },
    "summary": {
      "type": ["string", "null"],
      "description": "One paragraph summary of the content."
    },
    "entities": {
      "type": ["array", "null"],
      "description": "Key facts found in the input.",
      "items": {
        "type": "object",
        "properties": {
          "key": { "type": "string" },
          "value": { "type": "string" }
        },
        "required": ["key", "value"]
      }
    },
    "raw_items": {
      "type": ["array", "null"],
      "description": "Verbatim lines or items worth keeping.",
      "items": { "type": "string" }
    },
    "events": {
      "type": ["array", "null"],
      "description": "Calendar events found in the input. Empty when none exist.",
      "items": {
        "type": "object",
        "properties": {
          "summary": { "type": ["string", "null"] },
          "description": { "type": ["string", "null"] },
          "location": { "type": ["string", "null"] },
          		  "start": {
            "type": ["string", "null"],
            "description": "Event start as RFC3339 with an explicit UTC offset in the caller-provided time zone when the source states none. Resolve relative dates such as 'tomorrow' against the current date given in the system instruction."
          },
          "end": {
            "type": ["string", "null"],
            "description": "Event end as RFC3339 with an explicit UTC offset in the caller-provided time zone when the source states none. Resolve relative dates such as 'tomorrow' against the current date given in the system instruction."
          },
          "time_zone": {
            "type": ["string", "null"],
            "description": "IANA time zone such as Asia/Jakarta. Use the caller-provided time zone when the source does not state one."
          },
          "attendees": {
            "type": ["array", "null"],
            "items": { "type": "string" }
          },
          "reminders": {
            "type": ["object", "null"],
            "description": "Reminders to notify the user before the event starts. Only set when the source explicitly mentions a reminder time, e.g. 'remind me 1 hour before'. Use null when the source gives no reminder.",
            "properties": {
              "use_default": {
                "type": "boolean",
                "description": "Always false when overrides are set. Use true only when the source says to use the calendar's default reminders."
              },
              "overrides": {
                "type": ["array", "null"],
                "items": {
                  "type": "object",
                  "properties": {
                    "method": {
                      "type": "string",
                      "enum": ["popup", "email"],
                      "description": "'popup' for an on-screen alert, 'email' for an email reminder. Use 'popup' when the source does not specify."
                    },
                    "minutes": {
                      "type": "integer",
                      "minimum": 0,
                      "description": "How many minutes before the event start to notify. E.g. 1 hour = 60, 1 day = 1440, 0 = at start time."
                    }
                  },
                  "required": ["method", "minutes"]
                }
              }
            },
            "required": ["use_default", "overrides"]
          }
        },
        "required": ["summary", "start", "end"]
      }
    }
  },
  "required": ["document_type", "title", "summary", "entities", "raw_items", "events"]
}`

type generateRequest struct {
	Text       string          `json:"text"`
	Image      string          `json:"image"`
	MimeType   string          `json:"mime_type"`
	Schema     json.RawMessage `json:"schema"`
	CalendarID string          `json:"calendar_id"`
	TimeZone   string          `json:"time_zone"`
}

type generateResponse struct {
	Provider   string          `json:"provider"`
	CalendarID string          `json:"calendar_id"`
	TimeZone   string          `json:"time_zone,omitempty"`
	Events     []insertItem    `json:"events"`
	Extraction json.RawMessage `json:"extraction"`
	Warnings   []string        `json:"warnings,omitempty"`
}

func (c *Calendar) Generate(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie("access_token")
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	if _, err := auth.ParseToken(c.cfg.JWTSecret, cookie.Value); err != nil {
		response.Error(w, http.StatusUnauthorized, "Invalid token")
		return
	}

	if c.ai == nil || !c.ai.Enabled() {
		response.Error(w, http.StatusServiceUnavailable, "AI provider is not configured")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxGenerateBody)

	req, err := parseGenerateRequest(r)
	if err != nil {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}

	timeZone, err := resolveTimeZone(req.TimeZone)
	if err != nil {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}

	text := strings.TrimSpace(req.Text)
	imageBase64, mimeType, err := normalizeImage(req)
	if err != nil {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}

	if text == "" && imageBase64 == "" {
		response.Error(w, http.StatusBadRequest, "text or image is required")
		return
	}

	schema := req.Schema
	if len(schema) == 0 {
		schema = json.RawMessage(defaultGenerateSchema)
	} else {
		var probe map[string]any
		if err := json.Unmarshal(schema, &probe); err != nil {
			response.Error(w, http.StatusBadRequest, "schema must be a JSON object")
			return
		}
	}

	now := time.Now()
	if timeZone != "" {
		if loc, err := time.LoadLocation(timeZone); err == nil {
			now = now.In(loc)
		}
	}

	ctx, cancel := context.WithTimeout(r.Context(), 2*ai.ProviderTimeout+5*time.Second)
	defer cancel()

	result, err := c.ai.Generate(ctx, ai.Input{
		Text:        text,
		ImageBase64: imageBase64,
		MimeType:    mimeType,
		Schema:      schema,
		TimeZone:    timeZone,
		Now:         now,
	})
	if err != nil {
		status := http.StatusBadGateway
		if errors.Is(err, context.DeadlineExceeded) {
			status = http.StatusGatewayTimeout
		}
		log.Printf("calendar: generate failed: %v", err)
		response.Error(w, status, "Failed to generate calendar events: "+err.Error())
		return
	}

	if err := ai.Validate(schema, result.JSON); err != nil {
		log.Printf("calendar: generate returned schema-invalid JSON from %s: %v", result.Provider, err)
		response.Error(w, http.StatusBadGateway, "AI returned JSON that does not match the requested schema: "+err.Error())
		return
	}

	events, warnings := extractEvents(result.JSON, timeZone)

	calendarID := strings.TrimSpace(req.CalendarID)
	if calendarID == "" {
		calendarID = "primary"
	}

	if len(events) == 0 {
		response.JSON(w, http.StatusUnprocessableEntity, map[string]any{
			"error":       "No calendar events could be extracted from the input",
			"provider":    result.Provider,
			"calendar_id": calendarID,
			"time_zone":   timeZone,
			"events":      []insertItem{},
			"extraction":  result.JSON,
			"warnings":    warnings,
		})
		return
	}

	response.JSON(w, http.StatusOK, generateResponse{
		Provider:   result.Provider,
		CalendarID: calendarID,
		TimeZone:   timeZone,
		Events:     events,
		Extraction: result.JSON,
		Warnings:   warnings,
	})
}

func parseGenerateRequest(r *http.Request) (*generateRequest, error) {
	contentType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))

	if contentType == "multipart/form-data" {
		return parseMultipartRequest(r)
	}

	var req generateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return nil, errors.New("Invalid request body")
	}

	return &req, nil
}

func parseMultipartRequest(r *http.Request) (*generateRequest, error) {
	if err := r.ParseMultipartForm(16 << 20); err != nil {
		return nil, errors.New("Invalid multipart request body")
	}

	req := &generateRequest{
		Text:       r.FormValue("text"),
		MimeType:   r.FormValue("mime_type"),
		CalendarID: r.FormValue("calendar_id"),
		TimeZone:   r.FormValue("time_zone"),
	}

	if raw := strings.TrimSpace(r.FormValue("schema")); raw != "" {
		if !json.Valid([]byte(raw)) {
			return nil, errors.New("schema must be valid JSON")
		}
		req.Schema = json.RawMessage(raw)
	}

	for _, field := range []string{"image", "file"} {
		file, header, err := r.FormFile(field)
		if err != nil {
			continue
		}

		data, err := io.ReadAll(io.LimitReader(file, maxImageBytes+1))
		file.Close()
		if err != nil {
			return nil, errors.New("Failed to read uploaded image")
		}
		if len(data) > maxImageBytes {
			return nil, fmt.Errorf("image must be at most %d MB", maxImageBytes>>20)
		}

		if req.MimeType == "" && header != nil {
			req.MimeType = header.Header.Get("Content-Type")
		}
		req.Image = base64.StdEncoding.EncodeToString(data)
		break
	}

	return req, nil
}

var supportedImageTypes = map[string]bool{
	"image/jpeg": true,
	"image/png":  true,
	"image/webp": true,
}

func normalizeImage(req *generateRequest) (string, string, error) {
	raw := strings.TrimSpace(req.Image)
	if raw == "" {
		return "", "", nil
	}

	if strings.HasPrefix(raw, "data:") {
		if i := strings.IndexByte(raw, ','); i > 0 {
			if req.MimeType == "" {
				req.MimeType = strings.SplitN(raw[len("data:"):i], ";", 2)[0]
			}
			raw = raw[i+1:]
		}
	}

	raw = strings.Map(func(r rune) rune {
		switch r {
		case '\n', '\r', ' ', '\t':
			return -1
		}
		return r
	}, raw)

	data, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		data, err = base64.RawStdEncoding.DecodeString(raw)
		if err != nil {
			return "", "", errors.New("image must be valid base64")
		}
	}
	if len(data) == 0 {
		return "", "", errors.New("image is empty")
	}
	if len(data) > maxImageBytes {
		return "", "", fmt.Errorf("image must be at most %d MB", maxImageBytes>>20)
	}

	mimeType := normalizeMimeType(req.MimeType)
	if mimeType == "" {
		mimeType = normalizeMimeType(http.DetectContentType(data))
	}
	if mimeType == "" {
		return "", "", fmt.Errorf("unsupported image type %q, use image/jpeg, image/png or image/webp", req.MimeType)
	}

	return base64.StdEncoding.EncodeToString(data), mimeType, nil
}

func normalizeMimeType(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if i := strings.IndexByte(value, ';'); i >= 0 {
		value = strings.TrimSpace(value[:i])
	}
	if value == "image/jpg" {
		value = "image/jpeg"
	}
	if supportedImageTypes[value] {
		return value
	}
	return ""
}

var eventTimeLayouts = []string{
	time.RFC3339,
	time.RFC3339Nano,
	"2006-01-02T15:04:05Z0700",
	"2006-01-02T15:04:05",
	"2006-01-02T15:04",
	"2006-01-02 15:04:05",
	"2006-01-02 15:04",
	"2006-01-02",
}

func resolveTimeZone(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", nil
	}
	if _, err := time.LoadLocation(value); err != nil {
		return "", fmt.Errorf("time_zone must be a valid IANA time zone such as Asia/Jakarta")
	}
	return value, nil
}

func canonicalTimeZone(candidates ...string) string {
	for _, name := range candidates {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		if loc, err := time.LoadLocation(name); err == nil {
			return loc.String()
		}
	}
	return ""
}

func parseEventTime(value, timeZone string) (time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}, errors.New("time is missing")
	}

	loc := time.Local
	if timeZone != "" {
		if loaded, err := time.LoadLocation(timeZone); err == nil {
			loc = loaded
		}
	}

	for _, layout := range eventTimeLayouts {
		if t, err := time.ParseInLocation(layout, value, loc); err == nil {
			return t, nil
		}
	}

	return time.Time{}, fmt.Errorf("invalid time %q", value)
}

func extractEvents(data json.RawMessage, defaultTimeZone string) ([]insertItem, []string) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()

	var root map[string]any
	if err := decoder.Decode(&root); err != nil {
		return nil, []string{"AI output could not be parsed as an object"}
	}

	rawEvents, _ := root["events"].([]any)
	events := make([]insertItem, 0, len(rawEvents))
	warnings := make([]string, 0)

	for i, item := range rawEvents {
		object, ok := item.(map[string]any)
		if !ok {
			warnings = append(warnings, fmt.Sprintf("events[%d]: not an object", i))
			continue
		}

		summary := strings.TrimSpace(asString(object["summary"]))
		if summary == "" {
			summary = strings.TrimSpace(asString(object["title"]))
		}
		if summary == "" {
			warnings = append(warnings, fmt.Sprintf("events[%d]: summary is missing", i))
			continue
		}

		timeZone := canonicalTimeZone(asString(object["time_zone"]), defaultTimeZone)

		start, err := parseEventTime(asString(object["start"]), timeZone)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("events[%d]: %v", i, err))
			continue
		}

		end, endErr := parseEventTime(asString(object["end"]), timeZone)
		if endErr != nil || !end.After(start) {
			warnings = append(warnings, fmt.Sprintf("events[%d]: end time missing or before start, defaulted to start + 1h", i))
			end = start.Add(time.Hour)
		}

		parsedReminders, reminderProblems := parseEventReminders(object["reminders"])
		reminders, moreProblems := validateReminders(parsedReminders)
		for _, problem := range append(reminderProblems, moreProblems...) {
			warnings = append(warnings, fmt.Sprintf("events[%d]: %s", i, problem))
		}

		events = append(events, insertItem{
			Summary:     summary,
			Description: strings.TrimSpace(asString(object["description"])),
			Location:    strings.TrimSpace(asString(object["location"])),
			Start:       start.Format(time.RFC3339),
			End:         end.Format(time.RFC3339),
			TimeZone:    timeZone,
			Attendees:   cleanAttendees(object["attendees"]),
			Reminders:   reminders,
		})
	}

	return events, warnings
}

func asString(value any) string {
	switch v := value.(type) {
	case string:
		return v
	case json.Number:
		return v.String()
	case bool:
		return strconv.FormatBool(v)
	}
	return ""
}

func asInt(value any) (int, bool) {
	switch v := value.(type) {
	case json.Number:
		if n, err := v.Int64(); err == nil {
			return int(n), true
		}
		if f, err := v.Float64(); err == nil {
			return int(f), true
		}
	case float64:
		return int(v), true
	case int:
		return v, true
	}
	return 0, false
}

func parseEventReminders(value any) (*eventReminders, []string) {
	if value == nil {
		return nil, nil
	}
	object, ok := value.(map[string]any)
	if !ok {
		return nil, []string{"reminders: not an object"}
	}

	useDefault, _ := object["use_default"].(bool)
	reminders := &eventReminders{UseDefault: useDefault}

	overrides, ok := object["overrides"].([]any)
	if !ok {
		return reminders, nil
	}

	problems := make([]string, 0)
	for j, item := range overrides {
		entry, ok := item.(map[string]any)
		if !ok {
			problems = append(problems, fmt.Sprintf("reminders[%d]: not an object", j))
			continue
		}
		minutes, ok := asInt(entry["minutes"])
		if !ok {
			problems = append(problems, fmt.Sprintf("reminders[%d]: minutes is missing or not a number", j))
			continue
		}
		reminders.Overrides = append(reminders.Overrides, reminderOverride{
			Method:  asString(entry["method"]),
			Minutes: minutes,
		})
	}

	return reminders, problems
}

func cleanAttendees(value any) []string {
	var candidates []string

	switch v := value.(type) {
	case []any:
		for _, item := range v {
			candidates = append(candidates, asString(item))
		}
	case []string:
		candidates = append(candidates, v...)
	case string:
		candidates = append(candidates, strings.FieldsFunc(v, func(r rune) bool {
			return r == ',' || r == ';'
		})...)
	}

	attendees := make([]string, 0, len(candidates))
	seen := make(map[string]struct{}, len(candidates))

	for _, candidate := range candidates {
		email := strings.TrimSpace(candidate)
		if email == "" {
			continue
		}
		if _, ok := seen[email]; ok {
			continue
		}
		seen[email] = struct{}{}
		attendees = append(attendees, email)
	}

	return attendees
}
