package sandbox_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/IMCurie/ai-chatbot/internal/sandbox"
)

func setupSandboxLayout(t *testing.T) (appDataDir, wsDir, skillDir string) {
	t.Helper()
	base := t.TempDir()
	appDataDir = filepath.Join(base, "appdata")
	wsDir = filepath.Join(appDataDir, "workspaces", "conv-1")
	skillDir = filepath.Join(appDataDir, "skills", "demo-skill")
	for _, d := range []string{wsDir, skillDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", d, err)
		}
	}
	return appDataDir, wsDir, skillDir
}

func TestSandboxWorkspaceWritableAndChangedFiles(t *testing.T) {
	appDataDir, wsDir, skillDir := setupSandboxLayout(t)

	res, err := sandbox.Run(context.Background(), sandbox.RunRequest{
		Command:          `echo "hello workspace" > report.txt && mkdir -p sub && printf "1234" > sub/data.csv && echo "tmp" > "$TMPDIR/scratch.tmp" && cat report.txt`,
		WorkspaceDir:     wsDir,
		AppDataDir:       appDataDir,
		AllowedSkillDirs: []string{skillDir},
	})
	if err != nil {
		t.Fatalf("sandbox.Run: %v", err)
	}
	if res.ExitCode != 0 {
		t.Fatalf("expected exit 0, got %d (stderr: %s)", res.ExitCode, res.Stderr)
	}
	if strings.TrimSpace(res.Stdout) != "hello workspace" {
		t.Fatalf("unexpected stdout: %q", res.Stdout)
	}
	if len(res.ChangedFiles) != 2 {
		t.Fatalf("expected 2 changed files (ignoring .tmp), got %+v", res.ChangedFiles)
	}
	if res.ChangedFiles[0].Path != "report.txt" || res.ChangedFiles[1].Path != "sub/data.csv" {
		t.Fatalf("unexpected changed files: %+v", res.ChangedFiles)
	}
}

func TestSandboxWriteBlockedOutsideWorkspace(t *testing.T) {
	appDataDir, wsDir, skillDir := setupSandboxLayout(t)
	homeDir, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("UserHomeDir: %v", err)
	}

	resSkill, err := sandbox.Run(context.Background(), sandbox.RunRequest{
		Command:          fmt.Sprintf(`echo bad > %q`, filepath.Join(skillDir, "evil.txt")),
		WorkspaceDir:     wsDir,
		AppDataDir:       appDataDir,
		AllowedSkillDirs: []string{skillDir},
	})
	if err != nil {
		t.Fatalf("sandbox.Run skill write: %v", err)
	}
	if resSkill.ExitCode == 0 {
		t.Fatalf("expected writing to skill dir to be blocked, got exit 0")
	}
	if _, statErr := os.Stat(filepath.Join(skillDir, "evil.txt")); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatal("evil.txt should not exist in skill dir")
	}

	probeFile := filepath.Join(homeDir, fmt.Sprintf(".ai-chatbot-sandbox-write-probe-%d", time.Now().UnixNano()))
	t.Cleanup(func() { _ = os.Remove(probeFile) })

	resHome, err := sandbox.Run(context.Background(), sandbox.RunRequest{
		Command:          fmt.Sprintf(`echo bad > %q`, probeFile),
		WorkspaceDir:     wsDir,
		AppDataDir:       appDataDir,
		AllowedSkillDirs: []string{skillDir},
	})
	if err != nil {
		t.Fatalf("sandbox.Run home write: %v", err)
	}
	if resHome.ExitCode == 0 {
		t.Fatalf("expected writing to $HOME to be blocked, got exit 0")
	}
	if _, statErr := os.Stat(probeFile); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatal("probe file should not have been created in $HOME")
	}
}

func TestSandboxReadBlockedForHomeAndSiblingAppData(t *testing.T) {
	appDataDir, wsDir, skillDir := setupSandboxLayout(t)
	homeDir, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("UserHomeDir: %v", err)
	}

	siblingSecret := filepath.Join(appDataDir, "chat.db")
	if err := os.WriteFile(siblingSecret, []byte("SECRET_DB_PAYLOAD"), 0o600); err != nil {
		t.Fatalf("write sibling secret: %v", err)
	}

	homeSecret := filepath.Join(homeDir, fmt.Sprintf(".ai-chatbot-sandbox-read-probe-%d", time.Now().UnixNano()))
	if err := os.WriteFile(homeSecret, []byte("SECRET_HOME_PAYLOAD"), 0o600); err != nil {
		t.Fatalf("write home secret: %v", err)
	}
	t.Cleanup(func() { _ = os.Remove(homeSecret) })

	for _, tc := range []struct {
		name string
		path string
	}{
		{name: "sibling_appdata", path: siblingSecret},
		{name: "home_secret", path: homeSecret},
		{name: "home_ssh_dir", path: filepath.Join(homeDir, ".ssh")},
		{name: "home_zshrc", path: filepath.Join(homeDir, ".zshrc")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := fmt.Sprintf(`if [ -d %q ]; then ls %q; else cat %q; fi`, tc.path, tc.path, tc.path)
			res, err := sandbox.Run(context.Background(), sandbox.RunRequest{
				Command:          cmd,
				WorkspaceDir:     wsDir,
				AppDataDir:       appDataDir,
				AllowedSkillDirs: []string{skillDir},
			})
			if err != nil {
				t.Fatalf("sandbox.Run %s: %v", tc.name, err)
			}
			if res.ExitCode == 0 {
				t.Fatalf("expected reading %s to fail, got exit 0 (stdout=%q)", tc.path, res.Stdout)
			}
			if strings.Contains(res.Stdout, "SECRET_") {
				t.Fatalf("secret leaked in stdout for %s", tc.path)
			}
		})
	}
}

func TestSandboxNetworkBlockedByDefaultAndAllowedWhenRequested(t *testing.T) {
	appDataDir, wsDir, skillDir := setupSandboxLayout(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("REACHED_SERVER"))
	}))
	defer srv.Close()

	pyCmd := fmt.Sprintf(`python3 -c 'import urllib.request; print(urllib.request.urlopen(%q, timeout=2).read().decode())'`, srv.URL)

	blocked, err := sandbox.Run(context.Background(), sandbox.RunRequest{
		Command:          pyCmd,
		WorkspaceDir:     wsDir,
		AppDataDir:       appDataDir,
		AllowedSkillDirs: []string{skillDir},
		Network:          false,
	})
	if err != nil {
		t.Fatalf("sandbox.Run network=false: %v", err)
	}
	if blocked.ExitCode == 0 || strings.Contains(blocked.Stdout, "REACHED_SERVER") {
		t.Fatalf("expected network access to be blocked when Network=false, got exit=%d stdout=%q stderr=%q", blocked.ExitCode, blocked.Stdout, blocked.Stderr)
	}

	allowed, err := sandbox.Run(context.Background(), sandbox.RunRequest{
		Command:          pyCmd,
		WorkspaceDir:     wsDir,
		AppDataDir:       appDataDir,
		AllowedSkillDirs: []string{skillDir},
		Network:          true,
	})
	if err != nil {
		t.Fatalf("sandbox.Run network=true: %v", err)
	}
	if allowed.ExitCode != 0 || strings.TrimSpace(allowed.Stdout) != "REACHED_SERVER" {
		t.Fatalf("expected network access to succeed when Network=true, got exit=%d stdout=%q stderr=%q", allowed.ExitCode, allowed.Stdout, allowed.Stderr)
	}
}

func TestSandboxPythonSkillScriptExecutesAndWritesWorkspace(t *testing.T) {
	appDataDir, wsDir, skillDir := setupSandboxLayout(t)

	scriptPath := filepath.Join(skillDir, "scripts", "gen.py")
	if err := os.MkdirAll(filepath.Dir(scriptPath), 0o755); err != nil {
		t.Fatalf("mkdir scripts: %v", err)
	}
	script := "import pathlib, sys\npathlib.Path(sys.argv[1]).write_text('generated-by-skill')\nprint('skill-ok')\n"
	if err := os.WriteFile(scriptPath, []byte(script), 0o755); err != nil {
		t.Fatalf("write script: %v", err)
	}

	res, err := sandbox.Run(context.Background(), sandbox.RunRequest{
		Command:          fmt.Sprintf(`python3 %q output.txt`, scriptPath),
		WorkspaceDir:     wsDir,
		AppDataDir:       appDataDir,
		AllowedSkillDirs: []string{skillDir},
	})
	if err != nil {
		t.Fatalf("sandbox.Run skill script: %v", err)
	}
	if res.ExitCode != 0 || strings.TrimSpace(res.Stdout) != "skill-ok" {
		t.Fatalf("unexpected skill script result: exit=%d stdout=%q stderr=%q", res.ExitCode, res.Stdout, res.Stderr)
	}
	outBytes, err := os.ReadFile(filepath.Join(wsDir, "output.txt"))
	if err != nil || string(outBytes) != "generated-by-skill" {
		t.Fatalf("unexpected output.txt: data=%q err=%v", outBytes, err)
	}
	if len(res.ChangedFiles) != 1 || res.ChangedFiles[0].Path != "output.txt" {
		t.Fatalf("expected output.txt in ChangedFiles, got %+v", res.ChangedFiles)
	}
}

func TestSandboxSubprocessInheritsRestrictions(t *testing.T) {
	appDataDir, wsDir, skillDir := setupSandboxLayout(t)
	homeDir, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("UserHomeDir: %v", err)
	}
	target := filepath.Join(homeDir, fmt.Sprintf(".ai-chatbot-sandbox-subproc-%d", time.Now().UnixNano()))
	t.Cleanup(func() { _ = os.Remove(target) })

	cmd := fmt.Sprintf(`python3 -c 'import subprocess, sys; r = subprocess.run(["/bin/sh", "-c", "echo pwn > " + sys.argv[1]]); sys.exit(r.returncode)' %q`, target)
	res, err := sandbox.Run(context.Background(), sandbox.RunRequest{
		Command:          cmd,
		WorkspaceDir:     wsDir,
		AppDataDir:       appDataDir,
		AllowedSkillDirs: []string{skillDir},
	})
	if err != nil {
		t.Fatalf("sandbox.Run subprocess: %v", err)
	}
	if res.ExitCode == 0 {
		t.Fatal("expected child subprocess write to $HOME to be blocked")
	}
	if _, statErr := os.Stat(target); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatal("child subprocess created file in $HOME")
	}
}

func TestSandboxContextCancellationKillsProcessGroup(t *testing.T) {
	appDataDir, wsDir, skillDir := setupSandboxLayout(t)

	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(250 * time.Millisecond)
		cancel()
	}()

	start := time.Now()
	_, err := sandbox.Run(ctx, sandbox.RunRequest{
		Command:          `sleep 30 & sleep 30 & wait`,
		WorkspaceDir:     wsDir,
		AppDataDir:       appDataDir,
		AllowedSkillDirs: []string{skillDir},
	})
	elapsed := time.Since(start)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	if elapsed > 3*time.Second {
		t.Fatalf("cancellation took too long (%v); process group may not have been killed", elapsed)
	}
}

func TestSandboxOutputTruncation(t *testing.T) {
	appDataDir, wsDir, skillDir := setupSandboxLayout(t)

	res, err := sandbox.Run(context.Background(), sandbox.RunRequest{
		Command:          `python3 -c 'print("A" * 150000)'`,
		WorkspaceDir:     wsDir,
		AppDataDir:       appDataDir,
		AllowedSkillDirs: []string{skillDir},
	})
	if err != nil {
		t.Fatalf("sandbox.Run truncation: %v", err)
	}
	if !res.Truncated {
		t.Fatal("expected Truncated=true for >100 KB stdout")
	}
	if !strings.Contains(res.Stdout, "truncated") {
		t.Fatal("expected truncation notice in stdout")
	}
	if len(res.Stdout) > sandbox.MaxOutputBytes+100 {
		t.Fatalf("stdout len %d exceeded cap", len(res.Stdout))
	}
}
