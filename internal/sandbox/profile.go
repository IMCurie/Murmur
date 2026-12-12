package sandbox

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

var (
	systemReadDirs = []string{
		"/System",
		"/usr",
		"/bin",
		"/sbin",
		"/Library",
		"/opt/homebrew",
		"/private/etc",
		"/private/var",
		"/dev",
		"/private/tmp",
		"/tmp",
	}

	homeToolchainRelDirs = []string{
		".local",
		".cargo",
		".pyenv",
		".nvm",
		".bun",
		filepath.Join("Library", "Python"),
	}
)

type PolicyConfig struct {
	WorkspaceDir     string
	AppDataDir       string
	HomeDir          string
	TempDir          string
	AllowedSkillDirs []string
	ExtraReadDirs    []string
	Network          bool
}

func GenerateProfile(cfg PolicyConfig) (string, error) {
	if strings.TrimSpace(cfg.WorkspaceDir) == "" {
		return "", errors.New("sandbox: workspace dir is required")
	}

	wsDir, err := canonicalPath(cfg.WorkspaceDir)
	if err != nil {
		return "", fmt.Errorf("sandbox: resolve workspace dir: %w", err)
	}

	homeDir := cfg.HomeDir
	if homeDir == "" {
		homeDir, _ = os.UserHomeDir()
	}
	if homeDir != "" {
		homeDir, err = canonicalPath(homeDir)
		if err != nil {
			return "", fmt.Errorf("sandbox: resolve home dir: %w", err)
		}
	}

	var appDataDir string
	if cfg.AppDataDir != "" {
		appDataDir, err = canonicalPath(cfg.AppDataDir)
		if err != nil {
			return "", fmt.Errorf("sandbox: resolve app data dir: %w", err)
		}
	}

	tempDir := cfg.TempDir
	if tempDir == "" {
		tempDir = os.TempDir()
	}
	if tempDir != "" {
		tempDir, err = canonicalPath(tempDir)
		if err != nil {
			return "", fmt.Errorf("sandbox: resolve temp dir: %w", err)
		}
	}

	skillDirs := make([]string, 0, len(cfg.AllowedSkillDirs))
	for _, d := range cfg.AllowedSkillDirs {
		if strings.TrimSpace(d) == "" {
			continue
		}
		resolved, err := canonicalPath(d)
		if err != nil {
			return "", fmt.Errorf("sandbox: resolve skill dir %q: %w", d, err)
		}
		skillDirs = append(skillDirs, resolved)
	}

	extraReadDirs := make([]string, 0, len(cfg.ExtraReadDirs))
	for _, d := range cfg.ExtraReadDirs {
		if strings.TrimSpace(d) == "" {
			continue
		}
		resolved, err := canonicalPath(d)
		if err != nil {
			return "", fmt.Errorf("sandbox: resolve extra read dir %q: %w", d, err)
		}
		extraReadDirs = append(extraReadDirs, resolved)
	}

	var b strings.Builder
	b.WriteString("(version 1)\n")
	b.WriteString("(deny default)\n")
	b.WriteString("(import \"system.sb\")\n")
	b.WriteString("(allow process-exec*)\n")
	b.WriteString("(allow process-fork)\n")
	b.WriteString("(allow process-info* (target same-sandbox))\n")
	b.WriteString("(allow signal (target same-sandbox))\n")
	b.WriteString("(allow sysctl-read)\n")
	b.WriteString("(allow file-read-metadata)\n")
	b.WriteString("(allow file-ioctl)\n")

	readSystem := make([]string, 0, len(systemReadDirs)+1)
	readSystem = append(readSystem, systemReadDirs...)
	if tempDir != "" {
		readSystem = append(readSystem, tempDir)
	}
	if err := writeSubpathRule(&b, "allow", "file-read*", readSystem); err != nil {
		return "", err
	}

	var deniedRead []string
	if homeDir != "" {
		deniedRead = append(deniedRead, homeDir)
	}
	if appDataDir != "" {
		deniedRead = append(deniedRead, appDataDir)
	}
	if len(deniedRead) > 0 {
		if err := writeSubpathRule(&b, "deny", "file-read*", deniedRead); err != nil {
			return "", err
		}
		if err := writeSubpathRule(&b, "allow", "file-read-metadata", deniedRead); err != nil {
			return "", err
		}
	}

	allowedRead := make([]string, 0, 1+len(skillDirs)+len(homeToolchainRelDirs)+len(extraReadDirs))
	allowedRead = append(allowedRead, wsDir)
	allowedRead = append(allowedRead, skillDirs...)
	if homeDir != "" {
		for _, rel := range homeToolchainRelDirs {
			tc, err := canonicalPath(filepath.Join(homeDir, rel))
			if err != nil {
				return "", err
			}
			allowedRead = append(allowedRead, tc)
		}
	}
	allowedRead = append(allowedRead, extraReadDirs...)
	if err := writeSubpathRule(&b, "allow", "file-read*", allowedRead); err != nil {
		return "", err
	}

	writeTemp := []string{"/private/tmp", "/tmp"}
	if tempDir != "" {
		writeTemp = append(writeTemp, tempDir)
	}
	if err := writeSubpathRule(&b, "allow", "file-write*", writeTemp); err != nil {
		return "", err
	}
	b.WriteString("(allow file-write*\n  (literal \"/dev/null\")\n  (literal \"/dev/zero\")\n  (literal \"/dev/tty\")\n)\n")

	var deniedWrite []string
	if homeDir != "" {
		deniedWrite = append(deniedWrite, homeDir)
	}
	if appDataDir != "" {
		deniedWrite = append(deniedWrite, appDataDir)
	}
	deniedWrite = append(deniedWrite, skillDirs...)
	if len(deniedWrite) > 0 {
		if err := writeSubpathRule(&b, "deny", "file-write*", deniedWrite); err != nil {
			return "", err
		}
	}

	if err := writeSubpathRule(&b, "allow", "file-write*", []string{wsDir}); err != nil {
		return "", err
	}

	if cfg.Network {
		b.WriteString("(allow network*)\n")
	} else {
		b.WriteString("(deny network*)\n")
	}

	return b.String(), nil
}

func writeSubpathRule(b *strings.Builder, action, op string, paths []string) error {
	seen := make(map[string]struct{}, len(paths))
	unique := make([]string, 0, len(paths))
	for _, p := range paths {
		if p == "" {
			continue
		}
		if _, dup := seen[p]; dup {
			continue
		}
		seen[p] = struct{}{}
		unique = append(unique, p)
	}
	if len(unique) == 0 {
		return nil
	}

	fmt.Fprintf(b, "(%s %s\n", action, op)
	for _, p := range unique {
		quoted, err := quoteSBPL(p)
		if err != nil {
			return err
		}
		fmt.Fprintf(b, "  (subpath %s)\n", quoted)
	}
	b.WriteString(")\n")
	return nil
}

func quoteSBPL(s string) (string, error) {
	if strings.ContainsAny(s, "\x00\r\n") {
		return "", fmt.Errorf("sandbox: invalid path character in %q", s)
	}
	escaped := strings.ReplaceAll(s, `\`, `\\`)
	escaped = strings.ReplaceAll(escaped, `"`, `\"`)
	return `"` + escaped + `"`, nil
}

func canonicalPath(p string) (string, error) {
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	abs = filepath.Clean(abs)

	if real, err := filepath.EvalSymlinks(abs); err == nil {
		return filepath.Clean(real), nil
	}

	return resolveFromExistingAncestor(abs), nil
}

func resolveFromExistingAncestor(abs string) string {
	cur := abs
	var tail []string
	for {
		parent := filepath.Dir(cur)
		if parent == cur {
			return abs
		}
		tail = append(tail, filepath.Base(cur))
		cur = parent
		if real, err := filepath.EvalSymlinks(cur); err == nil {
			parts := make([]string, 0, 1+len(tail))
			parts = append(parts, real)
			for i := len(tail) - 1; i >= 0; i-- {
				parts = append(parts, tail[i])
			}
			return filepath.Clean(filepath.Join(parts...))
		}
	}
}
