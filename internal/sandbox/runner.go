package sandbox

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/IMCurie/ai-chatbot/internal/shellenv"
)

const (
	DefaultTimeout   = 120 * time.Second
	MaxOutputBytes   = 100 * 1024
	sandboxExecPath  = "/usr/bin/sandbox-exec"
	truncationNotice = "\n...[output truncated at 100 KB]"
)

type RunRequest struct {
	Command          string
	WorkspaceDir     string
	AppDataDir       string
	HomeDir          string
	AllowedSkillDirs []string
	ExtraReadDirs    []string
	Env              map[string]string
	Network          bool
	Timeout          time.Duration
}

type WorkspaceFile struct {
	Path    string    `json:"path"`
	Size    int64     `json:"size"`
	ModTime time.Time `json:"modTime"`
}

type RunResult struct {
	Stdout       string          `json:"stdout"`
	Stderr       string          `json:"stderr"`
	ExitCode     int             `json:"exitCode"`
	ChangedFiles []WorkspaceFile `json:"changedFiles,omitempty"`
	Truncated    bool            `json:"truncated,omitempty"`
	TimedOut     bool            `json:"timedOut,omitempty"`
}

func Run(ctx context.Context, req RunRequest) (RunResult, error) {
	if strings.TrimSpace(req.Command) == "" {
		return RunResult{}, errors.New("sandbox: command is required")
	}
	if strings.TrimSpace(req.WorkspaceDir) == "" {
		return RunResult{}, errors.New("sandbox: workspace dir is required")
	}

	wsDir, err := canonicalPath(req.WorkspaceDir)
	if err != nil {
		return RunResult{}, fmt.Errorf("sandbox: resolve workspace: %w", err)
	}

	tmpDir := filepath.Join(wsDir, ".tmp")
	cacheDir := filepath.Join(wsDir, ".cache")
	pipCache := filepath.Join(cacheDir, "pip")
	uvCache := filepath.Join(cacheDir, "uv")
	npmCache := filepath.Join(cacheDir, "npm")
	for _, d := range []string{wsDir, tmpDir, cacheDir, pipCache, uvCache, npmCache} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return RunResult{}, fmt.Errorf("sandbox: prepare workspace dir %s: %w", d, err)
		}
	}

	profile, err := GenerateProfile(PolicyConfig{
		WorkspaceDir:     wsDir,
		AppDataDir:       req.AppDataDir,
		HomeDir:          req.HomeDir,
		AllowedSkillDirs: req.AllowedSkillDirs,
		ExtraReadDirs:    req.ExtraReadDirs,
		Network:          req.Network,
	})
	if err != nil {
		return RunResult{}, err
	}

	profileFile, err := os.CreateTemp("", "ai-chatbot-sandbox-*.sb")
	if err != nil {
		return RunResult{}, fmt.Errorf("sandbox: create profile file: %w", err)
	}
	profilePath := profileFile.Name()
	defer os.Remove(profilePath)

	if _, err := profileFile.WriteString(profile); err != nil {
		profileFile.Close()
		return RunResult{}, fmt.Errorf("sandbox: write profile file: %w", err)
	}
	if err := profileFile.Close(); err != nil {
		return RunResult{}, fmt.Errorf("sandbox: close profile file: %w", err)
	}

	before, err := snapshotWorkspace(wsDir)
	if err != nil {
		return RunResult{}, fmt.Errorf("sandbox: snapshot workspace before run: %w", err)
	}

	timeout := req.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	baseEnv := req.Env
	if baseEnv == nil {
		baseEnv = currentEnvMap()
	}
	envOverrides := map[string]string{
		"TMPDIR":           tmpDir,
		"XDG_CACHE_HOME":   cacheDir,
		"PIP_CACHE_DIR":    pipCache,
		"UV_CACHE_DIR":     uvCache,
		"NPM_CONFIG_CACHE": npmCache,
	}

	cmd := exec.CommandContext(runCtx, sandboxExecPath, "-f", profilePath, "/bin/sh", "-c", req.Command)
	cmd.Dir = wsDir
	cmd.Env = shellenv.Environ(baseEnv, envOverrides)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if errors.Is(err, syscall.ESRCH) {
			return nil
		}
		return err
	}
	cmd.WaitDelay = 2 * time.Second

	stdoutBuf := newLimitedBuffer(MaxOutputBytes)
	stderrBuf := newLimitedBuffer(MaxOutputBytes)
	cmd.Stdout = stdoutBuf
	cmd.Stderr = stderrBuf

	runErr := cmd.Run()

	after, snapErr := snapshotWorkspace(wsDir)
	if snapErr != nil {
		return RunResult{}, fmt.Errorf("sandbox: snapshot workspace after run: %w", snapErr)
	}

	res := RunResult{
		Stdout:       stdoutBuf.String(),
		Stderr:       stderrBuf.String(),
		ChangedFiles: diffSnapshots(before, after),
		Truncated:    stdoutBuf.truncated || stderrBuf.truncated,
	}

	if runErr == nil {
		res.ExitCode = 0
		return res, nil
	}

	if errors.Is(runCtx.Err(), context.DeadlineExceeded) && ctx.Err() == nil {
		res.ExitCode = -1
		res.TimedOut = true
		return res, context.DeadlineExceeded
	}
	if ctx.Err() != nil {
		res.ExitCode = -1
		return res, ctx.Err()
	}

	var exitErr *exec.ExitError
	if errors.As(runErr, &exitErr) {
		res.ExitCode = exitErr.ExitCode()
		return res, nil
	}

	return res, fmt.Errorf("sandbox: run command: %w", runErr)
}

func currentEnvMap() map[string]string {
	entries := os.Environ()
	out := make(map[string]string, len(entries))
	for _, e := range entries {
		k, v, ok := strings.Cut(e, "=")
		if ok && k != "" {
			out[k] = v
		}
	}
	return out
}

func snapshotWorkspace(root string) (map[string]WorkspaceFile, error) {
	files := make(map[string]WorkspaceFile)
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if path == root {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if rel == ".tmp" || rel == ".cache" {
				return filepath.SkipDir
			}
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		slashRel := filepath.ToSlash(rel)
		files[slashRel] = WorkspaceFile{
			Path:    slashRel,
			Size:    info.Size(),
			ModTime: info.ModTime(),
		}
		return nil
	})
	return files, err
}

func diffSnapshots(before, after map[string]WorkspaceFile) []WorkspaceFile {
	var changed []WorkspaceFile
	for path, cur := range after {
		prev, existed := before[path]
		if !existed || prev.Size != cur.Size || !prev.ModTime.Equal(cur.ModTime) {
			changed = append(changed, cur)
		}
	}
	slices.SortFunc(changed, func(a, b WorkspaceFile) int {
		return strings.Compare(a.Path, b.Path)
	})
	return changed
}

type limitedBuffer struct {
	limit     int
	buf       bytes.Buffer
	truncated bool
}

func newLimitedBuffer(limit int) *limitedBuffer {
	return &limitedBuffer{limit: limit}
}

func (l *limitedBuffer) Write(p []byte) (int, error) {
	origLen := len(p)
	if l.buf.Len() >= l.limit {
		l.truncated = true
		return origLen, nil
	}
	remaining := l.limit - l.buf.Len()
	if len(p) > remaining {
		l.buf.Write(p[:remaining])
		l.truncated = true
		return origLen, nil
	}
	l.buf.Write(p)
	return origLen, nil
}

func (l *limitedBuffer) String() string {
	b := l.buf.Bytes()
	if !l.truncated {
		return string(b)
	}
	for len(b) > 0 && !utf8.Valid(b) {
		b = b[:len(b)-1]
	}
	return string(b) + truncationNotice
}
