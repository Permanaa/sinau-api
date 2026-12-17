package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	ProviderTimeout = 25 * time.Second

	geminiEndpoint     = "https://generativelanguage.googleapis.com/v1beta/models/"
	openRouterEndpoint = "https://openrouter.ai/api/v1/chat/completions"

	systemInstruction = `You extract accurate structured JSON strictly from the provided input (text and/or image).
Return only JSON matching the requested schema. Use null for missing or illegible fields.
Do not invent facts, names, amounts or identifiers that are not present in the input.

Current date and time: %s (%s).

Resolve relative and implicit date/time expressions against that reference point instead of copying them literally:
- "today", "tomorrow", "yesterday", "tonight", "this afternoon", "next Monday", "in two days", "this weekend", "end of the month".
- A bare weekday ("Friday", "Fri") means the next occurrence on or after today.
- A bare day of month ("the 12th") means the next occurrence of that day.
- A time with no date ("at 4 pm", "14:00") means today if that time is still ahead, otherwise tomorrow.
- "4 pm" = 16:00, "noon" = 12:00, "midnight" = 00:00 of the following day.
- A stated duration ("for 2 hours", "1-hour meeting") sets the end time.
- If a phrase is genuinely ambiguous ("sometime next week"), pick the most reasonable reading and say so in "description".

Keep the original phrase in "raw_items" and record the resolved date in "entities" (e.g. key "date", value "2026-12-12") so the resolution is auditable.

When producing calendar events, output "start" and "end" as RFC3339 timestamps with an explicit UTC offset in the time zone stated in the source (use the provided time_zone when the source has none). If an end time is unknown, use the start time plus one hour. If no calendar event is present in the input, return an empty "events" array.

Reminders: only set an event's "reminders" field when the source explicitly mentions a reminder time (e.g. "remind me 1 hour before", "30 minutes before", "a day before"). Use use_default false, and map each mentioned reminder to an override: method "popup" unless the source asks for an email, and minutes before start as a non-negative integer (1 hour = 60, 1 day = 1440, at start time = 0). When the source mentions no reminder, return reminders as null. Do not invent reminders.`
)

type Input struct {
	Text        string
	ImageBase64 string
	MimeType    string
	Schema      json.RawMessage
	TimeZone    string
	Now         time.Time
}

func systemPrompt(timeZone string, now time.Time) string {
	timeZone = strings.TrimSpace(timeZone)
	if now.IsZero() {
		now = time.Now()
	}

	zoneName := timeZone
	if zoneName == "" {
		zoneName = now.Location().String()
	}
	if zoneName == "" || zoneName == "Local" {
		zoneName = now.Format("MST")
	}

	prompt := fmt.Sprintf(systemInstruction, now.Format(time.RFC3339), zoneName)
	if timeZone == "" {
		return prompt
	}
	return prompt + "\nThe caller provided the default time zone \"" + timeZone + "\". Use it for the \"start\" and \"end\" UTC offsets and for \"time_zone\" when the source does not state a time zone. If the source does state a time zone, use the source's instead."
}

type Result struct {
	Provider string
	JSON     json.RawMessage
}

type StatusError struct {
	Provider string
	Status   int
	Body     string
}

func (e *StatusError) Error() string {
	body := strings.TrimSpace(e.Body)
	if len(body) > 300 {
		body = body[:300]
	}
	if body == "" {
		return fmt.Sprintf("%s returned HTTP %d", e.Provider, e.Status)
	}
	return fmt.Sprintf("%s returned HTTP %d: %s", e.Provider, e.Status, body)
}

func Retryable(err error) bool {
	if err == nil {
		return false
	}

	var statusErr *StatusError
	if errors.As(err, &statusErr) {
		switch statusErr.Status {
		case http.StatusTooManyRequests,
			http.StatusInternalServerError,
			http.StatusBadGateway,
			http.StatusServiceUnavailable,
			http.StatusGatewayTimeout:
			return true
		}
		return false
	}

	return true
}

type Config struct {
	GeminiAPIKey     string
	GeminiModel      string
	OpenRouterAPIKey string
	OpenRouterModel  string
}

type Client struct {
	cfg  Config
	http *http.Client
}

func New(cfg Config) *Client {
	if cfg.GeminiModel == "" {
		cfg.GeminiModel = "gemini-2.5-flash"
	}
	if cfg.OpenRouterModel == "" {
		cfg.OpenRouterModel = "openrouter/free"
	}

	return &Client{
		cfg:  cfg,
		http: &http.Client{},
	}
}

func (c *Client) Enabled() bool {
	return c.cfg.GeminiAPIKey != "" || c.cfg.OpenRouterAPIKey != ""
}

// Generate tries Google AI Studio first and falls back to OpenRouter when the
// primary call fails for a retryable reason (rate limit, quota, 5xx, timeout).
func (c *Client) Generate(ctx context.Context, in Input) (Result, error) {
	var primaryErr error

	if c.cfg.GeminiAPIKey != "" {
		out, err := c.gemini(ctx, in)
		if err == nil {
			if err = Validate(in.Schema, out); err == nil {
				return Result{Provider: "gemini", JSON: out}, nil
			}
			err = fmt.Errorf("gemini returned JSON that does not match the schema: %w", err)
		}
		if !Retryable(err) {
			return Result{}, err
		}
		primaryErr = err
		log.Printf("calendar: gemini failed, trying openrouter: %v", err)
	} else {
		primaryErr = errors.New("GEMINI_API_KEY is not configured")
	}

	if c.cfg.OpenRouterAPIKey == "" {
		return Result{}, fmt.Errorf("primary provider unavailable (%v) and OPENROUTER_API_KEY is not configured", primaryErr)
	}

	out, err := c.openRouter(ctx, in)
	if err != nil {
		return Result{}, fmt.Errorf("primary provider failed (%v); fallback failed: %w", primaryErr, err)
	}
	if err := Validate(in.Schema, out); err != nil {
		return Result{}, fmt.Errorf("openrouter returned JSON that does not match the schema: %w", err)
	}

	return Result{Provider: "openrouter", JSON: out}, nil
}

func (c *Client) gemini(ctx context.Context, in Input) (json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(ctx, ProviderTimeout)
	defer cancel()

	parts := make([]map[string]any, 0, 2)
	if text := strings.TrimSpace(in.Text); text != "" {
		parts = append(parts, map[string]any{"text": text})
	}
	if in.ImageBase64 != "" {
		parts = append(parts, map[string]any{
			"inlineData": map[string]any{
				"mimeType": in.MimeType,
				"data":     in.ImageBase64,
			},
		})
	}

	generationConfig := map[string]any{
		"responseMimeType": "application/json",
		"temperature":      0.1,
	}
	if schema := GeminiSchema(in.Schema); schema != nil {
		generationConfig["responseSchema"] = schema
	}

	payload := map[string]any{
		"systemInstruction": map[string]any{
			"parts": []map[string]any{{"text": systemPrompt(in.TimeZone, in.Now)}},
		},
		"contents": []map[string]any{
			{"role": "user", "parts": parts},
		},
		"generationConfig": generationConfig,
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("gemini: encode request: %w", err)
	}

	endpoint := geminiEndpoint + url.PathEscape(c.cfg.GeminiModel) + ":generateContent"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("gemini: build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", c.cfg.GeminiAPIKey)

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("gemini: %w", err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, fmt.Errorf("gemini: read response: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, &StatusError{Provider: "gemini", Status: resp.StatusCode, Body: string(raw)}
	}

	var parsed struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
			FinishReason string `json:"finishReason"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("gemini: decode response: %w", err)
	}

	var builder strings.Builder
	for _, candidate := range parsed.Candidates {
		for _, part := range candidate.Content.Parts {
			builder.WriteString(part.Text)
		}
		if builder.Len() > 0 {
			break
		}
	}

	text := strings.TrimSpace(builder.String())
	if text == "" {
		return nil, fmt.Errorf("gemini: empty response")
	}

	return StripFences([]byte(text)), nil
}

func (c *Client) openRouter(ctx context.Context, in Input) (json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(ctx, ProviderTimeout)
	defer cancel()

	prompt := systemPrompt(in.TimeZone, in.Now) + "\n\nReturn JSON matching this JSON Schema exactly:\n" + string(in.Schema)

	content := make([]map[string]any, 0, 2)
	if text := strings.TrimSpace(in.Text); text != "" {
		content = append(content, map[string]any{"type": "text", "text": text})
	}
	if in.ImageBase64 != "" {
		content = append(content, map[string]any{
			"type": "image_url",
			"image_url": map[string]any{
				"url": "data:" + in.MimeType + ";base64," + in.ImageBase64,
			},
		})
	}

	payload := map[string]any{
		"model": c.cfg.OpenRouterModel,
		"messages": []map[string]any{
			{"role": "system", "content": prompt},
			{"role": "user", "content": content},
		},
		"response_format": map[string]any{"type": "json_object"},
		"temperature":     0.1,
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("openrouter: encode request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, openRouterEndpoint, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("openrouter: build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.cfg.OpenRouterAPIKey)
	req.Header.Set("HTTP-Referer", "https://github.com/permanaa/sinau-api")
	req.Header.Set("X-Title", "sinau-api")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("openrouter: %w", err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, fmt.Errorf("openrouter: read response: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, &StatusError{Provider: "openrouter", Status: resp.StatusCode, Body: string(raw)}
	}

	var parsed struct {
		Choices []struct {
			Message struct {
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("openrouter: decode response: %w", err)
	}
	if parsed.Error != nil && parsed.Error.Message != "" {
		return nil, fmt.Errorf("openrouter: %s", parsed.Error.Message)
	}
	if len(parsed.Choices) == 0 {
		return nil, fmt.Errorf("openrouter: empty response")
	}

	text := strings.TrimSpace(messageText(parsed.Choices[0].Message.Content))
	if text == "" {
		return nil, fmt.Errorf("openrouter: empty message content")
	}

	return StripFences([]byte(text)), nil
}

func messageText(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}

	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		return text
	}

	var parts []struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal(raw, &parts); err != nil {
		return ""
	}

	var builder strings.Builder
	for _, part := range parts {
		builder.WriteString(part.Text)
	}
	return builder.String()
}
