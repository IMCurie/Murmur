package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/IMCurie/ai-chatbot/internal/domain"
	"github.com/IMCurie/ai-chatbot/internal/mcp"
	"github.com/IMCurie/ai-chatbot/internal/provider"
	"github.com/IMCurie/ai-chatbot/internal/secrets"
	"github.com/IMCurie/ai-chatbot/internal/stream"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/apptest"
)

type scriptAdapter struct {
	mu          sync.Mutex
	validateErr error
	models      []domain.ModelInfo
	stepFn      func(ctx context.Context, req provider.StepRequest, emit func(stream.Chunk) error) (provider.StepResult, error)
}

func (a *scriptAdapter) Validate(_ context.Context) error {
	return a.validateErr
}

func (a *scriptAdapter) ListModels(_ context.Context) ([]domain.ModelInfo, error) {
	return slices.Clone(a.models), nil
}

func (a *scriptAdapter) Step(ctx context.Context, req provider.StepRequest, emit func(stream.Chunk) error) (provider.StepResult, error) {
	a.mu.Lock()
	fn := a.stepFn
	a.mu.Unlock()
	if fn != nil {
		return fn(ctx, req, emit)
	}
	_ = emit(stream.TextStartChunk{ID: "t1"})
	_ = emit(stream.TextDeltaChunk{ID: "t1", Delta: "hello world"})
	_ = emit(stream.TextEndChunk{ID: "t1"})
	return provider.StepResult{Finish: provider.FinishStop}, nil
}

func TestChatServiceSendAttachStop(t *testing.T) {
	gate := make(chan struct{})
	firstSent := make(chan struct{})
	var firstOnce sync.Once
	slowStarted := make(chan struct{})
	var slowOnce sync.Once

	adapter := &scriptAdapter{
		stepFn: func(ctx context.Context, req provider.StepRequest, emit func(stream.Chunk) error) (provider.StepResult, error) {
			if strings.Contains(req.System, "title") {
				_ = emit(stream.TextStartChunk{ID: "title"})
				_ = emit(stream.TextDeltaChunk{ID: "title", Delta: "Test Chat"})
				_ = emit(stream.TextEndChunk{ID: "title"})
				return provider.StepResult{Finish: provider.FinishStop}, nil
			}
			userText := lastUserText(req.History)
			if userText == "stop me" {
				_ = emit(stream.TextStartChunk{ID: "t2"})
				slowOnce.Do(func() { close(slowStarted) })
				<-ctx.Done()
				return provider.StepResult{}, ctx.Err()
			}
			_ = emit(stream.TextStartChunk{ID: "t1"})
			_ = emit(stream.TextDeltaChunk{ID: "t1", Delta: "part-1 "})
			firstOnce.Do(func() { close(firstSent) })
			select {
			case <-gate:
			case <-ctx.Done():
				return provider.StepResult{}, ctx.Err()
			}
			_ = emit(stream.TextDeltaChunk{ID: "t1", Delta: "part-2"})
			_ = emit(stream.TextEndChunk{ID: "t1"})
			return provider.StepResult{Finish: provider.FinishStop}, nil
		},
	}

	rt, _ := newTestRuntime(t, func(o *RuntimeOptions) {
		o.AdapterFactory = func(_ domain.ProviderConfig, _ string) (provider.Adapter, error) {
			return adapter, nil
		}
	})

	ctx := context.Background()
	key := "sk-test-secret"
	if _, err := rt.Provider.Save(ctx, SaveProviderInput{
		ID:     "openai",
		Kind:   "openai",
		Name:   "OpenAI",
		APIKey: &key,
	}); err != nil {
		t.Fatalf("Save provider: %v", err)
	}

	convID := string(domain.NewConversationID())
	userMsgID := string(domain.NewMessageID())

	sendCtx, cancelSend := context.WithCancel(ctx)
	var firstChunks []json.RawMessage
	sendDone := make(chan error, 1)
	go func() {
		sendDone <- rt.Chat.sendTo(sendCtx, SendRequest{
			ConversationID: convID,
			Trigger:        "submit",
			UserMessage: &UserInputDTO{
				ID:   userMsgID,
				Text: "hello",
			},
			Model: domain.ModelRef{Provider: "openai", Model: "gpt-test"},
		}, func(raw json.RawMessage) error {
			firstChunks = append(firstChunks, raw)
			return nil
		})
	}()

	<-firstSent
	time.Sleep(20 * time.Millisecond)

	states := rt.Chat.ActiveStates()
	if states[convID] == "" {
		t.Fatalf("expected active state for %s, got %+v", convID, states)
	}

	cancelSend()
	if err := <-sendDone; err != nil {
		t.Fatalf("Send returned error on subscriber cancel: %v", err)
	}

	// Release the run only once Attach holds it: the first replayed chunk proves
	// the subscription exists while the run still waits on gate. Closing gate
	// earlier lets the run finish and unregister before Attach looks it up.
	var replayed []json.RawMessage
	attached := make(chan struct{})
	var attachedOnce sync.Once
	attachDone := make(chan error, 1)
	go func() {
		attachDone <- rt.Chat.attachTo(ctx, convID, 0, func(raw json.RawMessage) error {
			attachedOnce.Do(func() { close(attached) })
			replayed = append(replayed, raw)
			return nil
		})
	}()

	select {
	case <-attached:
	case err := <-attachDone:
		t.Fatalf("Attach returned before replaying the live run: %v", err)
	}
	close(gate)
	if err := <-attachDone; err != nil {
		t.Fatalf("Attach returned error: %v", err)
	}

	joined := make([]string, 0, len(replayed))
	for _, raw := range replayed {
		joined = append(joined, string(raw))
	}
	all := strings.Join(joined, "\n")
	if !strings.Contains(all, `"part-1 "`) || !strings.Contains(all, `"part-2"`) {
		t.Fatalf("expected replayed stream to contain part-1 and part-2, got:\n%s", all)
	}

	if err := rt.Chat.Stop(convID); err != nil {
		t.Fatalf("Stop on idle conversation should be idempotent, got: %v", err)
	}

	slowConvID := string(domain.NewConversationID())
	slowDone := make(chan error, 1)

	go func() {
		slowDone <- rt.Chat.sendTo(ctx, SendRequest{
			ConversationID: slowConvID,
			Trigger:        "submit",
			UserMessage: &UserInputDTO{
				ID:   string(domain.NewMessageID()),
				Text: "stop me",
			},
			Model: domain.ModelRef{Provider: "openai", Model: "gpt-test"},
		}, func(json.RawMessage) error { return nil })
	}()

	<-slowStarted
	if err := rt.Chat.Stop(slowConvID); err != nil {
		t.Fatalf("Stop active run: %v", err)
	}
	if err := <-slowDone; err != nil {
		t.Fatalf("stopped run sendTo error: %v", err)
	}
	detail, err := rt.Conversation.Get(ctx, slowConvID)
	if err != nil {
		t.Fatalf("Get stopped conversation: %v", err)
	}
	if len(detail.Messages) != 2 || detail.Messages[1].Status != domain.StatusAborted {
		t.Fatalf("expected aborted assistant message, got %+v", detail.Messages)
	}
}

func TestConversationServiceCRUDTreeSearchAndDelete(t *testing.T) {
	rt, capture := newTestRuntime(t, nil)
	ctx := context.Background()

	convID := domain.NewConversationID()
	if _, err := rt.store.CreateConversation(ctx, domain.Conversation{ID: convID, Title: "Initial"}); err != nil {
		t.Fatalf("CreateConversation: %v", err)
	}

	u1 := domain.NewMessageID()
	a1 := domain.NewMessageID()
	u2 := domain.NewMessageID()
	a2 := domain.NewMessageID()

	for _, msg := range []domain.Message{
		{
			ID:             u1,
			ConversationID: convID,
			Role:           domain.RoleUser,
			Parts:          []domain.Part{domain.TextPart{Text: "quantum computing basics"}},
			Status:         domain.StatusComplete,
		},
		{
			ID:             a1,
			ConversationID: convID,
			ParentID:       &u1,
			Role:           domain.RoleAssistant,
			Parts:          []domain.Part{domain.TextPart{Text: "qubits and superposition"}},
			Status:         domain.StatusComplete,
		},
		{
			ID:             u2,
			ConversationID: convID,
			Role:           domain.RoleUser,
			Parts:          []domain.Part{domain.TextPart{Text: "edited prompt"}},
			Status:         domain.StatusComplete,
		},
		{
			ID:             a2,
			ConversationID: convID,
			ParentID:       &u2,
			Role:           domain.RoleAssistant,
			Parts:          []domain.Part{domain.TextPart{Text: "second branch answer"}},
			Status:         domain.StatusComplete,
		},
	} {
		if _, err := rt.store.InsertMessage(ctx, msg); err != nil {
			t.Fatalf("InsertMessage: %v", err)
		}
	}
	if err := rt.store.UpdateActiveLeaf(ctx, convID, &a2); err != nil {
		t.Fatalf("UpdateActiveLeaf: %v", err)
	}

	detail, err := rt.Conversation.Get(ctx, string(convID))
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if len(detail.Messages) != 2 || detail.Messages[0].ID != string(u2) || detail.Messages[1].ID != string(a2) {
		t.Fatalf("unexpected active branch messages: %+v", detail.Messages)
	}
	sib := detail.Branches[string(u2)]
	if sib.Total != 2 || sib.CurrentIndex != 1 {
		t.Fatalf("unexpected branch siblings for u2: %+v", sib)
	}

	switched, err := rt.Conversation.SwitchBranch(ctx, string(convID), string(u1))
	if err != nil {
		t.Fatalf("SwitchBranch: %v", err)
	}
	if len(switched.Messages) != 2 || switched.Messages[0].ID != string(u1) || switched.Messages[1].ID != string(a1) {
		t.Fatalf("SwitchBranch to u1 should descend to leaf a1, got %+v", switched.Messages)
	}

	if err := rt.Conversation.Rename(ctx, string(convID), "Renamed Chat"); err != nil {
		t.Fatalf("Rename: %v", err)
	}
	if err := rt.Conversation.UpdateSystemPrompt(ctx, string(convID), "Be concise"); err != nil {
		t.Fatalf("UpdateSystemPrompt: %v", err)
	}

	page, err := rt.Conversation.List(ctx, "", 10)
	if err != nil || len(page.Items) != 1 || page.Items[0].Title != "Renamed Chat" || page.Items[0].SystemPrompt != "Be concise" {
		t.Fatalf("List = %+v, err = %v", page, err)
	}

	hits, err := rt.Conversation.Search(ctx, "superposition")
	if err != nil || len(hits) != 1 || hits[0].ConversationID != convID {
		t.Fatalf("Search = %+v, err = %v", hits, err)
	}

	wsDir := filepath.Join(rt.DataDir(), "workspaces", string(convID))
	if err := os.MkdirAll(wsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wsDir, "out.txt"), []byte("artifact"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := rt.Conversation.Delete(ctx, string(convID)); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := os.Stat(wsDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected workspace %s to be deleted, stat err = %v", wsDir, err)
	}
	pageAfter, err := rt.Conversation.List(ctx, "", 10)
	if err != nil || len(pageAfter.Items) != 0 {
		t.Fatalf("expected empty list after delete, got %+v, err = %v", pageAfter, err)
	}
	evs := capture.snapshotConversations()
	if len(evs) == 0 || !evs[len(evs)-1].Deleted || evs[len(evs)-1].ConversationID != string(convID) {
		t.Fatalf("expected deleted conversation.changed event, got %+v", evs)
	}
}

func TestProviderServiceNeverLeaksKeyAndRefreshesModels(t *testing.T) {
	var seenKey string
	adapter := &scriptAdapter{
		models: []domain.ModelInfo{
			{
				Ref:           domain.ModelRef{Provider: "anthropic", Model: "claude-sonnet"},
				DisplayName:   "Claude Sonnet",
				ContextWindow: 200000,
				Caps:          domain.ModelCaps{Tools: true, Reasoning: true},
				Enabled:       true,
			},
			{
				Ref:           domain.ModelRef{Provider: "anthropic", Model: "claude-haiku"},
				DisplayName:   "Claude Haiku",
				ContextWindow: 200000,
				Caps:          domain.ModelCaps{Tools: true},
				Enabled:       true,
			},
		},
	}

	rt, capture := newTestRuntime(t, func(o *RuntimeOptions) {
		o.AdapterFactory = func(_ domain.ProviderConfig, apiKey string) (provider.Adapter, error) {
			seenKey = apiKey
			return adapter, nil
		}
	})
	ctx := context.Background()

	secretKey := "sk-ant-super-secret-value-999"
	saved, err := rt.Provider.Save(ctx, SaveProviderInput{
		ID:     "anthropic",
		Kind:   "anthropic",
		Name:   "Anthropic",
		APIKey: &secretKey,
	})
	if err != nil {
		t.Fatalf("Save provider: %v", err)
	}
	if !saved.HasKey {
		t.Fatalf("expected HasKey=true, got %+v", saved)
	}

	listed, err := rt.Provider.List(ctx)
	if err != nil {
		t.Fatalf("List providers: %v", err)
	}
	rawJSON, err := json.Marshal(listed)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(rawJSON), secretKey) {
		t.Fatalf("provider list leaked raw API key in JSON: %s", string(rawJSON))
	}
	if len(listed) != 1 || !listed[0].HasKey {
		t.Fatalf("unexpected provider list: %+v", listed)
	}

	if err := rt.Provider.Validate(ctx, "anthropic"); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if seenKey != secretKey {
		t.Fatalf("adapter received key %q, want %q", seenKey, secretKey)
	}

	models, err := rt.Provider.ListModels(ctx, "anthropic", true)
	if err != nil {
		t.Fatalf("ListModels refresh: %v", err)
	}
	if len(models) != 2 {
		t.Fatalf("expected 2 models, got %+v", models)
	}
	if err := rt.Provider.SetModelEnabled(ctx, "anthropic", "claude-haiku", false); err != nil {
		t.Fatalf("SetModelEnabled: %v", err)
	}

	refreshed, err := rt.Provider.ListModels(ctx, "anthropic", true)
	if err != nil {
		t.Fatalf("second ListModels refresh: %v", err)
	}
	for _, m := range refreshed {
		if m.Ref.Model == "claude-haiku" && m.Enabled {
			t.Fatalf("expected disabled model state to be preserved across refresh")
		}
	}
	if len(capture.snapshotModels()) < 2 {
		t.Fatalf("expected models.changed events, got %+v", capture.snapshotModels())
	}

	if err := rt.Provider.Delete(ctx, "anthropic"); err != nil {
		t.Fatalf("Delete provider: %v", err)
	}
	if has, _ := rt.secrets.Has(secrets.ProviderKey("anthropic")); has {
		t.Fatalf("expected provider key to be deleted from secrets store")
	}
}

func TestProviderServiceNewModelDefaultsAndBulkEnable(t *testing.T) {
	adapter := &scriptAdapter{}
	rt, _ := newTestRuntime(t, func(o *RuntimeOptions) {
		o.AdapterFactory = func(_ domain.ProviderConfig, _ string) (provider.Adapter, error) {
			return adapter, nil
		}
	})
	ctx := context.Background()
	key := "sk-test"
	for _, id := range []string{"small", "big"} {
		if _, err := rt.Provider.Save(ctx, SaveProviderInput{ID: id, Kind: "openai-compatible", Name: id, BaseURL: "http://localhost:1", APIKey: &key}); err != nil {
			t.Fatalf("Save %s: %v", id, err)
		}
	}
	makeModels := func(provider domain.ProviderID, n int, prefix string) []domain.ModelInfo {
		out := make([]domain.ModelInfo, n)
		for i := range out {
			out[i] = domain.ModelInfo{Ref: domain.ModelRef{Provider: provider, Model: fmt.Sprintf("%s-%03d", prefix, i)}, Enabled: true}
		}
		return out
	}
	enabledCount := func(models []domain.ModelInfo) int {
		n := 0
		for _, m := range models {
			if m.Enabled {
				n++
			}
		}
		return n
	}

	// A short first fetch enables everything.
	adapter.models = makeModels("small", 3, "m")
	got, err := rt.Provider.ListModels(ctx, "small", true)
	if err != nil || enabledCount(got) != 3 {
		t.Fatalf("small first fetch: enabled=%d err=%v", enabledCount(got), err)
	}
	// Models discovered on a later fetch start disabled.
	adapter.models = append(makeModels("small", 3, "m"), makeModels("small", 1, "new")...)
	got, err = rt.Provider.ListModels(ctx, "small", true)
	if err != nil || enabledCount(got) != 3 || len(got) != 4 {
		t.Fatalf("small refetch: len=%d enabled=%d err=%v", len(got), enabledCount(got), err)
	}

	// A long first fetch (aggregators) enables nothing.
	adapter.models = makeModels("big", autoEnableModelLimit+1, "m")
	got, err = rt.Provider.ListModels(ctx, "big", true)
	if err != nil || enabledCount(got) != 0 {
		t.Fatalf("big first fetch: enabled=%d err=%v", enabledCount(got), err)
	}

	if err := rt.Provider.SetModelsEnabled(ctx, "big", []string{"m-000", "m-001", "missing"}, true); err != nil {
		t.Fatalf("SetModelsEnabled: %v", err)
	}
	got, _ = rt.Provider.ListModels(ctx, "big", false)
	if enabledCount(got) != 2 {
		t.Fatalf("after bulk enable: enabled=%d", enabledCount(got))
	}
}

func TestSkillServiceInstallToggleTrashAndRefuseLinkedUninstall(t *testing.T) {
	rt, capture := newTestRuntime(t, nil)
	ctx := context.Background()

	srcSkillDir := filepath.Join(t.TempDir(), "hello-skill")
	if err := os.MkdirAll(srcSkillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	skillMD := "---\nname: hello-skill\ndescription: Greets users nicely\n---\nSay hi.\n"
	if err := os.WriteFile(filepath.Join(srcSkillDir, "SKILL.md"), []byte(skillMD), 0o644); err != nil {
		t.Fatal(err)
	}

	preview, err := rt.Skill.PreviewInstall(srcSkillDir)
	if err != nil {
		t.Fatalf("PreviewInstall: %v", err)
	}
	if preview.Skill.Name != "hello-skill" {
		t.Fatalf("unexpected preview: %+v", preview)
	}

	installed, err := rt.Skill.Install(ctx, srcSkillDir)
	if err != nil {
		t.Fatalf("Install: %v", err)
	}
	if !installed.Enabled {
		t.Fatalf("installed skill should default to enabled")
	}

	if err := rt.Skill.SetEnabled(ctx, installed.Dir, false); err != nil {
		t.Fatalf("SetEnabled(false): %v", err)
	}
	listed, err := rt.Skill.List(ctx)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(listed.Skills) != 1 || listed.Skills[0].Enabled {
		t.Fatalf("expected disabled skill after SetEnabled(false), got %+v", listed.Skills)
	}

	linkedRoot := t.TempDir()
	linkedSkillDir := filepath.Join(linkedRoot, "linked-only")
	if err := os.MkdirAll(linkedSkillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	linkedMD := "---\nname: linked-only\ndescription: External linked skill\n---\nBody.\n"
	if err := os.WriteFile(filepath.Join(linkedSkillDir, "SKILL.md"), []byte(linkedMD), 0o644); err != nil {
		t.Fatal(err)
	}

	apptest.AnswerOpen([]string{linkedRoot})
	picked, err := rt.Skill.PickFolder(ctx)
	if err != nil || picked != linkedRoot {
		t.Fatalf("PickFolder = %q, %v; want %q", picked, err, linkedRoot)
	}

	if err := rt.Skill.AddFolder(ctx, linkedRoot); err != nil {
		t.Fatalf("AddFolder: %v", err)
	}
	if err := rt.Skill.Uninstall(ctx, "linked-only"); err == nil {
		t.Fatalf("expected Uninstall to refuse linked skill")
	}
	if got := apptest.Trashed(); len(got) != 0 {
		t.Fatalf("linked skill should not be trashed, got %v", got)
	}

	if err := rt.Skill.Uninstall(ctx, "hello-skill"); err != nil {
		t.Fatalf("Uninstall installed skill: %v", err)
	}
	if got := apptest.Trashed(); !slices.Equal(got, []string{installed.Dir}) {
		t.Fatalf("apptest.Trashed() = %v, want [%s]", got, installed.Dir)
	}
	if capture.snapshotSkillsCount() < 3 {
		t.Fatalf("expected skills.changed broadcasts, got %d", capture.snapshotSkillsCount())
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func jsonResponse(status int, body any) *http.Response {
	raw, _ := json.Marshal(body)
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(bytes.NewReader(raw)),
	}
}

func TestMCPServiceImportPolicyAndOAuthRoundTrip(t *testing.T) {
	const srvURL = "https://mcp.example.test"
	httpClient := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			switch r.URL.Path {
			case "/.well-known/oauth-protected-resource", "/.well-known/oauth-protected-resource/mcp":
				return jsonResponse(http.StatusOK, map[string]any{
					"resource":              srvURL + "/mcp",
					"authorization_servers": []string{srvURL},
				}), nil
			case "/.well-known/oauth-authorization-server":
				return jsonResponse(http.StatusOK, map[string]any{
					"issuer":                           srvURL,
					"authorization_endpoint":           srvURL + "/authorize",
					"token_endpoint":                   srvURL + "/token",
					"code_challenge_methods_supported": []string{"S256"},
				}), nil
			case "/token":
				return jsonResponse(http.StatusOK, map[string]any{
					"access_token":  "tok-abc-123",
					"token_type":    "Bearer",
					"refresh_token": "ref-xyz",
					"expires_in":    3600,
				}), nil
			default:
				return jsonResponse(http.StatusUnauthorized, map[string]any{"error": "unauthorized"}), nil
			}
		}),
	}

	rt, _ := newTestRuntime(t, func(o *RuntimeOptions) {
		o.HTTPClient = httpClient
	})
	ctx := context.Background()

	previews, err := rt.MCP.PreviewImport(`{"mcpServers":{"fs":{"command":"npx","args":["-y","@modelcontextprotocol/server-filesystem","/tmp"]}}}`)
	if err != nil {
		t.Fatalf("PreviewImport: %v", err)
	}
	if len(previews) != 1 || previews[0].Command != "npx" || previews[0].Server.Enabled {
		t.Fatalf("unexpected import preview: %+v", previews)
	}

	if err := rt.MCP.SetToolPolicy(ctx, "mcp__fs__read_file", "auto"); err != nil {
		t.Fatalf("SetToolPolicy: %v", err)
	}
	policies, err := rt.MCP.ListToolPolicies(ctx)
	if err != nil || len(policies) != 1 || policies[0].Mode != domain.ApprovalAuto {
		t.Fatalf("ListToolPolicies = %+v, err = %v", policies, err)
	}

	if _, err := rt.MCP.Save(ctx, SaveMCPServerInput{
		ID:      "remote-oauth",
		Name:    "Remote OAuth",
		Enabled: false,
		Transport: MCPTransportDTO{
			Kind: "http",
			URL:  srvURL + "/mcp",
			Auth: &MCPHTTPAuthDTO{Kind: domain.HTTPAuthOAuth},
		},
	}); err != nil {
		t.Fatalf("Save oauth server: %v", err)
	}

	authURL, err := rt.MCP.StartOAuth(ctx, "remote-oauth")
	if err != nil {
		t.Fatalf("StartOAuth: %v", err)
	}
	opened := apptest.OpenedURLs()
	if !slices.Equal(opened, []string{authURL}) {
		t.Fatalf("apptest.OpenedURLs() = %v, want [%s]", opened, authURL)
	}

	parsedAuth, err := url.Parse(authURL)
	if err != nil {
		t.Fatalf("parse authURL: %v", err)
	}
	state := parsedAuth.Query().Get("state")
	if state == "" || parsedAuth.Query().Get("redirect_uri") != OAuthRedirectURI {
		t.Fatalf("unexpected authURL query: %s", authURL)
	}

	desktop := NewDesktop(rt, DesktopOptions{})
	callbackURL := OAuthRedirectURI + "?code=auth-code-1&state=" + url.QueryEscape(state)
	if err := desktop.HandleOpenURL(ctx, callbackURL); err != nil {
		t.Fatalf("HandleOpenURL OAuth callback: %v", err)
	}

	storedToken, err := rt.secrets.Get(secrets.MCPOAuthKey("remote-oauth"))
	if err != nil || !strings.Contains(string(storedToken), "tok-abc-123") {
		t.Fatalf("expected OAuth token in secrets store, got %q, err=%v", string(storedToken), err)
	}
}

func TestWorkspaceServicePathBoundaryAndSymlinkEscape(t *testing.T) {
	var opened []string
	var revealed []string

	rt, _ := newTestRuntime(t, func(o *RuntimeOptions) {
		o.OpenPath = func(path string) error {
			opened = append(opened, path)
			return nil
		}
		o.ShowItemInFolder = func(path string) {
			revealed = append(revealed, path)
		}
	})

	convID := domain.NewConversationID()
	wsDir := filepath.Join(rt.DataDir(), "workspaces", string(convID))
	if err := os.MkdirAll(filepath.Join(wsDir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	validFile := filepath.Join(wsDir, "sub", "report.txt")
	if err := os.WriteFile(validFile, []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}

	outsideFile := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(outsideFile, []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	escapeLink := filepath.Join(wsDir, "escape.txt")
	if err := os.Symlink(outsideFile, escapeLink); err != nil {
		t.Fatal(err)
	}

	if err := rt.Workspace.OpenFile(string(convID), "sub/report.txt"); err != nil {
		t.Fatalf("OpenFile valid path: %v", err)
	}
	if err := rt.Workspace.RevealFile(string(convID), "sub/report.txt"); err != nil {
		t.Fatalf("RevealFile valid path: %v", err)
	}
	if len(opened) != 1 || len(revealed) != 1 {
		t.Fatalf("expected 1 open and 1 reveal, got opened=%v revealed=%v", opened, revealed)
	}

	for _, bad := range []string{"", ".", "..", "../secret.txt", "sub/../../secret.txt", "/etc/passwd", "escape.txt"} {
		if err := rt.Workspace.OpenFile(string(convID), bad); err == nil {
			t.Fatalf("OpenFile(%q) succeeded, expected rejection", bad)
		}
		if err := rt.Workspace.RevealFile(string(convID), bad); err == nil {
			t.Fatalf("RevealFile(%q) succeeded, expected rejection", bad)
		}
	}
}

func TestAttachmentArtifactAndSettingsServices(t *testing.T) {
	rt, _ := newTestRuntime(t, nil)
	ctx := context.Background()

	pngBytes := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00, 0x00, 0x0D}
	imgPath := filepath.Join(t.TempDir(), "sample.png")
	if err := os.WriteFile(imgPath, pngBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	apptest.AnswerOpen([]string{imgPath})
	parts, err := rt.Attachment.PickFiles(ctx)
	if err != nil || len(parts) != 1 || parts[0].MediaType != "image/png" {
		t.Fatalf("PickFiles = %+v, err = %v", parts, err)
	}
	dataURL, err := rt.Attachment.ReadDataURL(parts[0].URL)
	if err != nil || !strings.HasPrefix(dataURL, "data:image/png;base64,") {
		t.Fatalf("ReadDataURL = %q, err = %v", dataURL, err)
	}

	convID := domain.NewConversationID()
	msgID := domain.NewMessageID()
	_, _ = rt.store.CreateConversation(ctx, domain.Conversation{ID: convID})
	_, _ = rt.store.InsertMessage(ctx, domain.Message{
		ID:             msgID,
		ConversationID: convID,
		Role:           domain.RoleAssistant,
		Parts:          []domain.Part{domain.TextPart{Text: "art"}},
		Status:         domain.StatusComplete,
	})
	art := domain.Artifact{ID: "art-1", ConversationID: convID, Kind: domain.ArtifactHTML, Title: "Demo"}
	if _, err := rt.store.CreateArtifact(ctx, art, domain.ArtifactVersion{MessageID: msgID, Content: "<p>v1</p>"}); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.store.AddArtifactVersion(ctx, domain.ArtifactVersion{ArtifactID: "art-1", MessageID: msgID, Content: "<p>v2</p>"}); err != nil {
		t.Fatal(err)
	}

	latest, err := rt.Artifact.Get(ctx, "art-1", 0)
	if err != nil || latest.Version.Version != 2 || latest.Version.Content != "<p>v2</p>" {
		t.Fatalf("Artifact.Get(0) = %+v, err = %v", latest, err)
	}
	versions, err := rt.Artifact.ListVersions(ctx, "art-1")
	if err != nil || len(versions) != 2 {
		t.Fatalf("ListVersions = %+v, err = %v", versions, err)
	}
	byConv, err := rt.Artifact.ListByConversation(ctx, string(convID))
	if err != nil || len(byConv) != 1 {
		t.Fatalf("ListByConversation = %+v, err = %v", byConv, err)
	}

	searchSecret := "tvly-secret-search-key"
	updated, err := rt.Settings.Update(ctx, UpdateSettingsInput{
		Settings: domain.AppSettings{
			MaxSteps:          15,
			SearchBackend:     "tavily",
			RunCommandEnabled: true,
		},
		SearchAPIKeys: map[string]string{
			"tavily": searchSecret,
		},
	})
	if err != nil {
		t.Fatalf("Settings.Update: %v", err)
	}
	if !updated.SearchKeyConfigured["tavily"] || updated.SearchKeyConfigured["exa"] {
		t.Fatalf("unexpected searchKeyConfigured: %+v", updated.SearchKeyConfigured)
	}
	rawSettings, err := json.Marshal(updated)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(rawSettings), searchSecret) {
		t.Fatalf("SettingsResponse leaked raw search API key: %s", string(rawSettings))
	}
}

func TestFixtureAdapterModesAndSkillWatcher(t *testing.T) {
	rt, capture := newTestRuntime(t, func(o *RuntimeOptions) {
		o.WatchFiles = func(ctx context.Context, path string, opts mygo.FileWatchOptions) (*mygo.FileWatcher, error) {
			opts.Poll = true
			opts.PollInterval = 50 * time.Millisecond
			opts.Debounce = 20 * time.Millisecond
			opts.MaxDelay = 50 * time.Millisecond
			return mygo.WatchFiles(ctx, path, opts)
		}
	})
	ctx := context.Background()

	if _, err := rt.Provider.Save(ctx, SaveProviderInput{
		ID:   "fixture",
		Kind: "openai",
		Name: "Fixture",
	}); err != nil {
		t.Fatalf("Save fixture provider: %v", err)
	}
	models, err := rt.Provider.ListModels(ctx, "fixture", true)
	if err != nil || len(models) != 1 || models[0].Ref.Model != "fixture-chat" {
		t.Fatalf("ListModels fixture = %+v, err = %v", models, err)
	}

	convID := string(domain.NewConversationID())
	if err := rt.Chat.sendTo(ctx, SendRequest{
		ConversationID: convID,
		Trigger:        "submit",
		UserMessage: &UserInputDTO{
			ID:   string(domain.NewMessageID()),
			Text: "please create artifact",
		},
		Model: domain.ModelRef{Provider: "fixture", Model: "fixture-chat"},
	}, func(json.RawMessage) error { return nil }); err != nil {
		t.Fatalf("fixture artifact sendTo: %v", err)
	}

	arts, err := rt.Artifact.ListByConversation(ctx, convID)
	if err != nil || len(arts) != 1 || arts[0].Title != "Fixture Card" {
		t.Fatalf("expected fixture artifact created, got %+v, err = %v", arts, err)
	}

	if err := rt.StartSkillWatchers(ctx); err != nil {
		t.Fatalf("StartSkillWatchers: %v", err)
	}
	watchedSkill := filepath.Join(rt.installedDir, "live-skill")
	if err := os.MkdirAll(watchedSkill, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(watchedSkill, "SKILL.md"), []byte("---\nname: live-skill\ndescription: Added while watching\n---\nInstructions.\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if capture.snapshotSkillsCount() > 0 {
			listed, err := rt.Skill.List(ctx)
			if err == nil && len(listed.Skills) == 1 && listed.Skills[0].Name == "live-skill" {
				return
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("skill watcher did not detect newly added skill within timeout (events=%d)", capture.snapshotSkillsCount())
}

func TestMCPServiceCallToolEnforcesApprovalPolicy(t *testing.T) {
	rt, _ := newTestRuntime(t, nil)
	ctx := context.Background()

	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	if _, err := rt.MCP.Save(ctx, SaveMCPServerInput{
		ID:      "helper",
		Name:    "Helper",
		Enabled: true,
		Transport: MCPTransportDTO{
			Kind:    "stdio",
			Command: exe,
			Env:     map[string]string{"GO_WANT_APP_MCP_HELPER": "1"},
		},
	}); err != nil {
		t.Fatalf("Save stdio helper server: %v", err)
	}
	if err := rt.StartMCP(ctx); err != nil {
		t.Fatalf("StartMCP: %v", err)
	}

	deadline := time.Now().Add(5 * time.Second)
	ready := false
	for time.Now().Before(deadline) {
		items, listErr := rt.MCP.List(ctx)
		if listErr == nil && len(items) == 1 && items[0].Status.State == mcp.StateReady {
			ready = true
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if !ready {
		t.Fatalf("helper MCP server did not become ready")
	}

	apptest.Reset()
	apptest.AnswerMessage(mygo.MessageResult{Button: 0})
	if _, err := rt.MCP.CallTool(ctx, "helper", "echo", json.RawMessage(`{"text":"blocked"}`)); !errors.Is(err, ErrToolCallDenied) {
		t.Fatalf("denied CallTool err = %v, want ErrToolCallDenied", err)
	}
	dialogs := apptest.Dialogs()
	if len(dialogs) != 1 || dialogs[0].Message == nil {
		t.Fatalf("expected 1 confirmation dialog on deny, got %+v", dialogs)
	}
	if !slices.Equal(dialogs[0].Message.Buttons, []string{"Deny", "Allow"}) || dialogs[0].Message.CancelButton != 0 {
		t.Fatalf("unexpected dialog buttons/cancel: %+v", dialogs[0].Message)
	}
	if !strings.Contains(dialogs[0].Message.Detail, `"blocked"`) {
		t.Fatalf("expected args preview in dialog detail, got %q", dialogs[0].Message.Detail)
	}

	apptest.Reset()
	apptest.AnswerMessage(mygo.MessageResult{Button: 1})
	res, err := rt.MCP.CallTool(ctx, "helper", "echo", json.RawMessage(`{"text":"allowed-ok"}`))
	if err != nil {
		t.Fatalf("allowed CallTool err = %v", err)
	}
	if !strings.Contains(string(res), "echo:allowed-ok") {
		t.Fatalf("unexpected CallTool output: %s", string(res))
	}
	if got := apptest.Dialogs(); len(got) != 1 || !got[0].Answered {
		t.Fatalf("expected 1 answered dialog on allow, got %+v", got)
	}

	// Server-level auto-approve skips the dialog without reconnecting.
	if _, err := rt.MCP.Save(ctx, SaveMCPServerInput{
		ID:          "helper",
		Name:        "Helper",
		Enabled:     true,
		AutoApprove: true,
		Transport: MCPTransportDTO{
			Kind:    "stdio",
			Command: exe,
			Env:     map[string]string{"GO_WANT_APP_MCP_HELPER": "1"},
		},
	}); err != nil {
		t.Fatalf("Save auto-approve: %v", err)
	}
	if items, _ := rt.MCP.List(ctx); len(items) != 1 || !items[0].Server.AutoApprove || items[0].Status.State != mcp.StateReady {
		t.Fatalf("after auto-approve save: %+v", items)
	}
	apptest.Reset()
	if _, err := rt.MCP.CallTool(ctx, "helper", "echo", json.RawMessage(`{"text":"server-auto"}`)); err != nil {
		t.Fatalf("server auto-approve CallTool err = %v", err)
	}
	if got := apptest.Dialogs(); len(got) != 0 {
		t.Fatalf("expected no dialog for an auto-approve server, got %+v", got)
	}

	// A per-tool "ask" policy still wins over the server default.
	qualified := mcp.QualifyToolName("helper", "echo")
	if err := rt.MCP.SetToolPolicy(ctx, qualified, "ask"); err != nil {
		t.Fatalf("SetToolPolicy ask: %v", err)
	}
	apptest.Reset()
	apptest.AnswerMessage(mygo.MessageResult{Button: 0})
	if _, err := rt.MCP.CallTool(ctx, "helper", "echo", json.RawMessage(`{"text":"asked"}`)); !errors.Is(err, ErrToolCallDenied) {
		t.Fatalf("per-tool ask over auto server: err = %v, want ErrToolCallDenied", err)
	}

	if err := rt.MCP.SetToolPolicy(ctx, qualified, "auto"); err != nil {
		t.Fatalf("SetToolPolicy auto: %v", err)
	}
	apptest.Reset()
	autoRes, err := rt.MCP.CallTool(ctx, "helper", "echo", json.RawMessage(`{"text":"auto-ok"}`))
	if err != nil {
		t.Fatalf("auto policy CallTool err = %v", err)
	}
	if !strings.Contains(string(autoRes), "echo:auto-ok") {
		t.Fatalf("unexpected auto CallTool output: %s", string(autoRes))
	}
	if got := apptest.Dialogs(); len(got) != 0 {
		t.Fatalf("expected no dialog under auto policy, got %+v", got)
	}
}

func TestSkillWatcherConcurrentFolderUpdatesAndClose(t *testing.T) {
	var watchCalls sync.Mutex
	callsAfterClose := 0
	closed := false

	rt, _ := newTestRuntime(t, func(o *RuntimeOptions) {
		o.WatchFiles = func(ctx context.Context, path string, opts mygo.FileWatchOptions) (*mygo.FileWatcher, error) {
			watchCalls.Lock()
			if closed {
				callsAfterClose++
			}
			watchCalls.Unlock()
			opts.Poll = true
			opts.PollInterval = 25 * time.Millisecond
			opts.Debounce = 10 * time.Millisecond
			opts.MaxDelay = 25 * time.Millisecond
			return mygo.WatchFiles(ctx, path, opts)
		}
	})
	ctx := context.Background()

	if err := rt.StartSkillWatchers(ctx); err != nil {
		t.Fatalf("StartSkillWatchers: %v", err)
	}

	dirA := t.TempDir()
	dirB := t.TempDir()

	var wg sync.WaitGroup
	for i := range 6 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			dir := dirA
			if idx%2 == 1 {
				dir = dirB
			}
			for range 5 {
				_ = rt.Skill.AddFolder(ctx, dir)
				_ = rt.Skill.RemoveFolder(ctx, dir)
			}
		}(i)
	}

	time.Sleep(15 * time.Millisecond)
	if err := rt.Close(ctx); err != nil {
		t.Fatalf("Close: %v", err)
	}
	watchCalls.Lock()
	closed = true
	watchCalls.Unlock()

	wg.Wait()

	if err := rt.StartSkillWatchers(ctx); err != nil {
		t.Fatalf("StartSkillWatchers after Close: %v", err)
	}
	if err := rt.syncSkillWatchers(ctx); err != nil {
		t.Fatalf("syncSkillWatchers after Close: %v", err)
	}
	watchCalls.Lock()
	leaked := callsAfterClose
	watchCalls.Unlock()
	if leaked != 0 {
		t.Fatalf("watchers started after Close(): %d", leaked)
	}
}
