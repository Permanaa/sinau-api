-- +goose Up
CREATE TABLE flashcards (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id    BIGINT      NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    summary_id BIGINT      NOT NULL REFERENCES summaries(id) ON DELETE CASCADE,
    provider   TEXT        NOT NULL DEFAULT '',
    front      TEXT        NOT NULL,
    back       TEXT        NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_flashcards_user_created ON flashcards(user_id, created_at DESC);
CREATE INDEX idx_flashcards_summary ON flashcards(summary_id);

-- +goose Down
DROP TABLE flashcards;
