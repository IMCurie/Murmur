package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/IMCurie/ai-chatbot/internal/domain"
	"github.com/IMCurie/ai-chatbot/internal/secrets"
	"github.com/IMCurie/ai-chatbot/internal/shellenv"
)

const (
	defaultClientName       = "ai-chatbot"
	defaultClientVersion    = "0.1.0"
	defaultInitialBackoff   = 1 * time.Second
	defaultMaxBackoff       = 60 * time.Second
	defaultConnectTimeout   = 30 * time.Second
	defaultTerminateTimeout = 5 * time.Second
)

type ManagerOptions struct {
	BaseEnv          map[string]string
	Secrets          secrets.Store
	Blobs            BlobStore
	HTTPClient       *http.Client
	ClientName       string
	ClientVersion    string
	OAuthClientID    string
	InitialBackoff   time.Duration
	MaxBackoff       time.Duration
	ConnectTimeout   time.Duration
	TerminateTimeout time.Duration
	LogCapacity      int
	WaitBackoff      func(ctx context.Context, d time.Duration) error
	Now              func() time.Time
}

func normalizeOptions(opts ManagerOptions) ManagerOptions {
	if opts.ClientName == "" {
		opts.ClientName = defaultClientName
	}
	if opts.ClientVersion == "" {
		opts.ClientVersion = defaultClientVersion
	}
	if opts.InitialBackoff <= 0 {
		opts.InitialBackoff = defaultInitialBackoff
	}
	if opts.MaxBackoff <= 0 {
		opts.MaxBackoff = defaultMaxBackoff
	}
	if opts.MaxBackoff < opts.InitialBackoff {
		opts.MaxBackoff = opts.InitialBackoff
	}
	if opts.ConnectTimeout <= 0 {
		opts.ConnectTimeout = defaultConnectTimeout
	}
	if opts.TerminateTimeout <= 0 {
		opts.TerminateTimeout = defaultTerminateTimeout
	}
	if opts.LogCapacity <= 0 {
		opts.LogCapacity = DefaultLogCapacity
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.BaseEnv == nil {
		opts.BaseEnv = processEnvMap()
	} else {
		opts.BaseEnv = maps.Clone(opts.BaseEnv)
	}
	return opts
}

func processEnvMap() map[string]string {
	entries := os.Environ()
	out := make(map[string]string, len(entries))
	for _, entry := range entries {
		k, v, ok := strings.Cut(entry, "=")
		if !ok || k == "" {
			continue
		}
		out[k] = v
	}
	return out
}

type serverEntry struct {
	config    domain.MCPServer
	logs      *LogBuffer
	statusMu  sync.Mutex
	statusPtr atomic.Pointer[ServerStatus]
	tools     atomic.Pointer[[]ToolInfo]
	session   atomic.Pointer[sdkmcp.ClientSession]
	wakeCh    chan struct{}

	authMu    sync.Mutex
	challenge oauthChallenge

	runCancel context.CancelFunc
	runDone   chan struct{}
}

func newServerEntry(cfg domain.MCPServer, logCap int) *serverEntry {
	e := &serverEntry{
		config: cloneMCPServer(cfg),
		logs:   NewLogBuffer(logCap),
		wakeCh: make(chan struct{}, 1),
	}
	emptyTools := []ToolInfo(nil)
	e.tools.Store(&emptyTools)
	return e
}

func (e *serverEntry) status() ServerStatus {
	s := e.statusPtr.Load()
	if s == nil {
		return ServerStatus{ServerID: e.config.ID, State: StateDisabled}
	}
	return *s
}

func (e *serverEntry) wake() {
	select {
	case e.wakeCh <- struct{}{}:
	default:
	}
}

func (e *serverEntry) setAuthChallenge(ch oauthChallenge) {
	e.authMu.Lock()
	e.challenge = ch
	e.authMu.Unlock()
}

func (e *serverEntry) getAuthChallenge() oauthChallenge {
	e.authMu.Lock()
	defer e.authMu.Unlock()
	return e.challenge
}

type Manager struct {
	opts   ManagerOptions
	tokens *TokenStore

	lifecycleMu sync.Mutex
	started     bool
	rootCtx     context.Context
	rootCancel  context.CancelFunc

	mu      sync.RWMutex
	servers map[domain.ServerID]*serverEntry
	// autoApprove holds the servers whose tools run without asking. It lives
	// apart from the entries so flipping it doesn't reconnect the server.
	autoApprove map[domain.ServerID]bool

	catalogMu sync.Mutex
	catalog   atomic.Pointer[toolCatalog]

	listenerMu     sync.RWMutex
	nextListenerID uint64
	listeners      map[uint64]func(ServerStatus)

	oauthMu      sync.Mutex
	pendingOAuth map[string]pendingOAuthFlow
}

func NewManager(opts ManagerOptions) *Manager {
	norm := normalizeOptions(opts)
	m := &Manager{
		opts:         norm,
		tokens:       NewTokenStore(norm.Secrets, norm.Blobs),
		servers:      make(map[domain.ServerID]*serverEntry),
		listeners:    make(map[uint64]func(ServerStatus)),
		pendingOAuth: make(map[string]pendingOAuthFlow),
	}
	m.catalog.Store(buildToolCatalog(nil))
	return m
}

func (m *Manager) Start(ctx context.Context, servers []domain.MCPServer) error {
	if ctx == nil {
		ctx = context.Background()
	}
	m.lifecycleMu.Lock()
	defer m.lifecycleMu.Unlock()

	if !m.started {
		m.rootCtx, m.rootCancel = context.WithCancel(ctx)
		m.started = true
	}
	return m.syncServersLocked(servers)
}

func (m *Manager) SyncServers(servers []domain.MCPServer) error {
	m.lifecycleMu.Lock()
	defer m.lifecycleMu.Unlock()
	return m.syncServersLocked(servers)
}

func (m *Manager) syncServersLocked(servers []domain.MCPServer) error {
	desired := make(map[domain.ServerID]domain.MCPServer, len(servers))
	for _, srv := range servers {
		if err := validateMCPServer(srv); err != nil {
			return err
		}
		if _, dup := desired[srv.ID]; dup {
			return fmt.Errorf("%w: duplicate server id %q", ErrInvalidConfig, srv.ID)
		}
		desired[srv.ID] = cloneMCPServer(srv)
	}

	var toStop []*serverEntry
	var toStart []*serverEntry

	m.mu.Lock()
	m.autoApprove = make(map[domain.ServerID]bool, len(desired))
	for id, cfg := range desired {
		if cfg.AutoApprove {
			m.autoApprove[id] = true
		}
	}
	for id, existing := range m.servers {
		next, keep := desired[id]
		if !keep {
			delete(m.servers, id)
			if existing.runCancel != nil {
				toStop = append(toStop, existing)
			}
			continue
		}
		if !serverConfigEqual(existing.config, next) {
			if existing.runCancel != nil {
				toStop = append(toStop, existing)
			}
		}
	}
	m.mu.Unlock()

	for _, entry := range toStop {
		entry.runCancel()
	}
	for _, entry := range toStop {
		<-entry.runDone
	}

	var disabledEvents []*serverEntry

	m.mu.Lock()
	for id, cfg := range desired {
		existing, ok := m.servers[id]
		if ok && serverConfigEqual(existing.config, cfg) {
			if m.started && cfg.Enabled && existing.runCancel == nil {
				toStart = append(toStart, existing)
			}
			continue
		}

		entry := newServerEntry(cfg, m.opts.LogCapacity)
		if ok && existing.logs != nil {
			entry.logs = existing.logs
		}
		m.servers[id] = entry

		if m.started && cfg.Enabled {
			toStart = append(toStart, entry)
		} else {
			disabledEvents = append(disabledEvents, entry)
		}
	}
	m.mu.Unlock()

	for _, entry := range disabledEvents {
		m.setStatus(entry, StateDisabled, "", 0)
	}

	for _, entry := range toStart {
		entryCtx, cancel := context.WithCancel(m.rootCtx)
		done := make(chan struct{})
		entry.runCancel = cancel
		entry.runDone = done
		go m.supervise(entryCtx, entry, done)
	}

	m.rebuildCatalog()
	return nil
}

func (m *Manager) Reconnect(serverID domain.ServerID) error {
	m.mu.RLock()
	entry, ok := m.servers[serverID]
	m.mu.RUnlock()
	if !ok {
		return fmt.Errorf("%w: %s", ErrServerNotFound, serverID)
	}
	if !entry.config.Enabled {
		return fmt.Errorf("%w: server %s is disabled", ErrServerNotReady, serverID)
	}
	entry.wake()
	return nil
}

func (m *Manager) Stop(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}

	m.lifecycleMu.Lock()
	defer m.lifecycleMu.Unlock()

	if !m.started {
		return nil
	}
	m.started = false
	if m.rootCancel != nil {
		m.rootCancel()
		m.rootCancel = nil
	}

	m.mu.Lock()
	var doneChs []chan struct{}
	for _, entry := range m.servers {
		if entry.runCancel != nil {
			entry.runCancel()
			entry.runCancel = nil
		}
		if entry.runDone != nil {
			doneChs = append(doneChs, entry.runDone)
			entry.runDone = nil
		}
		entry.session.Store(nil)
		empty := []ToolInfo(nil)
		entry.tools.Store(&empty)
	}
	m.mu.Unlock()

	m.rebuildCatalog()

	for _, ch := range doneChs {
		select {
		case <-ch:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

func (m *Manager) OnStatusChange(fn func(ServerStatus)) func() {
	if fn == nil {
		return func() {}
	}
	m.listenerMu.Lock()
	m.nextListenerID++
	id := m.nextListenerID
	m.listeners[id] = fn
	m.listenerMu.Unlock()

	return func() {
		m.listenerMu.Lock()
		delete(m.listeners, id)
		m.listenerMu.Unlock()
	}
}

func (m *Manager) Status(serverID domain.ServerID) (ServerStatus, bool) {
	m.mu.RLock()
	entry, ok := m.servers[serverID]
	m.mu.RUnlock()
	if !ok {
		return ServerStatus{}, false
	}
	return entry.status(), true
}

func (m *Manager) AllStatuses() []ServerStatus {
	m.mu.RLock()
	out := make([]ServerStatus, 0, len(m.servers))
	for _, entry := range m.servers {
		out = append(out, entry.status())
	}
	m.mu.RUnlock()

	slices.SortFunc(out, func(a, b ServerStatus) int {
		return strings.Compare(string(a.ServerID), string(b.ServerID))
	})
	return out
}

func (m *Manager) Logs(serverID domain.ServerID) []string {
	m.mu.RLock()
	entry, ok := m.servers[serverID]
	m.mu.RUnlock()
	if !ok {
		return nil
	}
	return entry.logs.Lines()
}

// ProbeResult is what a one-off connection to an unsaved config found.
type ProbeResult struct {
	Tools     []ToolInfo `json:"tools"`
	NeedsAuth bool       `json:"needsAuth"`
	Error     string     `json:"error,omitempty"`
	// Logs holds the server's stderr, which usually explains a stdio failure.
	Logs []string `json:"logs,omitempty"`
}

// Probe connects to cfg once, lists its tools and disconnects, without
// touching the running servers. Connection failures are reported in the
// result rather than as an error, so the caller can show them inline.
func (m *Manager) Probe(ctx context.Context, cfg domain.MCPServer) (ProbeResult, error) {
	if err := validateMCPServer(cfg); err != nil {
		return ProbeResult{}, err
	}
	entry := newServerEntry(cloneMCPServer(cfg), m.opts.LogCapacity)
	session, tools, tracker, err := m.connectOnce(ctx, entry)
	res := ProbeResult{Tools: tools}
	if session != nil {
		_ = session.Close()
	}
	if err != nil {
		res.Error = err.Error()
		res.NeedsAuth = errors.Is(err, ErrAuthRequired) || (tracker != nil && tracker.sawUnauthorized())
	}
	if res.Tools == nil {
		res.Tools = []ToolInfo{}
	}
	res.Logs = entry.logs.Lines()
	return res, nil
}

// WithServerApprovals returns a copy of policies in which every tool of an
// auto-approve server that has no policy of its own is set to "auto".
func (m *Manager) WithServerApprovals(policies map[string]domain.ApprovalMode) map[string]domain.ApprovalMode {
	out := maps.Clone(policies)
	if out == nil {
		out = make(map[string]domain.ApprovalMode)
	}
	m.mu.RLock()
	auto := maps.Clone(m.autoApprove)
	m.mu.RUnlock()
	if len(auto) == 0 {
		return out
	}
	for _, t := range m.ToolsSnapshot() {
		if !auto[t.ServerID] {
			continue
		}
		if _, ok := out[t.QualifiedName]; !ok {
			out[t.QualifiedName] = domain.ApprovalAuto
		}
	}
	return out
}

func (m *Manager) ToolsSnapshot() []ToolInfo {
	cat := m.catalog.Load()
	if cat == nil || len(cat.tools) == 0 {
		return nil
	}
	out := make([]ToolInfo, len(cat.tools))
	for i, t := range cat.tools {
		out[i] = cloneToolInfo(t)
	}
	return out
}

func (m *Manager) ResolveTool(qualifiedName string) (domain.ServerID, string, bool) {
	cat := m.catalog.Load()
	if cat == nil {
		return "", "", false
	}
	target, ok := cat.byQualified[qualifiedName]
	if !ok {
		return "", "", false
	}
	return target.serverID, target.toolName, true
}

func (m *Manager) CallTool(ctx context.Context, serverID domain.ServerID, toolName string, args json.RawMessage) (json.RawMessage, error) {
	if toolName == "" {
		return nil, fmt.Errorf("%w: empty tool name", ErrToolNotFound)
	}

	m.mu.RLock()
	entry, ok := m.servers[serverID]
	m.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrServerNotFound, serverID)
	}
	session := entry.session.Load()
	if session == nil {
		return nil, fmt.Errorf("%w: %s", ErrServerNotReady, serverID)
	}

	var parsedArgs any = map[string]any{}
	trimmed := bytes.TrimSpace(args)
	if len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null")) {
		if !json.Valid(trimmed) {
			return nil, fmt.Errorf("mcp: invalid json arguments for tool %q", toolName)
		}
		parsedArgs = json.RawMessage(trimmed)
	}

	res, err := session.CallTool(ctx, &sdkmcp.CallToolParams{
		Name:      toolName,
		Arguments: parsedArgs,
	})
	if err != nil {
		if errors.Is(err, ErrAuthRequired) {
			entry.wake()
		}
		return nil, fmt.Errorf("mcp: call tool %s/%s: %w", serverID, toolName, err)
	}

	raw, marshalErr := json.Marshal(res)
	if marshalErr != nil {
		return nil, fmt.Errorf("mcp: marshal tool result %s/%s: %w", serverID, toolName, marshalErr)
	}
	if res.IsError {
		return raw, fmt.Errorf("mcp: tool %s/%s failed: %s", serverID, toolName, extractToolErrorText(res))
	}
	return raw, nil
}

func extractToolErrorText(res *sdkmcp.CallToolResult) string {
	var parts []string
	for _, c := range res.Content {
		if tc, ok := c.(*sdkmcp.TextContent); ok && strings.TrimSpace(tc.Text) != "" {
			parts = append(parts, strings.TrimSpace(tc.Text))
		}
	}
	if len(parts) > 0 {
		return strings.Join(parts, "\n")
	}
	if err := res.GetError(); err != nil {
		return err.Error()
	}
	return "tool reported error"
}

func (m *Manager) CallQualifiedTool(ctx context.Context, qualifiedName string, args json.RawMessage) (json.RawMessage, error) {
	serverID, toolName, ok := m.ResolveTool(qualifiedName)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrToolNotFound, qualifiedName)
	}
	return m.CallTool(ctx, serverID, toolName, args)
}

func (m *Manager) ReadResource(ctx context.Context, serverID domain.ServerID, uri string) (ResourceContent, error) {
	if strings.TrimSpace(uri) == "" {
		return ResourceContent{}, errors.New("mcp: resource uri is required")
	}

	m.mu.RLock()
	entry, ok := m.servers[serverID]
	m.mu.RUnlock()
	if !ok {
		return ResourceContent{}, fmt.Errorf("%w: %s", ErrServerNotFound, serverID)
	}
	session := entry.session.Load()
	if session == nil {
		return ResourceContent{}, fmt.Errorf("%w: %s", ErrServerNotReady, serverID)
	}

	res, err := session.ReadResource(ctx, &sdkmcp.ReadResourceParams{URI: uri})
	if err != nil {
		if errors.Is(err, ErrAuthRequired) {
			entry.wake()
		}
		return ResourceContent{}, fmt.Errorf("mcp: read resource %s (%s): %w", uri, serverID, err)
	}
	if len(res.Contents) == 0 {
		return ResourceContent{}, fmt.Errorf("mcp: resource %q returned no contents", uri)
	}

	chosen := res.Contents[0]
	for _, c := range res.Contents {
		if c != nil && c.URI == uri {
			chosen = c
			break
		}
	}
	if chosen == nil {
		return ResourceContent{}, fmt.Errorf("mcp: resource %q returned nil content", uri)
	}

	var metaCopy map[string]any
	if len(chosen.Meta) > 0 {
		metaCopy = maps.Clone(chosen.Meta)
	}
	return ResourceContent{
		URI:      chosen.URI,
		MIMEType: chosen.MIMEType,
		Text:     chosen.Text,
		Blob:     bytes.Clone(chosen.Blob),
		Meta:     metaCopy,
	}, nil
}

func (m *Manager) clearActiveSession(entry *serverEntry) {
	entry.session.Store(nil)
	empty := []ToolInfo(nil)
	entry.tools.Store(&empty)
	m.rebuildCatalog()
}

func (m *Manager) supervise(ctx context.Context, entry *serverEntry, done chan struct{}) {
	defer close(done)
	defer m.clearActiveSession(entry)

	backoff := m.opts.InitialBackoff

	for {
		if ctx.Err() != nil {
			return
		}

		m.setStatus(entry, StateConnecting, "", 0)

		session, tools, tracker, err := m.connectOnce(ctx, entry)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			m.clearActiveSession(entry)

			if errors.Is(err, ErrAuthRequired) || (tracker != nil && tracker.sawUnauthorized()) {
				if tracker != nil {
					if ch := tracker.getChallenge(); ch.resourceMetadataURL != "" || ch.scope != "" {
						entry.setAuthChallenge(ch)
					}
				}
				m.setStatus(entry, StateNeedsAuth, err.Error(), 0)
				select {
				case <-ctx.Done():
					return
				case <-entry.wakeCh:
					backoff = m.opts.InitialBackoff
					continue
				}
			}

			m.setStatus(entry, StateFailed, err.Error(), 0)
			woken, waitErr := m.waitBackoff(ctx, entry.wakeCh, backoff)
			if waitErr != nil || ctx.Err() != nil {
				return
			}
			if woken {
				backoff = m.opts.InitialBackoff
			} else {
				backoff = nextBackoff(backoff, m.opts.MaxBackoff)
			}
			continue
		}

		backoff = m.opts.InitialBackoff
		entry.session.Store(session)
		entry.tools.Store(&tools)
		m.rebuildCatalog()
		m.setStatus(entry, StateReady, "", len(tools))

		waitCh := make(chan error, 1)
		go func() {
			waitCh <- session.Wait()
		}()

		select {
		case <-ctx.Done():
			m.clearActiveSession(entry)
			_ = session.Close()
			<-waitCh
			return

		case <-entry.wakeCh:
			m.clearActiveSession(entry)
			_ = session.Close()
			<-waitCh
			backoff = m.opts.InitialBackoff
			continue

		case waitErr := <-waitCh:
			m.clearActiveSession(entry)
			_ = session.Close()

			if ctx.Err() != nil {
				return
			}

			if errors.Is(waitErr, ErrAuthRequired) || (tracker != nil && tracker.sawUnauthorized()) {
				errMsg := "authentication required"
				if waitErr != nil {
					errMsg = waitErr.Error()
				}
				m.setStatus(entry, StateNeedsAuth, errMsg, 0)
				select {
				case <-ctx.Done():
					return
				case <-entry.wakeCh:
					backoff = m.opts.InitialBackoff
					continue
				}
			}

			errMsg := "connection closed"
			if waitErr != nil {
				errMsg = waitErr.Error()
			}
			m.setStatus(entry, StateFailed, errMsg, 0)

			woken, werr := m.waitBackoff(ctx, entry.wakeCh, backoff)
			if werr != nil || ctx.Err() != nil {
				return
			}
			if woken {
				backoff = m.opts.InitialBackoff
			} else {
				backoff = nextBackoff(backoff, m.opts.MaxBackoff)
			}
		}
	}
}

func (m *Manager) connectOnce(ctx context.Context, entry *serverEntry) (*sdkmcp.ClientSession, []ToolInfo, *attemptAuthTracker, error) {
	connectCtx, cancel := context.WithTimeout(ctx, m.opts.ConnectTimeout)
	defer cancel()

	var transport sdkmcp.Transport
	var tracker *attemptAuthTracker

	switch t := entry.config.Transport.(type) {
	case *domain.StdioTransport:
		cmd := exec.Command(t.Command, t.Args...)
		cmd.Env = shellenv.Environ(m.opts.BaseEnv, t.Env)
		cmd.Dir = expandHome(t.Cwd)
		cmd.Stderr = entry.logs
		transport = &sdkmcp.CommandTransport{
			Command:           cmd,
			TerminateDuration: m.opts.TerminateTimeout,
		}

	case *domain.HTTPTransport:
		tracker = &attemptAuthTracker{}
		baseClient := m.httpClient()
		baseRT := baseClient.Transport
		if baseRT == nil {
			baseRT = http.DefaultTransport
		}
		var headers map[string]string
		if t.Auth.Kind == domain.HTTPAuthHeaders {
			headers = maps.Clone(t.Auth.Headers)
		}
		clientCopy := *baseClient
		clientCopy.Transport = &httpAuthRoundTripper{
			base:    baseRT,
			headers: headers,
			tracker: tracker,
		}

		if t.SSE {
			transport = &sdkmcp.SSEClientTransport{
				Endpoint:   t.URL,
				HTTPClient: &clientCopy,
			}
			break
		}

		streamable := &sdkmcp.StreamableClientTransport{
			Endpoint:   t.URL,
			HTTPClient: &clientCopy,
			MaxRetries: -1,
		}
		if t.Auth.Kind == domain.HTTPAuthOAuth {
			streamable.OAuthHandler = &managerOAuthHandler{
				manager: m,
				entry:   entry,
				tracker: tracker,
			}
		}
		transport = streamable

	default:
		return nil, nil, nil, fmt.Errorf("%w: unsupported transport %T", ErrInvalidConfig, entry.config.Transport)
	}

	client := sdkmcp.NewClient(
		&sdkmcp.Implementation{
			Name:    m.opts.ClientName,
			Version: m.opts.ClientVersion,
		},
		&sdkmcp.ClientOptions{
			ToolListChangedHandler: func(cbCtx context.Context, req *sdkmcp.ToolListChangedRequest) {
				if req == nil || req.Session == nil || entry.session.Load() != req.Session {
					return
				}
				updated, err := fetchServerTools(cbCtx, entry.config, req.Session)
				if err != nil {
					return
				}
				if entry.session.Load() != req.Session {
					return
				}
				entry.tools.Store(&updated)
				m.rebuildCatalog()
				if entry.status().State == StateReady {
					m.setStatus(entry, StateReady, "", len(updated))
				}
			},
		},
	)

	session, err := client.Connect(connectCtx, transport, nil)
	if err != nil {
		return nil, nil, tracker, err
	}

	tools, err := fetchServerTools(connectCtx, entry.config, session)
	if err != nil {
		_ = session.Close()
		return nil, nil, tracker, err
	}
	return session, tools, tracker, nil
}

func fetchServerTools(ctx context.Context, cfg domain.MCPServer, session *sdkmcp.ClientSession) ([]ToolInfo, error) {
	var tools []ToolInfo
	for tool, err := range session.Tools(ctx, nil) {
		if err != nil {
			return nil, err
		}
		if tool == nil {
			continue
		}
		var inputSchema json.RawMessage
		if tool.InputSchema != nil {
			raw, err := json.Marshal(tool.InputSchema)
			if err != nil {
				return nil, fmt.Errorf("marshal input schema for %q: %w", tool.Name, err)
			}
			inputSchema = raw
		} else {
			inputSchema = json.RawMessage(`{"type":"object"}`)
		}

		var outputSchema json.RawMessage
		if tool.OutputSchema != nil {
			raw, err := json.Marshal(tool.OutputSchema)
			if err != nil {
				return nil, fmt.Errorf("marshal output schema for %q: %w", tool.Name, err)
			}
			outputSchema = raw
		}

		var metaCopy map[string]any
		if len(tool.Meta) > 0 {
			metaCopy = maps.Clone(tool.Meta)
		}

		tools = append(tools, ToolInfo{
			QualifiedName: QualifyToolName(cfg.ID, tool.Name),
			ServerID:      cfg.ID,
			ServerName:    cfg.Name,
			Name:          tool.Name,
			Title:         tool.Title,
			Description:   tool.Description,
			InputSchema:   inputSchema,
			OutputSchema:  outputSchema,
			Meta:          metaCopy,
		})
	}
	return tools, nil
}

func (m *Manager) waitBackoff(ctx context.Context, wakeCh <-chan struct{}, d time.Duration) (bool, error) {
	if m.opts.WaitBackoff == nil {
		timer := time.NewTimer(d)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-wakeCh:
			return true, nil
		case <-timer.C:
			return false, nil
		}
	}

	sleepCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- m.opts.WaitBackoff(sleepCtx, d)
	}()

	select {
	case err := <-done:
		return false, err
	case <-wakeCh:
		cancel()
		<-done
		return true, nil
	case <-ctx.Done():
		cancel()
		<-done
		return false, ctx.Err()
	}
}

func nextBackoff(current, max time.Duration) time.Duration {
	if current <= 0 {
		return max
	}
	next := current * 2
	if next > max || next < current {
		return max
	}
	return next
}

func (m *Manager) setStatus(entry *serverEntry, state ServerState, errMsg string, toolCount int) {
	status := ServerStatus{
		ServerID:  entry.config.ID,
		State:     state,
		Error:     errMsg,
		ToolCount: toolCount,
		UpdatedAt: m.opts.Now(),
	}

	entry.statusMu.Lock()
	prev := entry.statusPtr.Load()
	if prev != nil && prev.State == state && prev.Error == errMsg && prev.ToolCount == toolCount {
		entry.statusMu.Unlock()
		return
	}
	entry.statusPtr.Store(&status)
	entry.statusMu.Unlock()

	m.listenerMu.RLock()
	cbs := make([]func(ServerStatus), 0, len(m.listeners))
	for _, fn := range m.listeners {
		cbs = append(cbs, fn)
	}
	m.listenerMu.RUnlock()

	for _, fn := range cbs {
		fn(status)
	}
}

func (m *Manager) rebuildCatalog() {
	m.catalogMu.Lock()
	defer m.catalogMu.Unlock()

	m.mu.RLock()
	var all []ToolInfo
	for _, entry := range m.servers {
		ptr := entry.tools.Load()
		if ptr == nil || len(*ptr) == 0 {
			continue
		}
		all = append(all, (*ptr)...)
	}
	m.mu.RUnlock()

	m.catalog.Store(buildToolCatalog(all))
}

func (m *Manager) httpClient() *http.Client {
	if m.opts.HTTPClient != nil {
		return m.opts.HTTPClient
	}
	return http.DefaultClient
}

func validateMCPServer(srv domain.MCPServer) error {
	if err := srv.ID.Validate(); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidConfig, err)
	}
	if strings.TrimSpace(srv.Name) == "" {
		return fmt.Errorf("%w: server %s requires name", ErrInvalidConfig, srv.ID)
	}
	if _, err := domain.MarshalMCPTransport(srv.Transport); err != nil {
		return fmt.Errorf("%w: server %s: %v", ErrInvalidConfig, srv.ID, err)
	}
	return nil
}

func cloneMCPServer(srv domain.MCPServer) domain.MCPServer {
	cp := domain.MCPServer{
		ID:          srv.ID,
		Name:        srv.Name,
		Enabled:     srv.Enabled,
		AutoApprove: srv.AutoApprove,
	}
	switch t := srv.Transport.(type) {
	case *domain.StdioTransport:
		if t != nil {
			cp.Transport = &domain.StdioTransport{
				Command: t.Command,
				Args:    slices.Clone(t.Args),
				Env:     maps.Clone(t.Env),
				Cwd:     t.Cwd,
			}
		}
	case *domain.HTTPTransport:
		if t != nil {
			auth := t.Auth
			if auth.Kind == "" {
				auth.Kind = domain.HTTPAuthNone
			}
			auth.Headers = maps.Clone(auth.Headers)
			cp.Transport = &domain.HTTPTransport{
				URL:  t.URL,
				Auth: auth,
				SSE:  t.SSE,
			}
		}
	}
	return cp
}

func serverConfigEqual(a, b domain.MCPServer) bool {
	if a.ID != b.ID || a.Name != b.Name || a.Enabled != b.Enabled {
		return false
	}
	switch ta := a.Transport.(type) {
	case *domain.StdioTransport:
		tb, ok := b.Transport.(*domain.StdioTransport)
		if !ok {
			return false
		}
		return ta.Command == tb.Command &&
			slices.Equal(ta.Args, tb.Args) &&
			maps.Equal(ta.Env, tb.Env) &&
			ta.Cwd == tb.Cwd
	case *domain.HTTPTransport:
		tb, ok := b.Transport.(*domain.HTTPTransport)
		if !ok {
			return false
		}
		return ta.URL == tb.URL &&
			ta.SSE == tb.SSE &&
			ta.Auth.Kind == tb.Auth.Kind &&
			maps.Equal(ta.Auth.Headers, tb.Auth.Headers)
	default:
		return false
	}
}

// expandHome resolves a leading "~/" so a working directory typed by hand works.
func expandHome(dir string) string {
	if dir == "~" || strings.HasPrefix(dir, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, strings.TrimPrefix(dir, "~"))
		}
	}
	return dir
}

func cloneToolInfo(t ToolInfo) ToolInfo {
	t.InputSchema = bytes.Clone(t.InputSchema)
	t.OutputSchema = bytes.Clone(t.OutputSchema)
	if t.Meta != nil {
		t.Meta = maps.Clone(t.Meta)
	}
	return t
}
