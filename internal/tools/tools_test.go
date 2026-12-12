package tools_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/IMCurie/ai-chatbot/internal/domain"
	"github.com/IMCurie/ai-chatbot/internal/stream"
	"github.com/IMCurie/ai-chatbot/internal/tools"
)

type stubTool struct {
	name string
}

func (s stubTool) Spec() tools.Spec {
	return tools.Spec{
		Name:        s.name,
		Description: "stub",
		InputSchema: json.RawMessage(`{"type":"object"}`),
	}
}

func (s stubTool) Call(_ context.Context, _ json.RawMessage, _ func(stream.Chunk) error) (json.RawMessage, error) {
	return json.RawMessage(`{"ok":true}`), nil
}

func TestRegistryOrderCloneAndDuplicateRejection(t *testing.T) {
	reg, err := tools.NewRegistry(stubTool{name: "alpha"}, stubTool{name: "beta"})
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	if err := reg.Register(stubTool{name: "alpha"}); !errors.Is(err, tools.ErrDuplicateTool) {
		t.Fatalf("expected ErrDuplicateTool, got %v", err)
	}
	if err := reg.Register(nil); !errors.Is(err, tools.ErrInvalidTool) {
		t.Fatalf("expected ErrInvalidTool for nil, got %v", err)
	}

	clone := reg.Clone()
	if err := clone.Register(stubTool{name: "gamma"}); err != nil {
		t.Fatalf("clone.Register: %v", err)
	}

	if _, ok := reg.Get("gamma"); ok {
		t.Fatal("mutating clone should not affect original registry")
	}
	specs := clone.Specs()
	if len(specs) != 3 || specs[0].Name != "alpha" || specs[1].Name != "beta" || specs[2].Name != "gamma" {
		t.Fatalf("unexpected specs order: %+v", specs)
	}
}

func TestNeedsApprovalPoliciesAndNetworkOverride(t *testing.T) {
	autoTools := []string{
		tools.NameWebSearch,
		tools.NameWebFetch,
		tools.NameCreateArtifact,
		tools.NameUpdateArtifact,
		tools.NameLoadSkill,
		tools.NameReadSkillFile,
	}
	for _, name := range autoTools {
		if tools.NeedsApproval(name, nil, nil, nil) {
			t.Fatalf("expected %s to default to auto approval", name)
		}
	}

	if !tools.NeedsApproval(tools.NameRunCommand, json.RawMessage(`{"command":"ls"}`), nil, nil) {
		t.Fatal("expected run_command to require approval by default")
	}
	if !tools.NeedsApproval("mcp__fs__read_file", nil, nil, nil) {
		t.Fatal("expected mcp__* tool to require approval by default")
	}

	if tools.NeedsApproval(tools.NameRunCommand, json.RawMessage(`{"command":"ls"}`), nil, map[string]bool{tools.NameRunCommand: true}) {
		t.Fatal("expected non-network run_command to be skipped when sessionAllowed")
	}

	netInput := json.RawMessage(`{"command":"curl https://example.com","network":true}`)
	if !tools.NeedsApproval(
		tools.NameRunCommand,
		netInput,
		map[string]domain.ApprovalMode{tools.NameRunCommand: domain.ApprovalAuto},
		map[string]bool{tools.NameRunCommand: true},
	) {
		t.Fatal("expected run_command with network:true to ALWAYS require approval")
	}

	if !tools.NeedsApproval(
		tools.NameWebFetch,
		nil,
		map[string]domain.ApprovalMode{tools.NameWebFetch: domain.ApprovalAsk},
		nil,
	) {
		t.Fatal("expected explicit policy ask to override auto default")
	}

	if tools.NeedsApproval(
		"mcp__fs__read_file",
		nil,
		map[string]domain.ApprovalMode{"mcp__fs__read_file": domain.ApprovalAuto},
		nil,
	) {
		t.Fatal("expected explicit policy auto to allow mcp tool")
	}
}

func TestTruncationHelpers(t *testing.T) {
	multiByte := strings.Repeat("界", 50)
	got, truncated := tools.TruncateString(multiByte, 20)
	if !truncated {
		t.Fatal("expected truncation")
	}
	if !utf8.ValidString(got) {
		t.Fatal("truncated string broke UTF-8 boundary")
	}
	if !strings.Contains(got, "truncated") {
		t.Fatal("expected truncation notice")
	}

	largeJSON := json.RawMessage(`{"data":"` + strings.Repeat("x", 500) + `"}`)
	out, truncated := tools.TruncateOutput(largeJSON, 200)
	if !truncated {
		t.Fatal("expected JSON output truncation")
	}
	var parsed map[string]any
	if err := json.Unmarshal(out, &parsed); err != nil {
		t.Fatalf("truncated output is not valid JSON: %v", err)
	}
	if parsed["truncated"] != true {
		t.Fatalf("expected truncated=true in JSON output, got %v", parsed)
	}
}
