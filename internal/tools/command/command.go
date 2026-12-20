package command

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/IMCurie/ai-chatbot/internal/sandbox"
	"github.com/IMCurie/ai-chatbot/internal/stream"
	"github.com/IMCurie/ai-chatbot/internal/tools"
)

const maxTimeoutSeconds = 600

type Config struct {
	WorkspaceDir     string
	AppDataDir       string
	HomeDir          string
	AllowedSkillDirs []string
	ExtraReadDirs    []string
	Env              map[string]string
	DefaultTimeout   time.Duration
	PrepareInputs    func(ctx context.Context, inputsDir string) error
	Runner           func(ctx context.Context, req sandbox.RunRequest) (sandbox.RunResult, error)
}

type Tool struct {
	cfg Config

	inputsMu       sync.Mutex
	inputsPrepared bool
}

func New(cfg Config) (*Tool, error) {
	if strings.TrimSpace(cfg.WorkspaceDir) == "" {
		return nil, errors.New("command: workspace dir is required")
	}
	if cfg.Runner == nil {
		cfg.Runner = sandbox.Run
	}
	if cfg.DefaultTimeout <= 0 {
		cfg.DefaultTimeout = sandbox.DefaultTimeout
	}
	return &Tool{cfg: cfg}, nil
}

func (t *Tool) Spec() tools.Spec {
	return tools.Spec{
		Name:        tools.NameRunCommand,
		Description: "Run a shell command inside the sandboxed conversation workspace. Files written to the workspace are reported in changedFiles.",
		InputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "description": {
      "type": "string",
      "description": "What the command does, in at most 10 words and in the user's language, shown to the user in place of the command (e.g. \"Clone the repo and list its files\")"
    },
    "command": {
      "type": "string",
      "description": "Shell command to execute in the workspace"
    },
    "network": {
      "type": "boolean",
      "description": "Set to true if the command requires network access",
      "default": false
    },
    "timeoutSeconds": {
      "type": "integer",
      "minimum": 1,
      "maximum": 600,
      "description": "Optional timeout in seconds (default 120)"
    }
  },
  "required": ["command"],
  "additionalProperties": false
}`),
	}
}

func (t *Tool) Call(ctx context.Context, input json.RawMessage, _ func(stream.Chunk) error) (json.RawMessage, error) {
	var args struct {
		Command        string `json:"command"`
		Network        bool   `json:"network"`
		TimeoutSeconds int    `json:"timeoutSeconds"`
	}
	if err := json.Unmarshal(input, &args); err != nil {
		return nil, fmt.Errorf("command: invalid input: %w", err)
	}
	cmd := strings.TrimSpace(args.Command)
	if cmd == "" {
		return nil, errors.New("command: command is required")
	}

	timeout := t.cfg.DefaultTimeout
	if args.TimeoutSeconds > 0 {
		if args.TimeoutSeconds > maxTimeoutSeconds {
			args.TimeoutSeconds = maxTimeoutSeconds
		}
		timeout = time.Duration(args.TimeoutSeconds) * time.Second
	}

	if err := t.ensureInputs(ctx); err != nil {
		return nil, fmt.Errorf("command: prepare inputs: %w", err)
	}

	res, err := t.cfg.Runner(ctx, sandbox.RunRequest{
		Command:          cmd,
		WorkspaceDir:     t.cfg.WorkspaceDir,
		AppDataDir:       t.cfg.AppDataDir,
		HomeDir:          t.cfg.HomeDir,
		AllowedSkillDirs: t.cfg.AllowedSkillDirs,
		ExtraReadDirs:    t.cfg.ExtraReadDirs,
		Env:              t.cfg.Env,
		Network:          args.Network,
		Timeout:          timeout,
	})
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil {
			res.TimedOut = true
			if res.Stderr != "" {
				res.Stderr += "\n"
			}
			res.Stderr += fmt.Sprintf("command timed out after %s", timeout)
		} else {
			return nil, err
		}
	}

	return json.Marshal(struct {
		Stdout       string                  `json:"stdout"`
		Stderr       string                  `json:"stderr"`
		ExitCode     int                     `json:"exitCode"`
		ChangedFiles []sandbox.WorkspaceFile `json:"changedFiles"`
		Truncated    bool                    `json:"truncated"`
		TimedOut     bool                    `json:"timedOut,omitempty"`
	}{
		Stdout:       res.Stdout,
		Stderr:       res.Stderr,
		ExitCode:     res.ExitCode,
		ChangedFiles: nonNilFiles(res.ChangedFiles),
		Truncated:    res.Truncated,
		TimedOut:     res.TimedOut,
	})
}

func (t *Tool) ensureInputs(ctx context.Context) error {
	if t.cfg.PrepareInputs == nil {
		return nil
	}
	t.inputsMu.Lock()
	defer t.inputsMu.Unlock()
	if t.inputsPrepared {
		return nil
	}
	inputsDir := filepath.Join(t.cfg.WorkspaceDir, "inputs")
	if err := os.MkdirAll(inputsDir, 0o755); err != nil {
		return err
	}
	if err := t.cfg.PrepareInputs(ctx, inputsDir); err != nil {
		return err
	}
	t.inputsPrepared = true
	return nil
}

func nonNilFiles(files []sandbox.WorkspaceFile) []sandbox.WorkspaceFile {
	if files == nil {
		return []sandbox.WorkspaceFile{}
	}
	return files
}
