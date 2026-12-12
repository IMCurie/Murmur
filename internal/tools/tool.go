package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/IMCurie/ai-chatbot/internal/stream"
)

var (
	ErrToolNotFound  = errors.New("tools: tool not found")
	ErrDuplicateTool = errors.New("tools: duplicate tool name")
	ErrInvalidTool   = errors.New("tools: invalid tool")
)

type Spec struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"inputSchema"`
}

type Tool interface {
	Spec() Spec
	Call(ctx context.Context, input json.RawMessage, emit func(stream.Chunk) error) (json.RawMessage, error)
}

type Registry struct {
	mu    sync.RWMutex
	order []string
	tools map[string]Tool
}

func NewRegistry(initial ...Tool) (*Registry, error) {
	r := &Registry{
		tools: make(map[string]Tool, len(initial)),
	}
	for _, t := range initial {
		if err := r.Register(t); err != nil {
			return nil, err
		}
	}
	return r, nil
}

func (r *Registry) Register(t Tool) error {
	if t == nil {
		return fmt.Errorf("%w: nil tool", ErrInvalidTool)
	}
	spec := t.Spec()
	if spec.Name == "" {
		return fmt.Errorf("%w: empty tool name", ErrInvalidTool)
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if r.tools == nil {
		r.tools = make(map[string]Tool)
	}
	if _, exists := r.tools[spec.Name]; exists {
		return fmt.Errorf("%w: %s", ErrDuplicateTool, spec.Name)
	}
	r.tools[spec.Name] = t
	r.order = append(r.order, spec.Name)
	return nil
}

func (r *Registry) Get(name string) (Tool, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	t, ok := r.tools[name]
	return t, ok
}

func (r *Registry) Specs() []Spec {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Spec, 0, len(r.order))
	for _, name := range r.order {
		out = append(out, r.tools[name].Spec())
	}
	return out
}

func (r *Registry) Clone() *Registry {
	r.mu.RLock()
	defer r.mu.RUnlock()
	copied := make(map[string]Tool, len(r.tools))
	for k, v := range r.tools {
		copied[k] = v
	}
	return &Registry{
		order: slices.Clone(r.order),
		tools: copied,
	}
}
