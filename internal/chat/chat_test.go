package chat_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/IMCurie/ai-chatbot/internal/attach"
	"github.com/IMCurie/ai-chatbot/internal/chat"
	"github.com/IMCurie/ai-chatbot/internal/domain"
	"github.com/IMCurie/ai-chatbot/internal/mcp"
	"github.com/IMCurie/ai-chatbot/internal/provider"
	"github.com/IMCurie/ai-chatbot/internal/secrets"
	"github.com/IMCurie/ai-chatbot/internal/skills"
	"github.com/IMCurie/ai-chatbot/internal/store"
	"github.com/IMCurie/ai-chatbot/internal/stream"
	"github.com/IMCurie/ai-chatbot/internal/tools"
)

type stepFn func(ctx context.Context, req provider.StepRequest, emit func(stream.Chunk) error) (provider.StepResult, error)

type scriptedAdapter struct {
	mu       sync.Mutex
	steps    []stepFn
	requests []provider.StepRequest
	idx      int
}

func newScriptedAdapter(steps ...stepFn) *scriptedAdapter {
	return &scriptedAdapter{steps: steps}
}

func (a *scriptedAdapter) Step(ctx context.Context, req provider.StepRequest, emit func(stream.Chunk) error) (provider.StepResult, error) {
	a.mu.Lock()
	a.requests = append(a.requests, req)
	i := a.idx
	a.idx++
	var fn stepFn
	if i < len(a.steps) {
		fn = a.steps[i]
	}
	a.mu.Unlock()

	if fn == nil {
		return provider.StepResult{Finish: provider.FinishStop}, nil
	}
	return fn(ctx, req, emit)
}

func (a *scriptedAdapter) Validate(context.Context) error { return nil }

func (a *scriptedAdapter) ListModels(context.Context) ([]domain.ModelInfo, error) { return nil, nil }

func (a *scriptedAdapter) Requests() []provider.StepRequest {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Clone(a.requests)
}

type testEnv struct {
	t        *testing.T
	dir      string
	store    *store.Store
	attach   *attach.Store
	secrets  *secrets.MemoryStore
	provider domain.ProviderConfig
	model    domain.ModelRef
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	dir := t.TempDir()
	ctx := context.Background()

	st, err := store.Open(ctx, filepath.Join(dir, "chat.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	att, err := attach.New(filepath.Join(dir, "attachments"))
	if err != nil {
		t.Fatalf("open attach store: %v", err)
	}

	sec := secrets.NewMemoryStore()
	prov := domain.ProviderConfig{
		ID:   "anthropic",
		Kind: domain.ProviderAnthropic,
		Name: "Anthropic",
	}
	if err := st.SaveProvider(ctx, prov); err != nil {
		t.Fatalf("save provider: %v", err)
	}
	if err := sec.Set(secrets.ProviderKey(prov.ID), []byte("test-key")); err != nil {
		t.Fatalf("set provider key: %v", err)
	}

	model := domain.ModelRef{Provider: prov.ID, Model: "claude-sonnet-4-6"}
	if err := st.UpsertModels(ctx, prov.ID, []domain.ModelInfo{
		{
			Ref:         model,
			DisplayName: "Claude Sonnet",
			Caps:        domain.ModelCaps{Tools: true, Vision: true, Reasoning: true},
			Enabled:     true,
		},
	}); err != nil {
		t.Fatalf("upsert model: %v", err)
	}

	return &testEnv{
		t:        t,
		dir:      dir,
		store:    st,
		attach:   att,
		secrets:  sec,
		provider: prov,
		model:    model,
	}
}

func (e *testEnv) newManager(cfg chat.Config) *chat.RunManager {
	e.t.Helper()
	if cfg.Store == nil {
		cfg.Store = e.store
	}
	if cfg.Attach == nil {
		cfg.Attach = e.attach
	}
	if cfg.Secrets == nil {
		cfg.Secrets = e.secrets
	}
	if cfg.DataDir == "" {
		cfg.DataDir = e.dir
	}
	if cfg.AppDataDir == "" {
		cfg.AppDataDir = e.dir
	}
	if cfg.FlushInterval == 0 {
		cfg.FlushInterval = 20 * time.Millisecond
	}
	mgr, err := chat.NewRunManager(cfg)
	if err != nil {
		e.t.Fatalf("new run manager: %v", err)
	}
	e.t.Cleanup(mgr.StopAll)
	return mgr
}

func emitText(emit func(stream.Chunk) error, id string, deltas ...string) error {
	if err := emit(stream.TextStartChunk{ID: id}); err != nil {
		return err
	}
	for _, d := range deltas {
		if err := emit(stream.TextDeltaChunk{ID: id, Delta: d}); err != nil {
			return err
		}
	}
	return emit(stream.TextEndChunk{ID: id})
}

func drainChunks(ch <-chan stream.Chunk) []stream.Chunk {
	var out []stream.Chunk
	for c := range ch {
		out = append(out, c)
	}
	return out
}

func TestSubmitStreamingAttachReplayAndDisconnect(t *testing.T) {
	env := newTestEnv(t)

	firstDeltaSent := make(chan struct{})
	releaseSecond := make(chan struct{})

	adapter := newScriptedAdapter(func(ctx context.Context, req provider.StepRequest, emit func(stream.Chunk) error) (provider.StepResult, error) {
		if err := emit(stream.TextStartChunk{ID: "t1"}); err != nil {
			return provider.StepResult{}, err
		}
		if err := emit(stream.TextDeltaChunk{ID: "t1", Delta: "Hello "}); err != nil {
			return provider.StepResult{}, err
		}
		close(firstDeltaSent)
		select {
		case <-releaseSecond:
		case <-ctx.Done():
			return provider.StepResult{}, ctx.Err()
		}
		if err := emit(stream.TextDeltaChunk{ID: "t1", Delta: "world!"}); err != nil {
			return provider.StepResult{}, err
		}
		if err := emit(stream.TextEndChunk{ID: "t1"}); err != nil {
			return provider.StepResult{}, err
		}
		return provider.StepResult{
			Finish: provider.FinishStop,
			Usage:  domain.Usage{InputTokens: 12, OutputTokens: 5},
		}, nil
	})

	var stateMu sync.Mutex
	var states []domain.RunState

	mgr := env.newManager(chat.Config{
		AdapterFactory: func(domain.ProviderConfig, string) (provider.Adapter, error) {
			return adapter, nil
		},
		OnRunState: func(_ domain.ConversationID, s domain.RunState) {
			stateMu.Lock()
			states = append(states, s)
			stateMu.Unlock()
		},
	})

	convID := domain.NewConversationID()
	userMsgID := domain.NewMessageID()

	callerCtx, callerCancel := context.WithCancel(context.Background())
	run, err := mgr.Start(callerCtx, chat.StartRequest{
		ConversationID: convID,
		Trigger:        chat.TriggerSubmit,
		UserMessage:    &chat.UserInput{ID: userMsgID, Text: "Say hello"},
		Model:          env.model,
	})
	if err != nil {
		t.Fatalf("start run: %v", err)
	}

	callerCancel()

	if _, err := mgr.Start(context.Background(), chat.StartRequest{
		ConversationID: convID,
		Trigger:        chat.TriggerSubmit,
		UserMessage:    &chat.UserInput{ID: domain.NewMessageID(), Text: "Concurrent"},
		Model:          env.model,
	}); !errors.Is(err, chat.ErrBusy) {
		t.Fatalf("expected ErrBusy for concurrent start, got %v", err)
	}

	subFull, cancelFull, err := mgr.Attach(convID, 0)
	if err != nil {
		t.Fatalf("attach full: %v", err)
	}
	defer cancelFull()

	subDrop, cancelDrop, err := mgr.Attach(convID, 0)
	if err != nil {
		t.Fatalf("attach drop: %v", err)
	}

	<-firstDeltaSent

	if st, ok := mgr.ActiveState(convID); !ok || st != domain.RunStreaming {
		t.Fatalf("expected active RunStreaming, got (%q, %v)", st, ok)
	}
	if active := mgr.ActiveStates(); active[convID] != domain.RunStreaming {
		t.Fatalf("expected convID in ActiveStates, got %+v", active)
	}

	<-subDrop
	cancelDrop()

	subMid, cancelMid, err := mgr.Attach(convID, 2)
	if err != nil {
		t.Fatalf("attach mid: %v", err)
	}
	defer cancelMid()

	close(releaseSecond)
	<-run.Done()

	fullChunks := drainChunks(subFull)
	midChunks := drainChunks(subMid)

	if len(fullChunks) < 6 {
		t.Fatalf("expected at least 6 chunks, got %d", len(fullChunks))
	}
	if len(midChunks) != len(fullChunks)-2 {
		t.Fatalf("mid-stream replay length mismatch: full=%d mid=%d", len(fullChunks), len(midChunks))
	}
	for i := range midChunks {
		if midChunks[i].ChunkType() != fullChunks[i+2].ChunkType() {
			t.Fatalf("mid chunk[%d] type=%q want %q", i, midChunks[i].ChunkType(), fullChunks[i+2].ChunkType())
		}
	}

	msg, err := env.store.GetMessage(context.Background(), run.MessageID())
	if err != nil {
		t.Fatalf("get assistant message: %v", err)
	}
	if msg.Status != domain.StatusComplete {
		t.Fatalf("expected StatusComplete, got %q", msg.Status)
	}
	if msg.Usage == nil || msg.Usage.InputTokens != 12 || msg.Usage.OutputTokens != 5 {
		t.Fatalf("unexpected usage: %+v", msg.Usage)
	}
	asm := stream.NewAssembler(nil)
	for _, c := range fullChunks {
		if err := asm.Apply(c); err != nil {
			t.Fatalf("apply chunk: %v", err)
		}
	}
	if len(msg.Parts) != len(asm.Parts()) {
		t.Fatalf("persisted parts count %d != assembled %d", len(msg.Parts), len(asm.Parts()))
	}
	var gotText string
	for _, p := range msg.Parts {
		if tp, ok := p.(domain.TextPart); ok {
			gotText += tp.Text
		}
	}
	if gotText != "Hello world!" {
		t.Fatalf("expected 'Hello world!', got %q", gotText)
	}

	if _, ok := mgr.ActiveState(convID); ok {
		t.Fatalf("expected no active run after completion")
	}

	stateMu.Lock()
	gotStates := slices.Clone(states)
	stateMu.Unlock()
	wantStates := []domain.RunState{domain.RunStarting, domain.RunStreaming, domain.RunComplete}
	if !slices.Equal(gotStates, wantStates) {
		t.Fatalf("run states = %v, want %v", gotStates, wantStates)
	}
}

func TestStopStopAndWaitAndDeleteWorkspace(t *testing.T) {
	env := newTestEnv(t)

	partialSent := make(chan struct{})
	var ctxCancelled atomic.Bool

	adapter := newScriptedAdapter(func(ctx context.Context, _ provider.StepRequest, emit func(stream.Chunk) error) (provider.StepResult, error) {
		_ = emit(stream.TextStartChunk{ID: "t1"})
		_ = emit(stream.TextDeltaChunk{ID: "t1", Delta: "Partial reply"})
		close(partialSent)
		<-ctx.Done()
		ctxCancelled.Store(true)
		return provider.StepResult{}, ctx.Err()
	})

	mgr := env.newManager(chat.Config{
		AdapterFactory: func(domain.ProviderConfig, string) (provider.Adapter, error) {
			return adapter, nil
		},
	})

	if err := mgr.Stop(domain.NewConversationID()); !errors.Is(err, chat.ErrRunNotFound) {
		t.Fatalf("expected ErrRunNotFound for unknown stop, got %v", err)
	}

	convID := domain.NewConversationID()
	wsDir := mgr.WorkspaceDir(convID)
	if err := os.MkdirAll(wsDir, 0o755); err != nil {
		t.Fatalf("mkdir workspace: %v", err)
	}
	if err := os.WriteFile(filepath.Join(wsDir, "note.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatalf("write workspace file: %v", err)
	}

	run, err := mgr.Start(context.Background(), chat.StartRequest{
		ConversationID: convID,
		Trigger:        chat.TriggerSubmit,
		UserMessage:    &chat.UserInput{ID: domain.NewMessageID(), Text: "Stream forever"},
		Model:          env.model,
	})
	if err != nil {
		t.Fatalf("start run: %v", err)
	}

	<-partialSent
	if err := mgr.DeleteWorkspace(convID); err != nil {
		t.Fatalf("delete workspace: %v", err)
	}
	if err := mgr.DeleteWorkspace(convID); err != nil {
		t.Fatalf("second delete workspace should be idempotent: %v", err)
	}

	if !ctxCancelled.Load() {
		t.Fatalf("expected adapter ctx to be cancelled")
	}
	if _, err := os.Stat(wsDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected workspace dir removed, stat err = %v", err)
	}

	msg, err := env.store.GetMessage(context.Background(), run.MessageID())
	if err != nil {
		t.Fatalf("get aborted message: %v", err)
	}
	if msg.Status != domain.StatusAborted {
		t.Fatalf("expected StatusAborted, got %q", msg.Status)
	}
	var gotText string
	for _, p := range msg.Parts {
		if tp, ok := p.(domain.TextPart); ok {
			gotText += tp.Text
		}
	}
	if gotText != "Partial reply" {
		t.Fatalf("expected partial text preserved, got %q", gotText)
	}

	stopStarted := make(chan struct{})
	stopAdapter := newScriptedAdapter(func(ctx context.Context, _ provider.StepRequest, emit func(stream.Chunk) error) (provider.StepResult, error) {
		_ = emit(stream.TextStartChunk{ID: "s1"})
		_ = emit(stream.TextDeltaChunk{ID: "s1", Delta: "Half"})
		close(stopStarted)
		<-ctx.Done()
		return provider.StepResult{}, ctx.Err()
	})
	stopMgr := env.newManager(chat.Config{
		AdapterFactory: func(domain.ProviderConfig, string) (provider.Adapter, error) {
			return stopAdapter, nil
		},
	})
	conv2 := domain.NewConversationID()
	run2, err := stopMgr.Start(context.Background(), chat.StartRequest{
		ConversationID: conv2,
		Trigger:        chat.TriggerSubmit,
		UserMessage:    &chat.UserInput{ID: domain.NewMessageID(), Text: "Stop me"},
		Model:          env.model,
	})
	if err != nil {
		t.Fatalf("start run2: %v", err)
	}
	<-stopStarted
	if err := stopMgr.Stop(conv2); err != nil {
		t.Fatalf("stop run2: %v", err)
	}
	stopMgr.StopAndWait(conv2)
	msg2, err := env.store.GetMessage(context.Background(), run2.MessageID())
	if err != nil || msg2.Status != domain.StatusAborted {
		t.Fatalf("expected StatusAborted after Stop+StopAndWait, got %+v (err=%v)", msg2, err)
	}
}

func TestMultiStepToolLoopParallelOrderAndArtifacts(t *testing.T) {
	env := newTestEnv(t)

	secondArrived := make(chan struct{})
	var secondOnce sync.Once
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		switch r.URL.Path {
		case "/first":
			select {
			case <-secondArrived:
			case <-time.After(3 * time.Second):
				http.Error(w, "parallel barrier timed out", http.StatusRequestTimeout)
				return
			}
			_, _ = w.Write([]byte("result-one"))
		case "/second":
			secondOnce.Do(func() { close(secondArrived) })
			_, _ = w.Write([]byte("result-two"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	adapter := newScriptedAdapter(
		func(_ context.Context, _ provider.StepRequest, emit func(stream.Chunk) error) (provider.StepResult, error) {
			in1, _ := json.Marshal(map[string]string{"url": srv.URL + "/first"})
			in2, _ := json.Marshal(map[string]string{"url": srv.URL + "/second"})
			in3, _ := json.Marshal(map[string]string{
				"id":      "art-1",
				"title":   "Demo",
				"kind":    "markdown",
				"content": "# Hello",
			})
			_ = emit(stream.ToolInputAvailableChunk{ToolCallID: "call-1", ToolName: tools.NameWebFetch, Input: in1})
			_ = emit(stream.ToolInputAvailableChunk{ToolCallID: "call-2", ToolName: tools.NameWebFetch, Input: in2})
			_ = emit(stream.ToolInputAvailableChunk{ToolCallID: "call-3", ToolName: tools.NameCreateArtifact, Input: in3})
			return provider.StepResult{Finish: provider.FinishToolCalls}, nil
		},
		func(_ context.Context, req provider.StepRequest, emit func(stream.Chunk) error) (provider.StepResult, error) {
			last := req.History[len(req.History)-1]
			if last.Role != domain.RoleAssistant {
				return provider.StepResult{}, fmt.Errorf("expected assistant message in history, got %q", last.Role)
			}
			var outputs []string
			for _, p := range last.Parts {
				if tp, ok := p.(domain.ToolPart); ok && tp.State == domain.ToolOutputAvailable {
					outputs = append(outputs, tp.ToolCallID)
				}
			}
			if !slices.Equal(outputs, []string{"call-1", "call-2", "call-3"}) {
				return provider.StepResult{}, fmt.Errorf("unexpected tool outputs in history: %v", outputs)
			}
			_ = emitText(emit, "final", "Fetched both pages and created artifact.")
			return provider.StepResult{Finish: provider.FinishStop}, nil
		},
	)

	mgr := env.newManager(chat.Config{
		AdapterFactory: func(domain.ProviderConfig, string) (provider.Adapter, error) {
			return adapter, nil
		},
	})

	convID := domain.NewConversationID()
	run, err := mgr.Start(context.Background(), chat.StartRequest{
		ConversationID: convID,
		Trigger:        chat.TriggerSubmit,
		UserMessage:    &chat.UserInput{ID: domain.NewMessageID(), Text: "Fetch two URLs and make an artifact"},
		Model:          env.model,
	})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	ch, cancel := run.Attach(0)
	defer cancel()
	chunks := drainChunks(ch)
	<-run.Done()

	var outputOrder []string
	var sawArtifactChunk bool
	for _, c := range chunks {
		switch v := c.(type) {
		case stream.ToolOutputAvailableChunk:
			outputOrder = append(outputOrder, v.ToolCallID)
		case stream.DataArtifactChunk:
			if v.Data.ArtifactID == "art-1" && v.Data.Version == 1 {
				sawArtifactChunk = true
			}
		}
	}
	if !slices.Equal(outputOrder, []string{"call-1", "call-2", "call-3"}) {
		t.Fatalf("expected deterministic output order [call-1 call-2 call-3], got %v", outputOrder)
	}
	if !sawArtifactChunk {
		t.Fatalf("expected DataArtifactChunk for art-1 v1")
	}

	art, ver, err := env.store.GetArtifact(context.Background(), "art-1", 0)
	if err != nil {
		t.Fatalf("get artifact: %v", err)
	}
	if art.Title != "Demo" || ver.Version != 1 || ver.Content != "# Hello" {
		t.Fatalf("unexpected persisted artifact: %+v %+v", art, ver)
	}
}

func TestMaxStepsCap(t *testing.T) {
	env := newTestEnv(t)
	settings := domain.DefaultAppSettings()
	settings.MaxSteps = 2
	if err := env.store.SaveAppSettings(context.Background(), settings); err != nil {
		t.Fatalf("save settings: %v", err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	var callCount atomic.Int32
	loopAdapter := newScriptedAdapter(
		func(_ context.Context, _ provider.StepRequest, emit func(stream.Chunk) error) (provider.StepResult, error) {
			n := callCount.Add(1)
			in, _ := json.Marshal(map[string]string{"url": srv.URL})
			_ = emit(stream.ToolInputAvailableChunk{ToolCallID: fmt.Sprintf("c-%d", n), ToolName: tools.NameWebFetch, Input: in})
			return provider.StepResult{Finish: provider.FinishToolCalls}, nil
		},
		func(_ context.Context, _ provider.StepRequest, emit func(stream.Chunk) error) (provider.StepResult, error) {
			n := callCount.Add(1)
			in, _ := json.Marshal(map[string]string{"url": srv.URL})
			_ = emit(stream.ToolInputAvailableChunk{ToolCallID: fmt.Sprintf("c-%d", n), ToolName: tools.NameWebFetch, Input: in})
			return provider.StepResult{Finish: provider.FinishToolCalls}, nil
		},
		func(_ context.Context, req provider.StepRequest, _ func(stream.Chunk) error) (provider.StepResult, error) {
			if strings.Contains(req.System, "title") {
				return provider.StepResult{Finish: provider.FinishStop}, nil
			}
			t.Errorf("step 3 should never execute when maxSteps=2")
			return provider.StepResult{Finish: provider.FinishStop}, nil
		},
	)

	mgr := env.newManager(chat.Config{
		AdapterFactory: func(domain.ProviderConfig, string) (provider.Adapter, error) {
			return loopAdapter, nil
		},
	})

	run, err := mgr.Start(context.Background(), chat.StartRequest{
		ConversationID: domain.NewConversationID(),
		Trigger:        chat.TriggerSubmit,
		UserMessage:    &chat.UserInput{ID: domain.NewMessageID(), Text: "Keep fetching"},
		Model:          env.model,
	})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	<-run.Done()

	if callCount.Load() != 2 {
		t.Fatalf("expected exactly 2 steps, got %d", callCount.Load())
	}

	msg, err := env.store.GetMessage(context.Background(), run.MessageID())
	if err != nil {
		t.Fatalf("get message: %v", err)
	}
	if msg.Status != domain.StatusComplete {
		t.Fatalf("expected StatusComplete on max steps, got %q", msg.Status)
	}
	foundNote := false
	for _, p := range msg.Parts {
		if tp, ok := p.(domain.TextPart); ok && strings.Contains(tp.Text, "maximum limit of 2") {
			foundNote = true
		}
		if tp, ok := p.(domain.ToolPart); ok && tp.State == domain.ToolInputAvailable {
			t.Fatalf("capped step left unexecuted tool call stuck in input-available: %+v", tp)
		}
	}
	if !foundNote {
		t.Fatalf("expected max-steps note in message parts: %+v", msg.Parts)
	}
}

func TestApprovalContinuationAllowSessionAndNetworkGate(t *testing.T) {
	env := newTestEnv(t)

	adapter := newScriptedAdapter(
		func(_ context.Context, _ provider.StepRequest, emit func(stream.Chunk) error) (provider.StepResult, error) {
			_ = emit(stream.ToolInputAvailableChunk{
				ToolCallID: "cmd-1",
				ToolName:   tools.NameRunCommand,
				Input:      json.RawMessage(`{"command":"echo step-one"}`),
			})
			return provider.StepResult{Finish: provider.FinishToolCalls}, nil
		},
		func(_ context.Context, _ provider.StepRequest, emit func(stream.Chunk) error) (provider.StepResult, error) {
			_ = emit(stream.ToolInputAvailableChunk{
				ToolCallID: "cmd-2",
				ToolName:   tools.NameRunCommand,
				Input:      json.RawMessage(`{"command":"echo step-two"}`),
			})
			return provider.StepResult{Finish: provider.FinishToolCalls}, nil
		},
		func(_ context.Context, _ provider.StepRequest, emit func(stream.Chunk) error) (provider.StepResult, error) {
			_ = emit(stream.ToolInputAvailableChunk{
				ToolCallID: "cmd-net",
				ToolName:   tools.NameRunCommand,
				Input:      json.RawMessage(`{"command":"echo net-cmd","network":true}`),
			})
			return provider.StepResult{Finish: provider.FinishToolCalls}, nil
		},
		func(_ context.Context, req provider.StepRequest, emit func(stream.Chunk) error) (provider.StepResult, error) {
			last := req.History[len(req.History)-1]
			sawDenied := false
			for _, p := range last.Parts {
				if tp, ok := p.(domain.ToolPart); ok && tp.ToolCallID == "cmd-net" && tp.State == domain.ToolOutputDenied {
					sawDenied = true
				}
			}
			if !sawDenied {
				return provider.StepResult{}, errors.New("expected denied tool part in history")
			}
			_ = emitText(emit, "done", "Understood, skipping network command.")
			return provider.StepResult{Finish: provider.FinishStop}, nil
		},
	)

	mgr := env.newManager(chat.Config{
		AdapterFactory: func(domain.ProviderConfig, string) (provider.Adapter, error) {
			return adapter, nil
		},
	})

	convID := domain.NewConversationID()
	run1, err := mgr.Start(context.Background(), chat.StartRequest{
		ConversationID: convID,
		Trigger:        chat.TriggerSubmit,
		UserMessage:    &chat.UserInput{ID: domain.NewMessageID(), Text: "Run commands"},
		Model:          env.model,
	})
	if err != nil {
		t.Fatalf("start run1: %v", err)
	}
	<-run1.Done()

	if _, active := mgr.ActiveState(convID); active {
		t.Fatalf("expected run1 to exit cleanly when awaiting approval")
	}

	msg1, err := env.store.GetMessage(context.Background(), run1.MessageID())
	if err != nil {
		t.Fatalf("get msg1: %v", err)
	}
	if msg1.Status != domain.StatusAwaitingApproval {
		t.Fatalf("expected StatusAwaitingApproval, got %q", msg1.Status)
	}
	var approval1 string
	for _, p := range msg1.Parts {
		if tp, ok := p.(domain.ToolPart); ok && tp.ToolCallID == "cmd-1" && tp.Approval != nil {
			approval1 = tp.Approval.ID
		}
	}
	if approval1 == "" {
		t.Fatalf("expected approval ID on cmd-1")
	}

	run2, err := mgr.Start(context.Background(), chat.StartRequest{
		ConversationID: convID,
		Trigger:        chat.TriggerContinue,
		Approvals: []chat.ApprovalReply{
			{ApprovalID: approval1, Approved: true, AllowSession: true},
		},
		Model: env.model,
	})
	if err != nil {
		t.Fatalf("start run2: %v", err)
	}
	<-run2.Done()

	if run2.MessageID() != run1.MessageID() {
		t.Fatalf("continue must append into same message: got %s want %s", run2.MessageID(), run1.MessageID())
	}

	msg2, err := env.store.GetMessage(context.Background(), run1.MessageID())
	if err != nil {
		t.Fatalf("get msg2: %v", err)
	}
	if msg2.Status != domain.StatusAwaitingApproval {
		t.Fatalf("expected second pause for network:true command, got %q", msg2.Status)
	}

	var cmd1Out, cmd2Out, netApprovalID string
	for _, p := range msg2.Parts {
		tp, ok := p.(domain.ToolPart)
		if !ok {
			continue
		}
		switch tp.ToolCallID {
		case "cmd-1":
			if tp.State != domain.ToolOutputAvailable {
				t.Fatalf("expected cmd-1 output-available, got %q (%s)", tp.State, tp.ErrorText)
			}
			cmd1Out = string(tp.Output)
		case "cmd-2":
			if tp.State != domain.ToolOutputAvailable {
				t.Fatalf("expected cmd-2 auto-executed via AllowSession, got %q (%s)", tp.State, tp.ErrorText)
			}
			cmd2Out = string(tp.Output)
		case "cmd-net":
			if tp.State != domain.ToolApprovalRequested || tp.Approval == nil {
				t.Fatalf("expected cmd-net awaiting approval despite AllowSession, got %+v", tp)
			}
			netApprovalID = tp.Approval.ID
		}
	}
	if !strings.Contains(cmd1Out, "step-one") || !strings.Contains(cmd2Out, "step-two") {
		t.Fatalf("unexpected command outputs: cmd1=%s cmd2=%s", cmd1Out, cmd2Out)
	}
	if netApprovalID == "" {
		t.Fatalf("missing approval ID for cmd-net")
	}

	run3, err := mgr.Start(context.Background(), chat.StartRequest{
		ConversationID: convID,
		Trigger:        chat.TriggerContinue,
		Approvals: []chat.ApprovalReply{
			{ApprovalID: netApprovalID, Approved: false, Reason: "no network"},
		},
		Model: env.model,
	})
	if err != nil {
		t.Fatalf("start run3: %v", err)
	}
	<-run3.Done()

	msg3, err := env.store.GetMessage(context.Background(), run1.MessageID())
	if err != nil {
		t.Fatalf("get msg3: %v", err)
	}
	if msg3.Status != domain.StatusComplete {
		t.Fatalf("expected StatusComplete after denial continuation, got %q", msg3.Status)
	}
	var finalText string
	for _, p := range msg3.Parts {
		if tp, ok := p.(domain.TextPart); ok {
			finalText += tp.Text
		}
	}
	if !strings.Contains(finalText, "skipping network command") {
		t.Fatalf("unexpected final text: %q", finalText)
	}
}

func TestSyntheticSkillLoadingAndDedup(t *testing.T) {
	env := newTestEnv(t)

	skillsRoot := filepath.Join(env.dir, "skills")
	skillDir := filepath.Join(skillsRoot, "pdf-helper")
	if err := os.MkdirAll(filepath.Join(skillDir, "references"), 0o755); err != nil {
		t.Fatalf("mkdir skill: %v", err)
	}
	skillMD := "---\nname: pdf-helper\ndescription: Helps process PDF files\n---\nAlways inspect page count first.\n"
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte(skillMD), 0o644); err != nil {
		t.Fatalf("write SKILL.md: %v", err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "references", "guide.txt"), []byte("Guide content 42"), 0o644); err != nil {
		t.Fatalf("write guide.txt: %v", err)
	}

	catalog := skills.NewCatalog(skillsRoot, nil)
	if _, err := catalog.Rescan(nil); err != nil {
		t.Fatalf("rescan skills: %v", err)
	}

	adapter := newScriptedAdapter(
		func(_ context.Context, req provider.StepRequest, emit func(stream.Chunk) error) (provider.StepResult, error) {
			if !strings.Contains(req.System, "<available_skills>") || !strings.Contains(req.System, "pdf-helper") {
				return provider.StepResult{}, fmt.Errorf("missing skills catalog in system prompt: %q", req.System)
			}
			last := req.History[len(req.History)-1]
			if last.Role != domain.RoleAssistant {
				return provider.StepResult{}, fmt.Errorf("expected synthetic assistant message in step 0 history, got %q", last.Role)
			}
			foundSynthetic := false
			for _, p := range last.Parts {
				if tp, ok := p.(domain.ToolPart); ok &&
					tp.ToolName == tools.NameLoadSkill &&
					tp.State == domain.ToolOutputAvailable &&
					strings.Contains(string(tp.Output), "Always inspect page count first.") {
					foundSynthetic = true
				}
			}
			if !foundSynthetic {
				return provider.StepResult{}, fmt.Errorf("expected synthetic load_skill output in step 0 history: %+v", last.Parts)
			}

			_ = emit(stream.ToolInputAvailableChunk{
				ToolCallID: "dup-load",
				ToolName:   tools.NameLoadSkill,
				Input:      json.RawMessage(`{"name":"pdf-helper"}`),
			})
			_ = emit(stream.ToolInputAvailableChunk{
				ToolCallID: "read-ref",
				ToolName:   tools.NameReadSkillFile,
				Input:      json.RawMessage(`{"name":"pdf-helper","path":"references/guide.txt"}`),
			})
			return provider.StepResult{Finish: provider.FinishToolCalls}, nil
		},
		func(_ context.Context, req provider.StepRequest, emit func(stream.Chunk) error) (provider.StepResult, error) {
			last := req.History[len(req.History)-1]
			var dupAlreadyLoaded bool
			var readRefOK bool
			for _, p := range last.Parts {
				tp, ok := p.(domain.ToolPart)
				if !ok {
					continue
				}
				if tp.ToolCallID == "dup-load" && strings.Contains(string(tp.Output), `"alreadyLoaded":true`) {
					dupAlreadyLoaded = true
				}
				if tp.ToolCallID == "read-ref" && strings.Contains(string(tp.Output), "Guide content 42") {
					readRefOK = true
				}
			}
			if !dupAlreadyLoaded {
				return provider.StepResult{}, fmt.Errorf("expected dedup alreadyLoaded:true on duplicate load_skill")
			}
			if !readRefOK {
				return provider.StepResult{}, fmt.Errorf("expected read_skill_file to return guide content")
			}
			_ = emitText(emit, "ok", "Processed PDF with guide.")
			return provider.StepResult{Finish: provider.FinishStop}, nil
		},
	)

	mgr := env.newManager(chat.Config{
		Skills: catalog,
		AdapterFactory: func(domain.ProviderConfig, string) (provider.Adapter, error) {
			return adapter, nil
		},
	})

	run, err := mgr.Start(context.Background(), chat.StartRequest{
		ConversationID: domain.NewConversationID(),
		Trigger:        chat.TriggerSubmit,
		UserMessage:    &chat.UserInput{ID: domain.NewMessageID(), Text: "Summarize this PDF"},
		Skills:         []domain.SkillName{"pdf-helper"},
		Model:          env.model,
	})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	<-run.Done()

	msg, err := env.store.GetMessage(context.Background(), run.MessageID())
	if err != nil {
		t.Fatalf("get message: %v", err)
	}
	if msg.Status != domain.StatusComplete {
		t.Fatalf("expected StatusComplete, got %q (err=%q)", msg.Status, msg.ErrorText)
	}
}

func TestEditAndRegenerateBranching(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	altModel := domain.ModelRef{Provider: env.provider.ID, Model: "claude-haiku-4-5"}
	if err := env.store.UpsertModels(ctx, env.provider.ID, []domain.ModelInfo{
		{Ref: altModel, DisplayName: "Claude Haiku", Caps: domain.ModelCaps{Tools: true}, Enabled: true},
	}); err != nil {
		t.Fatalf("upsert alt model: %v", err)
	}

	var replySeq atomic.Int32
	mgr := env.newManager(chat.Config{
		AdapterFactory: func(domain.ProviderConfig, string) (provider.Adapter, error) {
			return newScriptedAdapter(func(_ context.Context, req provider.StepRequest, emit func(stream.Chunk) error) (provider.StepResult, error) {
				n := replySeq.Add(1)
				_ = emitText(emit, "t", fmt.Sprintf("reply-%d-%s", n, req.Model))
				return provider.StepResult{Finish: provider.FinishStop}, nil
			}), nil
		},
	})

	convID := domain.NewConversationID()
	u1 := domain.NewMessageID()
	r1, err := mgr.Start(ctx, chat.StartRequest{
		ConversationID: convID,
		Trigger:        chat.TriggerSubmit,
		UserMessage:    &chat.UserInput{ID: u1, Text: "original prompt"},
		Model:          env.model,
	})
	if err != nil {
		t.Fatalf("r1: %v", err)
	}
	<-r1.Done()
	a1 := r1.MessageID()

	u2 := domain.NewMessageID()
	r2, err := mgr.Start(ctx, chat.StartRequest{
		ConversationID: convID,
		Trigger:        chat.TriggerSubmit,
		ParentID:       nil,
		UserMessage:    &chat.UserInput{ID: u2, Text: "edited prompt"},
		Model:          env.model,
	})
	if err != nil {
		t.Fatalf("r2: %v", err)
	}
	<-r2.Done()
	a2 := r2.MessageID()

	r3, err := mgr.Start(ctx, chat.StartRequest{
		ConversationID: convID,
		Trigger:        chat.TriggerRegenerate,
		RegenerateID:   &a2,
		Model:          altModel,
	})
	if err != nil {
		t.Fatalf("r3 regenerate: %v", err)
	}
	<-r3.Done()
	a3 := r3.MessageID()

	conv, err := env.store.GetConversation(ctx, convID)
	if err != nil {
		t.Fatalf("get conv: %v", err)
	}
	if conv.ActiveLeafID == nil || *conv.ActiveLeafID != a3 {
		t.Fatalf("expected active leaf %s, got %v", a3, conv.ActiveLeafID)
	}

	roots, err := env.store.ListChildren(ctx, convID, nil)
	if err != nil || len(roots) != 2 {
		t.Fatalf("expected 2 root user branches, got %d (err=%v)", len(roots), err)
	}

	siblings, err := env.store.ListChildren(ctx, convID, &u2)
	if err != nil || len(siblings) != 2 {
		t.Fatalf("expected 2 assistant siblings under u2, got %d (err=%v)", len(siblings), err)
	}
	if siblings[0].ID != a2 || siblings[1].ID != a3 {
		t.Fatalf("unexpected siblings: %s, %s", siblings[0].ID, siblings[1].ID)
	}
	if siblings[1].Model == nil || siblings[1].Model.Model != altModel.Model {
		t.Fatalf("expected regenerated sibling model %q, got %+v", altModel.Model, siblings[1].Model)
	}

	branch1, err := env.store.GetBranch(ctx, convID, a1)
	if err != nil || len(branch1) != 2 || branch1[0].ID != u1 || branch1[1].ID != a1 {
		t.Fatalf("original branch should remain intact: %+v (err=%v)", branch1, err)
	}
}

func TestProviderErrorPersistsStatusError(t *testing.T) {
	env := newTestEnv(t)

	adapter := newScriptedAdapter(func(_ context.Context, _ provider.StepRequest, emit func(stream.Chunk) error) (provider.StepResult, error) {
		_ = emit(stream.TextStartChunk{ID: "t1"})
		_ = emit(stream.TextDeltaChunk{ID: "t1", Delta: "Halfway..."})
		return provider.StepResult{Finish: provider.FinishError}, errors.New("upstream 503 overloaded")
	})

	mgr := env.newManager(chat.Config{
		AdapterFactory: func(domain.ProviderConfig, string) (provider.Adapter, error) {
			return adapter, nil
		},
	})

	run, err := mgr.Start(context.Background(), chat.StartRequest{
		ConversationID: domain.NewConversationID(),
		Trigger:        chat.TriggerSubmit,
		UserMessage:    &chat.UserInput{ID: domain.NewMessageID(), Text: "Fail please"},
		Model:          env.model,
	})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	ch, cancel := run.Attach(0)
	defer cancel()
	chunks := drainChunks(ch)
	<-run.Done()

	sawErrorChunk := false
	for _, c := range chunks {
		if ec, ok := c.(stream.ErrorChunk); ok && strings.Contains(ec.ErrorText, "503 overloaded") {
			sawErrorChunk = true
		}
	}
	if !sawErrorChunk {
		t.Fatalf("expected ErrorChunk in stream")
	}

	msg, err := env.store.GetMessage(context.Background(), run.MessageID())
	if err != nil {
		t.Fatalf("get message: %v", err)
	}
	if msg.Status != domain.StatusError {
		t.Fatalf("expected StatusError, got %q", msg.Status)
	}
	if !strings.Contains(msg.ErrorText, "503 overloaded") {
		t.Fatalf("unexpected ErrorText: %q", msg.ErrorText)
	}
}

func TestIdempotentSubmitRetry(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	mgr := env.newManager(chat.Config{
		AdapterFactory: func(domain.ProviderConfig, string) (provider.Adapter, error) {
			return newScriptedAdapter(func(_ context.Context, _ provider.StepRequest, emit func(stream.Chunk) error) (provider.StepResult, error) {
				_ = emitText(emit, "t", "ok")
				return provider.StepResult{Finish: provider.FinishStop}, nil
			}), nil
		},
	})

	convID := domain.NewConversationID()
	userID := domain.NewMessageID()
	req := chat.StartRequest{
		ConversationID: convID,
		Trigger:        chat.TriggerSubmit,
		UserMessage:    &chat.UserInput{ID: userID, Text: "Hello once"},
		Model:          env.model,
	}

	r1, err := mgr.Start(ctx, req)
	if err != nil {
		t.Fatalf("first submit: %v", err)
	}
	<-r1.Done()

	r2, err := mgr.Start(ctx, req)
	if err != nil {
		t.Fatalf("retry submit: %v", err)
	}
	<-r2.Done()

	roots, err := env.store.ListChildren(ctx, convID, nil)
	if err != nil {
		t.Fatalf("list roots: %v", err)
	}
	if len(roots) != 1 || roots[0].ID != userID {
		t.Fatalf("expected exactly 1 user message after retry, got %d", len(roots))
	}
}

func TestCrashRecoveryIntegration(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	convID := domain.NewConversationID()
	if _, err := env.store.CreateConversation(ctx, domain.Conversation{ID: convID}); err != nil {
		t.Fatalf("create conv: %v", err)
	}
	u1 := domain.NewMessageID()
	if _, err := env.store.InsertMessage(ctx, domain.Message{
		ID:             u1,
		ConversationID: convID,
		Role:           domain.RoleUser,
		Parts:          []domain.Part{domain.TextPart{Text: "Before crash"}},
		Status:         domain.StatusComplete,
	}); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	a1 := domain.NewMessageID()
	if _, err := env.store.InsertMessage(ctx, domain.Message{
		ID:             a1,
		ConversationID: convID,
		ParentID:       &u1,
		Role:           domain.RoleAssistant,
		Parts:          []domain.Part{domain.TextPart{Text: "Partial before crash"}},
		Status:         domain.StatusStreaming,
	}); err != nil {
		t.Fatalf("insert streaming assistant: %v", err)
	}

	recovered, err := env.store.RecoverStreamingMessages(ctx)
	if err != nil {
		t.Fatalf("recover streaming: %v", err)
	}
	if recovered != 1 {
		t.Fatalf("expected 1 recovered message, got %d", recovered)
	}

	msg, err := env.store.GetMessage(ctx, a1)
	if err != nil {
		t.Fatalf("get recovered: %v", err)
	}
	if msg.Status != domain.StatusAborted {
		t.Fatalf("expected StatusAborted after recovery, got %q", msg.Status)
	}

	mgr := env.newManager(chat.Config{
		AdapterFactory: func(domain.ProviderConfig, string) (provider.Adapter, error) {
			return newScriptedAdapter(func(_ context.Context, req provider.StepRequest, emit func(stream.Chunk) error) (provider.StepResult, error) {
				if len(req.History) != 3 {
					return provider.StepResult{}, fmt.Errorf("expected 3 history messages, got %d", len(req.History))
				}
				_ = emitText(emit, "t", "Back online!")
				return provider.StepResult{Finish: provider.FinishStop}, nil
			}), nil
		},
	})

	r, err := mgr.Start(ctx, chat.StartRequest{
		ConversationID: convID,
		Trigger:        chat.TriggerSubmit,
		ParentID:       &a1,
		UserMessage:    &chat.UserInput{ID: domain.NewMessageID(), Text: "Continue"},
		Model:          env.model,
	})
	if err != nil {
		t.Fatalf("start after recovery: %v", err)
	}
	<-r.Done()

	after, err := env.store.GetMessage(ctx, r.MessageID())
	if err != nil || after.Status != domain.StatusComplete {
		t.Fatalf("expected StatusComplete after recovery follow-up, got %+v (err=%v)", after, err)
	}
}

func TestTitleGenerationCheapModelAndNonFatalFailure(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	haiku := domain.ModelRef{Provider: env.provider.ID, Model: "claude-haiku-4-5"}
	if err := env.store.UpsertModels(ctx, env.provider.ID, []domain.ModelInfo{
		{Ref: haiku, DisplayName: "Claude Haiku", Caps: domain.ModelCaps{Tools: true}, Enabled: true},
	}); err != nil {
		t.Fatalf("upsert haiku: %v", err)
	}

	titleChanged := make(chan domain.ConversationID, 1)
	var titleModelUsed atomic.Value

	mgr := env.newManager(chat.Config{
		AdapterFactory: func(domain.ProviderConfig, string) (provider.Adapter, error) {
			return newScriptedAdapter(func(_ context.Context, req provider.StepRequest, emit func(stream.Chunk) error) (provider.StepResult, error) {
				if strings.Contains(req.System, "title") {
					titleModelUsed.Store(req.Model)
					_ = emitText(emit, "title", `"Go Concurrency Patterns."`)
					return provider.StepResult{Finish: provider.FinishStop}, nil
				}
				_ = emitText(emit, "reply", "Use channels and goroutines cleanly.")
				return provider.StepResult{Finish: provider.FinishStop}, nil
			}), nil
		},
		OnConversationChanged: func(id domain.ConversationID) {
			select {
			case titleChanged <- id:
			default:
			}
		},
	})

	convID := domain.NewConversationID()
	run, err := mgr.Start(ctx, chat.StartRequest{
		ConversationID: convID,
		Trigger:        chat.TriggerSubmit,
		UserMessage:    &chat.UserInput{ID: domain.NewMessageID(), Text: "Explain Go concurrency"},
		Model:          env.model,
	})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	<-run.Done()

	select {
	case gotID := <-titleChanged:
		if gotID != convID {
			t.Fatalf("OnConversationChanged got %s, want %s", gotID, convID)
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for title generation")
	}

	if used, _ := titleModelUsed.Load().(string); used != haiku.Model {
		t.Fatalf("expected cheapest model %q for title generation, got %q", haiku.Model, used)
	}

	conv, err := env.store.GetConversation(ctx, convID)
	if err != nil {
		t.Fatalf("get conv: %v", err)
	}
	if conv.Title != "Go Concurrency Patterns" {
		t.Fatalf("expected cleaned title 'Go Concurrency Patterns', got %q", conv.Title)
	}

	failMgr := env.newManager(chat.Config{
		AdapterFactory: func(domain.ProviderConfig, string) (provider.Adapter, error) {
			return newScriptedAdapter(func(_ context.Context, req provider.StepRequest, emit func(stream.Chunk) error) (provider.StepResult, error) {
				if strings.Contains(req.System, "title") {
					return provider.StepResult{}, errors.New("title provider down")
				}
				_ = emitText(emit, "reply", "Still succeeds")
				return provider.StepResult{Finish: provider.FinishStop}, nil
			}), nil
		},
	})
	conv2 := domain.NewConversationID()
	run2, err := failMgr.Start(ctx, chat.StartRequest{
		ConversationID: conv2,
		Trigger:        chat.TriggerSubmit,
		UserMessage:    &chat.UserInput{ID: domain.NewMessageID(), Text: "Hello"},
		Model:          env.model,
	})
	if err != nil {
		t.Fatalf("start run2: %v", err)
	}
	<-run2.Done()
	failMgr.StopAll()

	msg2, err := env.store.GetMessage(ctx, run2.MessageID())
	if err != nil || msg2.Status != domain.StatusComplete {
		t.Fatalf("title error must not fail run: status=%q err=%v", msg2.Status, err)
	}

	customTitleModel := domain.ModelRef{Provider: env.provider.ID, Model: "claude-custom-title"}
	settings := domain.DefaultAppSettings()
	settings.TitleModel = &customTitleModel
	if err := env.store.SaveAppSettings(ctx, settings); err != nil {
		t.Fatalf("save title model setting: %v", err)
	}
	var customModelUsed atomic.Value
	customChanged := make(chan domain.ConversationID, 1)
	customMgr := env.newManager(chat.Config{
		AdapterFactory: func(domain.ProviderConfig, string) (provider.Adapter, error) {
			return newScriptedAdapter(func(_ context.Context, req provider.StepRequest, emit func(stream.Chunk) error) (provider.StepResult, error) {
				if strings.Contains(req.System, "title") {
					customModelUsed.Store(req.Model)
					_ = emitText(emit, "title", "Custom Model Title")
					return provider.StepResult{Finish: provider.FinishStop}, nil
				}
				_ = emitText(emit, "reply", "Hello back")
				return provider.StepResult{Finish: provider.FinishStop}, nil
			}), nil
		},
		OnConversationChanged: func(id domain.ConversationID) {
			select {
			case customChanged <- id:
			default:
			}
		},
	})
	conv3 := domain.NewConversationID()
	run3, err := customMgr.Start(ctx, chat.StartRequest{
		ConversationID: conv3,
		Trigger:        chat.TriggerSubmit,
		UserMessage:    &chat.UserInput{ID: domain.NewMessageID(), Text: "Test custom title model"},
		Model:          env.model,
	})
	if err != nil {
		t.Fatalf("start run3: %v", err)
	}
	<-run3.Done()
	select {
	case <-customChanged:
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for custom title generation")
	}
	if used, _ := customModelUsed.Load().(string); used != customTitleModel.Model {
		t.Fatalf("expected TitleModel override %q, got %q", customTitleModel.Model, used)
	}
}

func TestSearchModesAndAttachmentLoader(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	nativeModel := domain.ModelRef{Provider: env.provider.ID, Model: "claude-native-search"}
	noToolsModel := domain.ModelRef{Provider: env.provider.ID, Model: "plain-text-only"}
	if err := env.store.UpsertModels(ctx, env.provider.ID, []domain.ModelInfo{
		{Ref: nativeModel, DisplayName: "Native Search", Caps: domain.ModelCaps{Tools: true, NativeWebSearch: true}, Enabled: true},
		{Ref: noToolsModel, DisplayName: "No Tools", Caps: domain.ModelCaps{Tools: false}, Enabled: true},
	}); err != nil {
		t.Fatalf("upsert models: %v", err)
	}

	settings := domain.DefaultAppSettings()
	settings.SearchBackend = "tavily"
	if err := env.store.SaveAppSettings(ctx, settings); err != nil {
		t.Fatalf("save settings: %v", err)
	}
	if err := env.secrets.Set(secrets.SearchKey("tavily"), []byte("tvly-test")); err != nil {
		t.Fatalf("set search key: %v", err)
	}

	fp, err := env.attach.PutBytes(ctx, "hello.txt", "text/plain", []byte("attachment-bytes"))
	if err != nil {
		t.Fatalf("put attachment: %v", err)
	}

	var captured []provider.StepRequest
	var mu sync.Mutex
	mgr := env.newManager(chat.Config{
		AdapterFactory: func(domain.ProviderConfig, string) (provider.Adapter, error) {
			return newScriptedAdapter(func(_ context.Context, req provider.StepRequest, emit func(stream.Chunk) error) (provider.StepResult, error) {
				mu.Lock()
				captured = append(captured, req)
				mu.Unlock()
				if len(req.History) > 0 && req.LoadAttachment != nil {
					for _, p := range req.History[0].Parts {
						if filePart, ok := p.(domain.FilePart); ok {
							_, data, err := req.LoadAttachment(filePart.URL)
							if err != nil || string(data) != "attachment-bytes" {
								return provider.StepResult{}, fmt.Errorf("attachment load mismatch: %q err=%v", string(data), err)
							}
						}
					}
				}
				_ = emitText(emit, "t", "ok")
				return provider.StepResult{Finish: provider.FinishStop}, nil
			}), nil
		},
	})

	runNative, err := mgr.Start(ctx, chat.StartRequest{
		ConversationID: domain.NewConversationID(),
		Trigger:        chat.TriggerSubmit,
		UserMessage:    &chat.UserInput{ID: domain.NewMessageID(), Text: "Search native", Files: []domain.FilePart{fp}},
		Model:          nativeModel,
		Options:        chat.RunOptions{WebSearch: true},
	})
	if err != nil {
		t.Fatalf("runNative: %v", err)
	}
	<-runNative.Done()

	runClient, err := mgr.Start(ctx, chat.StartRequest{
		ConversationID: domain.NewConversationID(),
		Trigger:        chat.TriggerSubmit,
		UserMessage:    &chat.UserInput{ID: domain.NewMessageID(), Text: "Search client"},
		Model:          env.model,
		Options:        chat.RunOptions{WebSearch: true},
	})
	if err != nil {
		t.Fatalf("runClient: %v", err)
	}
	<-runClient.Done()

	runNoTools, err := mgr.Start(ctx, chat.StartRequest{
		ConversationID: domain.NewConversationID(),
		Trigger:        chat.TriggerSubmit,
		UserMessage:    &chat.UserInput{ID: domain.NewMessageID(), Text: "Plain"},
		Model:          noToolsModel,
	})
	if err != nil {
		t.Fatalf("runNoTools: %v", err)
	}
	<-runNoTools.Done()

	runSearchOffNative, err := mgr.Start(ctx, chat.StartRequest{
		ConversationID: domain.NewConversationID(),
		Trigger:        chat.TriggerSubmit,
		UserMessage:    &chat.UserInput{ID: domain.NewMessageID(), Text: "No search native"},
		Model:          nativeModel,
		Options:        chat.RunOptions{WebSearch: false},
	})
	if err != nil {
		t.Fatalf("runSearchOffNative: %v", err)
	}
	<-runSearchOffNative.Done()

	runSearchOffClient, err := mgr.Start(ctx, chat.StartRequest{
		ConversationID: domain.NewConversationID(),
		Trigger:        chat.TriggerSubmit,
		UserMessage:    &chat.UserInput{ID: domain.NewMessageID(), Text: "No search client"},
		Model:          env.model,
		Options:        chat.RunOptions{WebSearch: false},
	})
	if err != nil {
		t.Fatalf("runSearchOffClient: %v", err)
	}
	<-runSearchOffClient.Done()
	mgr.StopAll()

	mu.Lock()
	defer mu.Unlock()

	var chatReqs []provider.StepRequest
	for _, r := range captured {
		if !strings.Contains(r.System, "title") {
			chatReqs = append(chatReqs, r)
		}
	}
	if len(chatReqs) != 5 {
		t.Fatalf("expected 5 chat requests, got %d", len(chatReqs))
	}

	hasTool := func(specs []provider.ToolSpec, name string) bool {
		for _, s := range specs {
			if s.Name == name {
				return true
			}
		}
		return false
	}

	if len(chatReqs[0].NativeTools) != 1 || chatReqs[0].NativeTools[0].Kind != provider.NativeWebSearch {
		t.Fatalf("expected NativeWebSearch on native model, got %+v", chatReqs[0].NativeTools)
	}
	if hasTool(chatReqs[0].Tools, tools.NameWebSearch) {
		t.Fatalf("did not expect client web_search when NativeWebSearch is enabled")
	}

	if len(chatReqs[1].NativeTools) != 0 {
		t.Fatalf("did not expect NativeTools on non-native model, got %+v", chatReqs[1].NativeTools)
	}
	if !hasTool(chatReqs[1].Tools, tools.NameWebSearch) {
		t.Fatalf("expected client web_search tool registered")
	}

	if len(chatReqs[2].Tools) != 0 {
		t.Fatalf("expected no tools when Caps.Tools=false, got %d", len(chatReqs[2].Tools))
	}

	if len(chatReqs[3].NativeTools) != 0 || hasTool(chatReqs[3].Tools, tools.NameWebSearch) {
		t.Fatalf("expected no web search when Options.WebSearch=false on native model")
	}
	if len(chatReqs[4].NativeTools) != 0 || hasTool(chatReqs[4].Tools, tools.NameWebSearch) {
		t.Fatalf("expected no web search when Options.WebSearch=false on client model")
	}
}

func TestMCPToolWrappingApprovalAndTruncation(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	mcpSrv := sdkmcp.NewServer(&sdkmcp.Implementation{
		Name:    "test-mcp",
		Version: "1.0.0",
	}, nil)
	largeText := strings.Repeat("x", tools.MaxOutputBytes+2048)
	mcpSrv.AddTool(&sdkmcp.Tool{
		Name:        "big_echo",
		Description: "Returns a large payload",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"tag":{"type":"string"}}}`),
	}, func(_ context.Context, _ *sdkmcp.CallToolRequest) (*sdkmcp.CallToolResult, error) {
		return &sdkmcp.CallToolResult{
			Content: []sdkmcp.Content{&sdkmcp.TextContent{Text: largeText}},
		}, nil
	})

	httpSrv := httptest.NewServer(sdkmcp.NewStreamableHTTPHandler(func(*http.Request) *sdkmcp.Server {
		return mcpSrv
	}, nil))
	t.Cleanup(httpSrv.Close)

	mcpMgr := mcp.NewManager(mcp.ManagerOptions{
		HTTPClient: httpSrv.Client(),
	})
	t.Cleanup(func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = mcpMgr.Stop(stopCtx)
	})

	serverID := domain.ServerID("demo")
	if err := mcpMgr.Start(ctx, []domain.MCPServer{
		{
			ID:      serverID,
			Name:    "Demo",
			Enabled: true,
			Transport: &domain.HTTPTransport{
				URL:  httpSrv.URL,
				Auth: domain.HTTPAuth{Kind: domain.HTTPAuthNone},
			},
		},
	}); err != nil {
		t.Fatalf("start mcp manager: %v", err)
	}

	qualifiedName := mcp.QualifyToolName(serverID, "big_echo")
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if len(mcpMgr.ToolsSnapshot()) > 0 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if len(mcpMgr.ToolsSnapshot()) == 0 {
		t.Fatalf("timed out waiting for MCP tool snapshot")
	}

	adapter := newScriptedAdapter(
		func(_ context.Context, req provider.StepRequest, emit func(stream.Chunk) error) (provider.StepResult, error) {
			found := false
			for _, spec := range req.Tools {
				if spec.Name == qualifiedName {
					found = true
					break
				}
			}
			if !found {
				return provider.StepResult{}, fmt.Errorf("missing MCP tool %q in specs", qualifiedName)
			}
			_ = emit(stream.ToolInputAvailableChunk{
				ToolCallID: "mcp-1",
				ToolName:   qualifiedName,
				Input:      json.RawMessage(`{"tag":"hi"}`),
			})
			return provider.StepResult{Finish: provider.FinishToolCalls}, nil
		},
		func(_ context.Context, req provider.StepRequest, emit func(stream.Chunk) error) (provider.StepResult, error) {
			last := req.History[len(req.History)-1]
			sawTruncated := false
			for _, p := range last.Parts {
				tp, ok := p.(domain.ToolPart)
				if !ok || tp.ToolCallID != "mcp-1" {
					continue
				}
				if tp.State == domain.ToolOutputAvailable &&
					len(tp.Output) <= tools.MaxOutputBytes+512 &&
					strings.Contains(string(tp.Output), `"truncated":true`) {
					sawTruncated = true
				}
			}
			if !sawTruncated {
				return provider.StepResult{}, errors.New("expected truncated MCP tool output")
			}
			_ = emitText(emit, "t", "MCP done")
			return provider.StepResult{Finish: provider.FinishStop}, nil
		},
	)

	mgr := env.newManager(chat.Config{
		MCP: mcpMgr,
		AdapterFactory: func(domain.ProviderConfig, string) (provider.Adapter, error) {
			return adapter, nil
		},
	})

	convID := domain.NewConversationID()
	r1, err := mgr.Start(ctx, chat.StartRequest{
		ConversationID: convID,
		Trigger:        chat.TriggerSubmit,
		UserMessage:    &chat.UserInput{ID: domain.NewMessageID(), Text: "Call MCP"},
		Model:          env.model,
	})
	if err != nil {
		t.Fatalf("start r1: %v", err)
	}
	<-r1.Done()

	msg1, err := env.store.GetMessage(ctx, r1.MessageID())
	if err != nil || msg1.Status != domain.StatusAwaitingApproval {
		t.Fatalf("expected MCP tool to require approval, got status=%q err=%v", msg1.Status, err)
	}
	var approvalID string
	for _, p := range msg1.Parts {
		if tp, ok := p.(domain.ToolPart); ok && tp.ToolCallID == "mcp-1" && tp.Approval != nil {
			approvalID = tp.Approval.ID
		}
	}
	if approvalID == "" {
		t.Fatalf("missing approval ID for MCP tool")
	}

	r2, err := mgr.Start(ctx, chat.StartRequest{
		ConversationID: convID,
		Trigger:        chat.TriggerContinue,
		Approvals: []chat.ApprovalReply{
			{ApprovalID: approvalID, Approved: true},
		},
		Model: env.model,
	})
	if err != nil {
		t.Fatalf("start r2: %v", err)
	}
	<-r2.Done()

	msg2, err := env.store.GetMessage(ctx, r1.MessageID())
	if err != nil || msg2.Status != domain.StatusComplete {
		t.Fatalf("expected StatusComplete after MCP continuation, got status=%q err=%v (%s)", msg2.Status, err, msg2.ErrorText)
	}

	// A chat that switched the server off doesn't offer its tools; a temporary
	// chat gets no generated title.
	checker := newScriptedAdapter(func(_ context.Context, req provider.StepRequest, emit func(stream.Chunk) error) (provider.StepResult, error) {
		for _, spec := range req.Tools {
			if spec.Name == qualifiedName {
				return provider.StepResult{}, fmt.Errorf("disabled server's tool %q was offered", qualifiedName)
			}
		}
		_ = emitText(emit, "t", "no tools")
		return provider.StepResult{Finish: provider.FinishStop}, nil
	})
	mgr2 := env.newManager(chat.Config{
		MCP:            mcpMgr,
		AdapterFactory: func(domain.ProviderConfig, string) (provider.Adapter, error) { return checker, nil },
	})
	tempID := domain.NewConversationID()
	r3, err := mgr2.Start(ctx, chat.StartRequest{
		ConversationID: tempID,
		Trigger:        chat.TriggerSubmit,
		UserMessage:    &chat.UserInput{ID: domain.NewMessageID(), Text: "No MCP please"},
		Model:          env.model,
		Options:        chat.RunOptions{DisabledMCPServers: []string{string(serverID)}},
		Temporary:      true,
		SystemPrompt:   "Answer in haiku.",
	})
	if err != nil {
		t.Fatalf("start r3: %v", err)
	}
	<-r3.Done()
	msg3, err := env.store.GetMessage(ctx, r3.MessageID())
	if err != nil || msg3.Status != domain.StatusComplete {
		t.Fatalf("disabled-server run: status=%q err=%v (%s)", msg3.Status, err, msg3.ErrorText)
	}
	mgr2.StopAll()
	if sys := checker.Requests()[0].System; !strings.Contains(sys, "Answer in haiku.") {
		t.Fatalf("first message should run with the new chat's instructions, system = %q", sys)
	}
	if sys := checker.Requests()[0].System; !strings.Contains(sys, "LaTeX between dollar signs") {
		t.Fatalf("every run should say how to write math, system = %q", sys)
	}
	if n := len(checker.Requests()); n != 1 {
		t.Fatalf("temporary chat made %d model requests, want 1 (no title)", n)
	}
	conv, err := env.store.GetConversation(ctx, tempID)
	if err != nil || !conv.Temporary || conv.Title != "" || conv.SystemPrompt != "Answer in haiku." {
		t.Fatalf("temporary conversation = %+v, %v", conv, err)
	}
}

func TestStopAllDuringCompletionDrainsTitleAndConcurrentCalls(t *testing.T) {
	for iter := range 5 {
		t.Run(fmt.Sprintf("iter-%d", iter), func(t *testing.T) {
			env := newTestEnv(t)
			ctx := context.Background()

			var stopAllReturned atomic.Bool
			var titleRanAfterStop atomic.Bool
			var convChangedAfterStop atomic.Bool
			var mgr *chat.RunManager

			mgr = env.newManager(chat.Config{
				AdapterFactory: func(domain.ProviderConfig, string) (provider.Adapter, error) {
					return newScriptedAdapter(func(stepCtx context.Context, req provider.StepRequest, emit func(stream.Chunk) error) (provider.StepResult, error) {
						if strings.Contains(req.System, "title") {
							if stopAllReturned.Load() {
								titleRanAfterStop.Store(true)
							}
							select {
							case <-stepCtx.Done():
								return provider.StepResult{}, stepCtx.Err()
							case <-time.After(150 * time.Millisecond):
								if stopAllReturned.Load() {
									titleRanAfterStop.Store(true)
								}
								_ = emitText(emit, "t", "Late Title")
								return provider.StepResult{Finish: provider.FinishStop}, nil
							}
						}
						_ = emitText(emit, "r", "Completed answer")
						return provider.StepResult{Finish: provider.FinishStop}, nil
					}), nil
				},
				OnRunState: func(_ domain.ConversationID, st domain.RunState) {
					if st == domain.RunComplete {
						var wg sync.WaitGroup
						for range 3 {
							wg.Add(1)
							go func() {
								defer wg.Done()
								mgr.StopAll()
							}()
						}
						mgr.StopAll()
						wg.Wait()
						stopAllReturned.Store(true)
					}
				},
				OnConversationChanged: func(domain.ConversationID) {
					if stopAllReturned.Load() {
						convChangedAfterStop.Store(true)
					}
				},
			})

			convID := domain.NewConversationID()
			run, err := mgr.Start(ctx, chat.StartRequest{
				ConversationID: convID,
				Trigger:        chat.TriggerSubmit,
				UserMessage:    &chat.UserInput{ID: domain.NewMessageID(), Text: "Shutdown race test"},
				Model:          env.model,
			})
			if err != nil {
				t.Fatalf("start: %v", err)
			}
			<-run.Done()

			if !stopAllReturned.Load() {
				t.Fatalf("expected StopAll to run in OnRunState(RunComplete)")
			}

			if err := env.store.Close(); err != nil {
				t.Fatalf("close store after StopAll: %v", err)
			}

			time.Sleep(50 * time.Millisecond)
			if titleRanAfterStop.Load() {
				t.Fatalf("title generation ran after StopAll returned")
			}
			if convChangedAfterStop.Load() {
				t.Fatalf("OnConversationChanged fired after StopAll returned")
			}
		})
	}
}

func TestThinkingIsTimedAndSummedUpForDisplay(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	var summaries atomic.Int32
	var summaryReq atomic.Value
	// Code points, not bytes, mark where each line's reasoning begins.
	first := "先看仓库：" + strings.Repeat("Let me read the repository first. ", 14)
	reasoning := func(emit func(stream.Chunk) error) {
		_ = emit(stream.ReasoningStartChunk{ID: "r"})
		_ = emit(stream.ReasoningDeltaChunk{ID: "r", Delta: first})
		time.Sleep(30 * time.Millisecond)
		_ = emit(stream.ReasoningDeltaChunk{ID: "r", Delta: strings.Repeat("Then lay out the page. ", 8)})
		_ = emit(stream.ReasoningEndChunk{ID: "r"})
	}
	newMgr := func() *chat.RunManager {
		return env.newManager(chat.Config{
			AdapterFactory: func(domain.ProviderConfig, string) (provider.Adapter, error) {
				step := func(_ context.Context, req provider.StepRequest, emit func(stream.Chunk) error) (provider.StepResult, error) {
					if strings.Contains(req.System, "progress notes") {
						summaryReq.Store(req)
						n := summaries.Add(1)
						_ = emitText(emit, "s", []string{`"Reading the repository."`, "Planning the page"}[min(int(n), 2)-1])
						return provider.StepResult{Finish: provider.FinishStop}, nil
					}
					if strings.Contains(req.System, "title") {
						return provider.StepResult{Finish: provider.FinishStop}, nil
					}
					reasoning(emit)
					_ = emitText(emit, "reply", "Here it is.")
					return provider.StepResult{Finish: provider.FinishStop}, nil
				}
				// The summarizer keeps its adapter, so it answers more than one step.
				return newScriptedAdapter(step, step, step, step), nil
			},
		})
	}
	thoughtOf := func(id domain.MessageID) domain.ThoughtPart {
		t.Helper()
		msg, err := env.store.GetMessage(ctx, id)
		if err != nil {
			t.Fatalf("get message: %v", err)
		}
		var found []domain.ThoughtPart
		for _, p := range msg.Parts {
			if tp, ok := p.(domain.ThoughtPart); ok {
				found = append(found, tp)
			}
		}
		if len(found) != 1 {
			t.Fatalf("want one thought part, got %d in %#v", len(found), msg.Parts)
		}
		return found[0]
	}

	run, err := newMgr().Start(ctx, chat.StartRequest{
		ConversationID: domain.NewConversationID(),
		Trigger:        chat.TriggerSubmit,
		UserMessage:    &chat.UserInput{ID: domain.NewMessageID(), Text: "给这个仓库做个落地页"},
		Model:          env.model,
	})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	<-run.Done()

	got := thoughtOf(run.MessageID())
	if got.Index != 0 || got.ID != "thought-0" {
		t.Fatalf("thought should belong to the first reasoning part: %+v", got)
	}
	if got.DurationMs < 30 {
		t.Fatalf("thought should be timed, got %dms", got.DurationMs)
	}
	if !slices.Equal(got.Lines, []string{"Reading the repository", "Planning the page"}) {
		t.Fatalf("want a cleaned line per stretch of thinking, got %q", got.Lines)
	}
	if want := []int{0, utf8.RuneCountInString(first)}; !slices.Equal(got.Starts, want) {
		t.Fatalf("each line should know where its reasoning begins: got %v, want %v", got.Starts, want)
	}
	req := summaryReq.Load().(provider.StepRequest)
	if prompt := req.History[0].Parts[0].(domain.TextPart).Text; !strings.Contains(prompt, "Request: 给这个仓库做个落地页") || !strings.Contains(prompt, "Previous note: Reading the repository") {
		t.Fatalf("summary prompt should carry the request and the previous note: %q", prompt)
	}

	settings := domain.DefaultAppSettings()
	settings.SummarizeThinking = false
	if err := env.store.SaveAppSettings(ctx, settings); err != nil {
		t.Fatalf("save settings: %v", err)
	}
	summaries.Store(0)
	run2, err := newMgr().Start(ctx, chat.StartRequest{
		ConversationID: domain.NewConversationID(),
		Trigger:        chat.TriggerSubmit,
		UserMessage:    &chat.UserInput{ID: domain.NewMessageID(), Text: "Again"},
		Model:          env.model,
	})
	if err != nil {
		t.Fatalf("start run2: %v", err)
	}
	<-run2.Done()
	if got := thoughtOf(run2.MessageID()); len(got.Lines) != 0 || got.DurationMs < 30 {
		t.Fatalf("with summaries off a thought is only timed: %+v", got)
	}
	if n := summaries.Load(); n != 0 {
		t.Fatalf("with summaries off no summary is asked for, got %d", n)
	}
}

func TestAModelSeenThinkingIsMarkedAsOneThatThinks(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	plain := domain.ModelRef{Provider: env.provider.ID, Model: "deepseek-flash"}
	if err := env.store.UpsertModels(ctx, env.provider.ID, []domain.ModelInfo{
		{Ref: plain, DisplayName: "deepseek-flash", Caps: domain.ModelCaps{Tools: true}, Enabled: true},
	}); err != nil {
		t.Fatalf("upsert: %v", err)
	}
	settings := domain.DefaultAppSettings()
	settings.SummarizeThinking = false
	if err := env.store.SaveAppSettings(ctx, settings); err != nil {
		t.Fatalf("save settings: %v", err)
	}

	changed := make(chan domain.ProviderID, 4)
	thinks := true
	mgr := env.newManager(chat.Config{
		AdapterFactory: func(domain.ProviderConfig, string) (provider.Adapter, error) {
			return newScriptedAdapter(func(_ context.Context, req provider.StepRequest, emit func(stream.Chunk) error) (provider.StepResult, error) {
				if strings.Contains(req.System, "title") {
					return provider.StepResult{Finish: provider.FinishStop}, nil
				}
				if thinks {
					_ = emit(stream.ReasoningStartChunk{ID: "r"})
					_ = emit(stream.ReasoningDeltaChunk{ID: "r", Delta: "Hmm."})
					_ = emit(stream.ReasoningEndChunk{ID: "r"})
				}
				_ = emitText(emit, "t", "Hi")
				return provider.StepResult{Finish: provider.FinishStop}, nil
			}), nil
		},
		OnModelsChanged: func(id domain.ProviderID) { changed <- id },
	})
	reasons := func(ref domain.ModelRef) bool {
		models, err := env.store.ListModels(ctx, ref.Provider)
		if err != nil {
			t.Fatalf("list models: %v", err)
		}
		for _, m := range models {
			if m.Ref == ref {
				return m.Caps.Reasoning
			}
		}
		t.Fatalf("model %v not found", ref)
		return false
	}
	start := func(model domain.ModelRef) {
		t.Helper()
		run, err := mgr.Start(ctx, chat.StartRequest{
			ConversationID: domain.NewConversationID(),
			Trigger:        chat.TriggerSubmit,
			UserMessage:    &chat.UserInput{ID: domain.NewMessageID(), Text: "Hi"},
			Model:          model,
		})
		if err != nil {
			t.Fatalf("start: %v", err)
		}
		<-run.Done()
	}

	thinks = false
	start(plain)
	if reasons(plain) || len(changed) != 0 {
		t.Fatalf("a reply without thinking teaches nothing")
	}
	thinks = true
	start(plain)
	if !reasons(plain) {
		t.Fatalf("a model seen thinking should be marked as one that thinks")
	}
	select {
	case id := <-changed:
		if id != env.provider.ID {
			t.Fatalf("models changed for %q, want %q", id, env.provider.ID)
		}
	default:
		t.Fatalf("the app should be told the provider's models changed")
	}
	start(plain)
	if len(changed) != 0 {
		t.Fatalf("a model already known to think is not news")
	}
}

// A step can call a tool that needs leave beside one that does not. The client
// continues only when every call of the step has an answer or a decision, so
// the free one runs before the pause, and is not run again after it.
func TestAStepPausedForApprovalStillRunsItsOtherCalls(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	var sawBoth atomic.Bool
	adapter := newScriptedAdapter(
		func(_ context.Context, _ provider.StepRequest, emit func(stream.Chunk) error) (provider.StepResult, error) {
			_ = emit(stream.ToolInputAvailableChunk{
				ToolCallID: "art",
				ToolName:   tools.NameCreateArtifact,
				Input:      json.RawMessage(`{"id":"notes","title":"Notes","kind":"markdown","content":"# Notes"}`),
			})
			_ = emit(stream.ToolInputAvailableChunk{
				ToolCallID: "cmd",
				ToolName:   tools.NameRunCommand,
				Input:      json.RawMessage(`{"command":"echo hi"}`),
			})
			return provider.StepResult{Finish: provider.FinishToolCalls}, nil
		},
		func(_ context.Context, req provider.StepRequest, emit func(stream.Chunk) error) (provider.StepResult, error) {
			done := 0
			for _, p := range req.History[len(req.History)-1].Parts {
				if tp, ok := p.(domain.ToolPart); ok && tp.State == domain.ToolOutputAvailable {
					done++
				}
			}
			sawBoth.Store(done == 2)
			_ = emitText(emit, "end", "Done.")
			return provider.StepResult{Finish: provider.FinishStop}, nil
		},
	)
	mgr := env.newManager(chat.Config{
		AdapterFactory: func(domain.ProviderConfig, string) (provider.Adapter, error) { return adapter, nil },
	})

	convID := domain.NewConversationID()
	run1, err := mgr.Start(ctx, chat.StartRequest{
		ConversationID: convID,
		Trigger:        chat.TriggerSubmit,
		UserMessage:    &chat.UserInput{ID: domain.NewMessageID(), Text: "Write notes and run a command"},
		Model:          env.model,
	})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	<-run1.Done()

	paused, err := env.store.GetMessage(ctx, run1.MessageID())
	if err != nil {
		t.Fatalf("get message: %v", err)
	}
	if paused.Status != domain.StatusAwaitingApproval {
		t.Fatalf("want a pause for the command, got %q", paused.Status)
	}
	var approvalID string
	for _, p := range paused.Parts {
		tp, ok := p.(domain.ToolPart)
		if !ok {
			continue
		}
		switch tp.ToolCallID {
		case "art":
			if tp.State != domain.ToolOutputAvailable {
				t.Fatalf("the artifact needs no leave, so it should be written before the pause, got %q", tp.State)
			}
		case "cmd":
			if tp.State != domain.ToolApprovalRequested || tp.Approval == nil {
				t.Fatalf("the command should wait for leave, got %q", tp.State)
			}
			approvalID = tp.Approval.ID
		}
	}

	run2, err := mgr.Start(ctx, chat.StartRequest{
		ConversationID: convID,
		Trigger:        chat.TriggerContinue,
		Approvals:      []chat.ApprovalReply{{ApprovalID: approvalID, Approved: true}},
		Model:          env.model,
	})
	if err != nil {
		t.Fatalf("continue: %v", err)
	}
	<-run2.Done()

	if !sawBoth.Load() {
		t.Fatalf("the next step should see both calls answered")
	}
	// Written twice, the second would have taken the next free id.
	if _, _, err := env.store.GetArtifact(ctx, "notes-2", 0); err == nil {
		t.Fatalf("the artifact should be written once")
	}
}
