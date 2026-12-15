-- +goose Up
ALTER TABLE mcp_servers ADD COLUMN auto_approve INTEGER NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE mcp_servers DROP COLUMN auto_approve;
