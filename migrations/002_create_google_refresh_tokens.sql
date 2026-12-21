-- +goose Up
CREATE TABLE google_refresh_tokens (
    user_id                 BIGINT      PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    refresh_token_encrypted TEXT        NOT NULL,
    created_at              TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE google_refresh_tokens;
