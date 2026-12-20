package app

import (
	"context"
	"encoding/json"
	"os"
	"sync"
	"testing"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/IMCurie/ai-chatbot/internal/secrets"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/apptest"
)

func TestMain(m *testing.M) {
	if os.Getenv("GO_WANT_APP_MCP_HELPER") == "1" {
		if err := runTestMCPHelperServer(); err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(apptest.Run(m))
}

func runTestMCPHelperServer() error {
	srv := sdkmcp.NewServer(&sdkmcp.Implementation{
		Name:    "app-test-mcp-helper",
		Version: "1.0.0",
	}, nil)
	srv.AddTool(&sdkmcp.Tool{
		Name:        "echo",
		Description: "Echoes text",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"text":{"type":"string"}},"required":["text"]}`),
	}, func(_ context.Context, req *sdkmcp.CallToolRequest) (*sdkmcp.CallToolResult, error) {
		var args struct {
			Text string `json:"text"`
		}
		if err := json.Unmarshal(req.Params.Arguments, &args); err != nil {
			return nil, err
		}
		return &sdkmcp.CallToolResult{
			Content: []sdkmcp.Content{&sdkmcp.TextContent{Text: "echo:" + args.Text}},
		}, nil
	})
	return srv.Run(context.Background(), &sdkmcp.StdioTransport{})
}

type eventCapture struct {
	mu            sync.Mutex
	conversations []ConversationChangedEvent
	runStates     []RunStateEvent
	mcpStatuses   []MCPStatusEvent
	modelsChanged []ModelsChangedEvent
	skillsChanged int
	settingsSaved int
	uiActions     []UIActionEvent
}

func (c *eventCapture) recordConversation(ev ConversationChangedEvent) {
	c.mu.Lock()
	c.conversations = append(c.conversations, ev)
	c.mu.Unlock()
}

func (c *eventCapture) recordRunState(ev RunStateEvent) {
	c.mu.Lock()
	c.runStates = append(c.runStates, ev)
	c.mu.Unlock()
}

func (c *eventCapture) recordMCPStatus(ev MCPStatusEvent) {
	c.mu.Lock()
	c.mcpStatuses = append(c.mcpStatuses, ev)
	c.mu.Unlock()
}

func (c *eventCapture) recordModels(ev ModelsChangedEvent) {
	c.mu.Lock()
	c.modelsChanged = append(c.modelsChanged, ev)
	c.mu.Unlock()
}

func (c *eventCapture) recordSkills(_ SkillsChangedEvent) {
	c.mu.Lock()
	c.skillsChanged++
	c.mu.Unlock()
}

func (c *eventCapture) recordSettings(_ SettingsChangedEvent) {
	c.mu.Lock()
	c.settingsSaved++
	c.mu.Unlock()
}

func (c *eventCapture) snapshotSettingsCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.settingsSaved
}

func (c *eventCapture) recordUIAction(ev UIActionEvent) {
	c.mu.Lock()
	c.uiActions = append(c.uiActions, ev)
	c.mu.Unlock()
}

func (c *eventCapture) snapshotUIActions() []UIActionEvent {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]UIActionEvent, len(c.uiActions))
	copy(out, c.uiActions)
	return out
}

func (c *eventCapture) snapshotSkillsCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.skillsChanged
}

func (c *eventCapture) snapshotConversations() []ConversationChangedEvent {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]ConversationChangedEvent, len(c.conversations))
	copy(out, c.conversations)
	return out
}

func (c *eventCapture) snapshotModels() []ModelsChangedEvent {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]ModelsChangedEvent, len(c.modelsChanged))
	copy(out, c.modelsChanged)
	return out
}

func newTestRuntime(t *testing.T, customize func(*RuntimeOptions)) (*Runtime, *eventCapture) {
	t.Helper()
	apptest.Reset()
	mygo.ClearNotifications()

	capture := &eventCapture{}
	dataDir := t.TempDir()
	homeDir := t.TempDir()

	opts := RuntimeOptions{
		Version:          "0.1.0-test",
		DataDir:          dataDir,
		AppDataDir:       dataDir,
		HomeDir:          homeDir,
		Secrets:          secrets.NewMemoryStore(),
		AdapterFactory:   FixtureAdapterFactory,
		SkipShellEnv:     true,
		EmitConversation: capture.recordConversation,
		EmitRunState:     capture.recordRunState,
		EmitMCPStatus:    capture.recordMCPStatus,
		EmitModels:       capture.recordModels,
		EmitSkills:       capture.recordSkills,
		EmitSettings:     capture.recordSettings,
		EmitUIAction:     capture.recordUIAction,
	}
	if customize != nil {
		customize(&opts)
	}

	rt, err := OpenRuntime(context.Background(), opts)
	if err != nil {
		t.Fatalf("OpenRuntime: %v", err)
	}
	t.Cleanup(func() {
		_ = rt.Close(context.Background())
		for _, w := range mygo.Windows() {
			w.Destroy()
		}
	})
	return rt, capture
}
