package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/IMCurie/ai-chatbot/internal/domain"
)

func (s *Store) InsertMessage(ctx context.Context, msg domain.Message) (bool, error) {
	if err := msg.ID.Validate(); err != nil {
		return false, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	if err := msg.ConversationID.Validate(); err != nil {
		return false, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	if msg.ParentID != nil {
		if err := msg.ParentID.Validate(); err != nil {
			return false, fmt.Errorf("%w: %v", ErrInvalidInput, err)
		}
	}
	if !msg.Role.Valid() {
		return false, fmt.Errorf("%w: invalid role %q", ErrInvalidInput, msg.Role)
	}
	if !msg.Status.Valid() {
		return false, fmt.Errorf("%w: invalid status %q", ErrInvalidInput, msg.Status)
	}

	partsJSON, err := domain.MarshalParts(msg.Parts)
	if err != nil {
		return false, fmt.Errorf("%w: marshal parts: %v", ErrInvalidInput, err)
	}
	modelJSON, err := marshalNullableJSON(msg.Model)
	if err != nil {
		return false, fmt.Errorf("store: marshal message model: %w", err)
	}
	usageJSON, err := marshalNullableJSON(msg.Usage)
	if err != nil {
		return false, fmt.Errorf("store: marshal message usage: %w", err)
	}

	if msg.CreatedAt.IsZero() {
		msg.CreatedAt = time.Now().UTC()
	}
	createdAt := toUnixNano(msg.CreatedAt)

	var parentID sql.NullString
	if msg.ParentID != nil {
		parentID = sql.NullString{String: string(*msg.ParentID), Valid: true}
	}

	searchText := extractSearchableText(msg.Parts)
	var created bool
	err = s.withWriteTx(ctx, func(tx *sql.Tx) error {
		var existingConv string
		err := tx.QueryRowContext(ctx, `SELECT conversation_id FROM messages WHERE id = ?`, string(msg.ID)).Scan(&existingConv)
		if err == nil {
			if existingConv != string(msg.ConversationID) {
				return fmt.Errorf("%w: message id belongs to another conversation", ErrInvalidInput)
			}
			return nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("store: check existing message: %w", err)
		}

		if msg.ParentID != nil {
			var parentConv string
			err := tx.QueryRowContext(ctx, `SELECT conversation_id FROM messages WHERE id = ?`, string(*msg.ParentID)).Scan(&parentConv)
			if errors.Is(err, sql.ErrNoRows) {
				return fmt.Errorf("%w: parent message not found", ErrNotFound)
			}
			if err != nil {
				return fmt.Errorf("store: lookup parent message: %w", err)
			}
			if parentConv != string(msg.ConversationID) {
				return fmt.Errorf("%w: parent belongs to different conversation", ErrInvalidInput)
			}
		}

		res, err := tx.ExecContext(
			ctx,
			`INSERT OR IGNORE INTO messages (id, conversation_id, parent_id, role, parts, model, usage, status, error_text, created_at, duration_ms)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			string(msg.ID),
			string(msg.ConversationID),
			parentID,
			string(msg.Role),
			string(partsJSON),
			modelJSON,
			usageJSON,
			string(msg.Status),
			msg.ErrorText,
			createdAt,
			msg.DurationMs,
		)
		if err != nil {
			return fmt.Errorf("store: insert message: %w", err)
		}
		n, err := res.RowsAffected()
		if err != nil {
			return fmt.Errorf("store: insert message rows affected: %w", err)
		}
		if n == 0 {
			return nil
		}
		created = true

		if searchText != "" {
			if _, err := tx.ExecContext(
				ctx,
				`INSERT INTO messages_fts (message_id, text) VALUES (?, ?)`,
				string(msg.ID),
				searchText,
			); err != nil {
				return fmt.Errorf("store: insert message fts: %w", err)
			}
		}

		if _, err := tx.ExecContext(
			ctx,
			`UPDATE conversations SET updated_at = MAX(updated_at, ?) WHERE id = ?`,
			createdAt,
			string(msg.ConversationID),
		); err != nil {
			return fmt.Errorf("store: touch conversation updated_at: %w", err)
		}
		return nil
	})
	return created, err
}

func (s *Store) UpdateMessage(ctx context.Context, msg domain.Message) error {
	if err := msg.ID.Validate(); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	if !msg.Status.Valid() {
		return fmt.Errorf("%w: invalid status %q", ErrInvalidInput, msg.Status)
	}

	partsJSON, err := domain.MarshalParts(msg.Parts)
	if err != nil {
		return fmt.Errorf("%w: marshal parts: %v", ErrInvalidInput, err)
	}
	modelJSON, err := marshalNullableJSON(msg.Model)
	if err != nil {
		return fmt.Errorf("store: marshal message model: %w", err)
	}
	usageJSON, err := marshalNullableJSON(msg.Usage)
	if err != nil {
		return fmt.Errorf("store: marshal message usage: %w", err)
	}

	searchText := extractSearchableText(msg.Parts)
	now := toUnixNano(time.Now())

	return s.withWriteTx(ctx, func(tx *sql.Tx) error {
		var convID string
		err := tx.QueryRowContext(ctx, `SELECT conversation_id FROM messages WHERE id = ?`, string(msg.ID)).Scan(&convID)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("store: lookup message for update: %w", err)
		}

		if _, err := tx.ExecContext(
			ctx,
			`UPDATE messages
			 SET parts = ?, usage = ?, status = ?, error_text = ?, model = ?, duration_ms = ?
			 WHERE id = ?`,
			string(partsJSON),
			usageJSON,
			string(msg.Status),
			msg.ErrorText,
			modelJSON,
			msg.DurationMs,
			string(msg.ID),
		); err != nil {
			return fmt.Errorf("store: update message: %w", err)
		}

		if _, err := tx.ExecContext(ctx, `DELETE FROM messages_fts WHERE message_id = ?`, string(msg.ID)); err != nil {
			return fmt.Errorf("store: delete message fts: %w", err)
		}
		if searchText != "" {
			if _, err := tx.ExecContext(
				ctx,
				`INSERT INTO messages_fts (message_id, text) VALUES (?, ?)`,
				string(msg.ID),
				searchText,
			); err != nil {
				return fmt.Errorf("store: insert updated message fts: %w", err)
			}
		}

		if _, err := tx.ExecContext(
			ctx,
			`UPDATE conversations SET updated_at = MAX(updated_at, ?) WHERE id = ?`,
			now,
			convID,
		); err != nil {
			return fmt.Errorf("store: touch conversation on message update: %w", err)
		}
		return nil
	})
}

func (s *Store) GetMessage(ctx context.Context, id domain.MessageID) (domain.Message, error) {
	if err := id.Validate(); err != nil {
		return domain.Message{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	row := s.db.QueryRowContext(
		ctx,
		`SELECT id, conversation_id, parent_id, role, parts, model, usage, status, error_text, created_at, duration_ms
		 FROM messages
		 WHERE id = ?`,
		string(id),
	)
	msg, err := scanMessage(row)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Message{}, ErrNotFound
	}
	if err != nil {
		return domain.Message{}, fmt.Errorf("store: get message: %w", err)
	}
	return msg, nil
}

func (s *Store) GetBranch(ctx context.Context, convID domain.ConversationID, leafID domain.MessageID) ([]domain.Message, error) {
	if err := convID.Validate(); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	if err := leafID.Validate(); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}

	rows, err := s.db.QueryContext(
		ctx,
		`WITH RECURSIVE branch(id, conversation_id, parent_id, role, parts, model, usage, status, error_text, created_at, duration_ms, depth) AS (
			SELECT id, conversation_id, parent_id, role, parts, model, usage, status, error_text, created_at, duration_ms, 0
			FROM messages
			WHERE id = ? AND conversation_id = ?
			UNION ALL
			SELECT m.id, m.conversation_id, m.parent_id, m.role, m.parts, m.model, m.usage, m.status, m.error_text, m.created_at, m.duration_ms, b.depth + 1
			FROM messages m
			JOIN branch b ON m.id = b.parent_id
			WHERE m.conversation_id = ? AND b.depth < 10000
		)
		SELECT id, conversation_id, parent_id, role, parts, model, usage, status, error_text, created_at, duration_ms
		FROM branch
		ORDER BY depth DESC`,
		string(leafID),
		string(convID),
		string(convID),
	)
	if err != nil {
		return nil, fmt.Errorf("store: get branch: %w", err)
	}
	defer rows.Close()

	var branch []domain.Message
	for rows.Next() {
		msg, scanErr := scanMessage(rows)
		if scanErr != nil {
			return nil, fmt.Errorf("store: scan branch message: %w", scanErr)
		}
		branch = append(branch, msg)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate branch: %w", err)
	}
	if len(branch) == 0 {
		return nil, ErrNotFound
	}
	return branch, nil
}

func (s *Store) ListChildren(ctx context.Context, convID domain.ConversationID, parentID *domain.MessageID) ([]domain.Message, error) {
	if err := convID.Validate(); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	if parentID != nil {
		if err := parentID.Validate(); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalidInput, err)
		}
	}

	var (
		rows *sql.Rows
		err  error
	)
	if parentID == nil {
		rows, err = s.db.QueryContext(
			ctx,
			`SELECT id, conversation_id, parent_id, role, parts, model, usage, status, error_text, created_at, duration_ms
			 FROM messages
			 WHERE conversation_id = ? AND parent_id IS NULL
			 ORDER BY created_at ASC, id ASC`,
			string(convID),
		)
	} else {
		rows, err = s.db.QueryContext(
			ctx,
			`SELECT id, conversation_id, parent_id, role, parts, model, usage, status, error_text, created_at, duration_ms
			 FROM messages
			 WHERE conversation_id = ? AND parent_id = ?
			 ORDER BY created_at ASC, id ASC`,
			string(convID),
			string(*parentID),
		)
	}
	if err != nil {
		return nil, fmt.Errorf("store: list children: %w", err)
	}
	defer rows.Close()

	var children []domain.Message
	for rows.Next() {
		msg, scanErr := scanMessage(rows)
		if scanErr != nil {
			return nil, fmt.Errorf("store: scan child message: %w", scanErr)
		}
		children = append(children, msg)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate children: %w", err)
	}
	return children, nil
}

func (s *Store) SwitchBranch(ctx context.Context, convID domain.ConversationID, leafID domain.MessageID) error {
	return s.UpdateActiveLeaf(ctx, convID, &leafID)
}

func scanMessage(r rowScanner) (domain.Message, error) {
	var (
		id        string
		convID    string
		parentID  sql.NullString
		role      string
		partsRaw  string
		modelRaw  sql.NullString
		usageRaw  sql.NullString
		status    string
		errorText string
		createdAt int64
		duration  int64
	)
	if err := r.Scan(&id, &convID, &parentID, &role, &partsRaw, &modelRaw, &usageRaw, &status, &errorText, &createdAt, &duration); err != nil {
		return domain.Message{}, err
	}

	parts, err := domain.UnmarshalParts([]byte(partsRaw))
	if err != nil {
		return domain.Message{}, fmt.Errorf("decode parts: %w", err)
	}

	msg := domain.Message{
		ID:             domain.MessageID(id),
		ConversationID: domain.ConversationID(convID),
		Role:           domain.Role(role),
		Parts:          parts,
		Status:         domain.MessageStatus(status),
		ErrorText:      errorText,
		CreatedAt:      fromUnixNano(createdAt),
		DurationMs:     duration,
	}
	if parentID.Valid && parentID.String != "" {
		pid := domain.MessageID(parentID.String)
		msg.ParentID = &pid
	}
	if modelRaw.Valid && modelRaw.String != "" {
		var m domain.ModelRef
		if err := json.Unmarshal([]byte(modelRaw.String), &m); err != nil {
			return domain.Message{}, fmt.Errorf("decode model: %w", err)
		}
		msg.Model = &m
	}
	if usageRaw.Valid && usageRaw.String != "" {
		var u domain.Usage
		if err := json.Unmarshal([]byte(usageRaw.String), &u); err != nil {
			return domain.Message{}, fmt.Errorf("decode usage: %w", err)
		}
		msg.Usage = &u
	}
	return msg, nil
}

func extractSearchableText(parts []domain.Part) string {
	var b strings.Builder
	for _, p := range parts {
		tp, ok := p.(domain.TextPart)
		if !ok {
			continue
		}
		text := strings.TrimSpace(tp.Text)
		if text == "" {
			continue
		}
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(text)
	}
	return b.String()
}
