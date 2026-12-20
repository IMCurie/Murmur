package domain

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"time"
)

type Message struct {
	ID             MessageID      `json:"id"`
	ConversationID ConversationID `json:"conversationId"`
	ParentID       *MessageID     `json:"parentId"`
	Role           Role           `json:"role"`
	Parts          []Part         `json:"parts"`
	Model          *ModelRef      `json:"model,omitempty"`
	Usage          *Usage         `json:"usage,omitempty"`
	Status         MessageStatus  `json:"status"`
	ErrorText      string         `json:"errorText,omitempty"`
	CreatedAt      time.Time      `json:"createdAt"`
	// DurationMs is how long a reply worked, in all its runs.
	DurationMs int64 `json:"durationMs,omitempty"`
}

type wireMessage struct {
	ID             MessageID       `json:"id"`
	ConversationID ConversationID  `json:"conversationId"`
	ParentID       *MessageID      `json:"parentId"`
	Role           Role            `json:"role"`
	Parts          json.RawMessage `json:"parts"`
	Model          *ModelRef       `json:"model,omitempty"`
	Usage          *Usage          `json:"usage,omitempty"`
	Status         MessageStatus   `json:"status"`
	ErrorText      string          `json:"errorText,omitempty"`
	CreatedAt      time.Time       `json:"createdAt"`
	DurationMs     int64           `json:"durationMs,omitempty"`
}

func (m Message) MarshalJSON() ([]byte, error) {
	partsJSON, err := MarshalParts(m.Parts)
	if err != nil {
		return nil, err
	}
	return json.Marshal(wireMessage{
		ID:             m.ID,
		ConversationID: m.ConversationID,
		ParentID:       m.ParentID,
		Role:           m.Role,
		Parts:          partsJSON,
		Model:          m.Model,
		Usage:          m.Usage,
		Status:         m.Status,
		ErrorText:      m.ErrorText,
		CreatedAt:      m.CreatedAt,
		DurationMs:     m.DurationMs,
	})
}

func (m *Message) UnmarshalJSON(data []byte) error {
	var w wireMessage
	if err := json.Unmarshal(data, &w); err != nil {
		return err
	}
	parts, err := UnmarshalParts(w.Parts)
	if err != nil {
		return err
	}
	*m = Message{
		ID:             w.ID,
		ConversationID: w.ConversationID,
		ParentID:       w.ParentID,
		Role:           w.Role,
		Parts:          parts,
		Model:          w.Model,
		Usage:          w.Usage,
		Status:         w.Status,
		ErrorText:      w.ErrorText,
		CreatedAt:      w.CreatedAt,
		DurationMs:     w.DurationMs,
	}
	return nil
}

type Conversation struct {
	ID           ConversationID `json:"id"`
	Title        string         `json:"title"`
	ActiveLeafID *MessageID     `json:"activeLeafId"`
	SystemPrompt string         `json:"systemPrompt,omitempty"`
	// Model is the model the conversation last ran with.
	Model *ModelRef `json:"model,omitempty"`
	// PinnedAt is set while the conversation is pinned to the top of the sidebar.
	PinnedAt *time.Time `json:"pinnedAt,omitempty"`
	// Temporary conversations stay out of the history and search, get no
	// generated title, and are deleted when the app starts.
	Temporary bool      `json:"temporary,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type MCPTransport interface {
	isMCPTransport()
	TransportKind() string
}

type StdioTransport struct {
	Command string            `json:"command"`
	Args    []string          `json:"args,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
	// Cwd is the working directory of the server process; empty means the app's.
	Cwd string `json:"cwd,omitempty"`
}

func (*StdioTransport) isMCPTransport()       {}
func (*StdioTransport) TransportKind() string { return "stdio" }

type HTTPAuthKind string

const (
	HTTPAuthNone    HTTPAuthKind = "none"
	HTTPAuthOAuth   HTTPAuthKind = "oauth"
	HTTPAuthHeaders HTTPAuthKind = "headers"
)

type HTTPAuth struct {
	Kind    HTTPAuthKind      `json:"kind"`
	Headers map[string]string `json:"headers,omitempty"`
}

func (a HTTPAuth) Validate() error {
	switch a.Kind {
	case HTTPAuthNone, HTTPAuthOAuth:
		if len(a.Headers) > 0 {
			return fmt.Errorf("http auth %q must not specify headers", a.Kind)
		}
		return nil
	case HTTPAuthHeaders:
		if len(a.Headers) == 0 {
			return errors.New("http auth \"headers\" requires at least one header")
		}
		return nil
	default:
		return fmt.Errorf("invalid http auth kind %q", a.Kind)
	}
}

func (a HTTPAuth) MarshalJSON() ([]byte, error) {
	if err := a.Validate(); err != nil {
		return nil, err
	}
	type alias HTTPAuth
	return json.Marshal(alias(a))
}

func (a *HTTPAuth) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return errors.New("empty http auth")
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return err
		}
		auth := HTTPAuth{Kind: HTTPAuthKind(s)}
		if err := auth.Validate(); err != nil {
			return err
		}
		*a = auth
		return nil
	}
	type alias struct {
		Kind    HTTPAuthKind      `json:"kind"`
		Headers map[string]string `json:"headers"`
	}
	var raw alias
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&raw); err != nil {
		return fmt.Errorf("decode http auth: %w", err)
	}
	if raw.Kind == "" && len(raw.Headers) > 0 {
		raw.Kind = HTTPAuthHeaders
	}
	auth := HTTPAuth{Kind: raw.Kind, Headers: raw.Headers}
	if err := auth.Validate(); err != nil {
		return err
	}
	*a = auth
	return nil
}

type HTTPTransport struct {
	URL  string   `json:"url"`
	Auth HTTPAuth `json:"auth"`
	// SSE selects the legacy HTTP+SSE transport (protocol 2024-11-05) instead
	// of Streamable HTTP, for servers that have not moved on.
	SSE bool `json:"sse,omitempty"`
}

func (*HTTPTransport) isMCPTransport() {}
func (t *HTTPTransport) TransportKind() string {
	if t != nil && t.SSE {
		return "sse"
	}
	return "http"
}

type MCPServer struct {
	ID        ServerID     `json:"id"`
	Name      string       `json:"name"`
	Enabled   bool         `json:"enabled"`
	Transport MCPTransport `json:"transport"`
	// AutoApprove runs this server's tools without asking, unless a per-tool
	// policy says otherwise.
	AutoApprove bool `json:"autoApprove"`
}

func MarshalMCPTransport(t MCPTransport) ([]byte, error) {
	switch v := t.(type) {
	case *StdioTransport:
		if v == nil || v.Command == "" {
			return nil, errors.New("domain: stdio transport requires command")
		}
		return json.Marshal(struct {
			Transport string            `json:"transport"`
			Command   string            `json:"command"`
			Args      []string          `json:"args,omitempty"`
			Env       map[string]string `json:"env,omitempty"`
			Cwd       string            `json:"cwd,omitempty"`
		}{
			Transport: "stdio",
			Command:   v.Command,
			Args:      v.Args,
			Env:       v.Env,
			Cwd:       v.Cwd,
		})
	case *HTTPTransport:
		if v == nil {
			return nil, errors.New("domain: nil http transport")
		}
		if err := validateHTTPURL(v.URL); err != nil {
			return nil, err
		}
		auth := v.Auth
		if auth.Kind == "" {
			auth.Kind = HTTPAuthNone
		}
		if err := auth.Validate(); err != nil {
			return nil, err
		}
		if v.SSE && auth.Kind == HTTPAuthOAuth {
			return nil, errors.New("domain: OAuth sign-in needs Streamable HTTP; legacy SSE servers take auth headers")
		}
		return json.Marshal(struct {
			Transport string   `json:"transport"`
			URL       string   `json:"url"`
			Auth      HTTPAuth `json:"auth"`
		}{
			Transport: v.TransportKind(),
			URL:       v.URL,
			Auth:      auth,
		})
	default:
		return nil, fmt.Errorf("domain: unsupported mcp transport %T", t)
	}
}

func UnmarshalMCPTransport(data []byte) (MCPTransport, error) {
	var head struct {
		Transport string `json:"transport"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return nil, fmt.Errorf("domain: decode mcp transport: %w", err)
	}
	switch head.Transport {
	case "stdio":
		var raw struct {
			Transport string            `json:"transport"`
			Command   string            `json:"command"`
			Args      []string          `json:"args"`
			Env       map[string]string `json:"env"`
			Cwd       string            `json:"cwd"`
		}
		dec := json.NewDecoder(bytes.NewReader(data))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&raw); err != nil {
			return nil, fmt.Errorf("domain: invalid stdio transport: %w", err)
		}
		if raw.Command == "" {
			return nil, errors.New("domain: stdio transport requires command")
		}
		return &StdioTransport{
			Command: raw.Command,
			Args:    raw.Args,
			Env:     raw.Env,
			Cwd:     raw.Cwd,
		}, nil
	case "http", "sse":
		var raw struct {
			Transport string    `json:"transport"`
			URL       string    `json:"url"`
			Auth      *HTTPAuth `json:"auth"`
		}
		dec := json.NewDecoder(bytes.NewReader(data))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&raw); err != nil {
			return nil, fmt.Errorf("domain: invalid http transport: %w", err)
		}
		if err := validateHTTPURL(raw.URL); err != nil {
			return nil, err
		}
		auth := HTTPAuth{Kind: HTTPAuthNone}
		if raw.Auth != nil {
			auth = *raw.Auth
		}
		if err := auth.Validate(); err != nil {
			return nil, err
		}
		if head.Transport == "sse" && auth.Kind == HTTPAuthOAuth {
			return nil, errors.New("domain: OAuth sign-in needs Streamable HTTP; legacy SSE servers take auth headers")
		}
		return &HTTPTransport{
			URL:  raw.URL,
			Auth: auth,
			SSE:  head.Transport == "sse",
		}, nil
	default:
		return nil, fmt.Errorf("domain: unknown mcp transport %q", head.Transport)
	}
}

func validateHTTPURL(raw string) error {
	if raw == "" {
		return errors.New("domain: http transport requires url")
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("domain: invalid http transport url %q", raw)
	}
	return nil
}

func (s MCPServer) MarshalJSON() ([]byte, error) {
	transportJSON, err := MarshalMCPTransport(s.Transport)
	if err != nil {
		return nil, err
	}
	return json.Marshal(struct {
		ID          ServerID        `json:"id"`
		Name        string          `json:"name"`
		Enabled     bool            `json:"enabled"`
		Transport   json.RawMessage `json:"transport"`
		AutoApprove bool            `json:"autoApprove,omitempty"`
	}{
		ID:          s.ID,
		Name:        s.Name,
		Enabled:     s.Enabled,
		Transport:   transportJSON,
		AutoApprove: s.AutoApprove,
	})
}

func (s *MCPServer) UnmarshalJSON(data []byte) error {
	var raw struct {
		ID          ServerID        `json:"id"`
		Name        string          `json:"name"`
		Enabled     bool            `json:"enabled"`
		Transport   json.RawMessage `json:"transport"`
		AutoApprove bool            `json:"autoApprove"`
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&raw); err != nil {
		return fmt.Errorf("domain: decode mcp server: %w", err)
	}
	if err := raw.ID.Validate(); err != nil {
		return err
	}
	if raw.Name == "" {
		return errors.New("domain: mcp server requires name")
	}
	transport, err := UnmarshalMCPTransport(raw.Transport)
	if err != nil {
		return err
	}
	*s = MCPServer{
		ID:          raw.ID,
		Name:        raw.Name,
		Enabled:     raw.Enabled,
		Transport:   transport,
		AutoApprove: raw.AutoApprove,
	}
	return nil
}

type ApprovalMode string

const (
	ApprovalAsk  ApprovalMode = "ask"
	ApprovalAuto ApprovalMode = "auto"
)

func (m ApprovalMode) Valid() bool {
	return m == ApprovalAsk || m == ApprovalAuto
}

type ToolPolicy struct {
	Tool string       `json:"tool"`
	Mode ApprovalMode `json:"mode"`
}

type SkillSource string

const (
	SkillSourceInstalled SkillSource = "installed"
	SkillSourceLinked    SkillSource = "linked"
)

func (s SkillSource) Valid() bool {
	return s == SkillSourceInstalled || s == SkillSourceLinked
}

type Skill struct {
	Name          SkillName   `json:"name"`
	Description   string      `json:"description"`
	Dir           string      `json:"dir"`
	Source        SkillSource `json:"source"`
	Enabled       bool        `json:"enabled"`
	Compatibility string      `json:"compatibility,omitempty"`
	HasScripts    bool        `json:"hasScripts"`
	Warnings      []string    `json:"warnings,omitempty"`
	// Origin is set for skills installed from GitHub or skills.sh.
	Origin *SkillOrigin `json:"origin,omitempty"`
}

// SkillOrigin records where a remotely installed skill came from.
type SkillOrigin struct {
	// Source is the "owner/repo[/path][@skill]" it was installed from.
	Source string `json:"source"`
	URL    string `json:"url"`
	Commit string `json:"commit,omitempty"`
}

type ArtifactKind string

const (
	ArtifactHTML     ArtifactKind = "html"
	ArtifactReact    ArtifactKind = "react"
	ArtifactSVG      ArtifactKind = "svg"
	ArtifactMermaid  ArtifactKind = "mermaid"
	ArtifactMarkdown ArtifactKind = "markdown"
)

func (k ArtifactKind) Valid() bool {
	switch k {
	case ArtifactHTML, ArtifactReact, ArtifactSVG, ArtifactMermaid, ArtifactMarkdown:
		return true
	default:
		return false
	}
}

type Artifact struct {
	ID             ArtifactID     `json:"id"`
	ConversationID ConversationID `json:"conversationId"`
	Kind           ArtifactKind   `json:"kind"`
	Title          string         `json:"title"`
}

type ArtifactVersion struct {
	ArtifactID ArtifactID `json:"artifactId"`
	Version    int        `json:"version"`
	MessageID  MessageID  `json:"messageId"`
	Content    string     `json:"content"`
	CreatedAt  time.Time  `json:"createdAt"`
}

type AppSettings struct {
	DefaultModel      *ModelRef `json:"defaultModel,omitempty"`
	TitleModel        *ModelRef `json:"titleModel,omitempty"`
	MaxSteps          int       `json:"maxSteps"`
	SearchBackend     string    `json:"searchBackend,omitempty"`
	RunCommandEnabled bool      `json:"runCommandEnabled"`
	AllowedReadPaths  []string  `json:"allowedReadPaths,omitempty"`
	LinkedSkillDirs   []string  `json:"linkedSkillDirs,omitempty"`
	// SummarizeThinking has the title model write a short line for each
	// stretch of a model's thinking, which the app shows in its place.
	SummarizeThinking bool `json:"summarizeThinking"`
	// Accent colors highlights and selected controls: a preset's name
	// ("amber", "blue", ...), "system" for the desktop's accent, or a
	// "#rrggbb" of the user's own. Empty is the default, amber.
	Accent string `json:"accent,omitempty"`
}

func DefaultAppSettings() AppSettings {
	return AppSettings{
		MaxSteps:          20,
		RunCommandEnabled: true,
		SummarizeThinking: true,
	}
}
