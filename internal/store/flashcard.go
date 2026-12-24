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

type FlashcardListItem struct {
	SummaryID int64
	Title     string
	FileName  string
	CardCount int
	CreatedAt time.Time
}

type FlashcardStore struct {
	pool *pgxpool.Pool
}

func NewFlashcardStore(pool *pgxpool.Pool) *FlashcardStore {
	return &FlashcardStore{pool: pool}
}

func (s *FlashcardStore) ListGroupsByUser(ctx context.Context, userID int64, limit, offset int) ([]FlashcardListItem, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT f.summary_id, s.title, s.file_name, COUNT(*), MAX(f.created_at)
		FROM flashcards f
		JOIN summaries s ON s.id = f.summary_id
		WHERE f.user_id = $1
		GROUP BY f.summary_id, s.title, s.file_name
		ORDER BY MAX(f.created_at) DESC, f.summary_id DESC
		LIMIT $2 OFFSET $3
	`, userID, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("list flashcard groups for user: %w", err)
	}
	defer rows.Close()

	items := make([]FlashcardListItem, 0)
	for rows.Next() {
		var item FlashcardListItem
		var count int64
		if err := rows.Scan(&item.SummaryID, &item.Title, &item.FileName, &count, &item.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan flashcard group: %w", err)
		}
		item.CardCount = int(count)
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list flashcard groups for user: %w", err)
	}
	return items, nil
}

func (s *FlashcardStore) ListBySummaryAndUser(ctx context.Context, userID, summaryID int64) ([]Flashcard, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, user_id, summary_id, provider, front, back, created_at
		FROM flashcards
		WHERE user_id = $1 AND summary_id = $2
		ORDER BY id ASC
	`, userID, summaryID)
	if err != nil {
		return nil, fmt.Errorf("list flashcards for summary: %w", err)
	}
	defer rows.Close()

	cards := make([]Flashcard, 0)
	for rows.Next() {
		var card Flashcard
		if err := rows.Scan(
			&card.ID, &card.UserID, &card.SummaryID, &card.Provider,
			&card.Front, &card.Back, &card.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan flashcard: %w", err)
		}
		cards = append(cards, card)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list flashcards for summary: %w", err)
	}
	return cards, nil
}

func (s *FlashcardStore) ExistsBySummaryAndUser(ctx context.Context, userID, summaryID int64) (bool, error) {
	var exists bool
	err := s.pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM flashcards WHERE user_id = $1 AND summary_id = $2
		)
	`, userID, summaryID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check flashcards for summary: %w", err)
	}
	return exists, nil
}

func (s *FlashcardStore) DeleteBySummaryAndUser(ctx context.Context, userID, summaryID int64) (int64, error) {
	tag, err := s.pool.Exec(ctx, `
		DELETE FROM flashcards
		WHERE user_id = $1 AND summary_id = $2
	`, userID, summaryID)
	if err != nil {
		return 0, fmt.Errorf("delete flashcards for summary: %w", err)
	}
	return tag.RowsAffected(), nil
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
