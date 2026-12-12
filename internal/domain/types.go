package domain

type Role string

const (
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
	RoleSystem    Role = "system"
)

func (r Role) Valid() bool {
	switch r {
	case RoleUser, RoleAssistant, RoleSystem:
		return true
	default:
		return false
	}
}

type MessageStatus string

const (
	StatusStreaming        MessageStatus = "streaming"
	StatusComplete         MessageStatus = "complete"
	StatusAwaitingApproval MessageStatus = "awaiting-approval"
	StatusAborted          MessageStatus = "aborted"
	StatusError            MessageStatus = "error"
)

func (s MessageStatus) Valid() bool {
	switch s {
	case StatusStreaming, StatusComplete, StatusAwaitingApproval, StatusAborted, StatusError:
		return true
	default:
		return false
	}
}

type RunState string

const (
	RunIdle             RunState = "idle"
	RunStarting         RunState = "starting"
	RunStreaming        RunState = "streaming"
	RunRunningTools     RunState = "running-tools"
	RunAwaitingApproval RunState = "awaiting-approval"
	RunComplete         RunState = "complete"
	RunAborted          RunState = "aborted"
	RunError            RunState = "error"
)

func (s RunState) Valid() bool {
	switch s {
	case RunIdle, RunStarting, RunStreaming, RunRunningTools, RunAwaitingApproval, RunComplete, RunAborted, RunError:
		return true
	default:
		return false
	}
}

type Usage struct {
	InputTokens  int `json:"inputTokens"`
	OutputTokens int `json:"outputTokens"`
}

type ModelRef struct {
	Provider ProviderID `json:"provider"`
	Model    string     `json:"model"`
}

type ModelCaps struct {
	Vision          bool `json:"vision"`
	PDF             bool `json:"pdf"`
	Reasoning       bool `json:"reasoning"`
	Tools           bool `json:"tools"`
	NativeWebSearch bool `json:"nativeWebSearch"`
}

type ModelInfo struct {
	Ref           ModelRef  `json:"ref"`
	DisplayName   string    `json:"displayName"`
	ContextWindow int       `json:"contextWindow"`
	Caps          ModelCaps `json:"caps"`
	Enabled       bool      `json:"enabled"`
}

type ProviderKind string

const (
	ProviderAnthropic        ProviderKind = "anthropic"
	ProviderOpenAI           ProviderKind = "openai"
	ProviderGoogle           ProviderKind = "google"
	ProviderDeepSeek         ProviderKind = "deepseek"
	ProviderOpenRouter       ProviderKind = "openrouter"
	ProviderOllama           ProviderKind = "ollama"
	ProviderOpenAICompatible ProviderKind = "openai-compatible"
)

func (k ProviderKind) Valid() bool {
	switch k {
	case ProviderAnthropic,
		ProviderOpenAI,
		ProviderGoogle,
		ProviderDeepSeek,
		ProviderOpenRouter,
		ProviderOllama,
		ProviderOpenAICompatible:
		return true
	default:
		return false
	}
}

type ProviderConfig struct {
	ID      ProviderID        `json:"id"`
	Kind    ProviderKind      `json:"kind"`
	Name    string            `json:"name"`
	BaseURL string            `json:"baseURL,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`
}

type Metadata map[string]map[string]any

func CloneMetadata(m Metadata) Metadata {
	if m == nil {
		return nil
	}
	out := make(Metadata, len(m))
	for k, inner := range m {
		if inner == nil {
			out[k] = nil
			continue
		}
		copied := make(map[string]any, len(inner))
		for ik, iv := range inner {
			copied[ik] = iv
		}
		out[k] = copied
	}
	return out
}
