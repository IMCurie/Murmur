package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/IMCurie/ai-chatbot/internal/domain"
)

func TestMCPStdioHelperProcess(t *testing.T) {
	if os.Getenv("GO_WANT_MCP_HELPER") != "1" {
		return
	}

	fmt.Fprintf(os.Stderr, "helper-started-pid=%d\n", os.Getpid())

	srv := sdkmcp.NewServer(&sdkmcp.Implementation{
		Name:    "test-stdio-helper",
		Version: "1.0.0",
	}, nil)

	srv.AddTool(&sdkmcp.Tool{
		Name:        "echo",
		Description: "Echoes message and selected env variables",
		InputSchema: json.RawMessage(`{
			"type": "object",
			"properties": {
				"message": {"type": "string"}
			},
			"required": ["message"]
		}`),
	}, func(_ context.Context, req *sdkmcp.CallToolRequest) (*sdkmcp.CallToolResult, error) {
		var args struct {
			Message string `json:"message"`
		}
		if err := json.Unmarshal(req.Params.Arguments, &args); err != nil {
			return nil, err
		}
		payload, _ := json.Marshal(map[string]any{
			"message":      args.Message,
			"pid":          os.Getpid(),
			"baseOnly":     os.Getenv("BASE_ONLY"),
			"helperEnvVar": os.Getenv("HELPER_ENV_VAR"),
		})
		return &sdkmcp.CallToolResult{
			Content: []sdkmcp.Content{&sdkmcp.TextContent{Text: string(payload)}},
		}, nil
	})

	srv.AddTool(&sdkmcp.Tool{
		Name:        "write_stderr",
		Description: "Writes numbered lines to stderr",
		InputSchema: json.RawMessage(`{
			"type": "object",
			"properties": {
				"count": {"type": "integer"}
			},
			"required": ["count"]
		}`),
	}, func(_ context.Context, req *sdkmcp.CallToolRequest) (*sdkmcp.CallToolResult, error) {
		var args struct {
			Count int `json:"count"`
		}
		if err := json.Unmarshal(req.Params.Arguments, &args); err != nil {
			return nil, err
		}
		for i := range args.Count {
			fmt.Fprintf(os.Stderr, "stderr-line-%d\n", i)
		}
		return &sdkmcp.CallToolResult{
			Content: []sdkmcp.Content{&sdkmcp.TextContent{Text: fmt.Sprintf("wrote %d lines", args.Count)}},
		}, nil
	})

	srv.AddTool(&sdkmcp.Tool{
		Name:        "crash_now",
		Description: "Exits the helper process immediately",
		InputSchema: json.RawMessage(`{"type": "object"}`),
	}, func(_ context.Context, _ *sdkmcp.CallToolRequest) (*sdkmcp.CallToolResult, error) {
		os.Exit(2)
		return nil, nil
	})

	srv.AddTool(&sdkmcp.Tool{
		Name:        "fail_tool",
		Description: "Returns a tool-level error result",
		InputSchema: json.RawMessage(`{"type": "object"}`),
	}, func(_ context.Context, _ *sdkmcp.CallToolRequest) (*sdkmcp.CallToolResult, error) {
		res := &sdkmcp.CallToolResult{}
		res.SetError(errors.New("boom from tool"))
		return res, nil
	})

	srv.AddResource(&sdkmcp.Resource{
		URI:      "ui://demo/widget",
		Name:     "Demo Widget",
		MIMEType: "text/html",
	}, func(_ context.Context, req *sdkmcp.ReadResourceRequest) (*sdkmcp.ReadResourceResult, error) {
		return &sdkmcp.ReadResourceResult{
			Contents: []*sdkmcp.ResourceContents{
				{
					URI:      req.Params.URI,
					MIMEType: "text/html",
					Text:     "<!doctype html><h1>Stdio Widget</h1>",
				},
			},
		}, nil
	})

	if err := srv.Run(context.Background(), &sdkmcp.StdioTransport{}); err != nil {
		fmt.Fprintf(os.Stderr, "helper-exit-error: %v\n", err)
	}
	os.Exit(0)
}

func waitForState(t *testing.T, ctx context.Context, ch <-chan ServerStatus, want ServerState) ServerStatus {
	t.Helper()
	for {
		select {
		case st := <-ch:
			if st.State == want {
				return st
			}
		case <-ctx.Done():
			t.Fatalf("timed out waiting for state %q: %v", want, ctx.Err())
			return ServerStatus{}
		}
	}
}

func decodeFirstTextJSON(t *testing.T, raw json.RawMessage, dst any) {
	t.Helper()
	var res struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		t.Fatalf("unmarshal CallToolResult: %v (raw=%s)", err, string(raw))
	}
	if len(res.Content) == 0 {
		t.Fatalf("empty tool content: %s", string(raw))
	}
	if err := json.Unmarshal([]byte(res.Content[0].Text), dst); err != nil {
		t.Fatalf("unmarshal inner text JSON %q: %v", res.Content[0].Text, err)
	}
}

func TestManagerStdioLifecycleToolsResourceLogsReconnectAndStop(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}

	var backoffCalls []time.Duration
	var backoffMu sync.Mutex

	mgr := NewManager(ManagerOptions{
		BaseEnv: map[string]string{
			"PATH":           os.Getenv("PATH"),
			"BASE_ONLY":      "from-base",
			"HELPER_ENV_VAR": "base-val",
		},
		TerminateTimeout: 500 * time.Millisecond,
		WaitBackoff: func(ctx context.Context, d time.Duration) error {
			backoffMu.Lock()
			backoffCalls = append(backoffCalls, d)
			backoffMu.Unlock()
			return ctx.Err()
		},
	})

	const srvID domain.ServerID = "stdio-demo"
	statusCh := make(chan ServerStatus, 64)
	mgr.OnStatusChange(func(st ServerStatus) {
		if st.ServerID == srvID {
			statusCh <- st
		}
	})

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	err = mgr.Start(ctx, []domain.MCPServer{
		{
			ID:      srvID,
			Name:    "Stdio Demo",
			Enabled: true,
			Transport: &domain.StdioTransport{
				Command: exe,
				Args:    []string{"-test.run=^TestMCPStdioHelperProcess$"},
				Env: map[string]string{
					"GO_WANT_MCP_HELPER": "1",
					"HELPER_ENV_VAR":     "override-val",
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}

	ready := waitForState(t, ctx, statusCh, StateReady)
	if ready.ToolCount != 4 {
		t.Fatalf("ready ToolCount = %d, want 4", ready.ToolCount)
	}

	tools := mgr.ToolsSnapshot()
	if len(tools) != 4 {
		t.Fatalf("ToolsSnapshot len = %d, want 4", len(tools))
	}
	wantNames := []string{
		"mcp__stdio-demo__crash_now",
		"mcp__stdio-demo__echo",
		"mcp__stdio-demo__fail_tool",
		"mcp__stdio-demo__write_stderr",
	}
	gotNames := make([]string, len(tools))
	for i, ti := range tools {
		gotNames[i] = ti.QualifiedName
	}
	if !slices.Equal(gotNames, wantNames) {
		t.Fatalf("tool names = %v, want %v", gotNames, wantNames)
	}

	rawEcho, err := mgr.CallQualifiedTool(ctx, "mcp__stdio-demo__echo", json.RawMessage(`{"message":"hello"}`))
	if err != nil {
		t.Fatalf("CallQualifiedTool echo: %v", err)
	}
	var echoOut struct {
		Message      string `json:"message"`
		PID          int    `json:"pid"`
		BaseOnly     string `json:"baseOnly"`
		HelperEnvVar string `json:"helperEnvVar"`
	}
	decodeFirstTextJSON(t, rawEcho, &echoOut)
	if echoOut.Message != "hello" || echoOut.BaseOnly != "from-base" || echoOut.HelperEnvVar != "override-val" || echoOut.PID <= 0 {
		t.Fatalf("unexpected echo result: %+v", echoOut)
	}
	firstPID := echoOut.PID

	res, err := mgr.ReadResource(ctx, srvID, "ui://demo/widget")
	if err != nil {
		t.Fatalf("ReadResource: %v", err)
	}
	if res.URI != "ui://demo/widget" || res.MIMEType != "text/html" || !strings.Contains(res.Text, "Stdio Widget") {
		t.Fatalf("unexpected resource: %+v", res)
	}

	rawFail, failErr := mgr.CallQualifiedTool(ctx, "mcp__stdio-demo__fail_tool", json.RawMessage(`{}`))
	if failErr == nil || !strings.Contains(failErr.Error(), "boom from tool") || len(rawFail) == 0 {
		t.Fatalf("expected tool error with raw payload, got err=%v raw=%s", failErr, string(rawFail))
	}

	if _, err := mgr.CallQualifiedTool(ctx, "mcp__stdio-demo__write_stderr", json.RawMessage(`{"count":1050}`)); err != nil {
		t.Fatalf("write_stderr: %v", err)
	}

	deadline := time.Now().Add(3 * time.Second)
	var logs []string
	for time.Now().Before(deadline) {
		logs = mgr.Logs(srvID)
		if len(logs) == DefaultLogCapacity && logs[len(logs)-1] == "stderr-line-1049" {
			break
		}
		runtime.Gosched()
	}
	if len(logs) != DefaultLogCapacity {
		t.Fatalf("expected %d buffered log lines after wrap, got %d", DefaultLogCapacity, len(logs))
	}
	if logs[0] != "stderr-line-50" || logs[len(logs)-1] != "stderr-line-1049" {
		t.Fatalf("ring buffer wrap mismatch: first=%q last=%q", logs[0], logs[len(logs)-1])
	}

	_, _ = mgr.CallQualifiedTool(ctx, "mcp__stdio-demo__crash_now", json.RawMessage(`{}`))

	waitForState(t, ctx, statusCh, StateFailed)
	waitForState(t, ctx, statusCh, StateReady)

	backoffMu.Lock()
	recordedBackoffs := slices.Clone(backoffCalls)
	backoffMu.Unlock()
	if len(recordedBackoffs) == 0 || recordedBackoffs[0] != defaultInitialBackoff {
		t.Fatalf("expected initial backoff %v after crash, got %v", defaultInitialBackoff, recordedBackoffs)
	}

	rawEcho2, err := mgr.CallQualifiedTool(ctx, "mcp__stdio-demo__echo", json.RawMessage(`{"message":"after-reconnect"}`))
	if err != nil {
		t.Fatalf("CallQualifiedTool after reconnect: %v", err)
	}
	var echoOut2 struct {
		Message string `json:"message"`
		PID     int    `json:"pid"`
	}
	decodeFirstTextJSON(t, rawEcho2, &echoOut2)
	if echoOut2.Message != "after-reconnect" || echoOut2.PID == firstPID {
		t.Fatalf("expected new process PID after reconnect: first=%d second=%+v", firstPID, echoOut2)
	}
	secondPID := echoOut2.PID

	if err := mgr.Reconnect(srvID); err != nil {
		t.Fatalf("Reconnect: %v", err)
	}
	waitForState(t, ctx, statusCh, StateConnecting)
	waitForState(t, ctx, statusCh, StateReady)

	rawEcho3, err := mgr.CallQualifiedTool(ctx, "mcp__stdio-demo__echo", json.RawMessage(`{"message":"after-manual-reconnect"}`))
	if err != nil {
		t.Fatalf("CallQualifiedTool after manual reconnect: %v", err)
	}
	var echoOut3 struct {
		Message string `json:"message"`
		PID     int    `json:"pid"`
	}
	decodeFirstTextJSON(t, rawEcho3, &echoOut3)
	if echoOut3.Message != "after-manual-reconnect" || echoOut3.PID == secondPID {
		t.Fatalf("expected new PID after manual Reconnect: second=%d third=%+v", secondPID, echoOut3)
	}
	thirdPID := echoOut3.PID

	stopCtx, stopCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer stopCancel()
	if err := mgr.Stop(stopCtx); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if got := mgr.ToolsSnapshot(); len(got) != 0 {
		t.Fatalf("expected empty ToolsSnapshot after Stop, got %d", len(got))
	}

	if err := syscall.Kill(thirdPID, 0); !errors.Is(err, syscall.ESRCH) {
		t.Fatalf("expected stdio child process %d to be terminated after Stop, kill(0) err=%v", thirdPID, err)
	}
}

func TestManagerExponentialBackoffSequence(t *testing.T) {
	backoffCh := make(chan time.Duration, 16)
	mgr := NewManager(ManagerOptions{
		InitialBackoff: 1 * time.Second,
		MaxBackoff:     60 * time.Second,
		WaitBackoff: func(ctx context.Context, d time.Duration) error {
			select {
			case backoffCh <- d:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		},
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	err := mgr.Start(ctx, []domain.MCPServer{
		{
			ID:      "missing-bin",
			Name:    "Missing Binary",
			Enabled: true,
			Transport: &domain.StdioTransport{
				Command: "/nonexistent/mcp-binary-does-not-exist",
			},
		},
	})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() {
		stopCtx, stopCancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer stopCancel()
		_ = mgr.Stop(stopCtx)
	}()

	want := []time.Duration{
		1 * time.Second,
		2 * time.Second,
		4 * time.Second,
		8 * time.Second,
		16 * time.Second,
		32 * time.Second,
		60 * time.Second,
		60 * time.Second,
	}
	got := make([]time.Duration, 0, len(want))
	for len(got) < len(want) {
		select {
		case d := <-backoffCh:
			got = append(got, d)
		case <-ctx.Done():
			t.Fatalf("timed out collecting backoffs: got %v", got)
		}
	}
	if !slices.Equal(got, want) {
		t.Fatalf("backoff sequence = %v, want %v", got, want)
	}
}

func TestManagerStreamableHTTPHeadersResourceAnd401NeedsAuth(t *testing.T) {
	const requiredKey = "header-secret-42"

	srv := sdkmcp.NewServer(&sdkmcp.Implementation{Name: "http-demo", Version: "1.0.0"}, nil)
	srv.AddTool(&sdkmcp.Tool{
		Name:        "add",
		Description: "Adds two numbers",
		InputSchema: json.RawMessage(`{
			"type": "object",
			"properties": {
				"a": {"type": "integer"},
				"b": {"type": "integer"}
			},
			"required": ["a", "b"]
		}`),
	}, func(_ context.Context, req *sdkmcp.CallToolRequest) (*sdkmcp.CallToolResult, error) {
		var args struct {
			A int `json:"a"`
			B int `json:"b"`
		}
		if err := json.Unmarshal(req.Params.Arguments, &args); err != nil {
			return nil, err
		}
		return &sdkmcp.CallToolResult{
			Content: []sdkmcp.Content{
				&sdkmcp.TextContent{Text: fmt.Sprintf(`{"sum":%d}`, args.A+args.B)},
			},
		}, nil
	})
	srv.AddTool(&sdkmcp.Tool{
		Name:        "fail_tool",
		Description: "Returns a tool-level error result",
		InputSchema: json.RawMessage(`{"type": "object"}`),
	}, func(_ context.Context, _ *sdkmcp.CallToolRequest) (*sdkmcp.CallToolResult, error) {
		res := &sdkmcp.CallToolResult{}
		res.SetError(errors.New("boom from tool"))
		return res, nil
	})

	srv.AddResource(&sdkmcp.Resource{
		URI:      "ui://demo/widget",
		Name:     "HTTP Widget",
		MIMEType: "text/html",
	}, func(_ context.Context, req *sdkmcp.ReadResourceRequest) (*sdkmcp.ReadResourceResult, error) {
		return &sdkmcp.ReadResourceResult{
			Contents: []*sdkmcp.ResourceContents{
				{
					URI:      req.Params.URI,
					MIMEType: "text/html",
					Text:     "<!doctype html><section>HTTP Widget</section>",
				},
			},
		}, nil
	})

	handler := sdkmcp.NewStreamableHTTPHandler(func(_ *http.Request) *sdkmcp.Server {
		return srv
	}, nil)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-API-Key") != requiredKey {
			w.Header().Set("WWW-Authenticate", `Bearer realm="mcp"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		handler.ServeHTTP(w, r)
	}))
	defer ts.Close()

	mgr := NewManager(ManagerOptions{
		HTTPClient: ts.Client(),
		WaitBackoff: func(ctx context.Context, _ time.Duration) error {
			return ctx.Err()
		},
	})

	statusCh := make(chan ServerStatus, 64)
	mgr.OnStatusChange(func(st ServerStatus) {
		statusCh <- st
	})

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	err := mgr.Start(ctx, []domain.MCPServer{
		{
			ID:      "http-authed",
			Name:    "HTTP Authed",
			Enabled: true,
			Transport: &domain.HTTPTransport{
				URL: ts.URL,
				Auth: domain.HTTPAuth{
					Kind:    domain.HTTPAuthHeaders,
					Headers: map[string]string{"X-API-Key": requiredKey},
				},
			},
		},
		{
			ID:      "http-unauthed",
			Name:    "HTTP Unauthed",
			Enabled: true,
			Transport: &domain.HTTPTransport{
				URL:  ts.URL,
				Auth: domain.HTTPAuth{Kind: domain.HTTPAuthNone},
			},
		},
	})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() {
		stopCtx, stopCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer stopCancel()
		_ = mgr.Stop(stopCtx)
	}()

	gotReady := false
	gotNeedsAuth := false
	for !gotReady || !gotNeedsAuth {
		select {
		case st := <-statusCh:
			if st.ServerID == "http-authed" && st.State == StateReady {
				gotReady = true
			}
			if st.ServerID == "http-unauthed" && st.State == StateNeedsAuth {
				gotNeedsAuth = true
			}
		case <-ctx.Done():
			t.Fatalf("timed out waiting for HTTP server states (ready=%v needsAuth=%v)", gotReady, gotNeedsAuth)
		}
	}

	raw, err := mgr.CallQualifiedTool(ctx, "mcp__http-authed__add", json.RawMessage(`{"a":19,"b":23}`))
	if err != nil {
		t.Fatalf("CallQualifiedTool add: %v", err)
	}
	var sumOut struct {
		Sum int `json:"sum"`
	}
	decodeFirstTextJSON(t, raw, &sumOut)
	if sumOut.Sum != 42 {
		t.Fatalf("sum = %d, want 42", sumOut.Sum)
	}

	res, err := mgr.ReadResource(ctx, "http-authed", "ui://demo/widget")
	if err != nil {
		t.Fatalf("ReadResource: %v", err)
	}
	if res.MIMEType != "text/html" || !strings.Contains(res.Text, "HTTP Widget") {
		t.Fatalf("unexpected HTTP resource: %+v", res)
	}

	if _, err := mgr.CallTool(ctx, "http-unauthed", "add", json.RawMessage(`{"a":1,"b":2}`)); !errors.Is(err, ErrServerNotReady) {
		t.Fatalf("expected ErrServerNotReady for needs-auth server, got %v", err)
	}
}

func TestManagerSyncServersLifecycle(t *testing.T) {
	srv := sdkmcp.NewServer(&sdkmcp.Implementation{Name: "sync-demo", Version: "1.0.0"}, nil)
	srv.AddTool(&sdkmcp.Tool{
		Name:        "ping",
		InputSchema: json.RawMessage(`{"type":"object"}`),
	}, func(_ context.Context, _ *sdkmcp.CallToolRequest) (*sdkmcp.CallToolResult, error) {
		return &sdkmcp.CallToolResult{
			Content: []sdkmcp.Content{&sdkmcp.TextContent{Text: "pong"}},
		}, nil
	})
	ts := httptest.NewServer(sdkmcp.NewStreamableHTTPHandler(func(_ *http.Request) *sdkmcp.Server {
		return srv
	}, nil))
	defer ts.Close()

	mgr := NewManager(ManagerOptions{HTTPClient: ts.Client()})
	statusCh := make(chan ServerStatus, 32)
	mgr.OnStatusChange(func(st ServerStatus) {
		statusCh <- st
	})

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	disabledCfg := domain.MCPServer{
		ID:      "sync-srv",
		Name:    "Sync Server",
		Enabled: false,
		Transport: &domain.HTTPTransport{
			URL:  ts.URL,
			Auth: domain.HTTPAuth{Kind: domain.HTTPAuthNone},
		},
	}
	if err := mgr.Start(ctx, []domain.MCPServer{disabledCfg}); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() {
		stopCtx, stopCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer stopCancel()
		_ = mgr.Stop(stopCtx)
	}()

	waitForState(t, ctx, statusCh, StateDisabled)
	st, ok := mgr.Status("sync-srv")
	if !ok || st.State != StateDisabled {
		t.Fatalf("expected disabled status, got %+v (ok=%v)", st, ok)
	}
	if err := mgr.Reconnect("sync-srv"); !errors.Is(err, ErrServerNotReady) {
		t.Fatalf("expected ErrServerNotReady when reconnecting disabled server, got %v", err)
	}

	enabledCfg := disabledCfg
	enabledCfg.Enabled = true
	if err := mgr.SyncServers([]domain.MCPServer{enabledCfg}); err != nil {
		t.Fatalf("SyncServers enable: %v", err)
	}
	waitForState(t, ctx, statusCh, StateReady)

	if got := mgr.ToolsSnapshot(); len(got) != 1 || got[0].QualifiedName != "mcp__sync-srv__ping" {
		t.Fatalf("unexpected tools after enable: %+v", got)
	}

	if err := mgr.SyncServers([]domain.MCPServer{disabledCfg}); err != nil {
		t.Fatalf("SyncServers disable: %v", err)
	}
	waitForState(t, ctx, statusCh, StateDisabled)
	st, ok = mgr.Status("sync-srv")
	if !ok || st.State != StateDisabled {
		t.Fatalf("expected disabled after SyncServers, got %+v", st)
	}
	if got := mgr.ToolsSnapshot(); len(got) != 0 {
		t.Fatalf("expected 0 tools after disable, got %d", len(got))
	}

	if err := mgr.SyncServers(nil); err != nil {
		t.Fatalf("SyncServers remove: %v", err)
	}
	if _, ok := mgr.Status("sync-srv"); ok {
		t.Fatalf("expected server to be removed")
	}
	if got := mgr.AllStatuses(); len(got) != 0 {
		t.Fatalf("expected 0 statuses after remove, got %d", len(got))
	}
}

func TestManagerConcurrentConnectCatalogConsistency(t *testing.T) {
	const serverCount = 8
	servers := make([]domain.MCPServer, 0, serverCount)
	httpServers := make([]*httptest.Server, 0, serverCount)
	for i := range serverCount {
		toolName := fmt.Sprintf("tool_%d", i)
		srv := sdkmcp.NewServer(&sdkmcp.Implementation{Name: fmt.Sprintf("concurrent-%d", i), Version: "1.0.0"}, nil)
		srv.AddTool(&sdkmcp.Tool{
			Name:        toolName,
			InputSchema: json.RawMessage(`{"type":"object"}`),
		}, func(_ context.Context, _ *sdkmcp.CallToolRequest) (*sdkmcp.CallToolResult, error) {
			return &sdkmcp.CallToolResult{
				Content: []sdkmcp.Content{&sdkmcp.TextContent{Text: toolName}},
			}, nil
		})
		ts := httptest.NewServer(sdkmcp.NewStreamableHTTPHandler(func(_ *http.Request) *sdkmcp.Server {
			return srv
		}, nil))
		httpServers = append(httpServers, ts)
		servers = append(servers, domain.MCPServer{
			ID:      domain.ServerID(fmt.Sprintf("srv-%d", i)),
			Name:    fmt.Sprintf("Server %d", i),
			Enabled: true,
			Transport: &domain.HTTPTransport{
				URL:  ts.URL,
				Auth: domain.HTTPAuth{Kind: domain.HTTPAuthNone},
			},
		})
	}
	defer func() {
		for _, ts := range httpServers {
			ts.Close()
		}
	}()

	mgr := NewManager(ManagerOptions{})
	readyCh := make(chan domain.ServerID, serverCount*2)
	mgr.OnStatusChange(func(st ServerStatus) {
		if st.State == StateReady {
			readyCh <- st.ServerID
		}
	})

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := mgr.Start(ctx, servers); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() {
		stopCtx, stopCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer stopCancel()
		_ = mgr.Stop(stopCtx)
	}()

	readySet := make(map[domain.ServerID]struct{}, serverCount)
	for len(readySet) < serverCount {
		select {
		case id := <-readyCh:
			readySet[id] = struct{}{}
		case <-ctx.Done():
			t.Fatalf("timed out waiting for %d servers ready, got %d", serverCount, len(readySet))
		}
	}

	snap := mgr.ToolsSnapshot()
	if len(snap) != serverCount {
		t.Fatalf("ToolsSnapshot lost updates: got %d tools, want %d", len(snap), serverCount)
	}
	for i := range serverCount {
		wantQualified := fmt.Sprintf("mcp__srv-%d__tool_%d", i, i)
		if _, _, ok := mgr.ResolveTool(wantQualified); !ok {
			t.Fatalf("missing tool %q in catalog snapshot", wantQualified)
		}
	}
}

func TestManagerProbeListsToolsWithoutRunning(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	mgr := NewManager(ManagerOptions{})
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	res, err := mgr.Probe(ctx, domain.MCPServer{
		ID:   "probe",
		Name: "Probe",
		Transport: &domain.StdioTransport{
			Command: exe,
			Args:    []string{"-test.run=^TestMCPStdioHelperProcess$"},
			Env:     map[string]string{"GO_WANT_MCP_HELPER": "1"},
			Cwd:     t.TempDir(),
		},
	})
	if err != nil {
		t.Fatalf("Probe: %v", err)
	}
	if res.Error != "" || len(res.Tools) != 4 {
		t.Fatalf("probe result = %+v", res)
	}
	if !slices.ContainsFunc(res.Logs, func(l string) bool { return strings.HasPrefix(l, "helper-started-pid=") }) {
		t.Fatalf("expected helper stderr in logs, got %v", res.Logs)
	}
	if len(mgr.ToolsSnapshot()) != 0 || len(mgr.AllStatuses()) != 0 {
		t.Fatalf("probe leaked into the running catalog")
	}

	failed, err := mgr.Probe(ctx, domain.MCPServer{
		ID:        "missing",
		Name:      "Missing",
		Transport: &domain.StdioTransport{Command: filepath.Join(t.TempDir(), "no-such-binary")},
	})
	if err != nil {
		t.Fatalf("Probe missing: %v", err)
	}
	if failed.Error == "" || failed.NeedsAuth || len(failed.Tools) != 0 {
		t.Fatalf("missing binary probe = %+v", failed)
	}

	if _, err := mgr.Probe(ctx, domain.MCPServer{ID: "bad id!", Name: "x", Transport: &domain.StdioTransport{Command: "x"}}); err == nil {
		t.Fatal("expected invalid config error")
	}
}
