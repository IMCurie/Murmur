package command_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/IMCurie/ai-chatbot/internal/sandbox"
	"github.com/IMCurie/ai-chatbot/internal/tools/command"
)

func TestRunCommandPreparesInputsOnceAndExecutesInSandbox(t *testing.T) {
	base := t.TempDir()
	appDataDir := filepath.Join(base, "appdata")
	wsDir := filepath.Join(appDataDir, "workspaces", "conv-cmd")

	var prepareCalls atomic.Int32
	tool, err := command.New(command.Config{
		WorkspaceDir: wsDir,
		AppDataDir:   appDataDir,
		PrepareInputs: func(_ context.Context, inputsDir string) error {
			prepareCalls.Add(1)
			return os.WriteFile(filepath.Join(inputsDir, "notes.txt"), []byte("attached-note"), 0o644)
		},
	})
	if err != nil {
		t.Fatalf("command.New: %v", err)
	}

	out1, err := tool.Call(context.Background(), json.RawMessage(`{"command":"cat inputs/notes.txt > summary.txt && cat summary.txt"}`), nil)
	if err != nil {
		t.Fatalf("Call 1: %v", err)
	}

	var res1 struct {
		Stdout       string                  `json:"stdout"`
		Stderr       string                  `json:"stderr"`
		ExitCode     int                     `json:"exitCode"`
		ChangedFiles []sandbox.WorkspaceFile `json:"changedFiles"`
		Truncated    bool                    `json:"truncated"`
	}
	if err := json.Unmarshal(out1, &res1); err != nil {
		t.Fatalf("unmarshal res1: %v", err)
	}
	if res1.ExitCode != 0 || strings.TrimSpace(res1.Stdout) != "attached-note" {
		t.Fatalf("unexpected res1: %+v", res1)
	}
	if len(res1.ChangedFiles) != 1 || res1.ChangedFiles[0].Path != "summary.txt" {
		t.Fatalf("expected only summary.txt in changedFiles (not pre-cloned inputs), got %+v", res1.ChangedFiles)
	}

	if _, err := tool.Call(context.Background(), json.RawMessage(`{"command":"echo second"}`), nil); err != nil {
		t.Fatalf("Call 2: %v", err)
	}
	if prepareCalls.Load() != 1 {
		t.Fatalf("expected PrepareInputs to run once, ran %d times", prepareCalls.Load())
	}
}

func TestRunCommandPassesNetworkAndReportsTimeout(t *testing.T) {
	wsDir := t.TempDir()
	var gotReq sandbox.RunRequest
	tool, err := command.New(command.Config{
		WorkspaceDir: wsDir,
		Runner: func(_ context.Context, req sandbox.RunRequest) (sandbox.RunResult, error) {
			gotReq = req
			return sandbox.RunResult{ExitCode: -1, Stdout: "partial"}, context.DeadlineExceeded
		},
	})
	if err != nil {
		t.Fatalf("command.New: %v", err)
	}

	out, err := tool.Call(context.Background(), json.RawMessage(`{"command":"sleep 10","network":true,"timeoutSeconds":5}`), nil)
	if err != nil {
		t.Fatalf("Call timeout should return structured result, got err: %v", err)
	}
	if !gotReq.Network {
		t.Fatal("expected Network=true to be forwarded")
	}
	if gotReq.Timeout.Seconds() != 5 {
		t.Fatalf("expected 5s timeout, got %v", gotReq.Timeout)
	}

	var res struct {
		TimedOut bool   `json:"timedOut"`
		Stderr   string `json:"stderr"`
		Stdout   string `json:"stdout"`
	}
	if err := json.Unmarshal(out, &res); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !res.TimedOut || !strings.Contains(res.Stderr, "timed out") || res.Stdout != "partial" {
		t.Fatalf("unexpected timeout response: %+v", res)
	}
}
