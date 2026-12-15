package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/IMCurie/ai-chatbot/internal/domain"
)

const defaultConversationListLimit = 50

type SearchResult struct {
	ConversationID domain.ConversationID `json:"conversationId"`
	MessageID      domain.MessageID      `json:"messageId"`
	Title          string                `json:"title"`
	Snippet        string                `json:"snippet"`
	UpdatedAt      time.Time             `json:"updatedAt"`
}

func (s *Store) CreateConversation(ctx context.Context, conv domain.Conversation) (bool, error) {
	if err := conv.ID.Validate(); err != nil {
		return false, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	if conv.ActiveLeafID != nil {
		if err := conv.ActiveLeafID.Validate(); err != nil {
			return false, fmt.Errorf("%w: %v", ErrInvalidInput, err)
		}
	}

	now := time.Now().UTC()
	if conv.CreatedAt.IsZero() {
		conv.CreatedAt = now
	}
	if conv.UpdatedAt.IsZero() {
		conv.UpdatedAt = conv.CreatedAt
	}

	var activeLeaf sql.NullString
	if conv.ActiveLeafID != nil {
		activeLeaf = sql.NullString{String: string(*conv.ActiveLeafID), Valid: true}
	}

	var created bool
	err := s.withWriteTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(
			ctx,
			`INSERT OR IGNORE INTO conversations (id, title, active_leaf_id, system_prompt, model_ref, temporary, created_at, updated_at)
			 VALUES (?, ?, ?, ?, NULL, ?, ?, ?)`,
			string(conv.ID),
			conv.Title,
			activeLeaf,
			conv.SystemPrompt,
			boolToInt(conv.Temporary),
			toUnixNano(conv.CreatedAt),
			toUnixNano(conv.UpdatedAt),
		)
		if err != nil {
			return fmt.Errorf("store: create conversation: %w", err)
		}
		n, err := res.RowsAffected()
		if err != nil {
			return fmt.Errorf("store: create conversation rows affected: %w", err)
		}
		created = n > 0
		return nil
	})
	return created, err
}

func (s *Store) GetConversation(ctx context.Context, id domain.ConversationID) (domain.Conversation, error) {
	if err := id.Validate(); err != nil {
		return domain.Conversation{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	row := s.db.QueryRowContext(
		ctx,
		`SELECT `+conversationColumns+`
		 FROM conversations
		 WHERE id = ?`,
		string(id),
	)
	conv, err := scanConversation(row)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Conversation{}, ErrNotFound
	}
	if err != nil {
		return domain.Conversation{}, fmt.Errorf("store: get conversation: %w", err)
	}
	return conv, nil
}

func (s *Store) ListConversations(ctx context.Context, cursor string, limit int) ([]domain.Conversation, string, error) {
	if limit <= 0 {
		limit = defaultConversationListLimit
	}

	var (
		rows *sql.Rows
		err  error
	)
	if cursor == "" {
		rows, err = s.db.QueryContext(
			ctx,
			`SELECT `+conversationColumns+`
			 FROM conversations
			 WHERE pinned_at IS NULL AND temporary = 0
			 ORDER BY updated_at DESC, id DESC
			 LIMIT ?`,
			limit+1,
		)
	} else {
		cursorTime, cursorID, parseErr := parseConversationCursor(cursor)
		if parseErr != nil {
			return nil, "", parseErr
		}
		rows, err = s.db.QueryContext(
			ctx,
			`SELECT `+conversationColumns+`
			 FROM conversations
			 WHERE pinned_at IS NULL AND temporary = 0
			   AND (updated_at < ? OR (updated_at = ? AND id < ?))
			 ORDER BY updated_at DESC, id DESC
			 LIMIT ?`,
			cursorTime,
			cursorTime,
			string(cursorID),
			limit+1,
		)
	}
	if err != nil {
		return nil, "", fmt.Errorf("store: list conversations: %w", err)
	}
	defer rows.Close()

	items := make([]domain.Conversation, 0, limit)
	for rows.Next() {
		conv, scanErr := scanConversation(rows)
		if scanErr != nil {
			return nil, "", fmt.Errorf("store: scan conversation: %w", scanErr)
		}
		items = append(items, conv)
	}
	if err := rows.Err(); err != nil {
		return nil, "", fmt.Errorf("store: iterate conversations: %w", err)
	}

	var nextCursor string
	if len(items) > limit {
		items = items[:limit]
		last := items[len(items)-1]
		nextCursor = formatConversationCursor(toUnixNano(last.UpdatedAt), last.ID)
	}
	return items, nextCursor, nil
}

func (s *Store) RenameConversation(ctx context.Context, id domain.ConversationID, title string) error {
	if err := id.Validate(); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	return s.withWriteTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(
			ctx,
			`UPDATE conversations SET title = ?, updated_at = ? WHERE id = ?`,
			title,
			toUnixNano(time.Now()),
			string(id),
		)
		if err != nil {
			return fmt.Errorf("store: rename conversation: %w", err)
		}
		return requireRowsAffected(res)
	})
}

func (s *Store) UpdateConversationSystemPrompt(ctx context.Context, id domain.ConversationID, systemPrompt string) error {
	if err := id.Validate(); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	return s.withWriteTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(
			ctx,
			`UPDATE conversations SET system_prompt = ?, updated_at = ? WHERE id = ?`,
			systemPrompt,
			toUnixNano(time.Now()),
			string(id),
		)
		if err != nil {
			return fmt.Errorf("store: update conversation system prompt: %w", err)
		}
		return requireRowsAffected(res)
	})
}

func (s *Store) UpdateConversationModel(ctx context.Context, id domain.ConversationID, model *domain.ModelRef) error {
	if err := id.Validate(); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	if model != nil {
		if err := model.Provider.Validate(); err != nil {
			return fmt.Errorf("%w: %v", ErrInvalidInput, err)
		}
		if strings.TrimSpace(model.Model) == "" {
			return fmt.Errorf("%w: empty model id", ErrInvalidInput)
		}
	}
	modelJSON, err := marshalNullableJSON(model)
	if err != nil {
		return fmt.Errorf("store: marshal conversation model: %w", err)
	}
	return s.withWriteTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(
			ctx,
			`UPDATE conversations SET model_ref = ?, updated_at = ? WHERE id = ?`,
			modelJSON,
			toUnixNano(time.Now()),
			string(id),
		)
		if err != nil {
			return fmt.Errorf("store: update conversation model: %w", err)
		}
		return requireRowsAffected(res)
	})
}

func (s *Store) GetConversationModel(ctx context.Context, id domain.ConversationID) (*domain.ModelRef, error) {
	if err := id.Validate(); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	var raw sql.NullString
	err := s.db.QueryRowContext(
		ctx,
		`SELECT model_ref FROM conversations WHERE id = ?`,
		string(id),
	).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("store: get conversation model: %w", err)
	}
	if !raw.Valid || raw.String == "" {
		return nil, nil
	}
	var ref domain.ModelRef
	if err := json.Unmarshal([]byte(raw.String), &ref); err != nil {
		return nil, fmt.Errorf("store: decode conversation model: %w", err)
	}
	return &ref, nil
}

func (s *Store) UpdateActiveLeaf(ctx context.Context, id domain.ConversationID, leafID *domain.MessageID) error {
	if err := id.Validate(); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	if leafID != nil {
		if err := leafID.Validate(); err != nil {
			return fmt.Errorf("%w: %v", ErrInvalidInput, err)
		}
	}

	return s.withWriteTx(ctx, func(tx *sql.Tx) error {
		var leaf sql.NullString
		if leafID != nil {
			var owner string
			err := tx.QueryRowContext(
				ctx,
				`SELECT conversation_id FROM messages WHERE id = ?`,
				string(*leafID),
			).Scan(&owner)
			if errors.Is(err, sql.ErrNoRows) || owner != string(id) {
				return ErrNotFound
			}
			if err != nil {
				return fmt.Errorf("store: validate active leaf: %w", err)
			}
			leaf = sql.NullString{String: string(*leafID), Valid: true}
		}
		res, err := tx.ExecContext(
			ctx,
			`UPDATE conversations SET active_leaf_id = ?, updated_at = ? WHERE id = ?`,
			leaf,
			toUnixNano(time.Now()),
			string(id),
		)
		if err != nil {
			return fmt.Errorf("store: update active leaf: %w", err)
		}
		return requireRowsAffected(res)
	})
}

func (s *Store) DeleteConversation(ctx context.Context, id domain.ConversationID) error {
	if err := id.Validate(); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	return s.withWriteTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(
			ctx,
			`DELETE FROM messages_fts WHERE message_id IN (SELECT id FROM messages WHERE conversation_id = ?)`,
			string(id),
		); err != nil {
			return fmt.Errorf("store: delete conversation fts: %w", err)
		}
		if _, err := tx.ExecContext(
			ctx,
			`DELETE FROM conversations WHERE id = ?`,
			string(id),
		); err != nil {
			return fmt.Errorf("store: delete conversation: %w", err)
		}
		return nil
	})
}

func (s *Store) SearchConversations(ctx context.Context, query string) ([]SearchResult, error) {
	ftsQuery := buildFTSQuery(query)
	if ftsQuery == "" {
		return nil, nil
	}

	rows, err := s.db.QueryContext(
		ctx,
		`SELECT m.conversation_id, m.id, c.title,
		        snippet(messages_fts, 1, '<mark>', '</mark>', '…', 16),
		        c.updated_at
		 FROM messages_fts
		 JOIN messages m ON m.id = messages_fts.message_id
		 JOIN conversations c ON c.id = m.conversation_id
		 WHERE messages_fts MATCH ? AND c.temporary = 0
		 ORDER BY bm25(messages_fts), c.updated_at DESC, m.id DESC`,
		ftsQuery,
	)
	if err != nil {
		return nil, fmt.Errorf("store: search conversations: %w", err)
	}
	defer rows.Close()

	seen := make(map[domain.ConversationID]struct{})
	var results []SearchResult
	for rows.Next() {
		var (
			convID    string
			msgID     string
			title     string
			snippet   string
			updatedAt int64
		)
		if err := rows.Scan(&convID, &msgID, &title, &snippet, &updatedAt); err != nil {
			return nil, fmt.Errorf("store: scan search result: %w", err)
		}
		cid := domain.ConversationID(convID)
		if _, ok := seen[cid]; ok {
			continue
		}
		seen[cid] = struct{}{}
		results = append(results, SearchResult{
			ConversationID: cid,
			MessageID:      domain.MessageID(msgID),
			Title:          title,
			Snippet:        snippet,
			UpdatedAt:      fromUnixNano(updatedAt),
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate search results: %w", err)
	}
	return results, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

// conversationColumns is what scanConversation reads, in order.
const conversationColumns = `id, title, active_leaf_id, system_prompt, model_ref, pinned_at, temporary, created_at, updated_at`

func scanConversation(r rowScanner) (domain.Conversation, error) {
	var (
		id         string
		title      string
		activeLeaf sql.NullString
		sysPrompt  string
		modelRef   sql.NullString
		pinnedAt   sql.NullInt64
		temporary  int
		createdAt  int64
		updatedAt  int64
	)
	if err := r.Scan(&id, &title, &activeLeaf, &sysPrompt, &modelRef, &pinnedAt, &temporary, &createdAt, &updatedAt); err != nil {
		return domain.Conversation{}, err
	}
	conv := domain.Conversation{
		ID:           domain.ConversationID(id),
		Title:        title,
		SystemPrompt: sysPrompt,
		Temporary:    temporary != 0,
		CreatedAt:    fromUnixNano(createdAt),
		UpdatedAt:    fromUnixNano(updatedAt),
	}
	if activeLeaf.Valid && activeLeaf.String != "" {
		leaf := domain.MessageID(activeLeaf.String)
		conv.ActiveLeafID = &leaf
	}
	if modelRef.Valid && modelRef.String != "" {
		var ref domain.ModelRef
		// A model_ref that no longer decodes only costs the sidebar its icon.
		if json.Unmarshal([]byte(modelRef.String), &ref) == nil {
			conv.Model = &ref
		}
	}
	if pinnedAt.Valid {
		t := fromUnixNano(pinnedAt.Int64)
		conv.PinnedAt = &t
	}
	return conv, nil
}

// ListPinnedConversations returns pinned conversations, most recently pinned first.
func (s *Store) ListPinnedConversations(ctx context.Context) ([]domain.Conversation, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+conversationColumns+`
		 FROM conversations
		 WHERE pinned_at IS NOT NULL AND temporary = 0
		 ORDER BY pinned_at DESC, id DESC`)
	if err != nil {
		return nil, fmt.Errorf("store: list pinned conversations: %w", err)
	}
	defer rows.Close()
	items := []domain.Conversation{}
	for rows.Next() {
		conv, err := scanConversation(rows)
		if err != nil {
			return nil, fmt.Errorf("store: scan conversation: %w", err)
		}
		items = append(items, conv)
	}
	return items, rows.Err()
}

// SetConversationPinned pins or unpins a conversation without touching its
// updated_at, so unpinning puts it back where it was in the history.
func (s *Store) SetConversationPinned(ctx context.Context, id domain.ConversationID, pinned bool) error {
	if err := id.Validate(); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	var at sql.NullInt64
	if pinned {
		at = sql.NullInt64{Int64: toUnixNano(time.Now()), Valid: true}
	}
	return s.withWriteTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE conversations SET pinned_at = ? WHERE id = ?`, at, string(id))
		if err != nil {
			return fmt.Errorf("store: pin conversation: %w", err)
		}
		return requireRowsAffected(res)
	})
}

// DeleteTemporaryConversations removes every temporary conversation and
// returns their IDs so callers can clean up what lives outside the database.
func (s *Store) DeleteTemporaryConversations(ctx context.Context) ([]domain.ConversationID, error) {
	var ids []domain.ConversationID
	err := s.withWriteTx(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `SELECT id FROM conversations WHERE temporary = 1`)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			ids = append(ids, domain.ConversationID(id))
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM messages_fts WHERE message_id IN (
			   SELECT m.id FROM messages m JOIN conversations c ON c.id = m.conversation_id WHERE c.temporary = 1)`); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM conversations WHERE temporary = 1`)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("store: delete temporary conversations: %w", err)
	}
	return ids, nil
}

func requireRowsAffected(res sql.Result) error {
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func formatConversationCursor(updatedAtNano int64, id domain.ConversationID) string {
	return strconv.FormatInt(updatedAtNano, 10) + ":" + string(id)
}

func parseConversationCursor(cursor string) (int64, domain.ConversationID, error) {
	tsStr, idStr, ok := strings.Cut(cursor, ":")
	if !ok {
		return 0, "", fmt.Errorf("%w: invalid cursor", ErrInvalidInput)
	}
	ts, err := strconv.ParseInt(tsStr, 10, 64)
	if err != nil {
		return 0, "", fmt.Errorf("%w: invalid cursor timestamp", ErrInvalidInput)
	}
	id, err := domain.ParseConversationID(idStr)
	if err != nil {
		return 0, "", fmt.Errorf("%w: invalid cursor id", ErrInvalidInput)
	}
	return ts, id, nil
}

func buildFTSQuery(raw string) string {
	fields := strings.Fields(raw)
	if len(fields) == 0 {
		return ""
	}
	terms := make([]string, 0, len(fields))
	for _, f := range fields {
		cleaned := strings.ReplaceAll(f, `"`, "")
		if cleaned == "" {
			continue
		}
		terms = append(terms, `"`+cleaned+`"*`)
	}
	return strings.Join(terms, " ")
}
