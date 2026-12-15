package mcp

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/IMCurie/ai-chatbot/internal/domain"
)

func TestParseImportJSONValidStdioAndHTTP(t *testing.T) {
	raw := []byte(`{
		"mcpServers": {
			"filesystem": {
				"command": "npx",
				"args": ["-y", "@modelcontextprotocol/server-filesystem", "/tmp"],
				"env": {
					"DEBUG": "1",
					"API_TOKEN": "secret-val"
				}
			},
			"remote-docs": {
				"url": "https://mcp.example.com/v1",
				"auth": " Headers ",
				"headers": {
					"Authorization": "Bearer abc"
				}
			},
			"My OAuth Server": {
				"url": "https://oauth.example.com/mcp",
				"auth": "oauth"
			}
		}
	}`)

	previews, err := ParseImportJSON(raw)
	if err != nil {
		t.Fatalf("ParseImportJSON failed: %v", err)
	}
	if len(previews) != 3 {
		t.Fatalf("got %d previews, want 3", len(previews))
	}

	byName := make(map[string]ImportPreview, len(previews))
	for _, p := range previews {
		byName[p.Server.Name] = p
		if p.Server.Enabled {
			t.Fatalf("imported preview %q must default to disabled before user confirmation", p.Server.Name)
		}
	}

	fs := byName["filesystem"]
	if fs.Server.ID != "filesystem" {
		t.Fatalf("fs ID = %q, want filesystem", fs.Server.ID)
	}
	if fs.Command != "npx" {
		t.Fatalf("fs Command = %q, want npx", fs.Command)
	}
	if !slices.Equal(fs.Args, []string{"-y", "@modelcontextprotocol/server-filesystem", "/tmp"}) {
		t.Fatalf("fs Args = %v", fs.Args)
	}
	if !slices.Equal(fs.EnvKeys, []string{"API_TOKEN", "DEBUG"}) {
		t.Fatalf("fs EnvKeys = %v, want [API_TOKEN DEBUG]", fs.EnvKeys)
	}
	if len(fs.Warnings) == 0 {
		t.Fatalf("expected warning for stdio command execution")
	}
	stdio, ok := fs.Server.Transport.(*domain.StdioTransport)
	if !ok || stdio.Env["API_TOKEN"] != "secret-val" {
		t.Fatalf("unexpected stdio transport: %#v", fs.Server.Transport)
	}

	remote := byName["remote-docs"]
	httpT, ok := remote.Server.Transport.(*domain.HTTPTransport)
	if !ok {
		t.Fatalf("expected HTTPTransport, got %T", remote.Server.Transport)
	}
	if remote.URL != "https://mcp.example.com/v1" || httpT.Auth.Kind != domain.HTTPAuthHeaders || httpT.Auth.Headers["Authorization"] != "Bearer abc" {
		t.Fatalf("unexpected remote transport: %#v", httpT)
	}

	oauthSrv := byName["My OAuth Server"]
	if err := oauthSrv.Server.ID.Validate(); err != nil {
		t.Fatalf("sanitized ID %q is invalid: %v", oauthSrv.Server.ID, err)
	}
	if len(oauthSrv.Warnings) == 0 {
		t.Fatalf("expected normalization warning for server name with spaces")
	}
	oauthHTTP, ok := oauthSrv.Server.Transport.(*domain.HTTPTransport)
	if !ok || oauthHTTP.Auth.Kind != domain.HTTPAuthOAuth {
		t.Fatalf("expected oauth HTTP transport, got %#v", oauthSrv.Server.Transport)
	}
}

func TestParseImportJSONErrors(t *testing.T) {
	cases := []struct {
		name string
		raw  string
	}{
		{name: "invalid json", raw: `{not valid`},
		{name: "missing mcpServers", raw: `{"other": {}}`},
		{name: "missing command and url", raw: `{"mcpServers": {"empty": {}}}`},
		{name: "both command and url", raw: `{"mcpServers": {"both": {"command": "echo", "url": "https://example.com"}}}`},
		{name: "invalid url scheme", raw: `{"mcpServers": {"badurl": {"url": "ftp://example.com"}}}`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseImportJSON([]byte(tc.raw))
			if !errors.Is(err, ErrInvalidConfig) {
				t.Fatalf("got err %v, want ErrInvalidConfig", err)
			}
		})
	}
}

func TestDetectImportFiles(t *testing.T) {
	home := t.TempDir()

	claudePath := filepath.Join(home, "Library", "Application Support", "Claude", "claude_desktop_config.json")
	if err := os.MkdirAll(filepath.Dir(claudePath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(claudePath, []byte(`{"mcpServers":{"fs":{"command":"npx","args":["-y","fs"]}}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	cursorPath := filepath.Join(home, ".cursor", "mcp.json")
	if err := os.MkdirAll(filepath.Dir(cursorPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cursorPath, []byte(`{"mcpServers":{"a":{"url":"https://a.example.com"},"b":{"url":"https://b.example.com"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	found := DetectImportFiles(home)
	if len(found) != 2 {
		t.Fatalf("got %d detected files, want 2: %+v", len(found), found)
	}
	if found[0].Source != "Claude Desktop" || found[0].Path != claudePath || found[0].ServerCount != 1 {
		t.Fatalf("unexpected Claude entry: %+v", found[0])
	}
	if found[1].Source != "Cursor" || found[1].Path != cursorPath || found[1].ServerCount != 2 {
		t.Fatalf("unexpected Cursor entry: %+v", found[1])
	}

	emptyHome := t.TempDir()
	if got := DetectImportFiles(emptyHome); len(got) != 0 {
		t.Fatalf("expected 0 detected files in empty home, got %+v", got)
	}
}

func TestParseImportJSONAcceptedShapes(t *testing.T) {
	cases := map[string]string{
		"bare map":       `{"tavily": {"url": "https://mcp.tavily.com/mcp/", "type": "sse"}}`,
		"vscode servers": `{"servers": {"tavily": {"url": "https://mcp.tavily.com/mcp/", "type": "sse"}}}`,
		"claude desktop": `{"mcpServers": {"tavily": {"url": "https://mcp.tavily.com/mcp/", "type": "sse"}}}`,
	}
	for name, raw := range cases {
		previews, err := ParseImportJSON([]byte(raw))
		if err != nil || len(previews) != 1 {
			t.Fatalf("%s: previews=%+v err=%v", name, previews, err)
		}
		ht, ok := previews[0].Server.Transport.(*domain.HTTPTransport)
		if !ok || !ht.SSE {
			t.Fatalf("%s: want sse transport, got %+v", name, previews[0].Server.Transport)
		}
		for _, w := range previews[0].Warnings {
			if w != "" && slices.Contains([]string{"legacy sse transport specified; will connect using streamable http"}, w) {
				t.Fatalf("%s: stale sse warning", name)
			}
		}
	}

	previews, err := ParseImportJSON([]byte(`{"srv": {"command": "node", "args": ["index.js"], "cwd": "~/srv"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if st := previews[0].Server.Transport.(*domain.StdioTransport); st.Cwd != "~/srv" {
		t.Fatalf("cwd = %q", st.Cwd)
	}

	if _, err := ParseImportJSON([]byte(`{"theme": "dark"}`)); err == nil {
		t.Fatal("expected an error for JSON that names no servers")
	}
}
