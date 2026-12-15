package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/IMCurie/ai-chatbot/internal/domain"
	"github.com/IMCurie/ai-chatbot/internal/mcp"
	"github.com/IMCurie/ai-chatbot/internal/secrets"
	"github.com/IMCurie/ai-chatbot/internal/tools"
	"github.com/egoist/mygo"
)

const (
	maxArgsPreviewBytes = 1024
	mcpTestTimeout      = 20 * time.Second
)

var ErrToolCallDenied = errors.New("mcp: tool call denied by user")

type MCPHTTPAuthDTO struct {
	Kind    domain.HTTPAuthKind `json:"kind"`
	Headers map[string]string   `json:"headers,omitempty"`
}

// MCPTransportDTO is a server's connection: Kind "stdio" (Command, Args,
// Env, Cwd), "http" for Streamable HTTP, or "sse" for legacy HTTP+SSE (URL, Auth).
type MCPTransportDTO struct {
	Kind    string            `json:"kind"`
	Command string            `json:"command,omitempty"`
	Args    []string          `json:"args,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
	Cwd     string            `json:"cwd,omitempty"`
	URL     string            `json:"url,omitempty"`
	Auth    *MCPHTTPAuthDTO   `json:"auth,omitempty"`
}

type MCPServerDTO struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Enabled     bool            `json:"enabled"`
	AutoApprove bool            `json:"autoApprove"`
	Transport   MCPTransportDTO `json:"transport"`
}

type SaveMCPServerInput struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Enabled     bool            `json:"enabled"`
	AutoApprove bool            `json:"autoApprove,omitempty"`
	Transport   MCPTransportDTO `json:"transport"`
}

type MCPServerItem struct {
	Server    MCPServerDTO     `json:"server"`
	Status    mcp.ServerStatus `json:"status"`
	ToolCount int              `json:"toolCount"`
	Tools     []mcp.ToolInfo   `json:"tools"`
}

type MCPImportPreviewDTO struct {
	Server   MCPServerDTO `json:"server"`
	Command  string       `json:"command,omitempty"`
	Args     []string     `json:"args,omitempty"`
	EnvKeys  []string     `json:"envKeys,omitempty"`
	URL      string       `json:"url,omitempty"`
	Warnings []string     `json:"warnings,omitempty"`
}

type MCPService struct {
	rt *Runtime
}

func (s *MCPService) List(ctx context.Context) ([]MCPServerItem, error) {
	servers, err := s.rt.store.ListMCPServers(ctx)
	if err != nil {
		return nil, err
	}
	toolsByServer := make(map[domain.ServerID][]mcp.ToolInfo)
	for _, ti := range s.rt.mcp.ToolsSnapshot() {
		toolsByServer[ti.ServerID] = append(toolsByServer[ti.ServerID], ti)
	}

	items := make([]MCPServerItem, 0, len(servers))
	for _, srv := range servers {
		dto, err := toMCPServerDTO(srv)
		if err != nil {
			return nil, err
		}
		st, ok := s.rt.mcp.Status(srv.ID)
		if !ok {
			st = mcp.ServerStatus{
				ServerID: srv.ID,
				State:    mcp.StateDisabled,
			}
		}
		srvTools := toolsByServer[srv.ID]
		if srvTools == nil {
			srvTools = []mcp.ToolInfo{}
		}
		toolCount := st.ToolCount
		if len(srvTools) > 0 {
			toolCount = len(srvTools)
		}
		items = append(items, MCPServerItem{
			Server:    dto,
			Status:    st,
			ToolCount: toolCount,
			Tools:     srvTools,
		})
	}
	return items, nil
}

func (s *MCPService) Save(ctx context.Context, input SaveMCPServerInput) (MCPServerDTO, error) {
	srv, err := fromMCPServerInput(input)
	if err != nil {
		return MCPServerDTO{}, err
	}
	if err := s.rt.store.SaveMCPServer(ctx, srv); err != nil {
		return MCPServerDTO{}, err
	}
	if err := s.syncManager(ctx); err != nil {
		return MCPServerDTO{}, err
	}
	return toMCPServerDTO(srv)
}

// Test connects to a server config once, without saving it, and reports
// the tools it offers or why it failed.
func (s *MCPService) Test(ctx context.Context, input SaveMCPServerInput) (mcp.ProbeResult, error) {
	srv, err := fromMCPServerInput(input)
	if err != nil {
		return mcp.ProbeResult{}, err
	}
	probeCtx, cancel := context.WithTimeout(ctx, mcpTestTimeout)
	defer cancel()
	return s.rt.mcp.Probe(probeCtx, srv)
}

func (s *MCPService) Delete(ctx context.Context, id string) error {
	sid, err := domain.ParseServerID(strings.TrimSpace(id))
	if err != nil {
		return err
	}
	if err := s.rt.store.DeleteMCPServer(ctx, sid); err != nil {
		return err
	}
	if s.rt.secrets != nil {
		oauthKey := secrets.MCPOAuthKey(sid)
		_ = s.rt.secrets.Delete(oauthKey)
		_ = storeBlobAdapter{store: s.rt.store}.DeleteBlob(oauthKey)
	}
	return s.syncManager(ctx)
}

func (s *MCPService) PreviewImport(rawJSON string) ([]MCPImportPreviewDTO, error) {
	previews, err := mcp.ParseImportJSON([]byte(rawJSON))
	if err != nil {
		return nil, err
	}
	out := make([]MCPImportPreviewDTO, 0, len(previews))
	for _, p := range previews {
		dto, err := toMCPServerDTO(p.Server)
		if err != nil {
			return nil, err
		}
		out = append(out, MCPImportPreviewDTO{
			Server:   dto,
			Command:  p.Command,
			Args:     p.Args,
			EnvKeys:  p.EnvKeys,
			URL:      p.URL,
			Warnings: p.Warnings,
		})
	}
	return out, nil
}

func (s *MCPService) PreviewImportFile(path string) ([]MCPImportPreviewDTO, error) {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return nil, errors.New("mcp: import file path is required")
	}
	raw, err := os.ReadFile(trimmed)
	if err != nil {
		return nil, fmt.Errorf("mcp: read import file: %w", err)
	}
	return s.PreviewImport(string(raw))
}

func (s *MCPService) DetectImports() []mcp.DetectedImport {
	found := mcp.DetectImportFiles(s.rt.homeDir)
	if found == nil {
		return []mcp.DetectedImport{}
	}
	return found
}

func (s *MCPService) ImportSelected(ctx context.Context, servers []SaveMCPServerInput) ([]MCPServerDTO, error) {
	if len(servers) == 0 {
		return []MCPServerDTO{}, nil
	}
	parsed := make([]domain.MCPServer, 0, len(servers))
	for _, input := range servers {
		srv, err := fromMCPServerInput(input)
		if err != nil {
			return nil, err
		}
		parsed = append(parsed, srv)
	}

	out := make([]MCPServerDTO, 0, len(parsed))
	for _, srv := range parsed {
		if err := s.rt.store.SaveMCPServer(ctx, srv); err != nil {
			return nil, err
		}
		dto, err := toMCPServerDTO(srv)
		if err != nil {
			return nil, err
		}
		out = append(out, dto)
	}
	if err := s.syncManager(ctx); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *MCPService) Reconnect(id string) error {
	sid, err := domain.ParseServerID(strings.TrimSpace(id))
	if err != nil {
		return err
	}
	return s.rt.mcp.Reconnect(sid)
}

func (s *MCPService) Logs(id string) ([]string, error) {
	sid, err := domain.ParseServerID(strings.TrimSpace(id))
	if err != nil {
		return nil, err
	}
	lines := s.rt.mcp.Logs(sid)
	if lines == nil {
		return []string{}, nil
	}
	return lines, nil
}

func (s *MCPService) StartOAuth(ctx context.Context, id string) (string, error) {
	sid, err := domain.ParseServerID(strings.TrimSpace(id))
	if err != nil {
		return "", err
	}
	authURL, err := s.rt.mcp.StartOAuth(ctx, sid, OAuthRedirectURI)
	if err != nil {
		return "", err
	}
	if err := s.rt.openExternal(authURL); err != nil {
		return "", fmt.Errorf("mcp: open browser for oauth: %w", err)
	}
	return authURL, nil
}

func (s *MCPService) ListToolPolicies(ctx context.Context) ([]domain.ToolPolicy, error) {
	policies, err := s.rt.store.ListToolPolicies(ctx)
	if err != nil {
		return nil, err
	}
	if policies == nil {
		return []domain.ToolPolicy{}, nil
	}
	return policies, nil
}

func (s *MCPService) SetToolPolicy(ctx context.Context, tool, mode string) error {
	trimmedTool := strings.TrimSpace(tool)
	if trimmedTool == "" {
		return errors.New("mcp: tool name is required")
	}
	trimmedMode := strings.TrimSpace(mode)
	if trimmedMode == "" {
		return s.rt.store.DeleteToolPolicy(ctx, trimmedTool)
	}
	m := domain.ApprovalMode(trimmedMode)
	if !m.Valid() {
		return fmt.Errorf("mcp: invalid approval mode %q", mode)
	}
	return s.rt.store.SetToolPolicy(ctx, domain.ToolPolicy{
		Tool: trimmedTool,
		Mode: m,
	})
}

func (s *MCPService) CallTool(ctx context.Context, serverID, toolName string, args json.RawMessage) (json.RawMessage, error) {
	sid, err := domain.ParseServerID(strings.TrimSpace(serverID))
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(toolName)
	if name == "" {
		return nil, errors.New("mcp: tool name is required")
	}

	qualifiedName := s.resolveQualifiedToolName(sid, name)
	policies, err := s.loadToolPoliciesMap(ctx)
	if err != nil {
		return nil, err
	}
	if tools.NeedsApproval(qualifiedName, args, policies, nil) {
		approved, err := s.rt.confirmToolCall(mygo.CallerWindow(ctx), sid, name, args)
		if err != nil {
			return nil, err
		}
		if !approved {
			return nil, ErrToolCallDenied
		}
	}

	return s.rt.mcp.CallTool(ctx, sid, name, args)
}

func (s *MCPService) resolveQualifiedToolName(serverID domain.ServerID, toolName string) string {
	for _, ti := range s.rt.mcp.ToolsSnapshot() {
		if ti.ServerID == serverID && ti.Name == toolName {
			return ti.QualifiedName
		}
	}
	return mcp.QualifyToolName(serverID, toolName)
}

func (s *MCPService) loadToolPoliciesMap(ctx context.Context) (map[string]domain.ApprovalMode, error) {
	list, err := s.rt.store.ListToolPolicies(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[string]domain.ApprovalMode, len(list))
	for _, p := range list {
		out[p.Tool] = p.Mode
	}
	return s.rt.mcp.WithServerApprovals(out), nil
}

func defaultConfirmToolCall(parent *mygo.Window, serverID domain.ServerID, toolName string, args json.RawMessage) (bool, error) {
	res, err := mygo.Dialog.Message(mygo.MessageOptions{
		Parent:        parent,
		Type:          mygo.MessageQuestion,
		Title:         "Approve MCP Tool Call",
		Message:       fmt.Sprintf("Allow MCP server %q to run tool %q?", serverID, toolName),
		Detail:        formatToolArgsPreview(args),
		Buttons:       []string{"Deny", "Allow"},
		DefaultButton: 0,
		CancelButton:  0,
	})
	if err != nil {
		return false, err
	}
	return res.Button == 1, nil
}

func formatToolArgsPreview(args json.RawMessage) string {
	trimmed := bytes.TrimSpace(args)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return "{}"
	}
	var formatted bytes.Buffer
	if err := json.Indent(&formatted, trimmed, "", "  "); err == nil {
		trimmed = formatted.Bytes()
	}
	if len(trimmed) > maxArgsPreviewBytes {
		return string(trimmed[:maxArgsPreviewBytes]) + "\n…"
	}
	return string(trimmed)
}

func (s *MCPService) ReadResource(ctx context.Context, serverID, uri string) (mcp.ResourceContent, error) {
	sid, err := domain.ParseServerID(strings.TrimSpace(serverID))
	if err != nil {
		return mcp.ResourceContent{}, err
	}
	trimmedURI := strings.TrimSpace(uri)
	if trimmedURI == "" {
		return mcp.ResourceContent{}, errors.New("mcp: resource uri is required")
	}
	return s.rt.mcp.ReadResource(ctx, sid, trimmedURI)
}

func (s *MCPService) syncManager(ctx context.Context) error {
	all, err := s.rt.store.ListMCPServers(ctx)
	if err != nil {
		return err
	}
	return s.rt.mcp.SyncServers(all)
}

func toMCPServerDTO(srv domain.MCPServer) (MCPServerDTO, error) {
	var transport MCPTransportDTO
	switch t := srv.Transport.(type) {
	case *domain.StdioTransport:
		if t == nil {
			return MCPServerDTO{}, errors.New("mcp: nil stdio transport")
		}
		transport = MCPTransportDTO{
			Kind:    "stdio",
			Command: t.Command,
			Args:    t.Args,
			Env:     t.Env,
			Cwd:     t.Cwd,
		}
	case *domain.HTTPTransport:
		if t == nil {
			return MCPServerDTO{}, errors.New("mcp: nil http transport")
		}
		auth := MCPHTTPAuthDTO{
			Kind:    t.Auth.Kind,
			Headers: t.Auth.Headers,
		}
		transport = MCPTransportDTO{
			Kind: t.TransportKind(),
			URL:  t.URL,
			Auth: &auth,
		}
	default:
		return MCPServerDTO{}, fmt.Errorf("mcp: unsupported transport %T", srv.Transport)
	}
	return MCPServerDTO{
		ID:          string(srv.ID),
		Name:        srv.Name,
		Enabled:     srv.Enabled,
		AutoApprove: srv.AutoApprove,
		Transport:   transport,
	}, nil
}

func fromMCPServerInput(input SaveMCPServerInput) (domain.MCPServer, error) {
	sid, err := domain.ParseServerID(strings.TrimSpace(input.ID))
	if err != nil {
		return domain.MCPServer{}, err
	}
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return domain.MCPServer{}, errors.New("mcp: server name is required")
	}

	var transport domain.MCPTransport
	switch strings.ToLower(strings.TrimSpace(input.Transport.Kind)) {
	case "stdio":
		cmd := strings.TrimSpace(input.Transport.Command)
		if cmd == "" {
			return domain.MCPServer{}, errors.New("mcp: stdio transport requires command")
		}
		transport = &domain.StdioTransport{
			Command: cmd,
			Args:    input.Transport.Args,
			Env:     input.Transport.Env,
			Cwd:     strings.TrimSpace(input.Transport.Cwd),
		}
	case "http", "sse":
		rawURL := strings.TrimSpace(input.Transport.URL)
		if rawURL == "" {
			return domain.MCPServer{}, errors.New("mcp: http transport requires url")
		}
		auth := domain.HTTPAuth{Kind: domain.HTTPAuthNone}
		if input.Transport.Auth != nil {
			auth = domain.HTTPAuth{
				Kind:    input.Transport.Auth.Kind,
				Headers: input.Transport.Auth.Headers,
			}
			if auth.Kind == "" {
				auth.Kind = domain.HTTPAuthNone
			}
		}
		if err := auth.Validate(); err != nil {
			return domain.MCPServer{}, err
		}
		transport = &domain.HTTPTransport{
			URL:  rawURL,
			Auth: auth,
			SSE:  strings.EqualFold(strings.TrimSpace(input.Transport.Kind), "sse"),
		}
	default:
		return domain.MCPServer{}, fmt.Errorf("mcp: unsupported transport kind %q", input.Transport.Kind)
	}

	if _, err := domain.MarshalMCPTransport(transport); err != nil {
		return domain.MCPServer{}, err
	}
	return domain.MCPServer{
		ID:          sid,
		Name:        name,
		Enabled:     input.Enabled,
		AutoApprove: input.AutoApprove,
		Transport:   transport,
	}, nil
}
