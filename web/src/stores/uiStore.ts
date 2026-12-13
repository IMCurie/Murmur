import { create } from "zustand";
import type { ArtifactKind } from "../bridge/mygo";

export type SettingsTab = "providers" | "models" | "mcp" | "skills" | "search" | "general";

export interface ActiveArtifactTarget {
  artifactId: string;
  version?: number;
  title?: string;
  kind?: ArtifactKind;
}

export interface ActiveMCPAppTarget {
  serverId: string;
  resourceUri: string;
  title: string;
  toolName?: string;
}

interface UIState {
  sidebarOpen: boolean;
  artifactOpen: boolean;
  artifactWidth: number;
  activeArtifact: ActiveArtifactTarget | null;
  activeMCPApp: ActiveMCPAppTarget | null;
  commandPaletteOpen: boolean;
  sourcesDrawerMessageId: string | null;
  updateAvailableVersion: string | null;
  settingsTab: SettingsTab;
  pendingFixPrompt: string | null;
  systemPromptOpen: boolean;
  setSystemPromptOpen: (open: boolean) => void;
  toggleSidebar: () => void;
  setSidebarOpen: (open: boolean) => void;
  toggleArtifact: () => void;
  setArtifactWidth: (width: number) => void;
  openArtifact: (target: ActiveArtifactTarget) => void;
  openMCPApp: (target: ActiveMCPAppTarget) => void;
  closeArtifact: () => void;
  setCommandPaletteOpen: (open: boolean) => void;
  setSourcesDrawerMessageId: (messageId: string | null) => void;
  setUpdateAvailableVersion: (version: string | null) => void;
  setSettingsTab: (tab: SettingsTab) => void;
  queueFixPrompt: (prompt: string) => void;
  consumeFixPrompt: () => string | null;
}

export const useUIStore = create<UIState>((set, get) => ({
  sidebarOpen: true,
  systemPromptOpen: false,
  setSystemPromptOpen: (open) => set({ systemPromptOpen: open }),
  artifactOpen: false,
  artifactWidth: 540,
  activeArtifact: null,
  activeMCPApp: null,
  commandPaletteOpen: false,
  sourcesDrawerMessageId: null,
  updateAvailableVersion: null,
  settingsTab: "providers",
  pendingFixPrompt: null,

  toggleSidebar: () => set((s) => ({ sidebarOpen: !s.sidebarOpen })),
  setSidebarOpen: (open) => set({ sidebarOpen: open }),
  toggleArtifact: () => set((s) => ({ artifactOpen: !s.artifactOpen })),
  setArtifactWidth: (width) => set({ artifactWidth: Math.min(820, Math.max(320, Math.round(width))) }),

  openArtifact: (target) =>
    set({
      activeArtifact: target,
      activeMCPApp: null,
      artifactOpen: true,
      sourcesDrawerMessageId: null,
    }),

  openMCPApp: (target) =>
    set({
      activeMCPApp: target,
      activeArtifact: null,
      artifactOpen: true,
      sourcesDrawerMessageId: null,
    }),

  closeArtifact: () => set({ artifactOpen: false }),
  setCommandPaletteOpen: (open) => set({ commandPaletteOpen: open }),
  setSourcesDrawerMessageId: (messageId) => set({ sourcesDrawerMessageId: messageId }),
  setUpdateAvailableVersion: (version) => set({ updateAvailableVersion: version }),
  setSettingsTab: (tab) => set({ settingsTab: tab }),

  queueFixPrompt: (prompt) => set({ pendingFixPrompt: prompt }),
  consumeFixPrompt: () => {
    const prompt = get().pendingFixPrompt;
    if (prompt !== null) {
      set({ pendingFixPrompt: null });
    }
    return prompt;
  },
}));
