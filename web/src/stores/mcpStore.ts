import { create } from "zustand";
import { api } from "../bridge/client";
import type {
  DetectedImport,
  MCPImportPreviewDTO,
  MCPServerItem,
  MCPStatusEvent,
  ProbeResult,
  SaveMCPServerInput,
  ServerState,
  ToolPolicy,
} from "../bridge/mygo";

interface MCPState {
  servers: MCPServerItem[];
  toolPolicies: ToolPolicy[];
  detectedImports: DetectedImport[];
  logsByServer: Record<string, string[]>;
  loaded: boolean;
  hydrate: () => Promise<void>;
  saveServer: (input: SaveMCPServerInput) => Promise<void>;
  setServerEnabled: (id: string, enabled: boolean) => Promise<void>;
  testServer: (input: SaveMCPServerInput) => Promise<ProbeResult>;
  deleteServer: (id: string) => Promise<void>;
  reconnectServer: (id: string) => Promise<void>;
  startOAuth: (id: string) => Promise<string>;
  fetchLogs: (id: string) => Promise<string[]>;
  setToolPolicy: (tool: string, mode: "ask" | "auto") => Promise<void>;
  previewImport: (rawJSON: string) => Promise<MCPImportPreviewDTO[]>;
  previewImportFile: (path: string) => Promise<MCPImportPreviewDTO[]>;
  importSelected: (servers: SaveMCPServerInput[]) => Promise<void>;
  applyMCPStatus: (evt: MCPStatusEvent) => void;
}

export const useMCPStore = create<MCPState>((set, get) => ({
  servers: [],
  toolPolicies: [],
  detectedImports: [],
  logsByServer: {},
  loaded: false,

  hydrate: async () => {
    try {
      const [servers, policies, detected] = await Promise.all([
        api.mcp.list(),
        api.mcp.listToolPolicies(),
        api.mcp.detectImports().catch(() => [] as DetectedImport[]),
      ]);
      set({
        servers: servers ?? [],
        toolPolicies: policies ?? [],
        detectedImports: detected ?? [],
        loaded: true,
      });
    } catch {
      set({ loaded: true });
    }
  },

  saveServer: async (input: SaveMCPServerInput) => {
    await api.mcp.save(input);
    await get().hydrate();
  },

  setServerEnabled: async (id: string, enabled: boolean) => {
    const item = get().servers.find((s) => s.server.id === id);
    if (!item) return;
    const { server } = item;
    // Optimistic: the switch should move at once; the status event follows.
    set((state) => ({
      servers: state.servers.map((s) => (s.server.id === id ? { ...s, server: { ...s.server, enabled } } : s)),
    }));
    try {
      await api.mcp.save({ id, name: server.name, enabled, autoApprove: server.autoApprove, transport: server.transport });
    } finally {
      await get().hydrate();
    }
  },

  testServer: async (input: SaveMCPServerInput) => api.mcp.test(input),

  deleteServer: async (id: string) => {
    await api.mcp.delete(id);
    set((state) => ({
      servers: state.servers.filter((item) => item.server.id !== id),
    }));
  },

  reconnectServer: async (id: string) => {
    await api.mcp.reconnect(id);
  },

  startOAuth: async (id: string) => {
    return api.mcp.startOAuth(id);
  },

  fetchLogs: async (id: string) => {
    const lines = await api.mcp.logs(id);
    set((state) => ({
      logsByServer: { ...state.logsByServer, [id]: lines ?? [] },
    }));
    return lines ?? [];
  },

  setToolPolicy: async (tool: string, mode: "ask" | "auto") => {
    await api.mcp.setToolPolicy(tool, mode);
    set((state) => {
      const exists = state.toolPolicies.some((p) => p.tool === tool);
      const next = exists
        ? state.toolPolicies.map((p) => (p.tool === tool ? { ...p, mode } : p))
        : [...state.toolPolicies, { tool, mode }];
      return { toolPolicies: next };
    });
  },

  previewImport: async (rawJSON: string) => {
    return api.mcp.previewImport(rawJSON);
  },

  previewImportFile: async (path: string) => {
    return api.mcp.previewImportFile(path);
  },

  importSelected: async (servers: SaveMCPServerInput[]) => {
    await api.mcp.importSelected(servers);
    await get().hydrate();
  },

  applyMCPStatus: (evt: MCPStatusEvent) => {
    set((state) => ({
      servers: state.servers.map((item) =>
        item.server.id === evt.serverId
          ? {
              ...item,
              toolCount: evt.toolCount,
              status: {
                ...item.status,
                state: evt.state as ServerState,
                error: evt.error,
                toolCount: evt.toolCount,
              },
            }
          : item,
      ),
    }));
  },
}));
