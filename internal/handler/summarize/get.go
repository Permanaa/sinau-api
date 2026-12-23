package summarize

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/permanaa/sinau-api/internal/auth"
	"github.com/permanaa/sinau-api/internal/store"
	"github.com/permanaa/sinau-api/internal/transport/response"
)

type summaryResponse struct {
	ID        int64           `json:"id"`
	Provider  string          `json:"provider"`
	Title     string          `json:"title"`
	FileName  string          `json:"file_name"`
	PageCount int             `json:"page_count"`
	CreatedAt time.Time       `json:"created_at"`
	Summary   json.RawMessage `json:"summary"`
}

func (s *Summarize) Get(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		response.Error(w, http.StatusBadRequest, "Invalid summary id")
		return
	}

	cookie, err := r.Cookie("access_token")
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	claims, err := auth.ParseToken(s.cfg.JWTSecret, cookie.Value)
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "Invalid token")
		return
	}

	user, err := s.stores.Users.FindByGoogleID(r.Context(), claims.GoogleID)
	if err != nil {
		if errors.Is(err, store.ErrUserNotFound) {
			response.Error(w, http.StatusUnauthorized, "User not found")
			return
		}
		log.Printf("summarize: find user failed: %v", err)
		response.Error(w, http.StatusInternalServerError, "Failed to load user")
		return
	}

	sum, err := s.stores.Summaries.FindByIDAndUser(r.Context(), user.ID, id)
	if errors.Is(err, store.ErrSummaryNotFound) {
		response.Error(w, http.StatusNotFound, "Summary not found")
		return
	}
	if err != nil {
		log.Printf("summarize: find summary %d failed: %v", id, err)
		response.Error(w, http.StatusInternalServerError, "Failed to load summary")
		return
	}

	response.JSON(w, http.StatusOK, summaryResponse{
		ID:        sum.ID,
		Provider:  sum.Provider,
		Title:     sum.Title,
		FileName:  sum.FileName,
		PageCount: sum.PageCount,
		CreatedAt: sum.CreatedAt,
		Summary:   json.RawMessage(sum.Content),
	})
}
