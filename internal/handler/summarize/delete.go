package summarize

import (
	"errors"
	"log"
	"net/http"
	"strconv"

	"github.com/permanaa/sinau-api/internal/auth"
	"github.com/permanaa/sinau-api/internal/store"
	"github.com/permanaa/sinau-api/internal/transport/response"
)

func (s *Summarize) Delete(w http.ResponseWriter, r *http.Request) {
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

	err = s.stores.Summaries.DeleteByIDAndUser(r.Context(), user.ID, id)
	if errors.Is(err, store.ErrSummaryNotFound) {
		response.Error(w, http.StatusNotFound, "Summary not found")
		return
	}
	if err != nil {
		log.Printf("summarize: delete summary %d failed: %v", id, err)
		response.Error(w, http.StatusInternalServerError, "Failed to delete summary")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
