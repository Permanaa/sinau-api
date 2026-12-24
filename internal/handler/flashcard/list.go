package flashcard

import (
	"errors"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/permanaa/sinau-api/internal/auth"
	"github.com/permanaa/sinau-api/internal/store"
	"github.com/permanaa/sinau-api/internal/transport/response"
)

const (
	defaultListLimit = 20
	maxListLimit     = 50
)

type listItem struct {
	SummaryID int64     `json:"summary_id"`
	Title     string    `json:"title"`
	FileName  string    `json:"file_name"`
	CardCount int       `json:"card_count"`
	CreatedAt time.Time `json:"created_at"`
}

func (f *Flashcard) List(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())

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

	limit := defaultListLimit
	if v := r.URL.Query().Get("limit"); v != "" {
		limit, err = strconv.Atoi(v)
		if err != nil || limit < 1 || limit > maxListLimit {
			response.Error(w, http.StatusBadRequest, "Invalid limit, expected 1-50")
			return
		}
	}

	offset := 0
	if v := r.URL.Query().Get("offset"); v != "" {
		offset, err = strconv.Atoi(v)
		if err != nil || offset < 0 {
			response.Error(w, http.StatusBadRequest, "Invalid offset, expected 0 or more")
			return
		}
	}

	items, err := f.stores.Flashcards.ListGroupsByUser(r.Context(), user.ID, limit, offset)
	if err != nil {
		log.Printf("flashcard: list failed for user %d: %v", user.ID, err)
		response.Error(w, http.StatusInternalServerError, "Failed to load flashcards")
		return
	}

	out := make([]listItem, len(items))
	for i, item := range items {
		out[i] = listItem{
			SummaryID: item.SummaryID,
			Title:     item.Title,
			FileName:  item.FileName,
			CardCount: item.CardCount,
			CreatedAt: item.CreatedAt,
		}
	}

	response.JSON(w, http.StatusOK, map[string]any{
		"limit":      limit,
		"offset":     offset,
		"count":      len(out),
		"flashcards": out,
	})
}
