package mcp

import (
	"regexp"
	"strings"
	"testing"
)

var validToolNameRe = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)

func TestQualifyToolName(t *testing.T) {
	t.Run("normal names", func(t *testing.T) {
		got := QualifyToolName("filesystem", "read_file")
		if got != "mcp__filesystem__read_file" {
			t.Fatalf("got %q, want %q", got, "mcp__filesystem__read_file")
		}
		if !validToolNameRe.MatchString(got) {
			t.Fatalf("invalid tool name %q", got)
		}
	})

	t.Run("sanitizes invalid characters", func(t *testing.T) {
		got := QualifyToolName("my.server", "fs/read:file@v2")
		if got != "mcp__my_server__fs_read_file_v2" {
			t.Fatalf("got %q, want %q", got, "mcp__my_server__fs_read_file_v2")
		}
		if !validToolNameRe.MatchString(got) {
			t.Fatalf("invalid tool name %q", got)
		}
	})

	t.Run("truncates over 64 chars with deterministic hash", func(t *testing.T) {
		longToolA := strings.Repeat("a", 60) + "_one"
		longToolB := strings.Repeat("a", 60) + "_two"

		a1 := QualifyToolName("very_long_server_name", longToolA)
		a2 := QualifyToolName("very_long_server_name", longToolA)
		b := QualifyToolName("very_long_server_name", longToolB)

		if a1 != a2 {
			t.Fatalf("non-deterministic truncation: %q vs %q", a1, a2)
		}
		if len(a1) != 64 || len(b) != 64 {
			t.Fatalf("expected length 64, got %d and %d", len(a1), len(b))
		}
		if a1 == b {
			t.Fatalf("truncation collision between distinct tools: %q", a1)
		}
		if !validToolNameRe.MatchString(a1) || !validToolNameRe.MatchString(b) {
			t.Fatalf("truncated names failed regex: %q, %q", a1, b)
		}
	})
}

func TestBuildToolCatalogResolvesSanitizationCollisions(t *testing.T) {
	cat := buildToolCatalog([]ToolInfo{
		{ServerID: "srv", ServerName: "Srv", Name: "read.file"},
		{ServerID: "srv", ServerName: "Srv", Name: "read/file"},
		{ServerID: "srv", ServerName: "Srv", Name: "write_file"},
	})

	if len(cat.tools) != 3 {
		t.Fatalf("got %d tools, want 3", len(cat.tools))
	}
	if len(cat.byQualified) != 3 {
		t.Fatalf("got %d reverse lookups, want 3", len(cat.byQualified))
	}

	seen := make(map[string]struct{}, 3)
	for _, info := range cat.tools {
		if !validToolNameRe.MatchString(info.QualifiedName) {
			t.Fatalf("invalid qualified name %q", info.QualifiedName)
		}
		if _, dup := seen[info.QualifiedName]; dup {
			t.Fatalf("duplicate qualified name %q", info.QualifiedName)
		}
		seen[info.QualifiedName] = struct{}{}

		target, ok := cat.byQualified[info.QualifiedName]
		if !ok {
			t.Fatalf("missing reverse lookup for %q", info.QualifiedName)
		}
		if target.serverID != info.ServerID || target.toolName != info.Name {
			t.Fatalf("reverse lookup mismatch for %q: got %+v, want %s/%s", info.QualifiedName, target, info.ServerID, info.Name)
		}
	}

	if target, ok := cat.byQualified["mcp__srv__write_file"]; !ok || target.toolName != "write_file" {
		t.Fatalf("non-colliding tool should keep clean name, got %+v (ok=%v)", target, ok)
	}
}
