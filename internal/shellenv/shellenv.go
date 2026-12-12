package shellenv

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"
)

const (
	defaultShell   = "/bin/zsh"
	defaultTimeout = 5 * time.Second
	startMarker    = "__AI_CHATBOT_ENV_START__"
	endMarker      = "__AI_CHATBOT_ENV_END__"
)

// Load reads the user's login shell environment so GUI-launched macOS apps
// inherit PATH and toolchain variables configured in shell profiles.
// On failure, it returns the current process environment alongside the error.
func Load(ctx context.Context) (map[string]string, error) {
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = defaultShell
	}
	return loadFromShell(ctx, shell)
}

func loadFromShell(ctx context.Context, shell string) (map[string]string, error) {
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, defaultTimeout)
		defer cancel()
	}

	script := fmt.Sprintf("printf '%%s' '%s' && /usr/bin/env -0 && printf '%%s' '%s'", startMarker, endMarker)
	cmd := exec.CommandContext(ctx, shell, "-ilc", script)
	cmd.Stdin = nil
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		return currentEnv(), fmt.Errorf("shellenv: run %s: %w (stderr: %s)", shell, err, strings.TrimSpace(stderr.String()))
	}

	parsed, err := parseMarkedNullEnv(stdout.Bytes())
	if err != nil {
		return currentEnv(), fmt.Errorf("shellenv: parse output from %s: %w", shell, err)
	}
	return parsed, nil
}

func parseMarkedNullEnv(out []byte) (map[string]string, error) {
	startIdx := bytes.Index(out, []byte(startMarker))
	if startIdx < 0 {
		return nil, errors.New("missing start marker")
	}
	rest := out[startIdx+len(startMarker):]
	endIdx := bytes.Index(rest, []byte(endMarker))
	if endIdx < 0 {
		return nil, errors.New("missing end marker")
	}
	payload := rest[:endIdx]

	env := make(map[string]string)
	for entry := range bytes.SplitSeq(payload, []byte{0}) {
		if len(entry) == 0 {
			continue
		}
		k, v, ok := bytes.Cut(entry, []byte{'='})
		if !ok || len(k) == 0 {
			continue
		}
		env[string(k)] = string(v)
	}
	return env, nil
}

func currentEnv() map[string]string {
	entries := os.Environ()
	env := make(map[string]string, len(entries))
	for _, entry := range entries {
		k, v, ok := strings.Cut(entry, "=")
		if !ok || k == "" {
			continue
		}
		env[k] = v
	}
	return env
}

func Environ(base, overrides map[string]string) []string {
	merged := make(map[string]string, len(base)+len(overrides))
	maps.Copy(merged, base)
	maps.Copy(merged, overrides)

	keys := slices.Sorted(maps.Keys(merged))
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		out = append(out, k+"="+merged[k])
	}
	return out
}
