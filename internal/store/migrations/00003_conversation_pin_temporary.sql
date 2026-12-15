-- +goose Up
ALTER TABLE conversations ADD COLUMN pinned_at INTEGER;
ALTER TABLE conversations ADD COLUMN temporary INTEGER NOT NULL DEFAULT 0;
CREATE INDEX idx_conversations_pinned ON conversations(pinned_at DESC) WHERE pinned_at IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS idx_conversations_pinned;
ALTER TABLE conversations DROP COLUMN temporary;
ALTER TABLE conversations DROP COLUMN pinned_at;
