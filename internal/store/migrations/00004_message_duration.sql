-- +goose Up
ALTER TABLE messages ADD COLUMN duration_ms INTEGER NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE messages DROP COLUMN duration_ms;
