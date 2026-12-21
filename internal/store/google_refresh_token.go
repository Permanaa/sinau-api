package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/permanaa/sinau-api/internal/auth"
)

var ErrRefreshTokenNotFound = errors.New("refresh token not found")

type GoogleRefreshTokenStore struct {
	pool   *pgxpool.Pool
	cipher *auth.Cipher
}

func NewGoogleRefreshTokenStore(pool *pgxpool.Pool, cipher *auth.Cipher) *GoogleRefreshTokenStore {
	return &GoogleRefreshTokenStore{pool: pool, cipher: cipher}
}

// Upsert stores the encrypted refresh token for a user.
func (s *GoogleRefreshTokenStore) Upsert(ctx context.Context, userID int64, refreshToken string) error {
	encrypted, err := s.cipher.Encrypt(refreshToken)
	if err != nil {
		return fmt.Errorf("encrypt refresh token: %w", err)
	}

	_, err = s.pool.Exec(ctx, `
		INSERT INTO google_refresh_tokens (user_id, refresh_token_encrypted)
		VALUES ($1, $2)
		ON CONFLICT (user_id) DO UPDATE
		SET refresh_token_encrypted = EXCLUDED.refresh_token_encrypted,
		    updated_at = now()
	`, userID, encrypted)
	if err != nil {
		return fmt.Errorf("upsert refresh token: %w", err)
	}

	return nil
}

// FindByGoogleID returns the decrypted refresh token for a Google user.
func (s *GoogleRefreshTokenStore) FindByGoogleID(ctx context.Context, googleID string) (string, error) {
	var encrypted string
	err := s.pool.QueryRow(ctx, `
		SELECT t.refresh_token_encrypted
		FROM google_refresh_tokens t
		JOIN users u ON u.id = t.user_id
		WHERE u.google_id = $1
	`, googleID).Scan(&encrypted)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrRefreshTokenNotFound
	}
	if err != nil {
		return "", fmt.Errorf("find refresh token: %w", err)
	}

	token, err := s.cipher.Decrypt(encrypted)
	if err != nil {
		return "", fmt.Errorf("decrypt refresh token: %w", err)
	}

	return token, nil
}

func (s *GoogleRefreshTokenStore) DeleteByGoogleID(ctx context.Context, googleID string) error {
	_, err := s.pool.Exec(ctx, `
		DELETE FROM google_refresh_tokens t
		USING users u
		WHERE u.id = t.user_id AND u.google_id = $1
	`, googleID)
	if err != nil {
		return fmt.Errorf("delete refresh token: %w", err)
	}

	return nil
}
