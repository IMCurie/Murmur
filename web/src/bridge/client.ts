import {
  Channel,
  isMyGo,
  onPreferences,
  preferences,
  type Channel as MyGoChannel,
  type ThemePreferences,
} from "mygo-runtime";
import {
  ArtifactService,
  AttachmentService,
  ChatService,
  ConversationService,
  HealthService,
  MCPService,
  ProviderService,
  SettingsService,
  SkillService,
  WorkspaceService,
  events,
  type Artifact,
  type ArtifactDetail,
  type ArtifactVersion,
  type Conversation,
  type ConversationChangedEvent,
  type ConversationDetail,
  type ConversationListPage,
  type DetectedImport,
  type FilePart,
  type HealthStatus,
  type InstallPreview,
  type RemoteInstallResult,
  type RemotePreview,
  type SkillsShResult,
  type MCPImportPreviewDTO,
  type MCPServerDTO,
  type MCPServerItem,
  type ProbeResult,
  type MCPStatusEvent,
  type ModelInfo,
  type ModelsChangedEvent,
  type ProviderDTO,
  type ResourceContent,
  type RunStateEvent,
  type SaveMCPServerInput,
  type SaveProviderInput,
  type SearchResult,
  type SendRequest,
  type SettingsResponse,
  type Skill,
  type SkillListResponse,
  type SettingsChangedEvent,
  type SkillsChangedEvent,
  type ToolPolicy,
  type UIActionEvent,
  type UpdateAvailableEvent,
  type UpdateSettingsInput,
} from "./mygo";
import { setSystemAccent } from "../ui/accent";

export type BridgeChannel<T = unknown> = {
  onmessage: ((value: T) => void) | null;
  onclose: (() => void) | null;
  readonly closed: boolean;
  close(): void;
  [Symbol.asyncIterator](): AsyncIterator<T>;
};

export interface ChatbotBridge {
  createChannel<T = unknown>(): BridgeChannel<T>;
  isDesktop(): boolean;
  health: {
    check(): Promise<HealthStatus>;
  };
  chat: {
    activeStates(): Promise<Record<string, string>>;
    attach(id: string, from: number, out: BridgeChannel<unknown>): Promise<void>;
    send(req: SendRequest, out: BridgeChannel<unknown>): Promise<void>;
    stop(id: string): Promise<void>;
  };
  conversations: {
    delete(id: string): Promise<void>;
    exportMarkdown(id: string): Promise<string>;
    get(id: string): Promise<ConversationDetail>;
    list(cursor: string, limit: number): Promise<ConversationListPage>;
    listPinned(): Promise<Conversation[]>;
    setPinned(id: string, pinned: boolean): Promise<void>;
    rename(id: string, title: string): Promise<void>;
    search(query: string): Promise<SearchResult[]>;
    switchBranch(id: string, leafID: string): Promise<ConversationDetail>;
    updateSystemPrompt(id: string, prompt: string): Promise<void>;
  };
  providers: {
    delete(id: string): Promise<void>;
    list(): Promise<ProviderDTO[]>;
    listModels(id: string, refresh: boolean): Promise<ModelInfo[]>;
    save(input: SaveProviderInput): Promise<ProviderDTO>;
    setModelEnabled(providerID: string, modelID: string, enabled: boolean): Promise<void>;
    setModelsEnabled(providerID: string, modelIDs: string[], enabled: boolean): Promise<void>;
    validate(id: string): Promise<void>;
  };
  mcp: {
    callTool(serverID: string, toolName: string, args: unknown): Promise<unknown>;
    delete(id: string): Promise<void>;
    detectImports(): Promise<DetectedImport[]>;
    importSelected(servers: SaveMCPServerInput[]): Promise<MCPServerDTO[]>;
    list(): Promise<MCPServerItem[]>;
    listToolPolicies(): Promise<ToolPolicy[]>;
    logs(id: string): Promise<string[]>;
    previewImport(rawJSON: string): Promise<MCPImportPreviewDTO[]>;
    previewImportFile(path: string): Promise<MCPImportPreviewDTO[]>;
    readResource(serverID: string, uri: string): Promise<ResourceContent>;
    reconnect(id: string): Promise<void>;
    save(input: SaveMCPServerInput): Promise<MCPServerDTO>;
    setToolPolicy(tool: string, mode: string): Promise<void>;
    startOAuth(id: string): Promise<string>;
    test(input: SaveMCPServerInput): Promise<ProbeResult>;
  };
  artifacts: {
    get(id: string, version: number): Promise<ArtifactDetail>;
    listByConversation(conversationID: string): Promise<Artifact[]>;
    listVersions(id: string): Promise<ArtifactVersion[]>;
  };
  attachments: {
    addFiles(paths: string[]): Promise<FilePart[]>;
    pickFiles(): Promise<FilePart[]>;
    readDataURL(attachmentURL: string): Promise<string>;
  };
  skills: {
    addFolder(dir: string): Promise<void>;
    detectFolders(): Promise<string[]>;
    install(path: string): Promise<Skill>;
    list(): Promise<SkillListResponse>;
    pickFolder(): Promise<string>;
    pickInstallSource(): Promise<string>;
    previewInstall(path: string): Promise<InstallPreview>;
    previewRemote(source: string): Promise<RemotePreview>;
    installRemote(source: string, commit: string, relPaths: string[]): Promise<RemoteInstallResult>;
    searchSkillsSh(query: string): Promise<SkillsShResult[]>;
    removeFolder(dir: string): Promise<void>;
    reveal(dir: string): Promise<void>;
    setEnabled(dir: string, enabled: boolean): Promise<void>;
    uninstall(name: string): Promise<void>;
  };
  workspace: {
    openFile(conversationID: string, relPath: string): Promise<void>;
    revealFile(conversationID: string, relPath: string): Promise<void>;
  };
  settings: {
    get(): Promise<SettingsResponse>;
    openSettingsWindow(): Promise<void>;
    update(input: UpdateSettingsInput): Promise<SettingsResponse>;
  };
  events: {
    conversationChanged(listener: (payload: ConversationChangedEvent) => void): () => void;
    runState(listener: (payload: RunStateEvent) => void): () => void;
    mcpStatus(listener: (payload: MCPStatusEvent) => void): () => void;
    modelsChanged(listener: (payload: ModelsChangedEvent) => void): () => void;
    skillsChanged(listener: (payload: SkillsChangedEvent) => void): () => void;
    settingsChanged(listener: (payload: SettingsChangedEvent) => void): () => void;
    updateAvailable(listener: (payload: UpdateAvailableEvent) => void): () => void;
    uiAction(listener: (payload: UIActionEvent) => void): () => void;
  };
}

declare global {
  interface Window {
    __CHATBOT_BRIDGE__?: ChatbotBridge;
  }
}

export class LocalChannel<T = unknown> implements BridgeChannel<T> {
  onmessage: ((value: T) => void) | null = null;
  onclose: (() => void) | null = null;
  private isClosed = false;
  private queue: T[] = [];
  private resolvers: Array<(res: IteratorResult<T>) => void> = [];

  get closed(): boolean {
    return this.isClosed;
  }

  push(value: T): void {
    if (this.isClosed) return;
    if (this.onmessage) {
      this.onmessage(value);
      return;
    }
    const resolver = this.resolvers.shift();
    if (resolver) {
      resolver({ value, done: false });
    } else {
      this.queue.push(value);
    }
  }

  close(): void {
    if (this.isClosed) return;
    this.isClosed = true;
    while (this.resolvers.length > 0) {
      const resolver = this.resolvers.shift();
      resolver?.({ value: undefined as unknown as T, done: true });
    }
    this.onclose?.();
  }

  [Symbol.asyncIterator](): AsyncIterator<T> {
    return {
      next: (): Promise<IteratorResult<T>> => {
        if (this.queue.length > 0) {
          const value = this.queue.shift()!;
          return Promise.resolve({ value, done: false });
        }
        if (this.isClosed) {
          return Promise.resolve({ value: undefined as unknown as T, done: true });
        }
        return new Promise((resolve) => {
          this.resolvers.push(resolve);
        });
      },
      return: (): Promise<IteratorResult<T>> => {
        this.close();
        return Promise.resolve({ value: undefined as unknown as T, done: true });
      },
    };
  }
}

const defaultBridge: ChatbotBridge = {
  createChannel<T = unknown>(): BridgeChannel<T> {
    if (isMyGo()) {
      return new Channel<T>();
    }
    return new LocalChannel<T>();
  },
  isDesktop(): boolean {
    return isMyGo();
  },
  health: {
    check: () => HealthService.check(),
  },
  chat: {
    activeStates: () => ChatService.activeStates(),
    attach: (id, from, out) => ChatService.attach(id, from, out as MyGoChannel<unknown>),
    send: (req, out) => ChatService.send(req, out as MyGoChannel<unknown>),
    stop: (id) => ChatService.stop(id),
  },
  conversations: {
    delete: (id) => ConversationService.delete(id),
    exportMarkdown: (id) => ConversationService.exportMarkdown(id),
    get: (id) => ConversationService.get(id),
    list: (cursor, limit) => ConversationService.list(cursor, limit),
    listPinned: () => ConversationService.listPinned(),
    setPinned: (id, pinned) => ConversationService.setPinned(id, pinned),
    rename: (id, title) => ConversationService.rename(id, title),
    search: (query) => ConversationService.search(query),
    switchBranch: (id, leafID) => ConversationService.switchBranch(id, leafID),
    updateSystemPrompt: (id, prompt) => ConversationService.updateSystemPrompt(id, prompt),
  },
  providers: {
    delete: (id) => ProviderService.delete(id),
    list: () => ProviderService.list(),
    listModels: (id, refresh) => ProviderService.listModels(id, refresh),
    save: (input) => ProviderService.save(input),
    setModelEnabled: (providerID, modelID, enabled) =>
      ProviderService.setModelEnabled(providerID, modelID, enabled),
    setModelsEnabled: (providerID, modelIDs, enabled) =>
      ProviderService.setModelsEnabled(providerID, modelIDs, enabled),
    validate: (id) => ProviderService.validate(id),
  },
  mcp: {
    callTool: (serverID, toolName, args) => MCPService.callTool(serverID, toolName, args),
    delete: (id) => MCPService.delete(id),
    detectImports: () => MCPService.detectImports(),
    importSelected: (servers) => MCPService.importSelected(servers),
    list: () => MCPService.list(),
    listToolPolicies: () => MCPService.listToolPolicies(),
    logs: (id) => MCPService.logs(id),
    previewImport: (rawJSON) => MCPService.previewImport(rawJSON),
    previewImportFile: (path) => MCPService.previewImportFile(path),
    readResource: (serverID, uri) => MCPService.readResource(serverID, uri),
    reconnect: (id) => MCPService.reconnect(id),
    save: (input) => MCPService.save(input),
    setToolPolicy: (tool, mode) => MCPService.setToolPolicy(tool, mode),
    startOAuth: (id) => MCPService.startOAuth(id),
    test: (input) => MCPService.test(input),
  },
  artifacts: {
    get: (id, version) => ArtifactService.get(id, version),
    listByConversation: (conversationID) => ArtifactService.listByConversation(conversationID),
    listVersions: (id) => ArtifactService.listVersions(id),
  },
  attachments: {
    addFiles: (paths) => AttachmentService.addFiles(paths),
    pickFiles: () => AttachmentService.pickFiles(),
    readDataURL: (attachmentURL) => AttachmentService.readDataURL(attachmentURL),
  },
  skills: {
    addFolder: (dir) => SkillService.addFolder(dir),
    detectFolders: () => SkillService.detectFolders(),
    install: (path) => SkillService.install(path),
    list: () => SkillService.list(),
    pickFolder: () => SkillService.pickFolder(),
    pickInstallSource: () => SkillService.pickInstallSource(),
    previewInstall: (path) => SkillService.previewInstall(path),
    previewRemote: (source) => SkillService.previewRemote(source),
    installRemote: (source, commit, relPaths) => SkillService.installRemote(source, commit, relPaths),
    searchSkillsSh: (query) => SkillService.searchSkillsSh(query),
    removeFolder: (dir) => SkillService.removeFolder(dir),
    reveal: (dir) => SkillService.reveal(dir),
    setEnabled: (dir, enabled) => SkillService.setEnabled(dir, enabled),
    uninstall: (name) => SkillService.uninstall(name),
  },
  workspace: {
    openFile: (conversationID, relPath) => WorkspaceService.openFile(conversationID, relPath),
    revealFile: (conversationID, relPath) => WorkspaceService.revealFile(conversationID, relPath),
  },
  settings: {
    get: () => SettingsService.get(),
    openSettingsWindow: () => SettingsService.openSettingsWindow(),
    update: (input) => SettingsService.update(input),
  },
  events: {
    conversationChanged: (listener) => (isMyGo() ? events.conversationChanged.on(listener) : () => {}),
    runState: (listener) => (isMyGo() ? events.runState.on(listener) : () => {}),
    mcpStatus: (listener) => (isMyGo() ? events.mcpStatus.on(listener) : () => {}),
    modelsChanged: (listener) => (isMyGo() ? events.modelsChanged.on(listener) : () => {}),
    skillsChanged: (listener) => (isMyGo() ? events.skillsChanged.on(listener) : () => {}),
    settingsChanged: (listener) => (isMyGo() ? events.settingsChanged.on(listener) : () => {}),
    updateAvailable: (listener) => (isMyGo() ? events.updateAvailable.on(listener) : () => {}),
    uiAction: (listener) => (isMyGo() ? events.uiAction.on(listener) : () => {}),
  },
};

export function getBridge(): ChatbotBridge {
  if (typeof window !== "undefined" && window.__CHATBOT_BRIDGE__) {
    return window.__CHATBOT_BRIDGE__;
  }
  return defaultBridge;
}

export const api: ChatbotBridge = {
  createChannel: <T = unknown>() => getBridge().createChannel<T>(),
  isDesktop: () => getBridge().isDesktop(),
  health: {
    check: () => getBridge().health.check(),
  },
  chat: {
    activeStates: () => getBridge().chat.activeStates(),
    attach: (id, from, out) => getBridge().chat.attach(id, from, out),
    send: (req, out) => getBridge().chat.send(req, out),
    stop: (id) => getBridge().chat.stop(id),
  },
  conversations: {
    delete: (id) => getBridge().conversations.delete(id),
    exportMarkdown: (id) => getBridge().conversations.exportMarkdown(id),
    get: (id) => getBridge().conversations.get(id),
    list: (cursor, limit) => getBridge().conversations.list(cursor, limit),
    listPinned: () => getBridge().conversations.listPinned(),
    setPinned: (id, pinned) => getBridge().conversations.setPinned(id, pinned),
    rename: (id, title) => getBridge().conversations.rename(id, title),
    search: (query) => getBridge().conversations.search(query),
    switchBranch: (id, leafID) => getBridge().conversations.switchBranch(id, leafID),
    updateSystemPrompt: (id, prompt) => getBridge().conversations.updateSystemPrompt(id, prompt),
  },
  providers: {
    delete: (id) => getBridge().providers.delete(id),
    list: () => getBridge().providers.list(),
    listModels: (id, refresh) => getBridge().providers.listModels(id, refresh),
    save: (input) => getBridge().providers.save(input),
    setModelEnabled: (providerID, modelID, enabled) =>
      getBridge().providers.setModelEnabled(providerID, modelID, enabled),
    setModelsEnabled: (providerID, modelIDs, enabled) =>
      getBridge().providers.setModelsEnabled(providerID, modelIDs, enabled),
    validate: (id) => getBridge().providers.validate(id),
  },
  mcp: {
    callTool: (serverID, toolName, args) => getBridge().mcp.callTool(serverID, toolName, args),
    delete: (id) => getBridge().mcp.delete(id),
    detectImports: () => getBridge().mcp.detectImports(),
    importSelected: (servers) => getBridge().mcp.importSelected(servers),
    list: () => getBridge().mcp.list(),
    listToolPolicies: () => getBridge().mcp.listToolPolicies(),
    logs: (id) => getBridge().mcp.logs(id),
    previewImport: (rawJSON) => getBridge().mcp.previewImport(rawJSON),
    previewImportFile: (path) => getBridge().mcp.previewImportFile(path),
    readResource: (serverID, uri) => getBridge().mcp.readResource(serverID, uri),
    reconnect: (id) => getBridge().mcp.reconnect(id),
    save: (input) => getBridge().mcp.save(input),
    setToolPolicy: (tool, mode) => getBridge().mcp.setToolPolicy(tool, mode),
    startOAuth: (id) => getBridge().mcp.startOAuth(id),
    test: (input) => getBridge().mcp.test(input),
  },
  artifacts: {
    get: (id, version) => getBridge().artifacts.get(id, version),
    listByConversation: (conversationID) => getBridge().artifacts.listByConversation(conversationID),
    listVersions: (id) => getBridge().artifacts.listVersions(id),
  },
  attachments: {
    addFiles: (paths) => getBridge().attachments.addFiles(paths),
    pickFiles: () => getBridge().attachments.pickFiles(),
    readDataURL: (attachmentURL) => getBridge().attachments.readDataURL(attachmentURL),
  },
  skills: {
    addFolder: (dir) => getBridge().skills.addFolder(dir),
    detectFolders: () => getBridge().skills.detectFolders(),
    install: (path) => getBridge().skills.install(path),
    list: () => getBridge().skills.list(),
    pickFolder: () => getBridge().skills.pickFolder(),
    pickInstallSource: () => getBridge().skills.pickInstallSource(),
    previewInstall: (path) => getBridge().skills.previewInstall(path),
    previewRemote: (source) => getBridge().skills.previewRemote(source),
    installRemote: (source, commit, relPaths) => getBridge().skills.installRemote(source, commit, relPaths),
    searchSkillsSh: (query) => getBridge().skills.searchSkillsSh(query),
    removeFolder: (dir) => getBridge().skills.removeFolder(dir),
    reveal: (dir) => getBridge().skills.reveal(dir),
    setEnabled: (dir, enabled) => getBridge().skills.setEnabled(dir, enabled),
    uninstall: (name) => getBridge().skills.uninstall(name),
  },
  workspace: {
    openFile: (conversationID, relPath) => getBridge().workspace.openFile(conversationID, relPath),
    revealFile: (conversationID, relPath) => getBridge().workspace.revealFile(conversationID, relPath),
  },
  settings: {
    get: () => getBridge().settings.get(),
    openSettingsWindow: () => getBridge().settings.openSettingsWindow(),
    update: (input) => getBridge().settings.update(input),
  },
  events: {
    conversationChanged: (listener) => getBridge().events.conversationChanged(listener),
    runState: (listener) => getBridge().events.runState(listener),
    mcpStatus: (listener) => getBridge().events.mcpStatus(listener),
    modelsChanged: (listener) => getBridge().events.modelsChanged(listener),
    skillsChanged: (listener) => getBridge().events.skillsChanged(listener),
    settingsChanged: (listener) => getBridge().events.settingsChanged(listener),
    updateAvailable: (listener) => getBridge().events.updateAvailable(listener),
    uiAction: (listener) => getBridge().events.uiAction(listener),
  },
};

export function syncMyGoThemePreferences(): () => void {
  if (typeof document === "undefined" || !api.isDesktop() || !isMyGo()) {
    return () => {};
  }
  const apply = (prefs: ThemePreferences | undefined) => {
    if (!prefs) return;
    setSystemAccent(prefs.accent);
    document.documentElement.dataset.reduceTransparency = prefs.reduceTransparency ? "true" : "false";
    document.documentElement.dataset.reduceMotion = prefs.reduceMotion ? "true" : "false";
  };

  try {
    apply(preferences());
    return onPreferences(apply);
  } catch {
    return () => {};
  }
}
