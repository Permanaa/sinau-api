package flashcard

import (
	"errors"
	"log"
	"net/http"
	"strconv"

	"github.com/permanaa/sinau-api/internal/auth"
	"github.com/permanaa/sinau-api/internal/store"
	"github.com/permanaa/sinau-api/internal/transport/response"
)

type deleteResponse struct {
	SummaryID int64 `json:"summary_id"`
	Deleted   int64 `json:"deleted"`
}

func (f *Flashcard) Delete(w http.ResponseWriter, r *http.Request) {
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

	_, err = f.stores.Summaries.FindByIDAndUser(r.Context(), user.ID, summaryID)
	if errors.Is(err, store.ErrSummaryNotFound) {
		response.Error(w, http.StatusNotFound, "Summary not found")
		return
	}
	if err != nil {
		log.Printf("flashcard: find summary %d failed: %v", summaryID, err)
		response.Error(w, http.StatusInternalServerError, "Failed to load summary")
		return
	}

	deleted, err := f.stores.Flashcards.DeleteBySummaryAndUser(r.Context(), user.ID, summaryID)
	if err != nil {
		log.Printf("flashcard: delete cards for summary %d failed: %v", summaryID, err)
		response.Error(w, http.StatusInternalServerError, "Failed to delete flashcards")
		return
	}
	if deleted == 0 {
		response.Error(w, http.StatusNotFound, "Flashcards not found")
		return
	}

	response.JSON(w, http.StatusOK, deleteResponse{
		SummaryID: summaryID,
		Deleted:   deleted,
	})
}
