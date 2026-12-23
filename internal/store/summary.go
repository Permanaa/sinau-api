package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrSummaryNotFound = errors.New("summary not found")

type Summary struct {
	ID        int64
	UserID    int64
	Title     string
	FileName  string
	PageCount int
	FileHash  string
	Provider  string
	Content   []byte
	CreatedAt time.Time
}

type SummaryStore struct {
	pool *pgxpool.Pool
}

func NewSummaryStore(pool *pgxpool.Pool) *SummaryStore {
	return &SummaryStore{pool: pool}
}

type SummaryListItem struct {
	ID        int64
	Provider  string
	Title     string
	FileName  string
	PageCount int
	CreatedAt time.Time
}

func (s *SummaryStore) ListByUser(ctx context.Context, userID int64, limit, offset int) ([]SummaryListItem, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, provider, title, file_name, page_count, created_at
		FROM summaries
		WHERE user_id = $1
		ORDER BY created_at DESC, id DESC
		LIMIT $2 OFFSET $3
	`, userID, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("list summaries for user: %w", err)
	}
	defer rows.Close()

	items := make([]SummaryListItem, 0)
	for rows.Next() {
		var item SummaryListItem
		if err := rows.Scan(&item.ID, &item.Provider, &item.Title, &item.FileName, &item.PageCount, &item.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan summary: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list summaries for user: %w", err)
	}
	return items, nil
}

func (s *SummaryStore) DeleteByIDAndUser(ctx context.Context, userID, id int64) error {
	tag, err := s.pool.Exec(ctx, `
		DELETE FROM summaries
		WHERE id = $1 AND user_id = $2
	`, id, userID)
	if err != nil {
		return fmt.Errorf("delete summary by id and user: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrSummaryNotFound
	}
	return nil
}

func (s *SummaryStore) FindByIDAndUser(ctx context.Context, userID, id int64) (*Summary, error) {
	var sum Summary
	err := s.pool.QueryRow(ctx, `
		SELECT id, user_id, title, file_name, page_count, file_hash, provider, content, created_at
		FROM summaries
		WHERE id = $1 AND user_id = $2
	`, id, userID).Scan(
		&sum.ID, &sum.UserID, &sum.Title, &sum.FileName, &sum.PageCount,
		&sum.FileHash, &sum.Provider, &sum.Content, &sum.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrSummaryNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find summary by id and user: %w", err)
	}
	return &sum, nil
}

func (s *SummaryStore) FindByUserAndHash(ctx context.Context, userID int64, fileHash string) (*Summary, error) {
	var sum Summary
	err := s.pool.QueryRow(ctx, `
		SELECT id, user_id, title, file_name, page_count, file_hash, provider, content, created_at
		FROM summaries
		WHERE user_id = $1 AND file_hash = $2
	`, userID, fileHash).Scan(
		&sum.ID, &sum.UserID, &sum.Title, &sum.FileName, &sum.PageCount,
		&sum.FileHash, &sum.Provider, &sum.Content, &sum.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrSummaryNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find summary by user and hash: %w", err)
	}
	return &sum, nil
}

func (s *SummaryStore) Create(ctx context.Context, sum *Summary) (*Summary, error) {
	var out Summary
	err := s.pool.QueryRow(ctx, `
		INSERT INTO summaries (user_id, title, file_name, page_count, file_hash, provider, content)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, user_id, title, file_name, page_count, file_hash, provider, content, created_at
	`, sum.UserID, sum.Title, sum.FileName, sum.PageCount, sum.FileHash, sum.Provider, sum.Content).Scan(
		&out.ID, &out.UserID, &out.Title, &out.FileName, &out.PageCount,
		&out.FileHash, &out.Provider, &out.Content, &out.CreatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("create summary: %w", err)
	}
	return &out, nil
}

func (s *SummaryStore) TrimForUser(ctx context.Context, userID int64, keep int) (int64, error) {
	if keep < 0 {
		keep = 0
	}
	tag, err := s.pool.Exec(ctx, `
		DELETE FROM summaries
		WHERE user_id = $1
		  AND id NOT IN (
			SELECT id FROM summaries
			WHERE user_id = $1
			ORDER BY created_at DESC, id DESC
			LIMIT $2
		  )
	`, userID, keep)
	if err != nil {
		return 0, fmt.Errorf("trim summaries for user: %w", err)
	}
	return tag.RowsAffected(), nil
}
