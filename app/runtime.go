package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/IMCurie/ai-chatbot/internal/attach"
	"github.com/IMCurie/ai-chatbot/internal/chat"
	"github.com/IMCurie/ai-chatbot/internal/domain"
	"github.com/IMCurie/ai-chatbot/internal/mcp"
	"github.com/IMCurie/ai-chatbot/internal/provider"
	"github.com/IMCurie/ai-chatbot/internal/secrets"
	"github.com/IMCurie/ai-chatbot/internal/shellenv"
	"github.com/IMCurie/ai-chatbot/internal/skills"
	"github.com/IMCurie/ai-chatbot/internal/store"
	"github.com/egoist/mygo"
)

const (
	OAuthRedirectURI  = "aichatbot://oauth/callback"
	defaultAppVersion = "0.1.0-dev"
	mcpBlobSettingKey = "mcp:blob:"
)

type RuntimeOptions struct {
	Version        string
	DataDir        string
	AppDataDir     string
	HomeDir        string
	Secrets        secrets.Store
	AdapterFactory chat.AdapterFactory
	BaseEnv        map[string]string
	SkipShellEnv   bool
	HTTPClient     *http.Client
	// SkillsCodeloadURL and SkillsSearchURL override GitHub's codeload and
	// skills.sh for remote skill installs; empty means the real services.
	SkillsCodeloadURL string
	SkillsSearchURL   string
	OpenExternal      func(url string) error
	OpenPath          func(path string) error
	ShowItemInFolder  func(path string)
	TrashItem         func(path string) error
	PickFiles         func(parent *mygo.Window) ([]string, error)
	PickFolder        func(parent *mygo.Window) (string, error)
	PickSkillSource   func(parent *mygo.Window) (string, error)
	// SaveFile asks where to save a file; "" means canceled.
	SaveFile         func(parent *mygo.Window, defaultName string) (string, error)
	ConfirmToolCall  func(parent *mygo.Window, serverID domain.ServerID, toolName string, args json.RawMessage) (bool, error)
	WatchFiles       func(ctx context.Context, path string, opts mygo.FileWatchOptions) (*mygo.FileWatcher, error)
	OnOpenSettings   func()
	OnRunState       func(convID domain.ConversationID, state domain.RunState)
	EmitConversation func(ConversationChangedEvent)
	EmitRunState     func(RunStateEvent)
	EmitMCPStatus    func(MCPStatusEvent)
	EmitModels       func(ModelsChangedEvent)
	EmitSkills       func(SkillsChangedEvent)
	EmitSettings     func(SettingsChangedEvent)
	EmitUpdate       func(UpdateAvailableEvent)
	EmitUIAction     func(UIActionEvent)
}

type Runtime struct {
	version        string
	dataDir        string
	appDataDir     string
	homeDir        string
	installedDir   string
	store          *store.Store
	attach         *attach.Store
	secrets        secrets.Store
	providers      *provider.Registry
	adapterFactory chat.AdapterFactory
	skills         *skills.Catalog
	mcp            *mcp.Manager
	runs           *chat.RunManager
	baseEnv        map[string]string
	skillFetcher   skills.Fetcher
	skillsSearch   string
	skillsHTTP     *http.Client

	openExternal     func(url string) error
	openPath         func(path string) error
	showItemInFolder func(path string)
	trashItem        func(path string) error
	pickFiles        func(parent *mygo.Window) ([]string, error)
	pickFolder       func(parent *mygo.Window) (string, error)
	pickSkillSource  func(parent *mygo.Window) (string, error)
	saveFile         func(parent *mygo.Window, defaultName string) (string, error)
	confirmToolCall  func(parent *mygo.Window, serverID domain.ServerID, toolName string, args json.RawMessage) (bool, error)
	watchFiles       func(ctx context.Context, path string, opts mygo.FileWatchOptions) (*mygo.FileWatcher, error)

	hookMu           sync.RWMutex
	onOpenSettings   func()
	onRunState       func(convID domain.ConversationID, state domain.RunState)
	emitConversation func(ConversationChangedEvent)
	emitRunState     func(RunStateEvent)
	emitMCPStatus    func(MCPStatusEvent)
	emitModels       func(ModelsChangedEvent)
	emitSkills       func(SkillsChangedEvent)
	emitSettings     func(SettingsChangedEvent)
	emitUpdate       func(UpdateAvailableEvent)
	emitUIAction     func(UIActionEvent)

	mcpUnsub     func()
	watchMu      sync.Mutex
	watchCancel  context.CancelFunc
	watchWG      sync.WaitGroup
	watchStarted bool
	watchClosed  bool
	closeOnce    sync.Once

	Health       *HealthService
	Chat         *ChatService
	Conversation *ConversationService
	Provider     *ProviderService
	MCP          *MCPService
	Artifact     *ArtifactService
	Attachment   *AttachmentService
	Skill        *SkillService
	Workspace    *WorkspaceService
	Settings     *SettingsService
}

func NewPlaceholderRuntime(version string) *Runtime {
	rt := &Runtime{version: version}
	rt.initServices()
	return rt
}

func OpenRuntime(ctx context.Context, opts RuntimeOptions) (*Runtime, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	version := opts.Version
	if version == "" {
		version = defaultAppVersion
	}

	dataDir := opts.DataDir
	if dataDir == "" {
		dir, err := mygo.App.Path(mygo.PathUserData)
		if err != nil {
			return nil, fmt.Errorf("app: resolve user data dir: %w", err)
		}
		if err := migrateLegacyDataDir(dir); err != nil {
			return nil, err
		}
		dataDir = dir
	}
	absDataDir, err := filepath.Abs(dataDir)
	if err != nil {
		return nil, fmt.Errorf("app: resolve data dir: %w", err)
	}
	if err := os.MkdirAll(absDataDir, 0o755); err != nil {
		return nil, fmt.Errorf("app: create data dir: %w", err)
	}

	appDataDir := opts.AppDataDir
	if appDataDir == "" {
		appDataDir = absDataDir
	}

	homeDir := opts.HomeDir
	if homeDir == "" {
		if h, err := os.UserHomeDir(); err == nil {
			homeDir = h
		}
	}

	dbPath := filepath.Join(absDataDir, dbFileName)
	st, err := store.Open(ctx, dbPath)
	if err != nil {
		return nil, fmt.Errorf("app: open store: %w", err)
	}
	if _, err := st.RecoverStreamingMessages(ctx); err != nil {
		_ = st.Close()
		return nil, fmt.Errorf("app: recover streaming messages: %w", err)
	}

	attStore, err := attach.New(filepath.Join(absDataDir, "attachments"))
	if err != nil {
		_ = st.Close()
		return nil, fmt.Errorf("app: open attachments: %w", err)
	}

	installedSkillsDir := filepath.Join(absDataDir, "skills")
	if err := os.MkdirAll(installedSkillsDir, 0o755); err != nil {
		_ = st.Close()
		return nil, fmt.Errorf("app: create skills dir: %w", err)
	}

	sec := opts.Secrets
	if sec == nil {
		sec = NewSecretsAdapter(mygo.Secrets)
	}

	baseEnv := maps.Clone(opts.BaseEnv)
	if baseEnv == nil {
		if opts.SkipShellEnv {
			baseEnv = currentProcessEnv()
		} else {
			envCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			loaded, _ := shellenv.Load(envCtx)
			cancel()
			baseEnv = loaded
		}
	}

	settings, err := st.GetAppSettings(ctx)
	if err != nil {
		_ = st.Close()
		return nil, fmt.Errorf("app: load app settings: %w", err)
	}

	skillStates, err := st.GetSkillStates(ctx)
	if err != nil {
		_ = st.Close()
		return nil, fmt.Errorf("app: load skill states: %w", err)
	}
	catalog := skills.NewCatalog(installedSkillsDir, settings.LinkedSkillDirs)
	if _, err := catalog.Rescan(skillStates); err != nil {
		_ = st.Close()
		return nil, fmt.Errorf("app: initial skill scan: %w", err)
	}

	rt := &Runtime{
		version:          version,
		dataDir:          absDataDir,
		appDataDir:       appDataDir,
		homeDir:          homeDir,
		installedDir:     installedSkillsDir,
		store:            st,
		attach:           attStore,
		secrets:          sec,
		providers:        provider.NewRegistry(),
		adapterFactory:   opts.AdapterFactory,
		skills:           catalog,
		baseEnv:          baseEnv,
		skillFetcher:     skills.Fetcher{Client: remoteSkillClient(opts.HTTPClient), CodeloadURL: opts.SkillsCodeloadURL},
		skillsSearch:     opts.SkillsSearchURL,
		skillsHTTP:       remoteSkillClient(opts.HTTPClient),
		openExternal:     opts.OpenExternal,
		openPath:         opts.OpenPath,
		showItemInFolder: opts.ShowItemInFolder,
		trashItem:        opts.TrashItem,
		pickFiles:        opts.PickFiles,
		pickFolder:       opts.PickFolder,
		pickSkillSource:  opts.PickSkillSource,
		saveFile:         opts.SaveFile,
		confirmToolCall:  opts.ConfirmToolCall,
		watchFiles:       opts.WatchFiles,
		onOpenSettings:   opts.OnOpenSettings,
		onRunState:       opts.OnRunState,
		emitConversation: opts.EmitConversation,
		emitRunState:     opts.EmitRunState,
		emitMCPStatus:    opts.EmitMCPStatus,
		emitModels:       opts.EmitModels,
		emitSkills:       opts.EmitSkills,
		emitSettings:     opts.EmitSettings,
		emitUpdate:       opts.EmitUpdate,
		emitUIAction:     opts.EmitUIAction,
	}
	rt.applyDefaultPlatformFuncs()

	mcpMgr := mcp.NewManager(mcp.ManagerOptions{
		BaseEnv:       baseEnv,
		Secrets:       sec,
		Blobs:         storeBlobAdapter{store: st},
		HTTPClient:    opts.HTTPClient,
		ClientName:    AppName,
		ClientVersion: version,
	})
	rt.mcp = mcpMgr
	rt.mcpUnsub = mcpMgr.OnStatusChange(func(st mcp.ServerStatus) {
		rt.broadcastMCPStatus(MCPStatusEvent{
			ServerID:  string(st.ServerID),
			State:     string(st.State),
			Error:     st.Error,
			ToolCount: st.ToolCount,
		})
	})

	runMgr, err := chat.NewRunManager(chat.Config{
		Store:          st,
		Attach:         attStore,
		Secrets:        sec,
		Providers:      rt.providers,
		AdapterFactory: opts.AdapterFactory,
		Skills:         catalog,
		MCP:            mcpMgr,
		BaseEnv:        baseEnv,
		DataDir:        absDataDir,
		AppDataDir:     appDataDir,
		HomeDir:        homeDir,
		OnRunState: func(convID domain.ConversationID, state domain.RunState) {
			rt.broadcastRunState(RunStateEvent{
				ConversationID: string(convID),
				State:          string(state),
			})
			rt.hookMu.RLock()
			hook := rt.onRunState
			rt.hookMu.RUnlock()
			if hook != nil {
				hook(convID, state)
			}
		},
		OnConversationChanged: func(convID domain.ConversationID) {
			rt.broadcastConversationChanged(ConversationChangedEvent{
				ConversationID: string(convID),
			})
		},
		OnModelsChanged: func(pid domain.ProviderID) {
			rt.broadcastModelsChanged(string(pid))
		},
	})
	if err != nil {
		rt.mcpUnsub()
		_ = st.Close()
		return nil, fmt.Errorf("app: create run manager: %w", err)
	}
	rt.runs = runMgr
	rt.initServices()

	// Temporary chats last until the app quits; clear any a crash left behind.
	if ids, err := st.DeleteTemporaryConversations(ctx); err == nil {
		for _, id := range ids {
			_ = runMgr.DeleteWorkspace(id)
		}
	}

	return rt, nil
}

func (r *Runtime) initServices() {
	r.Health = NewHealthService(r.version)
	r.Chat = &ChatService{rt: r}
	r.Conversation = &ConversationService{rt: r}
	r.Provider = &ProviderService{rt: r}
	r.MCP = &MCPService{rt: r}
	r.Artifact = &ArtifactService{rt: r}
	r.Attachment = &AttachmentService{rt: r}
	r.Skill = &SkillService{rt: r}
	r.Workspace = &WorkspaceService{rt: r}
	r.Settings = &SettingsService{rt: r}
}

func (r *Runtime) BindAll() {
	mygo.Bind(
		r.Health,
		r.Chat,
		r.Conversation,
		r.Provider,
		r.MCP,
		r.Artifact,
		r.Attachment,
		r.Skill,
		r.Workspace,
		r.Settings,
	)
}

func (r *Runtime) applyDefaultPlatformFuncs() {
	if r.openExternal == nil {
		r.openExternal = mygo.Shell.OpenExternal
	}
	if r.openPath == nil {
		r.openPath = mygo.Shell.OpenPath
	}
	if r.showItemInFolder == nil {
		r.showItemInFolder = mygo.Shell.ShowItemInFolder
	}
	if r.trashItem == nil {
		r.trashItem = mygo.Shell.TrashItem
	}
	if r.pickFiles == nil {
		r.pickFiles = func(parent *mygo.Window) ([]string, error) {
			return mygo.Dialog.Open(mygo.OpenDialogOptions{
				Parent:   parent,
				Title:    "Attach Files",
				Multiple: true,
			})
		}
	}
	if r.pickFolder == nil {
		r.pickFolder = func(parent *mygo.Window) (string, error) {
			paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
				Parent:    parent,
				Title:     "Select Skills Folder",
				Directory: true,
			})
			if err != nil || len(paths) == 0 {
				return "", err
			}
			return paths[0], nil
		}
	}
	if r.pickSkillSource == nil {
		r.pickSkillSource = func(parent *mygo.Window) (string, error) {
			paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
				Parent: parent,
				Title:  "Select Skill Archive",
				Filters: []mygo.FileFilter{
					{Name: "Skill Archives", Extensions: []string{"skill", "zip"}},
				},
			})
			if err != nil || len(paths) == 0 {
				return "", err
			}
			return paths[0], nil
		}
	}
	if r.saveFile == nil {
		r.saveFile = func(parent *mygo.Window, defaultName string) (string, error) {
			return mygo.Dialog.Save(mygo.SaveDialogOptions{
				Parent:            parent,
				Title:             "Export Chat",
				DefaultPath:       defaultName,
				CreateDirectories: true,
				Filters:           []mygo.FileFilter{{Name: "Markdown", Extensions: []string{"md"}}},
			})
		}
	}
	if r.confirmToolCall == nil {
		r.confirmToolCall = defaultConfirmToolCall
	}
	if r.watchFiles == nil {
		r.watchFiles = mygo.WatchFiles
	}
	if r.emitConversation == nil {
		r.emitConversation = func(ev ConversationChangedEvent) { _ = EventConversationChanged.Broadcast(ev) }
	}
	if r.emitRunState == nil {
		r.emitRunState = func(ev RunStateEvent) { _ = EventRunState.Broadcast(ev) }
	}
	if r.emitMCPStatus == nil {
		r.emitMCPStatus = func(ev MCPStatusEvent) { _ = EventMCPStatus.Broadcast(ev) }
	}
	if r.emitModels == nil {
		r.emitModels = func(ev ModelsChangedEvent) { _ = EventModelsChanged.Broadcast(ev) }
	}
	if r.emitSkills == nil {
		r.emitSkills = func(ev SkillsChangedEvent) { _ = EventSkillsChanged.Broadcast(ev) }
	}
	if r.emitSettings == nil {
		r.emitSettings = func(ev SettingsChangedEvent) { _ = EventSettingsChanged.Broadcast(ev) }
	}
	if r.emitUpdate == nil {
		r.emitUpdate = func(ev UpdateAvailableEvent) { _ = EventUpdateAvailable.Broadcast(ev) }
	}
	if r.emitUIAction == nil {
		r.emitUIAction = func(ev UIActionEvent) { _ = EventUIAction.Broadcast(ev) }
	}
}

func (r *Runtime) StartMCP(ctx context.Context) error {
	if r.mcp == nil || r.store == nil {
		return nil
	}
	servers, err := r.store.ListMCPServers(ctx)
	if err != nil {
		return fmt.Errorf("app: list mcp servers: %w", err)
	}
	return r.mcp.Start(ctx, servers)
}

func (r *Runtime) StartSkillWatchers(ctx context.Context) error {
	r.watchMu.Lock()
	defer r.watchMu.Unlock()
	if r.watchClosed {
		return nil
	}
	r.watchStarted = true
	return r.syncSkillWatchersLocked(ctx)
}

func (r *Runtime) syncSkillWatchers(ctx context.Context) error {
	r.watchMu.Lock()
	defer r.watchMu.Unlock()
	return r.syncSkillWatchersLocked(ctx)
}

func (r *Runtime) syncSkillWatchersLocked(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if r.watchClosed || !r.watchStarted || r.store == nil || r.watchFiles == nil {
		return nil
	}

	settings, err := r.store.GetAppSettings(ctx)
	if err != nil {
		return err
	}

	dirs := make([]string, 0, 1+len(settings.LinkedSkillDirs))
	if r.installedDir != "" {
		dirs = append(dirs, r.installedDir)
	}
	for _, d := range settings.LinkedSkillDirs {
		cleaned := strings.TrimSpace(d)
		if cleaned == "" {
			continue
		}
		if info, statErr := os.Stat(cleaned); statErr == nil && info.IsDir() {
			if !slices.Contains(dirs, cleaned) {
				dirs = append(dirs, cleaned)
			}
		}
	}

	r.stopSkillWatchersLocked()

	watchCtx, cancel := context.WithCancel(context.Background())
	r.watchCancel = cancel

	for _, dir := range dirs {
		watcher, watchErr := r.watchFiles(watchCtx, dir, mygo.FileWatchOptions{
			Recursive: true,
			Ignore: func(path string, isDir bool) bool {
				base := filepath.Base(path)
				return isDir && (base == ".git" || base == "node_modules")
			},
			Debounce: 150 * time.Millisecond,
			MaxDelay: 500 * time.Millisecond,
		})
		if watchErr != nil {
			continue
		}

		r.watchWG.Add(1)
		go func(w *mygo.FileWatcher) {
			defer r.watchWG.Done()
			defer w.Close()
			for {
				events, nextErr := w.Next(watchCtx)
				if nextErr != nil {
					return
				}
				if len(events) == 0 {
					continue
				}
				if _, rescanErr := r.rescanSkills(watchCtx); rescanErr == nil {
					r.broadcastSkillsChanged()
				}
			}
		}(watcher)
	}
	return nil
}

func (r *Runtime) stopSkillWatchersLocked() {
	cancel := r.watchCancel
	r.watchCancel = nil
	if cancel != nil {
		cancel()
	}
	r.watchWG.Wait()
}

func (r *Runtime) closeSkillWatchers() {
	r.watchMu.Lock()
	r.watchClosed = true
	r.stopSkillWatchersLocked()
	r.watchMu.Unlock()
}

func (r *Runtime) Close(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	var closeErr error
	r.closeOnce.Do(func() {
		r.closeSkillWatchers()
		if r.runs != nil {
			r.runs.StopAll()
		}
		if r.mcpUnsub != nil {
			r.mcpUnsub()
		}
		if r.mcp != nil {
			stopCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			_ = r.mcp.Stop(stopCtx)
			cancel()
		}
		if r.store != nil {
			closeErr = r.store.Close()
		}
	})
	return closeErr
}

func (r *Runtime) SetDesktopHooks(onOpenSettings func(), onRunState func(domain.ConversationID, domain.RunState)) {
	r.hookMu.Lock()
	r.onOpenSettings = onOpenSettings
	r.onRunState = onRunState
	r.hookMu.Unlock()
}

func (r *Runtime) Store() *store.Store          { return r.store }
func (r *Runtime) Attach() *attach.Store        { return r.attach }
func (r *Runtime) Secrets() secrets.Store       { return r.secrets }
func (r *Runtime) MCPManager() *mcp.Manager     { return r.mcp }
func (r *Runtime) RunManager() *chat.RunManager { return r.runs }
func (r *Runtime) DataDir() string              { return r.dataDir }

func (r *Runtime) newAdapter(cfg domain.ProviderConfig, apiKey string) (provider.Adapter, error) {
	if r.adapterFactory != nil {
		return r.adapterFactory(cfg, apiKey)
	}
	return r.providers.New(cfg, apiKey)
}

func (r *Runtime) rescanSkills(ctx context.Context) (*skills.Snapshot, error) {
	overrides, err := r.store.GetSkillStates(ctx)
	if err != nil {
		return nil, err
	}
	return r.skills.Rescan(overrides)
}

func (r *Runtime) broadcastConversationChanged(ev ConversationChangedEvent) {
	r.hookMu.RLock()
	fn := r.emitConversation
	r.hookMu.RUnlock()
	if fn != nil {
		fn(ev)
	}
}

func (r *Runtime) broadcastRunState(ev RunStateEvent) {
	r.hookMu.RLock()
	fn := r.emitRunState
	r.hookMu.RUnlock()
	if fn != nil {
		fn(ev)
	}
}

func (r *Runtime) broadcastMCPStatus(ev MCPStatusEvent) {
	r.hookMu.RLock()
	fn := r.emitMCPStatus
	r.hookMu.RUnlock()
	if fn != nil {
		fn(ev)
	}
}

func (r *Runtime) broadcastModelsChanged(providerID string) {
	r.hookMu.RLock()
	fn := r.emitModels
	r.hookMu.RUnlock()
	if fn != nil {
		fn(ModelsChangedEvent{ProviderID: providerID})
	}
}

func (r *Runtime) broadcastSkillsChanged() {
	r.hookMu.RLock()
	fn := r.emitSkills
	r.hookMu.RUnlock()
	if fn != nil {
		fn(SkillsChangedEvent{})
	}
}

func (r *Runtime) broadcastSettingsChanged() {
	r.hookMu.RLock()
	fn := r.emitSettings
	r.hookMu.RUnlock()
	if fn != nil {
		fn(SettingsChangedEvent{})
	}
}

func (r *Runtime) broadcastUpdateAvailable(version string) {
	r.hookMu.RLock()
	fn := r.emitUpdate
	r.hookMu.RUnlock()
	if fn != nil {
		fn(UpdateAvailableEvent{Version: version})
	}
}

func (r *Runtime) broadcastUIAction(ev UIActionEvent) {
	r.hookMu.RLock()
	fn := r.emitUIAction
	r.hookMu.RUnlock()
	if fn != nil {
		fn(ev)
	}
}

type storeBlobAdapter struct {
	store *store.Store
}

func (a storeBlobAdapter) GetBlob(key string) ([]byte, error) {
	raw, err := a.store.GetSetting(context.Background(), mcpBlobSettingKey+key)
	if errors.Is(err, store.ErrNotFound) {
		return nil, mcp.ErrBlobNotFound
	}
	if err != nil {
		return nil, err
	}
	var encoded string
	if err := json.Unmarshal(raw, &encoded); err != nil {
		return nil, err
	}
	return base64.StdEncoding.DecodeString(encoded)
}

func (a storeBlobAdapter) SetBlob(key string, value []byte) error {
	raw, err := json.Marshal(base64.StdEncoding.EncodeToString(value))
	if err != nil {
		return err
	}
	return a.store.SetSetting(context.Background(), mcpBlobSettingKey+key, raw)
}

func (a storeBlobAdapter) DeleteBlob(key string) error {
	return a.store.DeleteSetting(context.Background(), mcpBlobSettingKey+key)
}

func currentProcessEnv() map[string]string {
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

// remoteSkillClient bounds skill downloads and searches so a stalled
// connection can't hang the Settings window.
func remoteSkillClient(base *http.Client) *http.Client {
	if base != nil {
		return base
	}
	return &http.Client{Timeout: 60 * time.Second}
}
