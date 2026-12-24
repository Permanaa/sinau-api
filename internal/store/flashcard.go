package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Flashcard struct {
	ID        int64
	UserID    int64
	SummaryID int64
	Provider  string
	Front     string
	Back      string
	CreatedAt time.Time
}

type FlashcardStore struct {
	pool *pgxpool.Pool
}

func NewFlashcardStore(pool *pgxpool.Pool) *FlashcardStore {
	return &FlashcardStore{pool: pool}
}

func (s *FlashcardStore) CreateMany(ctx context.Context, userID, summaryID int64, provider string, cards []Flashcard) ([]Flashcard, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin flashcard transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	out := make([]Flashcard, 0, len(cards))
	for _, card := range cards {
		var saved Flashcard
		err := tx.QueryRow(ctx, `
			INSERT INTO flashcards (user_id, summary_id, provider, front, back)
			VALUES ($1, $2, $3, $4, $5)
			RETURNING id, user_id, summary_id, provider, front, back, created_at
		`, userID, summaryID, provider, card.Front, card.Back).Scan(
			&saved.ID, &saved.UserID, &saved.SummaryID, &saved.Provider,
			&saved.Front, &saved.Back, &saved.CreatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("insert flashcard: %w", err)
		}
		out = append(out, saved)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit flashcards: %w", err)
	}

	return out, nil
}
