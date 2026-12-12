package sandbox_test

import (
	"strings"
	"testing"

	"github.com/IMCurie/ai-chatbot/internal/sandbox"
)

func TestGenerateProfileRulesAndValidation(t *testing.T) {
	if _, err := sandbox.GenerateProfile(sandbox.PolicyConfig{}); err == nil {
		t.Fatal("expected error when WorkspaceDir is empty")
	}

	ws := t.TempDir()
	extra := t.TempDir()

	if _, err := sandbox.GenerateProfile(sandbox.PolicyConfig{
		WorkspaceDir:  ws,
		ExtraReadDirs: []string{"/tmp/bad\npath"},
	}); err == nil {
		t.Fatal("expected error for path containing newline")
	}

	profile, err := sandbox.GenerateProfile(sandbox.PolicyConfig{
		WorkspaceDir:  ws,
		HomeDir:       "/Users/example",
		ExtraReadDirs: []string{extra},
		Network:       false,
	})
	if err != nil {
		t.Fatalf("GenerateProfile: %v", err)
	}

	for _, want := range []string{
		"(deny default)",
		"(deny network*)",
		"/Users/example/.local",
		"/Users/example/.cargo",
		"/Users/example/.pyenv",
		"/Users/example/.nvm",
		"/Users/example/.bun",
		"/Users/example/Library/Python",
	} {
		if !strings.Contains(profile, want) {
			t.Fatalf("expected profile to contain %q", want)
		}
	}

	netProfile, err := sandbox.GenerateProfile(sandbox.PolicyConfig{
		WorkspaceDir: ws,
		Network:      true,
	})
	if err != nil {
		t.Fatalf("GenerateProfile network=true: %v", err)
	}
	if !strings.Contains(netProfile, "(allow network*)") {
		t.Fatal("expected (allow network*) when Network=true")
	}
}
