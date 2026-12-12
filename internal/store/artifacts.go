package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/IMCurie/ai-chatbot/internal/domain"
)

func (s *Store) CreateArtifact(ctx context.Context, art domain.Artifact, firstVersion domain.ArtifactVersion) (domain.ArtifactVersion, error) {
	if err := art.ID.Validate(); err != nil {
		return domain.ArtifactVersion{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	if err := art.ConversationID.Validate(); err != nil {
		return domain.ArtifactVersion{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	if !art.Kind.Valid() {
		return domain.ArtifactVersion{}, fmt.Errorf("%w: invalid artifact kind %q", ErrInvalidInput, art.Kind)
	}
	if err := firstVersion.MessageID.Validate(); err != nil {
		return domain.ArtifactVersion{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}

	now := time.Now().UTC()
	if firstVersion.CreatedAt.IsZero() {
		firstVersion.CreatedAt = now
	}
	firstVersion.ArtifactID = art.ID
	firstVersion.Version = 1

	err := s.withWriteTx(ctx, func(tx *sql.Tx) error {
		var msgConv string
		err := tx.QueryRowContext(ctx, `SELECT conversation_id FROM messages WHERE id = ?`, string(firstVersion.MessageID)).Scan(&msgConv)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: message not found", ErrNotFound)
		}
		if err != nil {
			return fmt.Errorf("store: validate artifact message: %w", err)
		}
		if msgConv != string(art.ConversationID) {
			return fmt.Errorf("%w: message belongs to different conversation", ErrInvalidInput)
		}

		if _, err := tx.ExecContext(
			ctx,
			`INSERT INTO artifacts (id, conversation_id, kind, title, created_at)
			 VALUES (?, ?, ?, ?, ?)`,
			string(art.ID),
			string(art.ConversationID),
			string(art.Kind),
			art.Title,
			toUnixNano(now),
		); err != nil {
			return fmt.Errorf("store: create artifact: %w", err)
		}
		if _, err := tx.ExecContext(
			ctx,
			`INSERT INTO artifact_versions (artifact_id, version, message_id, content, created_at)
			 VALUES (?, ?, ?, ?, ?)`,
			string(firstVersion.ArtifactID),
			firstVersion.Version,
			string(firstVersion.MessageID),
			firstVersion.Content,
			toUnixNano(firstVersion.CreatedAt),
		); err != nil {
			return fmt.Errorf("store: insert initial artifact version: %w", err)
		}
		return nil
	})
	if err != nil {
		return domain.ArtifactVersion{}, err
	}
	firstVersion.CreatedAt = fromUnixNano(toUnixNano(firstVersion.CreatedAt))
	return firstVersion, nil
}

func (s *Store) AddArtifactVersion(ctx context.Context, version domain.ArtifactVersion) (domain.ArtifactVersion, error) {
	if err := version.ArtifactID.Validate(); err != nil {
		return domain.ArtifactVersion{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	if err := version.MessageID.Validate(); err != nil {
		return domain.ArtifactVersion{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	if version.CreatedAt.IsZero() {
		version.CreatedAt = time.Now().UTC()
	}

	err := s.withWriteTx(ctx, func(tx *sql.Tx) error {
		var artConv string
		err := tx.QueryRowContext(ctx, `SELECT conversation_id FROM artifacts WHERE id = ?`, string(version.ArtifactID)).Scan(&artConv)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("store: lookup artifact: %w", err)
		}

		var msgConv string
		err = tx.QueryRowContext(ctx, `SELECT conversation_id FROM messages WHERE id = ?`, string(version.MessageID)).Scan(&msgConv)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: message not found", ErrNotFound)
		}
		if err != nil {
			return fmt.Errorf("store: lookup artifact version message: %w", err)
		}
		if msgConv != artConv {
			return fmt.Errorf("%w: message belongs to different conversation", ErrInvalidInput)
		}

		var maxVersion int
		if err := tx.QueryRowContext(
			ctx,
			`SELECT COALESCE(MAX(version), 0) FROM artifact_versions WHERE artifact_id = ?`,
			string(version.ArtifactID),
		).Scan(&maxVersion); err != nil {
			return fmt.Errorf("store: compute next artifact version: %w", err)
		}
		version.Version = maxVersion + 1

		if _, err := tx.ExecContext(
			ctx,
			`INSERT INTO artifact_versions (artifact_id, version, message_id, content, created_at)
			 VALUES (?, ?, ?, ?, ?)`,
			string(version.ArtifactID),
			version.Version,
			string(version.MessageID),
			version.Content,
			toUnixNano(version.CreatedAt),
		); err != nil {
			return fmt.Errorf("store: insert artifact version: %w", err)
		}
		return nil
	})
	if err != nil {
		return domain.ArtifactVersion{}, err
	}
	version.CreatedAt = fromUnixNano(toUnixNano(version.CreatedAt))
	return version, nil
}

func (s *Store) GetArtifact(ctx context.Context, id domain.ArtifactID, version int) (domain.Artifact, domain.ArtifactVersion, error) {
	if err := id.Validate(); err != nil {
		return domain.Artifact{}, domain.ArtifactVersion{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	if version < 0 {
		return domain.Artifact{}, domain.ArtifactVersion{}, fmt.Errorf("%w: negative version %d", ErrInvalidInput, version)
	}

	var (
		art  domain.Artifact
		kind string
	)
	err := s.db.QueryRowContext(
		ctx,
		`SELECT id, conversation_id, kind, title FROM artifacts WHERE id = ?`,
		string(id),
	).Scan(&art.ID, &art.ConversationID, &kind, &art.Title)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Artifact{}, domain.ArtifactVersion{}, ErrNotFound
	}
	if err != nil {
		return domain.Artifact{}, domain.ArtifactVersion{}, fmt.Errorf("store: get artifact: %w", err)
	}
	art.Kind = domain.ArtifactKind(kind)

	var row *sql.Row
	if version == 0 {
		row = s.db.QueryRowContext(
			ctx,
			`SELECT artifact_id, version, message_id, content, created_at
			 FROM artifact_versions
			 WHERE artifact_id = ?
			 ORDER BY version DESC
			 LIMIT 1`,
			string(id),
		)
	} else {
		row = s.db.QueryRowContext(
			ctx,
			`SELECT artifact_id, version, message_id, content, created_at
			 FROM artifact_versions
			 WHERE artifact_id = ? AND version = ?`,
			string(id),
			version,
		)
	}

	ver, err := scanArtifactVersion(row)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Artifact{}, domain.ArtifactVersion{}, ErrNotFound
	}
	if err != nil {
		return domain.Artifact{}, domain.ArtifactVersion{}, fmt.Errorf("store: get artifact version: %w", err)
	}
	return art, ver, nil
}

func (s *Store) ListArtifactVersions(ctx context.Context, id domain.ArtifactID) ([]domain.ArtifactVersion, error) {
	if err := id.Validate(); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	rows, err := s.db.QueryContext(
		ctx,
		`SELECT artifact_id, version, message_id, content, created_at
		 FROM artifact_versions
		 WHERE artifact_id = ?
		 ORDER BY version ASC`,
		string(id),
	)
	if err != nil {
		return nil, fmt.Errorf("store: list artifact versions: %w", err)
	}
	defer rows.Close()

	var versions []domain.ArtifactVersion
	for rows.Next() {
		ver, scanErr := scanArtifactVersion(rows)
		if scanErr != nil {
			return nil, fmt.Errorf("store: scan artifact version: %w", scanErr)
		}
		versions = append(versions, ver)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate artifact versions: %w", err)
	}
	return versions, nil
}

func (s *Store) ListConversationArtifacts(ctx context.Context, convID domain.ConversationID) ([]domain.Artifact, error) {
	if err := convID.Validate(); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	rows, err := s.db.QueryContext(
		ctx,
		`SELECT id, conversation_id, kind, title
		 FROM artifacts
		 WHERE conversation_id = ?
		 ORDER BY created_at ASC, id ASC`,
		string(convID),
	)
	if err != nil {
		return nil, fmt.Errorf("store: list conversation artifacts: %w", err)
	}
	defer rows.Close()

	var items []domain.Artifact
	for rows.Next() {
		var (
			art  domain.Artifact
			kind string
		)
		if err := rows.Scan(&art.ID, &art.ConversationID, &kind, &art.Title); err != nil {
			return nil, fmt.Errorf("store: scan conversation artifact: %w", err)
		}
		art.Kind = domain.ArtifactKind(kind)
		items = append(items, art)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate conversation artifacts: %w", err)
	}
	return items, nil
}

func scanArtifactVersion(r rowScanner) (domain.ArtifactVersion, error) {
	var (
		artID     string
		version   int
		messageID string
		content   string
		createdAt int64
	)
	if err := r.Scan(&artID, &version, &messageID, &content, &createdAt); err != nil {
		return domain.ArtifactVersion{}, err
	}
	return domain.ArtifactVersion{
		ArtifactID: domain.ArtifactID(artID),
		Version:    version,
		MessageID:  domain.MessageID(messageID),
		Content:    content,
		CreatedAt:  fromUnixNano(createdAt),
	}, nil
}
