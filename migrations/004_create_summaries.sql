-- +goose Up
CREATE TABLE summaries (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id    BIGINT      NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title      TEXT        NOT NULL DEFAULT '',
    file_name  TEXT        NOT NULL DEFAULT '',
    page_count INTEGER     NOT NULL DEFAULT 0,
    file_hash  TEXT        NOT NULL,
    provider   TEXT        NOT NULL DEFAULT '',
    content    JSONB       NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (user_id, file_hash)
);

CREATE INDEX idx_summaries_user_created ON summaries(user_id, created_at DESC);

-- +goose Down
DROP TABLE summaries;
