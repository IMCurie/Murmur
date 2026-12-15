package mcp

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/IMCurie/ai-chatbot/internal/domain"
)

type ImportPreview struct {
	Server   domain.MCPServer `json:"server"`
	Command  string           `json:"command,omitempty"`
	Args     []string         `json:"args,omitempty"`
	EnvKeys  []string         `json:"envKeys,omitempty"`
	URL      string           `json:"url,omitempty"`
	Warnings []string         `json:"warnings,omitempty"`
}

type DetectedImport struct {
	Source      string `json:"source"`
	Path        string `json:"path"`
	ServerCount int    `json:"serverCount"`
}

type rawImportDocument struct {
	MCPServers map[string]rawImportServer `json:"mcpServers"`
	// Servers is VS Code's mcp.json spelling.
	Servers map[string]rawImportServer `json:"servers"`
}

type rawImportServer struct {
	Command string            `json:"command"`
	Args    []string          `json:"args"`
	Env     map[string]string `json:"env"`
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers"`
	Auth    string            `json:"auth"`
	Type    string            `json:"type"`
	Cwd     string            `json:"cwd"`
}

func ParseImportJSON(raw []byte) ([]ImportPreview, error) {
	var doc rawImportDocument
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("%w: decode json: %v", ErrInvalidConfig, err)
	}
	if doc.MCPServers == nil {
		doc.MCPServers = doc.Servers
	}
	if doc.MCPServers == nil {
		// A bare {"name": {...}} map, as copied from a server's README.
		var bare map[string]rawImportServer
		if err := json.Unmarshal(raw, &bare); err == nil && len(bare) > 0 && looksLikeServers(bare) {
			doc.MCPServers = bare
		}
	}
	if doc.MCPServers == nil {
		return nil, fmt.Errorf("%w: missing \"mcpServers\" object", ErrInvalidConfig)
	}
	if len(doc.MCPServers) == 0 {
		return nil, nil
	}

	names := slices.Sorted(maps.Keys(doc.MCPServers))
	usedIDs := make(map[domain.ServerID]struct{}, len(names))
	previews := make([]ImportPreview, 0, len(names))

	for _, name := range names {
		entry := doc.MCPServers[name]
		preview, err := buildImportPreview(name, entry, usedIDs)
		if err != nil {
			return nil, err
		}
		previews = append(previews, preview)
	}
	return previews, nil
}

// looksLikeServers reports whether every entry names a command or a url.
func looksLikeServers(m map[string]rawImportServer) bool {
	for _, e := range m {
		if strings.TrimSpace(e.Command) == "" && strings.TrimSpace(e.URL) == "" {
			return false
		}
	}
	return true
}

func buildImportPreview(name string, entry rawImportServer, usedIDs map[domain.ServerID]struct{}) (ImportPreview, error) {
	trimmedName := strings.TrimSpace(name)
	if trimmedName == "" {
		return ImportPreview{}, fmt.Errorf("%w: server entry has empty name", ErrInvalidConfig)
	}

	command := strings.TrimSpace(entry.Command)
	rawURL := strings.TrimSpace(entry.URL)
	if command == "" && rawURL == "" {
		return ImportPreview{}, fmt.Errorf("%w: server %q requires either command or url", ErrInvalidConfig, trimmedName)
	}
	if command != "" && rawURL != "" {
		return ImportPreview{}, fmt.Errorf("%w: server %q cannot specify both command and url", ErrInvalidConfig, trimmedName)
	}

	var warnings []string
	serverID, sanitized := makeImportServerID(trimmedName, usedIDs)
	usedIDs[serverID] = struct{}{}
	if sanitized {
		warnings = append(warnings, fmt.Sprintf("server id normalized from %q to %q", trimmedName, serverID))
	}

	sse := strings.EqualFold(strings.TrimSpace(entry.Type), "sse")

	if command != "" {
		args := slices.Clone(entry.Args)
		var envCopy map[string]string
		var envKeys []string
		if len(entry.Env) > 0 {
			envCopy = maps.Clone(entry.Env)
			envKeys = slices.Sorted(maps.Keys(entry.Env))
		}
		warnings = append(warnings, "executes local command on this machine; review command and arguments before enabling")
		return ImportPreview{
			Server: domain.MCPServer{
				ID:      serverID,
				Name:    trimmedName,
				Enabled: false,
				Transport: &domain.StdioTransport{
					Command: command,
					Args:    args,
					Env:     envCopy,
					Cwd:     strings.TrimSpace(entry.Cwd),
				},
			},
			Command:  command,
			Args:     args,
			EnvKeys:  envKeys,
			Warnings: warnings,
		}, nil
	}

	parsedURL, err := url.Parse(rawURL)
	if err != nil || (parsedURL.Scheme != "http" && parsedURL.Scheme != "https") || parsedURL.Host == "" {
		return ImportPreview{}, fmt.Errorf("%w: server %q has invalid url %q", ErrInvalidConfig, trimmedName, rawURL)
	}
	if parsedURL.Scheme == "http" && !isLoopbackHost(parsedURL.Hostname()) {
		warnings = append(warnings, "remote server uses unencrypted http")
	}

	auth, err := buildImportHTTPAuth(entry)
	if err != nil {
		return ImportPreview{}, fmt.Errorf("%w: server %q: %v", ErrInvalidConfig, trimmedName, err)
	}

	return ImportPreview{
		Server: domain.MCPServer{
			ID:      serverID,
			Name:    trimmedName,
			Enabled: false,
			Transport: &domain.HTTPTransport{
				URL:  rawURL,
				Auth: auth,
				SSE:  sse,
			},
		},
		URL:      rawURL,
		Warnings: warnings,
	}, nil
}

func buildImportHTTPAuth(entry rawImportServer) (domain.HTTPAuth, error) {
	authKind := strings.ToLower(strings.TrimSpace(entry.Auth))
	if len(entry.Headers) > 0 {
		if authKind != "" && authKind != string(domain.HTTPAuthHeaders) {
			return domain.HTTPAuth{}, fmt.Errorf("cannot combine headers with auth %q", entry.Auth)
		}
		return domain.HTTPAuth{
			Kind:    domain.HTTPAuthHeaders,
			Headers: maps.Clone(entry.Headers),
		}, nil
	}
	switch authKind {
	case "", string(domain.HTTPAuthNone):
		return domain.HTTPAuth{Kind: domain.HTTPAuthNone}, nil
	case string(domain.HTTPAuthOAuth):
		return domain.HTTPAuth{Kind: domain.HTTPAuthOAuth}, nil
	default:
		return domain.HTTPAuth{}, fmt.Errorf("unsupported auth %q", entry.Auth)
	}
}

func makeImportServerID(name string, used map[domain.ServerID]struct{}) (domain.ServerID, bool) {
	if id, err := domain.ParseServerID(name); err == nil {
		if _, exists := used[id]; !exists {
			return id, false
		}
	}

	var b strings.Builder
	for i := 0; i < len(name); i++ {
		c := name[i]
		isValid := (c >= 'a' && c <= 'z') ||
			(c >= 'A' && c <= 'Z') ||
			(c >= '0' && c <= '9') ||
			c == '.' || c == '_' || c == '-'
		if isValid {
			b.WriteByte(c)
		} else {
			b.WriteByte('-')
		}
	}
	base := strings.TrimLeft(b.String(), "._-")
	if base == "" {
		base = "server"
	}
	if len(base) > 64 {
		base = base[:64]
	}

	candidate := domain.ServerID(base)
	if _, exists := used[candidate]; !exists {
		if _, err := domain.ParseServerID(string(candidate)); err == nil {
			return candidate, true
		}
	}

	sum := sha256.Sum256([]byte(name))
	suffix := "-" + hex.EncodeToString(sum[:])[:6]
	prefix := base
	if len(prefix) > 64-len(suffix) {
		prefix = prefix[:64-len(suffix)]
	}
	for n := 0; ; n++ {
		trySuffix := suffix
		if n > 0 {
			trySuffix = fmt.Sprintf("%s-%d", suffix, n)
			if len(prefix) > 64-len(trySuffix) {
				prefix = prefix[:64-len(trySuffix)]
			}
		}
		candidate = domain.ServerID(prefix + trySuffix)
		if _, exists := used[candidate]; !exists {
			return candidate, true
		}
	}
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func DetectImportFiles(homeDir string) []DetectedImport {
	if strings.TrimSpace(homeDir) == "" {
		return nil
	}
	candidates := []struct {
		source string
		path   string
	}{
		{
			source: "Claude Desktop",
			path:   filepath.Join(homeDir, "Library", "Application Support", "Claude", "claude_desktop_config.json"),
		},
		{
			source: "Cursor",
			path:   filepath.Join(homeDir, ".cursor", "mcp.json"),
		},
	}

	var detected []DetectedImport
	for _, c := range candidates {
		data, err := os.ReadFile(c.path)
		if err != nil {
			continue
		}
		previews, err := ParseImportJSON(data)
		if err != nil || len(previews) == 0 {
			continue
		}
		detected = append(detected, DetectedImport{
			Source:      c.source,
			Path:        c.path,
			ServerCount: len(previews),
		})
	}
	return detected
}
