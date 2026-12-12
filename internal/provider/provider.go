package provider

import (
	"fmt"
	"maps"
	"sync"

	"github.com/IMCurie/ai-chatbot/internal/domain"
	"github.com/IMCurie/ai-chatbot/internal/provider/anthropic"
	"github.com/IMCurie/ai-chatbot/internal/provider/core"
	"github.com/IMCurie/ai-chatbot/internal/provider/gemini"
	"github.com/IMCurie/ai-chatbot/internal/provider/openaichat"
	"github.com/IMCurie/ai-chatbot/internal/provider/openairesponses"
)

type Adapter = core.Adapter
type Factory = core.Factory
type ToolSpec = core.ToolSpec
type NativeToolKind = core.NativeToolKind
type NativeTool = core.NativeTool
type ModelOptions = core.ModelOptions
type AttachmentLoader = core.AttachmentLoader
type StepRequest = core.StepRequest
type StepResult = core.StepResult
type FinishReason = core.FinishReason

const (
	NativeWebSearch = core.NativeWebSearch

	FinishStop          = core.FinishStop
	FinishToolCalls     = core.FinishToolCalls
	FinishLength        = core.FinishLength
	FinishContentFilter = core.FinishContentFilter
	FinishError         = core.FinishError
	FinishOther         = core.FinishOther
)

var defaultFactories = map[domain.ProviderKind]Factory{
	domain.ProviderAnthropic:        anthropic.New,
	domain.ProviderOpenAI:           openairesponses.New,
	domain.ProviderGoogle:           gemini.New,
	domain.ProviderDeepSeek:         openaichat.New,
	domain.ProviderOpenRouter:       openaichat.New,
	domain.ProviderOllama:           openaichat.New,
	domain.ProviderOpenAICompatible: openaichat.New,
}

type Registry struct {
	mu        sync.RWMutex
	factories map[domain.ProviderKind]Factory
}

func NewRegistry() *Registry {
	return &Registry{
		factories: maps.Clone(defaultFactories),
	}
}

func (r *Registry) Register(kind domain.ProviderKind, factory Factory) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.factories == nil {
		r.factories = make(map[domain.ProviderKind]Factory)
	}
	r.factories[kind] = factory
}

func (r *Registry) Supports(kind domain.ProviderKind) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	_, ok := r.factories[kind]
	return ok
}

func (r *Registry) New(cfg domain.ProviderConfig, apiKey string) (Adapter, error) {
	r.mu.RLock()
	factory, ok := r.factories[cfg.Kind]
	r.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("provider: unsupported kind %q", cfg.Kind)
	}
	return factory(cfg, apiKey)
}

func New(cfg domain.ProviderConfig, apiKey string) (Adapter, error) {
	factory, ok := defaultFactories[cfg.Kind]
	if !ok {
		return nil, fmt.Errorf("provider: unsupported kind %q", cfg.Kind)
	}
	return factory(cfg, apiKey)
}

func DefaultBaseURL(kind domain.ProviderKind) string {
	return core.DefaultBaseURL(kind)
}

func FormatArtifactReference(p domain.ArtifactPart) string {
	return core.FormatArtifactReference(p)
}
