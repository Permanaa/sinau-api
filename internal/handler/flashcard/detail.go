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

type detailCard struct {
	ID        int64     `json:"id"`
	Front     string    `json:"front"`
	Back      string    `json:"back"`
	CreatedAt time.Time `json:"created_at"`
}

type detailResponse struct {
	SummaryID int64        `json:"summary_id"`
	Title     string       `json:"title"`
	FileName  string       `json:"file_name"`
	CardCount int          `json:"card_count"`
	Cards     []detailCard `json:"cards"`
}

func (f *Flashcard) Detail(w http.ResponseWriter, r *http.Request) {
	summaryID, err := strconv.ParseInt(r.PathValue("summary_id"), 10, 64)
	if err != nil || summaryID <= 0 {
		response.Error(w, http.StatusBadRequest, "Invalid summary id")
		return
	}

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

	sum, err := f.stores.Summaries.FindByIDAndUser(r.Context(), user.ID, summaryID)
	if errors.Is(err, store.ErrSummaryNotFound) {
		response.Error(w, http.StatusNotFound, "Summary not found")
		return
	}
	if err != nil {
		log.Printf("flashcard: find summary %d failed: %v", summaryID, err)
		response.Error(w, http.StatusInternalServerError, "Failed to load summary")
		return
	}

	cards, err := f.stores.Flashcards.ListBySummaryAndUser(r.Context(), user.ID, summaryID)
	if err != nil {
		log.Printf("flashcard: list cards for summary %d failed: %v", summaryID, err)
		response.Error(w, http.StatusInternalServerError, "Failed to load flashcards")
		return
	}
	if len(cards) == 0 {
		response.Error(w, http.StatusNotFound, "Flashcards not found")
		return
	}

	out := make([]detailCard, len(cards))
	for i, card := range cards {
		out[i] = detailCard{
			ID:        card.ID,
			Front:     card.Front,
			Back:      card.Back,
			CreatedAt: card.CreatedAt,
		}
	}

	response.JSON(w, http.StatusOK, detailResponse{
		SummaryID: sum.ID,
		Title:     sum.Title,
		FileName:  sum.FileName,
		CardCount: len(out),
		Cards:     out,
	})
}
