package mcp

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/IMCurie/ai-chatbot/internal/domain"
)

type ServerState string

const (
	StateDisabled   ServerState = "disabled"
	StateConnecting ServerState = "connecting"
	StateReady      ServerState = "ready"
	StateNeedsAuth  ServerState = "needs-auth"
	StateFailed     ServerState = "failed"
)

func (s ServerState) Valid() bool {
	switch s {
	case StateDisabled, StateConnecting, StateReady, StateNeedsAuth, StateFailed:
		return true
	default:
		return false
	}
}

type ServerStatus struct {
	ServerID  domain.ServerID `json:"serverId"`
	State     ServerState     `json:"state"`
	Error     string          `json:"error,omitempty"`
	ToolCount int             `json:"toolCount"`
	UpdatedAt time.Time       `json:"updatedAt"`
}

type ToolInfo struct {
	QualifiedName string          `json:"qualifiedName"`
	ServerID      domain.ServerID `json:"serverId"`
	ServerName    string          `json:"serverName"`
	Name          string          `json:"name"`
	Title         string          `json:"title,omitempty"`
	Description   string          `json:"description,omitempty"`
	InputSchema   json.RawMessage `json:"inputSchema"`
	OutputSchema  json.RawMessage `json:"outputSchema,omitempty"`
	Meta          map[string]any  `json:"meta,omitempty"`
}

type ResourceContent struct {
	URI      string         `json:"uri"`
	MIMEType string         `json:"mimeType,omitempty"`
	Text     string         `json:"text,omitempty"`
	Blob     []byte         `json:"blob,omitempty"`
	Meta     map[string]any `json:"meta,omitempty"`
}

var (
	ErrServerNotFound       = errors.New("mcp server not found")
	ErrServerNotReady       = errors.New("mcp server not ready")
	ErrToolNotFound         = errors.New("mcp tool not found")
	ErrAuthRequired         = errors.New("mcp authentication required")
	ErrOAuthNotConfigured   = errors.New("mcp oauth not configured")
	ErrInvalidOAuthCallback = errors.New("invalid mcp oauth callback")
	ErrInvalidConfig        = errors.New("invalid mcp server config")
	ErrBlobNotFound         = errors.New("mcp blob not found")
)
