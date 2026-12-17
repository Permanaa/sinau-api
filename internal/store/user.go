package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrUserNotFound = errors.New("user not found")

type User struct {
	ID        int64
	GoogleID  string
	Email     string
	Name      string
	Picture   string
	CreatedAt time.Time
	UpdatedAt time.Time
}

type UserStore struct {
	pool *pgxpool.Pool
}

func NewUserStore(pool *pgxpool.Pool) *UserStore {
	return &UserStore{pool: pool}
}

func (s *UserStore) FindByGoogleID(ctx context.Context, googleID string) (*User, error) {
	var u User
	err := s.pool.QueryRow(ctx, `
		SELECT id, google_id, email, name, picture, created_at, updated_at
		FROM users
		WHERE google_id = $1
	`, googleID).Scan(
		&u.ID, &u.GoogleID, &u.Email, &u.Name, &u.Picture, &u.CreatedAt, &u.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrUserNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find user by google id: %w", err)
	}
	return &u, nil
}

func (s *UserStore) Create(ctx context.Context, googleID, email, name, picture string) (*User, error) {
	var u User
	err := s.pool.QueryRow(ctx, `
		INSERT INTO users (google_id, email, name, picture)
		VALUES ($1, $2, $3, $4)
		RETURNING id, google_id, email, name, picture, created_at, updated_at
	`, googleID, email, name, picture).Scan(
		&u.ID, &u.GoogleID, &u.Email, &u.Name, &u.Picture, &u.CreatedAt, &u.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("create user: %w", err)
	}
	return &u, nil
}

func (s *UserStore) UpdateProfile(ctx context.Context, id int64, email, name, picture string) (*User, error) {
	var u User
	err := s.pool.QueryRow(ctx, `
		UPDATE users
		SET email = $2, name = $3, picture = $4, updated_at = now()
		WHERE id = $1
		RETURNING id, google_id, email, name, picture, created_at, updated_at
	`, id, email, name, picture).Scan(
		&u.ID, &u.GoogleID, &u.Email, &u.Name, &u.Picture, &u.CreatedAt, &u.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("update user profile: %w", err)
	}
	return &u, nil
}
