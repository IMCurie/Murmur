package shellenv

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestParseMarkedNullEnvStripsNoiseAndSupportsMultiline(t *testing.T) {
	raw := []byte(
		"Welcome to noisy MOTD!\n" +
			startMarker +
			"FOO=bar\x00MULTI=line1\nline2\x00EMPTY=\x00" +
			endMarker +
			"\ntrailing hook output",
	)
	env, err := parseMarkedNullEnv(raw)
	if err != nil {
		t.Fatalf("parseMarkedNullEnv: %v", err)
	}
	if env["FOO"] != "bar" {
		t.Errorf("FOO = %q, want bar", env["FOO"])
	}
	if env["MULTI"] != "line1\nline2" {
		t.Errorf("MULTI = %q, want multiline", env["MULTI"])
	}
	if v, ok := env["EMPTY"]; !ok || v != "" {
		t.Errorf("EMPTY = (%q, %v), want (\"\", true)", v, ok)
	}
}

func TestLoadFromFakeShellAndFallback(t *testing.T) {
	dir := t.TempDir()

	goodShell := filepath.Join(dir, "good-sh")
	goodScript := "#!/bin/sh\necho 'banner noise'\nexport TEST_SHELLENV_VAR='from-login-shell'\n/bin/sh -c \"$2\"\necho 'goodbye'\n"
	if err := os.WriteFile(goodShell, []byte(goodScript), 0o755); err != nil {
		t.Fatalf("write good shell: %v", err)
	}

	env, err := loadFromShell(context.Background(), goodShell)
	if err != nil {
		t.Fatalf("loadFromShell(good): %v", err)
	}
	if env["TEST_SHELLENV_VAR"] != "from-login-shell" {
		t.Fatalf("TEST_SHELLENV_VAR = %q, want from-login-shell", env["TEST_SHELLENV_VAR"])
	}

	badShell := filepath.Join(dir, "bad-sh")
	if err := os.WriteFile(badShell, []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatalf("write bad shell: %v", err)
	}
	t.Setenv("FALLBACK_SENTINEL", "present")
	fallback, err := loadFromShell(context.Background(), badShell)
	if err == nil {
		t.Fatalf("expected error from failing shell")
	}
	if fallback["FALLBACK_SENTINEL"] != "present" {
		t.Fatalf("fallback env missing FALLBACK_SENTINEL")
	}
}

func TestEnvironMergesAndSorts(t *testing.T) {
	base := map[string]string{"B": "1", "A": "old", "C": "3"}
	overrides := map[string]string{"A": "new", "D": "4"}

	got := Environ(base, overrides)
	want := []string{"A=new", "B=1", "C=3", "D=4"}
	if !slices.Equal(got, want) {
		t.Fatalf("Environ = %v, want %v", got, want)
	}
}
