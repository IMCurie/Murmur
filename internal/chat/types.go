package chat

import (
	"errors"
	"time"

	"github.com/IMCurie/ai-chatbot/internal/attach"
	"github.com/IMCurie/ai-chatbot/internal/domain"
	"github.com/IMCurie/ai-chatbot/internal/mcp"
	"github.com/IMCurie/ai-chatbot/internal/provider"
	"github.com/IMCurie/ai-chatbot/internal/secrets"
	"github.com/IMCurie/ai-chatbot/internal/skills"
	"github.com/IMCurie/ai-chatbot/internal/store"
)

type Trigger string

const (
	TriggerSubmit     Trigger = "submit"
	TriggerRegenerate Trigger = "regenerate"
	TriggerContinue   Trigger = "continue"
)

func (t Trigger) Valid() bool {
	switch t {
	case TriggerSubmit, TriggerRegenerate, TriggerContinue:
		return true
	default:
		return false
	}
}

type UserInput struct {
	ID    domain.MessageID  `json:"id"`
	Text  string            `json:"text"`
	Files []domain.FilePart `json:"files,omitempty"`
}

type ApprovalReply struct {
	ApprovalID   string `json:"approvalId"`
	Approved     bool   `json:"approved"`
	Reason       string `json:"reason,omitempty"`
	AllowSession bool   `json:"allowSession,omitempty"`
}

type RunOptions struct {
	WebSearch       bool     `json:"webSearch,omitempty"`
	ReasoningEffort string   `json:"reasoningEffort,omitempty"`
	Temperature     *float64 `json:"temperature,omitempty"`
	MaxTokens       int      `json:"maxTokens,omitempty"`
	// DisabledMCPServers hides these servers' tools from this run.
	DisabledMCPServers []string `json:"disabledMCPServers,omitempty"`
}

type StartRequest struct {
	ConversationID domain.ConversationID `json:"conversationId"`
	Trigger        Trigger               `json:"trigger"`
	ParentID       *domain.MessageID     `json:"parentId,omitempty"`
	UserMessage    *UserInput            `json:"userMessage,omitempty"`
	RegenerateID   *domain.MessageID     `json:"regenerateId,omitempty"`
	Approvals      []ApprovalReply       `json:"approvals,omitempty"`
	Model          domain.ModelRef       `json:"model"`
	Skills         []domain.SkillName    `json:"skills,omitempty"`
	Options        RunOptions            `json:"options,omitempty"`
	// Temporary and SystemPrompt set up a new conversation; both are
	// ignored once it exists.
	Temporary    bool   `json:"temporary,omitempty"`
	SystemPrompt string `json:"systemPrompt,omitempty"`
}

var (
	ErrBusy           = errors.New("chat: conversation already has an active run")
	ErrRunNotFound    = errors.New("chat: no active run for conversation")
	ErrInvalidRequest = errors.New("chat: invalid request")
)

type AdapterFactory func(cfg domain.ProviderConfig, apiKey string) (provider.Adapter, error)

type Config struct {
	Store                 *store.Store
	Attach                *attach.Store
	Secrets               secrets.Store
	Providers             *provider.Registry
	AdapterFactory        AdapterFactory
	Skills                *skills.Catalog
	MCP                   *mcp.Manager
	BaseEnv               map[string]string
	DataDir               string
	AppDataDir            string
	HomeDir               string
	FlushInterval         time.Duration
	OnRunState            func(domain.ConversationID, domain.RunState)
	OnConversationChanged func(domain.ConversationID)
	// OnModelsChanged is told when the run manager learns something about a
	// provider's models, such as that one of them thinks.
	OnModelsChanged func(domain.ProviderID)
}
