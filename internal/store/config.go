package store

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/IMCurie/ai-chatbot/internal/domain"
)

const (
	appSettingsKey      = "app"
	encryptedBlobPrefix = "encrypted:"
)

func (s *Store) SaveProvider(ctx context.Context, cfg domain.ProviderConfig) error {
	if err := cfg.ID.Validate(); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	if !cfg.Kind.Valid() {
		return fmt.Errorf("%w: invalid provider kind %q", ErrInvalidInput, cfg.Kind)
	}
	if strings.TrimSpace(cfg.Name) == "" {
		return fmt.Errorf("%w: provider name is required", ErrInvalidInput)
	}

	headers := cfg.Headers
	if headers == nil {
		headers = map[string]string{}
	}
	headersJSON, err := json.Marshal(headers)
	if err != nil {
		return fmt.Errorf("store: marshal provider headers: %w", err)
	}

	return s.withWriteTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(
			ctx,
			`INSERT INTO providers (id, kind, name, base_url, headers)
			 VALUES (?, ?, ?, ?, ?)
			 ON CONFLICT(id) DO UPDATE SET
			   kind = excluded.kind,
			   name = excluded.name,
			   base_url = excluded.base_url,
			   headers = excluded.headers`,
			string(cfg.ID),
			string(cfg.Kind),
			cfg.Name,
			cfg.BaseURL,
			string(headersJSON),
		); err != nil {
			return fmt.Errorf("store: save provider: %w", err)
		}
		return nil
	})
}

func (s *Store) GetProvider(ctx context.Context, id domain.ProviderID) (domain.ProviderConfig, error) {
	if err := id.Validate(); err != nil {
		return domain.ProviderConfig{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	row := s.db.QueryRowContext(
		ctx,
		`SELECT id, kind, name, base_url, headers FROM providers WHERE id = ?`,
		string(id),
	)
	cfg, err := scanProvider(row)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ProviderConfig{}, ErrNotFound
	}
	if err != nil {
		return domain.ProviderConfig{}, fmt.Errorf("store: get provider: %w", err)
	}
	return cfg, nil
}

func (s *Store) ListProviders(ctx context.Context) ([]domain.ProviderConfig, error) {
	rows, err := s.db.QueryContext(
		ctx,
		`SELECT id, kind, name, base_url, headers FROM providers ORDER BY id ASC`,
	)
	if err != nil {
		return nil, fmt.Errorf("store: list providers: %w", err)
	}
	defer rows.Close()

	var items []domain.ProviderConfig
	for rows.Next() {
		cfg, scanErr := scanProvider(rows)
		if scanErr != nil {
			return nil, fmt.Errorf("store: scan provider: %w", scanErr)
		}
		items = append(items, cfg)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate providers: %w", err)
	}
	return items, nil
}

func (s *Store) DeleteProvider(ctx context.Context, id domain.ProviderID) error {
	if err := id.Validate(); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	return s.withWriteTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM providers WHERE id = ?`, string(id)); err != nil {
			return fmt.Errorf("store: delete provider: %w", err)
		}
		return nil
	})
}

func (s *Store) UpsertModels(ctx context.Context, providerID domain.ProviderID, models []domain.ModelInfo) error {
	if err := providerID.Validate(); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	for i, m := range models {
		if m.Ref.Provider != "" && m.Ref.Provider != providerID {
			return fmt.Errorf("%w: models[%d] provider %q does not match %q", ErrInvalidInput, i, m.Ref.Provider, providerID)
		}
		if strings.TrimSpace(m.Ref.Model) == "" {
			return fmt.Errorf("%w: models[%d] missing model id", ErrInvalidInput, i)
		}
	}

	return s.withWriteTx(ctx, func(tx *sql.Tx) error {
		var exists string
		err := tx.QueryRowContext(ctx, `SELECT id FROM providers WHERE id = ?`, string(providerID)).Scan(&exists)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("store: verify provider for models: %w", err)
		}

		for _, m := range models {
			capsJSON, err := json.Marshal(m.Caps)
			if err != nil {
				return fmt.Errorf("store: marshal model caps: %w", err)
			}
			displayName := m.DisplayName
			if displayName == "" {
				displayName = m.Ref.Model
			}
			if _, err := tx.ExecContext(
				ctx,
				`INSERT INTO models (provider_id, model, display_name, context_window, caps, enabled)
				 VALUES (?, ?, ?, ?, ?, ?)
				 ON CONFLICT(provider_id, model) DO UPDATE SET
				   display_name = excluded.display_name,
				   context_window = excluded.context_window,
				   caps = excluded.caps,
				   enabled = excluded.enabled`,
				string(providerID),
				m.Ref.Model,
				displayName,
				m.ContextWindow,
				string(capsJSON),
				boolToInt(m.Enabled),
			); err != nil {
				return fmt.Errorf("store: upsert model %q: %w", m.Ref.Model, err)
			}
		}
		return nil
	})
}

func (s *Store) ListModels(ctx context.Context, providerID domain.ProviderID) ([]domain.ModelInfo, error) {
	var (
		rows *sql.Rows
		err  error
	)
	if providerID == "" {
		rows, err = s.db.QueryContext(
			ctx,
			`SELECT provider_id, model, display_name, context_window, caps, enabled
			 FROM models
			 ORDER BY provider_id ASC, model ASC`,
		)
	} else {
		if err := providerID.Validate(); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalidInput, err)
		}
		rows, err = s.db.QueryContext(
			ctx,
			`SELECT provider_id, model, display_name, context_window, caps, enabled
			 FROM models
			 WHERE provider_id = ?
			 ORDER BY model ASC`,
			string(providerID),
		)
	}
	if err != nil {
		return nil, fmt.Errorf("store: list models: %w", err)
	}
	defer rows.Close()

	var items []domain.ModelInfo
	for rows.Next() {
		var (
			pid           string
			model         string
			displayName   string
			contextWindow int
			capsRaw       string
			enabled       int
		)
		if err := rows.Scan(&pid, &model, &displayName, &contextWindow, &capsRaw, &enabled); err != nil {
			return nil, fmt.Errorf("store: scan model: %w", err)
		}
		var caps domain.ModelCaps
		if err := json.Unmarshal([]byte(capsRaw), &caps); err != nil {
			return nil, fmt.Errorf("store: decode model caps: %w", err)
		}
		items = append(items, domain.ModelInfo{
			Ref: domain.ModelRef{
				Provider: domain.ProviderID(pid),
				Model:    model,
			},
			DisplayName:   displayName,
			ContextWindow: contextWindow,
			Caps:          caps,
			Enabled:       enabled != 0,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate models: %w", err)
	}
	return items, nil
}

// MarkModelReasoning records that a model thinks, having seen it do so. It
// reports whether that is news; a model the store does not know is ignored.
func (s *Store) MarkModelReasoning(ctx context.Context, ref domain.ModelRef) (bool, error) {
	if err := ref.Provider.Validate(); err != nil {
		return false, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	changed := false
	err := s.withWriteTx(ctx, func(tx *sql.Tx) error {
		var capsRaw string
		err := tx.QueryRowContext(ctx, `SELECT caps FROM models WHERE provider_id = ? AND model = ?`, string(ref.Provider), ref.Model).Scan(&capsRaw)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("store: read model caps: %w", err)
		}
		var caps domain.ModelCaps
		if err := json.Unmarshal([]byte(capsRaw), &caps); err != nil {
			return fmt.Errorf("store: decode model caps: %w", err)
		}
		if caps.Reasoning {
			return nil
		}
		caps.Reasoning = true
		raw, err := json.Marshal(caps)
		if err != nil {
			return fmt.Errorf("store: marshal model caps: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE models SET caps = ? WHERE provider_id = ? AND model = ?`, string(raw), string(ref.Provider), ref.Model); err != nil {
			return fmt.Errorf("store: mark model reasoning: %w", err)
		}
		changed = true
		return nil
	})
	return changed, err
}

func (s *Store) SetModelEnabled(ctx context.Context, ref domain.ModelRef, enabled bool) error {
	if err := ref.Provider.Validate(); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	if strings.TrimSpace(ref.Model) == "" {
		return fmt.Errorf("%w: empty model id", ErrInvalidInput)
	}
	return s.withWriteTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(
			ctx,
			`UPDATE models SET enabled = ? WHERE provider_id = ? AND model = ?`,
			boolToInt(enabled),
			string(ref.Provider),
			ref.Model,
		)
		if err != nil {
			return fmt.Errorf("store: set model enabled: %w", err)
		}
		return requireRowsAffected(res)
	})
}

// SetModelsEnabled flips the enabled flag of many models of one provider in a
// single transaction. Unknown model IDs are ignored.
func (s *Store) SetModelsEnabled(ctx context.Context, providerID domain.ProviderID, modelIDs []string, enabled bool) error {
	if err := providerID.Validate(); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	return s.withWriteTx(ctx, func(tx *sql.Tx) error {
		stmt, err := tx.PrepareContext(ctx, `UPDATE models SET enabled = ? WHERE provider_id = ? AND model = ?`)
		if err != nil {
			return fmt.Errorf("store: prepare set models enabled: %w", err)
		}
		defer stmt.Close()
		for _, id := range modelIDs {
			if strings.TrimSpace(id) == "" {
				continue
			}
			if _, err := stmt.ExecContext(ctx, boolToInt(enabled), string(providerID), id); err != nil {
				return fmt.Errorf("store: set models enabled: %w", err)
			}
		}
		return nil
	})
}

func (s *Store) SaveMCPServer(ctx context.Context, srv domain.MCPServer) error {
	if err := srv.ID.Validate(); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	if strings.TrimSpace(srv.Name) == "" {
		return fmt.Errorf("%w: mcp server name is required", ErrInvalidInput)
	}
	transportJSON, err := domain.MarshalMCPTransport(srv.Transport)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}

	return s.withWriteTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(
			ctx,
			`INSERT INTO mcp_servers (id, name, enabled, transport, auto_approve)
			 VALUES (?, ?, ?, ?, ?)
			 ON CONFLICT(id) DO UPDATE SET
			   name = excluded.name,
			   enabled = excluded.enabled,
			   transport = excluded.transport,
			   auto_approve = excluded.auto_approve`,
			string(srv.ID),
			srv.Name,
			boolToInt(srv.Enabled),
			string(transportJSON),
			boolToInt(srv.AutoApprove),
		); err != nil {
			return fmt.Errorf("store: save mcp server: %w", err)
		}
		return nil
	})
}

func (s *Store) GetMCPServer(ctx context.Context, id domain.ServerID) (domain.MCPServer, error) {
	if err := id.Validate(); err != nil {
		return domain.MCPServer{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	row := s.db.QueryRowContext(
		ctx,
		`SELECT id, name, enabled, transport, auto_approve FROM mcp_servers WHERE id = ?`,
		string(id),
	)
	srv, err := scanMCPServer(row)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.MCPServer{}, ErrNotFound
	}
	if err != nil {
		return domain.MCPServer{}, fmt.Errorf("store: get mcp server: %w", err)
	}
	return srv, nil
}

func (s *Store) ListMCPServers(ctx context.Context) ([]domain.MCPServer, error) {
	rows, err := s.db.QueryContext(
		ctx,
		`SELECT id, name, enabled, transport, auto_approve FROM mcp_servers ORDER BY id ASC`,
	)
	if err != nil {
		return nil, fmt.Errorf("store: list mcp servers: %w", err)
	}
	defer rows.Close()

	var items []domain.MCPServer
	for rows.Next() {
		srv, scanErr := scanMCPServer(rows)
		if scanErr != nil {
			return nil, fmt.Errorf("store: scan mcp server: %w", scanErr)
		}
		items = append(items, srv)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate mcp servers: %w", err)
	}
	return items, nil
}

func (s *Store) DeleteMCPServer(ctx context.Context, id domain.ServerID) error {
	if err := id.Validate(); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	return s.withWriteTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM mcp_servers WHERE id = ?`, string(id)); err != nil {
			return fmt.Errorf("store: delete mcp server: %w", err)
		}
		return nil
	})
}

func (s *Store) GetToolPolicy(ctx context.Context, tool string) (domain.ToolPolicy, error) {
	if strings.TrimSpace(tool) == "" {
		return domain.ToolPolicy{}, fmt.Errorf("%w: empty tool name", ErrInvalidInput)
	}
	var (
		name string
		mode string
	)
	err := s.db.QueryRowContext(
		ctx,
		`SELECT tool, mode FROM tool_policies WHERE tool = ?`,
		tool,
	).Scan(&name, &mode)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ToolPolicy{}, ErrNotFound
	}
	if err != nil {
		return domain.ToolPolicy{}, fmt.Errorf("store: get tool policy: %w", err)
	}
	return domain.ToolPolicy{Tool: name, Mode: domain.ApprovalMode(mode)}, nil
}

func (s *Store) ListToolPolicies(ctx context.Context) ([]domain.ToolPolicy, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT tool, mode FROM tool_policies ORDER BY tool ASC`)
	if err != nil {
		return nil, fmt.Errorf("store: list tool policies: %w", err)
	}
	defer rows.Close()

	var items []domain.ToolPolicy
	for rows.Next() {
		var (
			name string
			mode string
		)
		if err := rows.Scan(&name, &mode); err != nil {
			return nil, fmt.Errorf("store: scan tool policy: %w", err)
		}
		items = append(items, domain.ToolPolicy{Tool: name, Mode: domain.ApprovalMode(mode)})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate tool policies: %w", err)
	}
	return items, nil
}

func (s *Store) SetToolPolicy(ctx context.Context, policy domain.ToolPolicy) error {
	if strings.TrimSpace(policy.Tool) == "" {
		return fmt.Errorf("%w: empty tool name", ErrInvalidInput)
	}
	if !policy.Mode.Valid() {
		return fmt.Errorf("%w: invalid approval mode %q", ErrInvalidInput, policy.Mode)
	}
	return s.withWriteTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(
			ctx,
			`INSERT INTO tool_policies (tool, mode)
			 VALUES (?, ?)
			 ON CONFLICT(tool) DO UPDATE SET mode = excluded.mode`,
			policy.Tool,
			string(policy.Mode),
		); err != nil {
			return fmt.Errorf("store: set tool policy: %w", err)
		}
		return nil
	})
}

func (s *Store) DeleteToolPolicy(ctx context.Context, tool string) error {
	if strings.TrimSpace(tool) == "" {
		return fmt.Errorf("%w: empty tool name", ErrInvalidInput)
	}
	return s.withWriteTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM tool_policies WHERE tool = ?`, tool); err != nil {
			return fmt.Errorf("store: delete tool policy: %w", err)
		}
		return nil
	})
}

func (s *Store) GetSkillStates(ctx context.Context) (map[string]bool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT dir, enabled FROM skill_states ORDER BY dir ASC`)
	if err != nil {
		return nil, fmt.Errorf("store: get skill states: %w", err)
	}
	defer rows.Close()

	states := make(map[string]bool)
	for rows.Next() {
		var (
			dir     string
			enabled int
		)
		if err := rows.Scan(&dir, &enabled); err != nil {
			return nil, fmt.Errorf("store: scan skill state: %w", err)
		}
		states[dir] = enabled != 0
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate skill states: %w", err)
	}
	return states, nil
}

func (s *Store) SetSkillState(ctx context.Context, dir string, enabled bool) error {
	if strings.TrimSpace(dir) == "" {
		return fmt.Errorf("%w: empty skill dir", ErrInvalidInput)
	}
	return s.withWriteTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(
			ctx,
			`INSERT INTO skill_states (dir, enabled)
			 VALUES (?, ?)
			 ON CONFLICT(dir) DO UPDATE SET enabled = excluded.enabled`,
			dir,
			boolToInt(enabled),
		); err != nil {
			return fmt.Errorf("store: set skill state: %w", err)
		}
		return nil
	})
}

func (s *Store) GetSetting(ctx context.Context, key string) (json.RawMessage, error) {
	if strings.TrimSpace(key) == "" {
		return nil, fmt.Errorf("%w: empty setting key", ErrInvalidInput)
	}
	var val string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, key).Scan(&val)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("store: get setting %q: %w", key, err)
	}
	return json.RawMessage(val), nil
}

func (s *Store) SetSetting(ctx context.Context, key string, rawJSON json.RawMessage) error {
	if strings.TrimSpace(key) == "" {
		return fmt.Errorf("%w: empty setting key", ErrInvalidInput)
	}
	if !json.Valid(rawJSON) {
		return fmt.Errorf("%w: setting value must be valid JSON", ErrInvalidInput)
	}
	return s.withWriteTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(
			ctx,
			`INSERT INTO settings (key, value)
			 VALUES (?, ?)
			 ON CONFLICT(key) DO UPDATE SET value = excluded.value`,
			key,
			string(rawJSON),
		); err != nil {
			return fmt.Errorf("store: set setting %q: %w", key, err)
		}
		return nil
	})
}

func (s *Store) DeleteSetting(ctx context.Context, key string) error {
	if strings.TrimSpace(key) == "" {
		return fmt.Errorf("%w: empty setting key", ErrInvalidInput)
	}
	return s.withWriteTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM settings WHERE key = ?`, key); err != nil {
			return fmt.Errorf("store: delete setting %q: %w", key, err)
		}
		return nil
	})
}

func (s *Store) GetAppSettings(ctx context.Context) (domain.AppSettings, error) {
	cfg := domain.DefaultAppSettings()
	raw, err := s.GetSetting(ctx, appSettingsKey)
	if errors.Is(err, ErrNotFound) {
		return cfg, nil
	}
	if err != nil {
		return domain.AppSettings{}, err
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return domain.AppSettings{}, fmt.Errorf("store: decode app settings: %w", err)
	}
	return cfg, nil
}

func (s *Store) SaveAppSettings(ctx context.Context, cfg domain.AppSettings) error {
	raw, err := json.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("store: encode app settings: %w", err)
	}
	return s.SetSetting(ctx, appSettingsKey, raw)
}

type encryptedEnvelope struct {
	Version    int    `json:"v"`
	Nonce      string `json:"nonce"`
	Ciphertext string `json:"ciphertext"`
}

func (s *Store) SetEncryptedBlob(ctx context.Context, key string, masterKey []byte, plaintext []byte) error {
	if strings.TrimSpace(key) == "" {
		return fmt.Errorf("%w: empty blob key", ErrInvalidInput)
	}
	aead, err := newAESGCM(masterKey)
	if err != nil {
		return err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return fmt.Errorf("store: generate nonce: %w", err)
	}
	sealed := aead.Seal(nil, nonce, plaintext, []byte(key))
	raw, err := json.Marshal(encryptedEnvelope{
		Version:    1,
		Nonce:      base64.StdEncoding.EncodeToString(nonce),
		Ciphertext: base64.StdEncoding.EncodeToString(sealed),
	})
	if err != nil {
		return fmt.Errorf("store: marshal encrypted blob: %w", err)
	}
	return s.SetSetting(ctx, encryptedBlobPrefix+key, raw)
}

func (s *Store) GetEncryptedBlob(ctx context.Context, key string, masterKey []byte) ([]byte, error) {
	if strings.TrimSpace(key) == "" {
		return nil, fmt.Errorf("%w: empty blob key", ErrInvalidInput)
	}
	aead, err := newAESGCM(masterKey)
	if err != nil {
		return nil, err
	}
	raw, err := s.GetSetting(ctx, encryptedBlobPrefix+key)
	if err != nil {
		return nil, err
	}
	var env encryptedEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, fmt.Errorf("store: decode encrypted blob: %w", err)
	}
	if env.Version != 1 {
		return nil, fmt.Errorf("store: unsupported encrypted blob version %d", env.Version)
	}
	nonce, err := base64.StdEncoding.DecodeString(env.Nonce)
	if err != nil {
		return nil, fmt.Errorf("store: decode blob nonce: %w", err)
	}
	ciphertext, err := base64.StdEncoding.DecodeString(env.Ciphertext)
	if err != nil {
		return nil, fmt.Errorf("store: decode blob ciphertext: %w", err)
	}
	plaintext, err := aead.Open(nil, nonce, ciphertext, []byte(key))
	if err != nil {
		return nil, fmt.Errorf("store: decrypt blob: %w", err)
	}
	return plaintext, nil
}

func (s *Store) DeleteEncryptedBlob(ctx context.Context, key string) error {
	if strings.TrimSpace(key) == "" {
		return fmt.Errorf("%w: empty blob key", ErrInvalidInput)
	}
	return s.DeleteSetting(ctx, encryptedBlobPrefix+key)
}

func newAESGCM(masterKey []byte) (cipher.AEAD, error) {
	if len(masterKey) != 32 {
		return nil, fmt.Errorf("%w: master key must be 32 bytes, got %d", ErrInvalidInput, len(masterKey))
	}
	block, err := aes.NewCipher(masterKey)
	if err != nil {
		return nil, fmt.Errorf("store: create aes cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("store: create gcm: %w", err)
	}
	return aead, nil
}

func scanProvider(r rowScanner) (domain.ProviderConfig, error) {
	var (
		id         string
		kind       string
		name       string
		baseURL    string
		headersRaw string
	)
	if err := r.Scan(&id, &kind, &name, &baseURL, &headersRaw); err != nil {
		return domain.ProviderConfig{}, err
	}
	var headers map[string]string
	if headersRaw != "" && headersRaw != "{}" {
		if err := json.Unmarshal([]byte(headersRaw), &headers); err != nil {
			return domain.ProviderConfig{}, fmt.Errorf("decode provider headers: %w", err)
		}
	}
	return domain.ProviderConfig{
		ID:      domain.ProviderID(id),
		Kind:    domain.ProviderKind(kind),
		Name:    name,
		BaseURL: baseURL,
		Headers: headers,
	}, nil
}

func scanMCPServer(r rowScanner) (domain.MCPServer, error) {
	var (
		id           string
		name         string
		enabled      int
		transportRaw string
		autoApprove  int
	)
	if err := r.Scan(&id, &name, &enabled, &transportRaw, &autoApprove); err != nil {
		return domain.MCPServer{}, err
	}
	transport, err := domain.UnmarshalMCPTransport([]byte(transportRaw))
	if err != nil {
		return domain.MCPServer{}, fmt.Errorf("decode mcp transport: %w", err)
	}
	return domain.MCPServer{
		ID:          domain.ServerID(id),
		Name:        name,
		Enabled:     enabled != 0,
		Transport:   transport,
		AutoApprove: autoApprove != 0,
	}, nil
}
