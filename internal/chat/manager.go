package chat

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/IMCurie/ai-chatbot/internal/attach"
	"github.com/IMCurie/ai-chatbot/internal/domain"
	"github.com/IMCurie/ai-chatbot/internal/mcp"
	"github.com/IMCurie/ai-chatbot/internal/provider"
	"github.com/IMCurie/ai-chatbot/internal/secrets"
	"github.com/IMCurie/ai-chatbot/internal/skills"
	"github.com/IMCurie/ai-chatbot/internal/store"
	"github.com/IMCurie/ai-chatbot/internal/stream"
)

type RunManager struct {
	store                 *store.Store
	attach                *attach.Store
	secrets               secrets.Store
	providers             *provider.Registry
	adapterFactory        AdapterFactory
	skills                *skills.Catalog
	mcp                   *mcp.Manager
	baseEnv               map[string]string
	dataDir               string
	appDataDir            string
	homeDir               string
	flushInterval         time.Duration
	onRunState            func(domain.ConversationID, domain.RunState)
	onConversationChanged func(domain.ConversationID)
	onModelsChanged       func(domain.ProviderID)

	stopMu sync.Mutex

	mu             sync.RWMutex
	rootCtx        context.Context
	rootCancel     context.CancelFunc
	stopping       bool
	starting       map[domain.ConversationID]struct{}
	runs           map[domain.ConversationID]*Run
	sessionAllowed map[domain.ConversationID]map[string]bool
	titleInFlight  map[domain.ConversationID]struct{}

	runWG   sync.WaitGroup
	titleWG sync.WaitGroup
}

func NewRunManager(cfg Config) (*RunManager, error) {
	if cfg.Store == nil {
		return nil, fmt.Errorf("%w: store is required", ErrInvalidRequest)
	}
	providers := cfg.Providers
	if providers == nil {
		providers = provider.NewRegistry()
	}
	flushInterval := cfg.FlushInterval
	if flushInterval <= 0 {
		flushInterval = defaultFlushInterval
	}
	appDataDir := cfg.AppDataDir
	if appDataDir == "" {
		appDataDir = cfg.DataDir
	}
	rootCtx, rootCancel := context.WithCancel(context.Background())

	return &RunManager{
		store:                 cfg.Store,
		attach:                cfg.Attach,
		secrets:               cfg.Secrets,
		providers:             providers,
		adapterFactory:        cfg.AdapterFactory,
		skills:                cfg.Skills,
		mcp:                   cfg.MCP,
		baseEnv:               maps.Clone(cfg.BaseEnv),
		dataDir:               cfg.DataDir,
		appDataDir:            appDataDir,
		homeDir:               cfg.HomeDir,
		flushInterval:         flushInterval,
		onRunState:            cfg.OnRunState,
		onConversationChanged: cfg.OnConversationChanged,
		onModelsChanged:       cfg.OnModelsChanged,
		rootCtx:               rootCtx,
		rootCancel:            rootCancel,
		starting:              make(map[domain.ConversationID]struct{}),
		runs:                  make(map[domain.ConversationID]*Run),
		sessionAllowed:        make(map[domain.ConversationID]map[string]bool),
		titleInFlight:         make(map[domain.ConversationID]struct{}),
	}, nil
}

func (m *RunManager) Start(ctx context.Context, req StartRequest) (*Run, error) {
	if err := validateStartRequest(req); err != nil {
		return nil, err
	}

	m.mu.Lock()
	if m.stopping {
		m.mu.Unlock()
		return nil, errors.New("chat: run manager is stopping")
	}
	if _, busy := m.runs[req.ConversationID]; busy {
		m.mu.Unlock()
		return nil, ErrBusy
	}
	if _, busy := m.starting[req.ConversationID]; busy {
		m.mu.Unlock()
		return nil, ErrBusy
	}
	m.starting[req.ConversationID] = struct{}{}
	m.mu.Unlock()

	committed := false
	defer func() {
		if !committed {
			m.mu.Lock()
			delete(m.starting, req.ConversationID)
			m.mu.Unlock()
		}
	}()

	prep, err := m.prepareRun(ctx, req)
	if err != nil {
		return nil, err
	}

	m.mu.Lock()
	if m.stopping {
		m.mu.Unlock()
		m.rollbackStreamingStatus(prep.assistantMsg, req.Trigger)
		return nil, errors.New("chat: run manager is stopping")
	}
	runCtx, runCancel := context.WithCancel(m.rootCtx)
	run := &Run{
		manager:       m,
		convID:        req.ConversationID,
		assistantMsg:  prep.assistantMsg,
		startedAt:     time.Now(),
		prefixBranch:  prep.prefixBranch,
		trigger:       req.Trigger,
		model:         prep.model,
		options:       req.Options,
		reqSkills:     req.Skills,
		approvals:     req.Approvals,
		maxSteps:      prep.maxSteps,
		flushInterval: m.flushInterval,
		adapter:       prep.adapter,
		toolbox:       prep.toolbox,
		policies:      prep.policies,
		assembler:     stream.NewAssembler(prep.assistantMsg.Parts),
		usage:         prep.initialUsage,
		knownToReason: prep.reasons,
		ctx:           runCtx,
		cancel:        runCancel,
		done:          make(chan struct{}),
		state:         domain.RunStarting,
		notify:        make(chan struct{}),
	}
	var summarize summarizeFunc
	if prep.summarize {
		summarize = m.thoughtSummarizer(prep.model)
	}
	run.thoughts = newThoughtWatcher(runCtx, prep.assistantMsg.Parts, lastUserText(prep.prefixBranch), summarize, run.emit)

	delete(m.starting, req.ConversationID)
	m.runs[req.ConversationID] = run
	m.runWG.Add(1)
	committed = true
	m.mu.Unlock()

	if m.onRunState != nil {
		m.onRunState(req.ConversationID, domain.RunStarting)
	}

	go run.execute()
	return run, nil
}

func (m *RunManager) Attach(id domain.ConversationID, from int) (<-chan stream.Chunk, func(), error) {
	m.mu.RLock()
	run, ok := m.runs[id]
	m.mu.RUnlock()
	if !ok {
		return nil, nil, ErrRunNotFound
	}
	ch, cancel := run.Attach(from)
	return ch, cancel, nil
}

func (m *RunManager) Stop(id domain.ConversationID) error {
	m.mu.RLock()
	run, ok := m.runs[id]
	m.mu.RUnlock()
	if !ok {
		return ErrRunNotFound
	}
	run.stop()
	return nil
}

func (m *RunManager) StopAndWait(id domain.ConversationID) {
	m.mu.RLock()
	run, ok := m.runs[id]
	m.mu.RUnlock()
	if !ok {
		return
	}
	run.stop()
	<-run.Done()
}

func (m *RunManager) StopAll() {
	m.stopMu.Lock()
	defer m.stopMu.Unlock()

	m.mu.Lock()
	m.stopping = true
	m.rootCancel()
	active := make([]*Run, 0, len(m.runs))
	for _, r := range m.runs {
		active = append(active, r)
	}
	m.mu.Unlock()

	for _, r := range active {
		r.stop()
	}
	m.runWG.Wait()
	for _, r := range active {
		<-r.Done()
	}

	m.titleWG.Wait()

	m.mu.Lock()
	m.rootCtx, m.rootCancel = context.WithCancel(context.Background())
	m.stopping = false
	m.mu.Unlock()
}

func (m *RunManager) ActiveState(id domain.ConversationID) (domain.RunState, bool) {
	m.mu.RLock()
	run, ok := m.runs[id]
	m.mu.RUnlock()
	if !ok {
		return domain.RunIdle, false
	}
	return run.State(), true
}

func (m *RunManager) ActiveStates() map[domain.ConversationID]domain.RunState {
	m.mu.RLock()
	out := make(map[domain.ConversationID]domain.RunState, len(m.runs))
	for id, run := range m.runs {
		out[id] = run.State()
	}
	m.mu.RUnlock()
	return out
}

func (m *RunManager) WorkspaceDir(id domain.ConversationID) string {
	if m.dataDir == "" || id == "" {
		return ""
	}
	return filepath.Join(m.dataDir, "workspaces", string(id))
}

func (m *RunManager) DeleteWorkspace(id domain.ConversationID) error {
	if err := id.Validate(); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidRequest, err)
	}
	m.StopAndWait(id)

	m.mu.Lock()
	delete(m.sessionAllowed, id)
	m.mu.Unlock()

	wsDir := m.WorkspaceDir(id)
	if wsDir == "" {
		return nil
	}
	if err := os.RemoveAll(wsDir); err != nil {
		return fmt.Errorf("chat: delete workspace %s: %w", id, err)
	}
	return nil
}

func (m *RunManager) removeRun(id domain.ConversationID, target *Run) {
	m.mu.Lock()
	if cur, ok := m.runs[id]; ok && cur == target {
		delete(m.runs, id)
	}
	m.mu.Unlock()
}

func (m *RunManager) allowToolForSession(id domain.ConversationID, toolName string) {
	if toolName == "" {
		return
	}
	m.mu.Lock()
	allowed := m.sessionAllowed[id]
	if allowed == nil {
		allowed = make(map[string]bool)
		m.sessionAllowed[id] = allowed
	}
	allowed[toolName] = true
	m.mu.Unlock()
}

func (m *RunManager) snapshotSessionAllowed(id domain.ConversationID) map[string]bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	src := m.sessionAllowed[id]
	if len(src) == 0 {
		return nil
	}
	return maps.Clone(src)
}

type preparedRun struct {
	assistantMsg domain.Message
	prefixBranch []domain.Message
	model        domain.ModelRef
	maxSteps     int
	adapter      provider.Adapter
	toolbox      *runToolbox
	policies     map[string]domain.ApprovalMode
	initialUsage domain.Usage
	summarize    bool
	reasons      bool // the model is known to think
}

func (m *RunManager) prepareRun(ctx context.Context, req StartRequest) (*preparedRun, error) {
	settings, err := m.store.GetAppSettings(ctx)
	if err != nil {
		return nil, fmt.Errorf("chat: load settings: %w", err)
	}
	maxSteps := settings.MaxSteps
	if maxSteps <= 0 {
		maxSteps = domain.DefaultAppSettings().MaxSteps
	}

	policies, err := m.loadToolPolicies(ctx)
	if err != nil {
		return nil, err
	}

	var (
		conv         domain.Conversation
		assistantMsg domain.Message
		prefixBranch []domain.Message
		modelRef     = req.Model
		initialUsage domain.Usage
		adapter      provider.Adapter
	)

	switch req.Trigger {
	case TriggerSubmit:
		adapter, err = m.newAdapter(ctx, modelRef.Provider)
		if err != nil {
			return nil, err
		}
		conv, assistantMsg, prefixBranch, err = m.prepareSubmit(ctx, req)
	case TriggerRegenerate:
		adapter, err = m.newAdapter(ctx, modelRef.Provider)
		if err != nil {
			return nil, err
		}
		conv, assistantMsg, prefixBranch, err = m.prepareRegenerate(ctx, req)
	case TriggerContinue:
		conv, assistantMsg, prefixBranch, modelRef, adapter, err = m.prepareContinue(ctx, req)
		if err == nil && assistantMsg.Usage != nil {
			initialUsage = *assistantMsg.Usage
		}
	default:
		return nil, fmt.Errorf("%w: unsupported trigger %q", ErrInvalidRequest, req.Trigger)
	}
	if err != nil {
		return nil, err
	}

	caps := m.resolveModelCaps(ctx, modelRef)
	toolbox, err := m.buildToolbox(conv, assistantMsg.ID, prefixBranch, assistantMsg.Parts, caps, settings, req.Options)
	if err != nil {
		m.rollbackStreamingStatus(assistantMsg, req.Trigger)
		return nil, err
	}

	return &preparedRun{
		assistantMsg: assistantMsg,
		prefixBranch: prefixBranch,
		model:        modelRef,
		maxSteps:     maxSteps,
		adapter:      adapter,
		toolbox:      toolbox,
		policies:     policies,
		initialUsage: initialUsage,
		summarize:    settings.SummarizeThinking,
		reasons:      caps.Reasoning,
	}, nil
}

func (m *RunManager) rollbackStreamingStatus(msg domain.Message, trigger Trigger) {
	if msg.ID == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), persistTimeout)
	defer cancel()
	if trigger == TriggerContinue {
		msg.Status = domain.StatusAwaitingApproval
	} else {
		msg.Status = domain.StatusError
	}
	_ = m.store.UpdateMessage(ctx, msg)
}

func (m *RunManager) prepareSubmit(ctx context.Context, req StartRequest) (domain.Conversation, domain.Message, []domain.Message, error) {
	if req.ParentID != nil {
		parent, err := m.store.GetMessage(ctx, *req.ParentID)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) || errors.Is(err, store.ErrInvalidInput) {
				return domain.Conversation{}, domain.Message{}, nil, fmt.Errorf("%w: parent message not found", ErrInvalidRequest)
			}
			return domain.Conversation{}, domain.Message{}, nil, fmt.Errorf("chat: load parent message: %w", err)
		}
		if parent.ConversationID != req.ConversationID {
			return domain.Conversation{}, domain.Message{}, nil, fmt.Errorf("%w: parent belongs to different conversation", ErrInvalidRequest)
		}
	}

	if _, err := m.store.CreateConversation(ctx, domain.Conversation{ID: req.ConversationID, Temporary: req.Temporary, SystemPrompt: req.SystemPrompt}); err != nil {
		return domain.Conversation{}, domain.Message{}, nil, fmt.Errorf("chat: create conversation: %w", err)
	}
	if err := m.store.UpdateConversationModel(ctx, req.ConversationID, &req.Model); err != nil {
		return domain.Conversation{}, domain.Message{}, nil, fmt.Errorf("chat: update conversation model: %w", err)
	}

	userParts := make([]domain.Part, 0, len(req.UserMessage.Files)+1)
	for _, fp := range req.UserMessage.Files {
		userParts = append(userParts, fp)
	}
	if req.UserMessage.Text != "" {
		userParts = append(userParts, domain.TextPart{Text: req.UserMessage.Text})
	}

	userMsg := domain.Message{
		ID:             req.UserMessage.ID,
		ConversationID: req.ConversationID,
		ParentID:       req.ParentID,
		Role:           domain.RoleUser,
		Parts:          userParts,
		Status:         domain.StatusComplete,
	}
	if _, err := m.store.InsertMessage(ctx, userMsg); err != nil {
		if errors.Is(err, store.ErrInvalidInput) || errors.Is(err, store.ErrNotFound) {
			return domain.Conversation{}, domain.Message{}, nil, fmt.Errorf("%w: %v", ErrInvalidRequest, err)
		}
		return domain.Conversation{}, domain.Message{}, nil, fmt.Errorf("chat: insert user message: %w", err)
	}

	parentID := req.UserMessage.ID
	modelRef := req.Model
	assistantMsg := domain.Message{
		ID:             domain.NewMessageID(),
		ConversationID: req.ConversationID,
		ParentID:       &parentID,
		Role:           domain.RoleAssistant,
		Parts:          []domain.Part{},
		Model:          &modelRef,
		Status:         domain.StatusStreaming,
	}
	if _, err := m.store.InsertMessage(ctx, assistantMsg); err != nil {
		return domain.Conversation{}, domain.Message{}, nil, fmt.Errorf("chat: insert assistant message: %w", err)
	}
	if err := m.store.UpdateActiveLeaf(ctx, req.ConversationID, &assistantMsg.ID); err != nil {
		m.rollbackStreamingStatus(assistantMsg, TriggerSubmit)
		return domain.Conversation{}, domain.Message{}, nil, fmt.Errorf("chat: update active leaf: %w", err)
	}

	conv, err := m.store.GetConversation(ctx, req.ConversationID)
	if err != nil {
		m.rollbackStreamingStatus(assistantMsg, TriggerSubmit)
		return domain.Conversation{}, domain.Message{}, nil, fmt.Errorf("chat: load conversation: %w", err)
	}
	branch, err := m.store.GetBranch(ctx, req.ConversationID, parentID)
	if err != nil {
		m.rollbackStreamingStatus(assistantMsg, TriggerSubmit)
		return domain.Conversation{}, domain.Message{}, nil, fmt.Errorf("chat: load branch: %w", err)
	}
	return conv, assistantMsg, branch, nil
}

func (m *RunManager) prepareRegenerate(ctx context.Context, req StartRequest) (domain.Conversation, domain.Message, []domain.Message, error) {
	target, err := m.store.GetMessage(ctx, *req.RegenerateID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return domain.Conversation{}, domain.Message{}, nil, fmt.Errorf("%w: regenerate message not found", ErrInvalidRequest)
		}
		return domain.Conversation{}, domain.Message{}, nil, fmt.Errorf("chat: load regenerate target: %w", err)
	}
	if target.ConversationID != req.ConversationID || target.Role != domain.RoleAssistant {
		return domain.Conversation{}, domain.Message{}, nil, fmt.Errorf("%w: regenerate target must be an assistant message in the conversation", ErrInvalidRequest)
	}

	if err := m.store.UpdateConversationModel(ctx, req.ConversationID, &req.Model); err != nil {
		return domain.Conversation{}, domain.Message{}, nil, fmt.Errorf("chat: update conversation model: %w", err)
	}

	modelRef := req.Model
	assistantMsg := domain.Message{
		ID:             domain.NewMessageID(),
		ConversationID: req.ConversationID,
		ParentID:       target.ParentID,
		Role:           domain.RoleAssistant,
		Parts:          []domain.Part{},
		Model:          &modelRef,
		Status:         domain.StatusStreaming,
	}
	if _, err := m.store.InsertMessage(ctx, assistantMsg); err != nil {
		return domain.Conversation{}, domain.Message{}, nil, fmt.Errorf("chat: insert regenerated message: %w", err)
	}
	if err := m.store.UpdateActiveLeaf(ctx, req.ConversationID, &assistantMsg.ID); err != nil {
		m.rollbackStreamingStatus(assistantMsg, TriggerRegenerate)
		return domain.Conversation{}, domain.Message{}, nil, fmt.Errorf("chat: update active leaf: %w", err)
	}

	conv, err := m.store.GetConversation(ctx, req.ConversationID)
	if err != nil {
		m.rollbackStreamingStatus(assistantMsg, TriggerRegenerate)
		return domain.Conversation{}, domain.Message{}, nil, fmt.Errorf("chat: load conversation: %w", err)
	}
	var branch []domain.Message
	if target.ParentID != nil {
		branch, err = m.store.GetBranch(ctx, req.ConversationID, *target.ParentID)
		if err != nil {
			m.rollbackStreamingStatus(assistantMsg, TriggerRegenerate)
			return domain.Conversation{}, domain.Message{}, nil, fmt.Errorf("chat: load branch: %w", err)
		}
	}
	return conv, assistantMsg, branch, nil
}

func (m *RunManager) prepareContinue(ctx context.Context, req StartRequest) (domain.Conversation, domain.Message, []domain.Message, domain.ModelRef, provider.Adapter, error) {
	conv, err := m.store.GetConversation(ctx, req.ConversationID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return domain.Conversation{}, domain.Message{}, nil, domain.ModelRef{}, nil, fmt.Errorf("%w: conversation not found", ErrInvalidRequest)
		}
		return domain.Conversation{}, domain.Message{}, nil, domain.ModelRef{}, nil, fmt.Errorf("chat: load conversation: %w", err)
	}
	if conv.ActiveLeafID == nil {
		return domain.Conversation{}, domain.Message{}, nil, domain.ModelRef{}, nil, fmt.Errorf("%w: conversation has no active leaf", ErrInvalidRequest)
	}

	existing, err := m.store.GetMessage(ctx, *conv.ActiveLeafID)
	if err != nil {
		return domain.Conversation{}, domain.Message{}, nil, domain.ModelRef{}, nil, fmt.Errorf("chat: load active message: %w", err)
	}
	if existing.ConversationID != req.ConversationID || existing.Role != domain.RoleAssistant || existing.Status != domain.StatusAwaitingApproval {
		return domain.Conversation{}, domain.Message{}, nil, domain.ModelRef{}, nil, fmt.Errorf("%w: active message is not awaiting approval", ErrInvalidRequest)
	}

	if err := validateApprovalReplies(existing.Parts, req.Approvals); err != nil {
		return domain.Conversation{}, domain.Message{}, nil, domain.ModelRef{}, nil, err
	}

	modelRef := req.Model
	if modelRef.Provider == "" || strings.TrimSpace(modelRef.Model) == "" {
		if existing.Model == nil || existing.Model.Provider == "" || strings.TrimSpace(existing.Model.Model) == "" {
			return domain.Conversation{}, domain.Message{}, nil, domain.ModelRef{}, nil, fmt.Errorf("%w: model is required", ErrInvalidRequest)
		}
		modelRef = *existing.Model
	}

	adapter, err := m.newAdapter(ctx, modelRef.Provider)
	if err != nil {
		return domain.Conversation{}, domain.Message{}, nil, domain.ModelRef{}, nil, err
	}

	existing.Status = domain.StatusStreaming
	existing.ErrorText = ""
	if err := m.store.UpdateMessage(ctx, existing); err != nil {
		return domain.Conversation{}, domain.Message{}, nil, domain.ModelRef{}, nil, fmt.Errorf("chat: mark continuing message streaming: %w", err)
	}

	var branch []domain.Message
	if existing.ParentID != nil {
		branch, err = m.store.GetBranch(ctx, req.ConversationID, *existing.ParentID)
		if err != nil {
			m.rollbackStreamingStatus(existing, TriggerContinue)
			return domain.Conversation{}, domain.Message{}, nil, domain.ModelRef{}, nil, fmt.Errorf("chat: load branch: %w", err)
		}
	}
	return conv, existing, branch, modelRef, adapter, nil
}

func (m *RunManager) newAdapter(ctx context.Context, providerID domain.ProviderID) (provider.Adapter, error) {
	cfg, err := m.store.GetProvider(ctx, providerID)
	if err != nil {
		return nil, fmt.Errorf("chat: load provider %q: %w", providerID, err)
	}
	var apiKey string
	if m.secrets != nil {
		raw, err := m.secrets.Get(secrets.ProviderKey(cfg.ID))
		if err != nil && !errors.Is(err, secrets.ErrNotFound) {
			return nil, fmt.Errorf("chat: load provider key %q: %w", providerID, err)
		}
		apiKey = strings.TrimSpace(string(raw))
	}
	if m.adapterFactory != nil {
		return m.adapterFactory(cfg, apiKey)
	}
	return m.providers.New(cfg, apiKey)
}

// learnReasoning marks a model that was not known to think as one that does,
// once a reply from it holds thinking, so the app offers its thinking options.
func (m *RunManager) learnReasoning(ref domain.ModelRef, parts []domain.Part) {
	thought := false
	for _, p := range parts {
		if rp, ok := p.(domain.ReasoningPart); ok && strings.TrimSpace(rp.Text) != "" {
			thought = true
			break
		}
	}
	if !thought {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), persistTimeout)
	defer cancel()
	if changed, err := m.store.MarkModelReasoning(ctx, ref); err == nil && changed && m.onModelsChanged != nil {
		m.onModelsChanged(ref.Provider)
	}
}

func (m *RunManager) resolveModelCaps(ctx context.Context, ref domain.ModelRef) domain.ModelCaps {
	models, err := m.store.ListModels(ctx, ref.Provider)
	if err != nil {
		return domain.ModelCaps{Tools: true}
	}
	for _, info := range models {
		if info.Ref.Model == ref.Model {
			return info.Caps
		}
	}
	return domain.ModelCaps{Tools: true}
}

func (m *RunManager) loadToolPolicies(ctx context.Context) (map[string]domain.ApprovalMode, error) {
	list, err := m.store.ListToolPolicies(ctx)
	if err != nil {
		return nil, fmt.Errorf("chat: load tool policies: %w", err)
	}
	policies := make(map[string]domain.ApprovalMode, len(list))
	for _, p := range list {
		policies[p.Tool] = p.Mode
	}
	if m.mcp != nil {
		policies = m.mcp.WithServerApprovals(policies)
	}
	return policies, nil
}

func validateStartRequest(req StartRequest) error {
	if err := req.ConversationID.Validate(); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidRequest, err)
	}
	if !req.Trigger.Valid() {
		return fmt.Errorf("%w: invalid trigger %q", ErrInvalidRequest, req.Trigger)
	}

	if req.Trigger != TriggerContinue || req.Model.Provider != "" || strings.TrimSpace(req.Model.Model) != "" {
		if err := req.Model.Provider.Validate(); err != nil {
			return fmt.Errorf("%w: %v", ErrInvalidRequest, err)
		}
		if strings.TrimSpace(req.Model.Model) == "" {
			return fmt.Errorf("%w: model is required", ErrInvalidRequest)
		}
	}

	switch req.Trigger {
	case TriggerSubmit:
		if req.UserMessage == nil {
			return fmt.Errorf("%w: userMessage is required for submit", ErrInvalidRequest)
		}
		if err := req.UserMessage.ID.Validate(); err != nil {
			return fmt.Errorf("%w: %v", ErrInvalidRequest, err)
		}
		if strings.TrimSpace(req.UserMessage.Text) == "" && len(req.UserMessage.Files) == 0 {
			return fmt.Errorf("%w: userMessage must have text or files", ErrInvalidRequest)
		}
		if req.ParentID != nil {
			if err := req.ParentID.Validate(); err != nil {
				return fmt.Errorf("%w: %v", ErrInvalidRequest, err)
			}
		}
		for _, sk := range req.Skills {
			if err := sk.Validate(); err != nil {
				return fmt.Errorf("%w: %v", ErrInvalidRequest, err)
			}
		}

	case TriggerRegenerate:
		if req.RegenerateID == nil {
			return fmt.Errorf("%w: regenerateId is required for regenerate", ErrInvalidRequest)
		}
		if err := req.RegenerateID.Validate(); err != nil {
			return fmt.Errorf("%w: %v", ErrInvalidRequest, err)
		}

	case TriggerContinue:
		if len(req.Approvals) == 0 {
			return fmt.Errorf("%w: approvals are required for continue", ErrInvalidRequest)
		}
	}

	return nil
}

func validateApprovalReplies(parts []domain.Part, replies []ApprovalReply) error {
	pending := make(map[string]struct{})
	for _, p := range parts {
		tp, ok := p.(domain.ToolPart)
		if ok && tp.State == domain.ToolApprovalRequested && tp.Approval != nil && tp.Approval.ID != "" {
			pending[tp.Approval.ID] = struct{}{}
		}
	}
	if len(pending) == 0 {
		return fmt.Errorf("%w: no pending tool approvals on active message", ErrInvalidRequest)
	}

	seen := make(map[string]struct{}, len(replies))
	for _, rep := range replies {
		if rep.ApprovalID == "" {
			return fmt.Errorf("%w: approvalId is required", ErrInvalidRequest)
		}
		if _, dup := seen[rep.ApprovalID]; dup {
			return fmt.Errorf("%w: duplicate approvalId %q", ErrInvalidRequest, rep.ApprovalID)
		}
		if _, ok := pending[rep.ApprovalID]; !ok {
			return fmt.Errorf("%w: unknown approvalId %q", ErrInvalidRequest, rep.ApprovalID)
		}
		seen[rep.ApprovalID] = struct{}{}
	}
	if len(seen) != len(pending) {
		return fmt.Errorf("%w: expected %d approval replies, got %d", ErrInvalidRequest, len(pending), len(seen))
	}
	return nil
}
