package domain

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/google/uuid"
)

type ConversationID string
type MessageID string
type ArtifactID string
type ProviderID string
type ServerID string
type SkillName string

var (
	ErrInvalidID = errors.New("invalid identifier")

	identPattern     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
	skillNamePattern = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,62}[a-z0-9])?$`)
)

func NewConversationID() ConversationID {
	return ConversationID(mustUUIDv7())
}

func NewMessageID() MessageID {
	return MessageID(mustUUIDv7())
}

func mustUUIDv7() string {
	id, err := uuid.NewV7()
	if err != nil {
		panic(fmt.Errorf("domain: generate uuidv7: %w", err))
	}
	return id.String()
}

func parseUUIDv7(raw string) (string, error) {
	u, err := uuid.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrInvalidID, err)
	}
	if u.Version() != 7 {
		return "", fmt.Errorf("%w: expected UUIDv7, got v%d", ErrInvalidID, u.Version())
	}
	return u.String(), nil
}

func ParseConversationID(raw string) (ConversationID, error) {
	id, err := parseUUIDv7(raw)
	if err != nil {
		return "", fmt.Errorf("conversation id: %w", err)
	}
	return ConversationID(id), nil
}

func ParseMessageID(raw string) (MessageID, error) {
	id, err := parseUUIDv7(raw)
	if err != nil {
		return "", fmt.Errorf("message id: %w", err)
	}
	return MessageID(id), nil
}

func ParseArtifactID(raw string) (ArtifactID, error) {
	if raw == "" || len(raw) > 128 || strings.TrimSpace(raw) != raw {
		return "", fmt.Errorf("artifact id: %w", ErrInvalidID)
	}
	for _, r := range raw {
		if r < 0x20 || r == 0x7f || r == '/' || r == '\\' {
			return "", fmt.Errorf("artifact id: %w", ErrInvalidID)
		}
	}
	return ArtifactID(raw), nil
}

func ParseProviderID(raw string) (ProviderID, error) {
	if !identPattern.MatchString(raw) {
		return "", fmt.Errorf("provider id %q: %w", raw, ErrInvalidID)
	}
	return ProviderID(raw), nil
}

func ParseServerID(raw string) (ServerID, error) {
	if !identPattern.MatchString(raw) {
		return "", fmt.Errorf("server id %q: %w", raw, ErrInvalidID)
	}
	return ServerID(raw), nil
}

func ParseSkillName(raw string) (SkillName, error) {
	if !skillNamePattern.MatchString(raw) || strings.Contains(raw, "--") {
		return "", fmt.Errorf("skill name %q: %w", raw, ErrInvalidID)
	}
	return SkillName(raw), nil
}

func (id ConversationID) Validate() error {
	_, err := ParseConversationID(string(id))
	return err
}

func (id MessageID) Validate() error {
	_, err := ParseMessageID(string(id))
	return err
}

func (id ArtifactID) Validate() error {
	_, err := ParseArtifactID(string(id))
	return err
}

func (id ProviderID) Validate() error {
	_, err := ParseProviderID(string(id))
	return err
}

func (id ServerID) Validate() error {
	_, err := ParseServerID(string(id))
	return err
}

func (n SkillName) Validate() error {
	_, err := ParseSkillName(string(n))
	return err
}
