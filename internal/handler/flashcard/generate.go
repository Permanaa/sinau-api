package flashcard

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
	maxBodyBytes     = 1 << 20
	defaultCardCount = 10
	maxCardCount     = 50
)

type generateRequest struct {
	SummaryID int64 `json:"summary_id"`
	Count     int   `json:"count"`
}

type flashcardItem struct {
	ID    int64  `json:"id"`
	Front string `json:"front"`
	Back  string `json:"back"`
}

type generateResponse struct {
	SummaryID int64           `json:"summary_id"`
	Cached    bool            `json:"cached"`
	Provider  string          `json:"provider"`
	Cards     []flashcardItem `json:"cards"`
	Warnings  []string        `json:"warnings,omitempty"`
}

func (f *Flashcard) Generate(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())

	if f.ai == nil || !f.ai.Enabled() {
		response.Error(w, http.StatusServiceUnavailable, "AI provider is not configured")
		return
	}

	user, err := f.stores.Users.FindByGoogleID(r.Context(), claims.GoogleID)
	if err != nil {
		if errors.Is(err, store.ErrUserNotFound) {
			response.Error(w, http.StatusUnauthorized, "User not found")
			return
		}
		log.Printf("flashcard: find user failed: %v", err)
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

	sum, err := f.stores.Summaries.FindByIDAndUser(r.Context(), user.ID, req.SummaryID)
	if errors.Is(err, store.ErrSummaryNotFound) {
		response.Error(w, http.StatusNotFound, "Summary not found")
		return
	}
	if err != nil {
		log.Printf("flashcard: find summary %d failed: %v", req.SummaryID, err)
		response.Error(w, http.StatusInternalServerError, "Failed to load summary")
		return
	}

	existing, err := f.stores.Flashcards.ListBySummaryAndUser(r.Context(), user.ID, sum.ID)
	if err != nil {
		log.Printf("flashcard: load existing cards for summary %d failed: %v", sum.ID, err)
		response.Error(w, http.StatusInternalServerError, "Failed to load flashcards")
		return
	}
	if len(existing) > 0 {
		out := make([]flashcardItem, len(existing))
		for i, card := range existing {
			out[i] = flashcardItem{ID: card.ID, Front: card.Front, Back: card.Back}
		}
		response.JSON(w, http.StatusOK, generateResponse{
			SummaryID: sum.ID,
			Cached:    true,
			Provider:  existing[0].Provider,
			Cards:     out,
		})
		return
	}

	count := req.Count
	if count == 0 {
		count = defaultCardCount
	}
	if count < 1 || count > maxCardCount {
		response.Error(w, http.StatusBadRequest, fmt.Sprintf("Invalid count, expected 1-%d", maxCardCount))
		return
	}

	text, err := summaryText(sum.Content)
	if err != nil {
		log.Printf("flashcard: summary %d has invalid content: %v", sum.ID, err)
		response.Error(w, http.StatusInternalServerError, "Failed to read summary")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), ai.ProviderTimeout+10*time.Second)
	defer cancel()

	schema := json.RawMessage(flashcardSchema)
	result, err := f.ai.Generate(ctx, ai.Input{
		Prompt: fmt.Sprintf("%s\n- Create %d flashcards.", flashcardPrompt, count),
		Text:   text,
		Schema: schema,
	})
	if err != nil {
		status := http.StatusBadGateway
		if errors.Is(err, context.DeadlineExceeded) {
			status = http.StatusGatewayTimeout
		}
		log.Printf("flashcard: generate failed: %v", err)
		response.Error(w, status, "Failed to generate flashcards: "+err.Error())
		return
	}
	if err := ai.Validate(schema, result.JSON); err != nil {
		log.Printf("flashcard: AI returned schema-invalid JSON from %s: %v", result.Provider, err)
		response.Error(w, http.StatusBadGateway, "AI returned JSON that does not match the schema: "+err.Error())
		return
	}

	cards, warnings := parseCards(result.JSON)
	if len(cards) == 0 {
		response.Error(w, http.StatusUnprocessableEntity, "AI returned no flashcards")
		return
	}

	saved, err := f.stores.Flashcards.CreateMany(r.Context(), user.ID, sum.ID, result.Provider, cards)
	if err != nil {
		log.Printf("flashcard: save failed for summary %d: %v", sum.ID, err)
		response.Error(w, http.StatusInternalServerError, "Failed to save flashcards")
		return
	}

	out := make([]flashcardItem, len(saved))
	for i, card := range saved {
		out[i] = flashcardItem{ID: card.ID, Front: card.Front, Back: card.Back}
	}

	response.JSON(w, http.StatusCreated, generateResponse{
		SummaryID: sum.ID,
		Cached:    false,
		Provider:  result.Provider,
		Cards:     out,
		Warnings:  warnings,
	})
}

// "questions" property excluded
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

func parseCards(data json.RawMessage) ([]store.Flashcard, []string) {
	var parsed struct {
		Cards []struct {
			Front string `json:"front"`
			Back  string `json:"back"`
		} `json:"cards"`
	}
	if err := json.Unmarshal(data, &parsed); err != nil {
		return nil, []string{"AI output could not be parsed"}
	}

	cards := make([]store.Flashcard, 0, len(parsed.Cards))
	warnings := make([]string, 0)
	for i, item := range parsed.Cards {
		front := strings.TrimSpace(item.Front)
		back := strings.TrimSpace(item.Back)
		if front == "" || back == "" {
			warnings = append(warnings, fmt.Sprintf("cards[%d]: front or back is empty", i))
			continue
		}
		cards = append(cards, store.Flashcard{Front: front, Back: back})
	}

	return cards, warnings
}
