package app

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/IMCurie/ai-chatbot/internal/domain"
	"github.com/IMCurie/ai-chatbot/internal/provider"
	"github.com/IMCurie/ai-chatbot/internal/stream"
)

func FixtureAdapterFactory(cfg domain.ProviderConfig, _ string) (provider.Adapter, error) {
	return &fixtureAdapter{providerID: cfg.ID}, nil
}

type fixtureAdapter struct {
	providerID domain.ProviderID
}

func (a *fixtureAdapter) Validate(_ context.Context) error {
	return nil
}

func (a *fixtureAdapter) ListModels(_ context.Context) ([]domain.ModelInfo, error) {
	return []domain.ModelInfo{
		{
			Ref:           domain.ModelRef{Provider: a.providerID, Model: "fixture-chat"},
			DisplayName:   "Fixture Chat",
			ContextWindow: 128000,
			Caps: domain.ModelCaps{
				Vision:          true,
				PDF:             true,
				Reasoning:       true,
				Tools:           true,
				NativeWebSearch: true,
			},
			Enabled: true,
		},
	}, nil
}

func (a *fixtureAdapter) Step(ctx context.Context, req provider.StepRequest, emit func(stream.Chunk) error) (provider.StepResult, error) {
	if hasToolOutputInLastAssistant(req.History) {
		return emitFixtureText(ctx, emit, "Fixture tool step completed.")
	}

	userText := lastUserText(req.History)
	lower := strings.ToLower(userText)

	if strings.Contains(lower, "create artifact") && hasToolSpec(req.Tools, "create_artifact") {
		input := json.RawMessage(`{"title":"Fixture Card","kind":"html","content":"<h1>Hello from Fixture Artifact</h1>"}`)
		if err := emit(stream.ToolInputAvailableChunk{
			ToolCallID: "fixture-call-artifact",
			ToolName:   "create_artifact",
			Input:      input,
		}); err != nil {
			return provider.StepResult{}, err
		}
		return provider.StepResult{
			Finish: provider.FinishToolCalls,
			Usage:  domain.Usage{InputTokens: 12, OutputTokens: 16},
		}, nil
	}

	if strings.Contains(lower, "run command") && hasToolSpec(req.Tools, "run_command") {
		input := json.RawMessage(`{"command":"echo fixture"}`)
		if err := emit(stream.ToolInputAvailableChunk{
			ToolCallID: "fixture-call-command",
			ToolName:   "run_command",
			Input:      input,
		}); err != nil {
			return provider.StepResult{}, err
		}
		return provider.StepResult{
			Finish: provider.FinishToolCalls,
			Usage:  domain.Usage{InputTokens: 10, OutputTokens: 12},
		}, nil
	}

	if strings.Contains(lower, "slow") {
		if err := emit(stream.TextStartChunk{ID: "fixture-text"}); err != nil {
			return provider.StepResult{}, err
		}
		for i := range 20 {
			select {
			case <-ctx.Done():
				return provider.StepResult{}, ctx.Err()
			case <-time.After(25 * time.Millisecond):
				if err := emit(stream.TextDeltaChunk{
					ID:    "fixture-text",
					Delta: fmt.Sprintf("chunk-%d ", i),
				}); err != nil {
					return provider.StepResult{}, err
				}
			}
		}
		if err := emit(stream.TextEndChunk{ID: "fixture-text"}); err != nil {
			return provider.StepResult{}, err
		}
		return provider.StepResult{
			Finish: provider.FinishStop,
			Usage:  domain.Usage{InputTokens: 10, OutputTokens: 20},
		}, nil
	}

	reply := "Fixture response"
	if userText != "" {
		reply = "Fixture response: " + userText
	}
	return emitFixtureText(ctx, emit, reply)
}

func emitFixtureText(ctx context.Context, emit func(stream.Chunk) error, text string) (provider.StepResult, error) {
	if err := ctx.Err(); err != nil {
		return provider.StepResult{}, err
	}
	if err := emit(stream.TextStartChunk{ID: "fixture-text"}); err != nil {
		return provider.StepResult{}, err
	}
	if err := emit(stream.TextDeltaChunk{ID: "fixture-text", Delta: text}); err != nil {
		return provider.StepResult{}, err
	}
	if err := emit(stream.TextEndChunk{ID: "fixture-text"}); err != nil {
		return provider.StepResult{}, err
	}
	return provider.StepResult{
		Finish: provider.FinishStop,
		Usage:  domain.Usage{InputTokens: 8, OutputTokens: len(text)},
	}, nil
}

func lastUserText(history []domain.Message) string {
	for i := len(history) - 1; i >= 0; i-- {
		if history[i].Role != domain.RoleUser {
			continue
		}
		var parts []string
		for _, p := range history[i].Parts {
			if tp, ok := p.(domain.TextPart); ok && strings.TrimSpace(tp.Text) != "" {
				parts = append(parts, tp.Text)
			}
		}
		if len(parts) > 0 {
			return strings.Join(parts, "\n")
		}
	}
	return ""
}

func hasToolOutputInLastAssistant(history []domain.Message) bool {
	if len(history) == 0 {
		return false
	}
	last := history[len(history)-1]
	if last.Role != domain.RoleAssistant {
		return false
	}
	for _, p := range last.Parts {
		if tp, ok := p.(domain.ToolPart); ok {
			if tp.State == domain.ToolOutputAvailable || tp.State == domain.ToolOutputError || tp.State == domain.ToolOutputDenied {
				return true
			}
		}
	}
	return false
}

func hasToolSpec(specs []provider.ToolSpec, name string) bool {
	for _, s := range specs {
		if s.Name == name {
			return true
		}
	}
	return false
}
