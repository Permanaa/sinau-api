package quiz

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/permanaa/sinau-api/internal/ai"
	"github.com/permanaa/sinau-api/internal/auth"
	"github.com/permanaa/sinau-api/internal/store"
	"github.com/permanaa/sinau-api/internal/transport/response"
)

const (
	maxBodyBytes         = 1 << 20
	defaultQuestionCount = 10
	quizTemperature      = 1.0
)

type generateRequest struct {
	SummaryID int64 `json:"summary_id"`
	Count     int   `json:"count"`
}

type questionItem struct {
	Question    string   `json:"question"`
	Options     []string `json:"options"`
	Answer      string   `json:"answer"`
	Explanation string   `json:"explanation"`
}

type generateResponse struct {
	SummaryID int64          `json:"summary_id"`
	Provider  string         `json:"provider"`
	Questions []questionItem `json:"questions"`
	Warnings  []string       `json:"warnings,omitempty"`
}

func (q *Quiz) Generate(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())

	if q.ai == nil || !q.ai.Enabled() {
		response.Error(w, http.StatusServiceUnavailable, "AI provider is not configured")
		return
	}

	user, err := q.stores.Users.FindByGoogleID(r.Context(), claims.GoogleID)
	if err != nil {
		if errors.Is(err, store.ErrUserNotFound) {
			response.Error(w, http.StatusUnauthorized, "User not found")
			return
		}
		log.Printf("quiz: find user failed: %v", err)
		response.Error(w, http.StatusInternalServerError, "Failed to load user")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)

	var req generateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if req.SummaryID <= 0 {
		response.Error(w, http.StatusBadRequest, "summary_id is required")
		return
	}

	sum, err := q.stores.Summaries.FindByIDAndUser(r.Context(), user.ID, req.SummaryID)
	if errors.Is(err, store.ErrSummaryNotFound) {
		response.Error(w, http.StatusNotFound, "Summary not found")
		return
	}
	if err != nil {
		log.Printf("quiz: find summary %d failed: %v", req.SummaryID, err)
		response.Error(w, http.StatusInternalServerError, "Failed to load summary")
		return
	}

	count := req.Count
	if count == 0 {
		count = defaultQuestionCount
	}
	if count < 1 || count > maxQuestions {
		response.Error(w, http.StatusBadRequest, fmt.Sprintf("Invalid count, expected 1-%d", maxQuestions))
		return
	}

	text, err := summaryText(sum.Content)
	if err != nil {
		log.Printf("quiz: summary %d has invalid content: %v", sum.ID, err)
		response.Error(w, http.StatusInternalServerError, "Failed to read summary")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), ai.ProviderTimeout+10*time.Second)
	defer cancel()

	schema := json.RawMessage(quizSchema)
	result, err := q.ai.Generate(ctx, ai.Input{
		Prompt: fmt.Sprintf(
			"%s\n- Create %d questions.\n- Variation %d: pick different topics and wording than a previous quiz.",
			quizPrompt, count, time.Now().UnixNano(),
		),
		Text:        text,
		Schema:      schema,
		Temperature: quizTemperature,
	})
	if err != nil {
		status := http.StatusBadGateway
		if errors.Is(err, context.DeadlineExceeded) {
			status = http.StatusGatewayTimeout
		}
		log.Printf("quiz: generate failed: %v", err)
		response.Error(w, status, "Failed to generate quiz: "+err.Error())
		return
	}
	if err := ai.Validate(schema, result.JSON); err != nil {
		log.Printf("quiz: AI returned schema-invalid JSON from %s: %v", result.Provider, err)
		response.Error(w, http.StatusBadGateway, "AI returned JSON that does not match the schema: "+err.Error())
		return
	}

	questions, warnings := parseQuestions(result.JSON)
	if len(questions) == 0 {
		response.Error(w, http.StatusUnprocessableEntity, "AI returned no quiz questions")
		return
	}

	response.JSON(w, http.StatusOK, generateResponse{
		SummaryID: sum.ID,
		Provider:  result.Provider,
		Questions: questions,
		Warnings:  warnings,
	})
}

// "questions" property excluded so the quiz does not copy the study questions.
func summaryText(content []byte) (string, error) {
	var root map[string]any
	if err := json.Unmarshal(content, &root); err != nil {
		return "", err
	}
	delete(root, "questions")

	data, err := json.Marshal(root)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func parseQuestions(data json.RawMessage) ([]questionItem, []string) {
	var parsed struct {
		Questions []struct {
			Question    string   `json:"question"`
			Options     []string `json:"options"`
			Answer      string   `json:"answer"`
			Explanation string   `json:"explanation"`
		} `json:"questions"`
	}
	if err := json.Unmarshal(data, &parsed); err != nil {
		return nil, []string{"AI output could not be parsed"}
	}

	questions := make([]questionItem, 0, len(parsed.Questions))
	warnings := make([]string, 0)
	for i, item := range parsed.Questions {
		question := strings.TrimSpace(item.Question)
		answer := strings.TrimSpace(item.Answer)
		explanation := strings.TrimSpace(item.Explanation)

		if question == "" || answer == "" {
			warnings = append(warnings, fmt.Sprintf("questions[%d]: question or answer is empty", i))
			continue
		}

		options := make([]string, 0, len(item.Options))
		for _, option := range item.Options {
			if trimmed := strings.TrimSpace(option); trimmed != "" {
				options = append(options, trimmed)
			}
		}

		if len(options) < 2 {
			warnings = append(warnings, fmt.Sprintf("questions[%d]: needs at least 2 options", i))
			continue
		}

		foundAnswer := false
		for _, option := range options {
			if option == answer {
				foundAnswer = true
				break
			}
		}
		if !foundAnswer {
			warnings = append(warnings, fmt.Sprintf("questions[%d]: answer is not one of the options", i))
			continue
		}

		questions = append(questions, questionItem{
			Question:    question,
			Options:     options,
			Answer:      answer,
			Explanation: explanation,
		})
	}

	return questions, warnings
}
