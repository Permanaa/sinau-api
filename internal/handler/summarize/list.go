package summarize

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

type summaryListItem struct {
	ID        int64     `json:"id"`
	Provider  string    `json:"provider"`
	Title     string    `json:"title"`
	FileName  string    `json:"file_name"`
	PageCount int       `json:"page_count"`
	CreatedAt time.Time `json:"created_at"`
}

func (s *Summarize) List(w http.ResponseWriter, r *http.Request) {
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

	items, err := s.stores.Summaries.ListByUser(r.Context(), user.ID, limit, offset)
	if err != nil {
		log.Printf("summarize: list failed for user %d: %v", user.ID, err)
		response.Error(w, http.StatusInternalServerError, "Failed to load summaries")
		return
	}

	out := make([]summaryListItem, len(items))
	for i, item := range items {
		out[i] = summaryListItem{
			ID:        item.ID,
			Provider:  item.Provider,
			Title:     item.Title,
			FileName:  item.FileName,
			PageCount: item.PageCount,
			CreatedAt: item.CreatedAt,
		}
	}

	response.JSON(w, http.StatusOK, map[string]any{
		"limit":     limit,
		"offset":    offset,
		"count":     len(out),
		"summaries": out,
	})
}
