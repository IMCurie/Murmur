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
  activeArtifact: ActiveArtifactTarget | null;
  activeMCPApp: ActiveMCPAppTarget | null;
  settingsTab: SettingsTab;
  /** A chat waiting for delete confirmation. */
  pendingDelete: { id: string; title: string } | null;
  commandPaletteOpen: boolean;
  toggleSidebar: () => void;
  toggleArtifact: () => void;
  openArtifact: (target: ActiveArtifactTarget) => void;
  openMCPApp: (target: ActiveMCPAppTarget) => void;
  closeArtifact: () => void;
  setSettingsTab: (tab: SettingsTab) => void;
  confirmDelete: (target: { id: string; title: string } | null) => void;
  setCommandPaletteOpen: (open: boolean) => void;
}

export const useUIStore = create<UIState>((set) => ({
  sidebarOpen: true,
  artifactOpen: false,
  activeArtifact: null,
  activeMCPApp: null,
  settingsTab: "providers",
  pendingDelete: null,
  commandPaletteOpen: false,

  toggleSidebar: () => set((s) => ({ sidebarOpen: !s.sidebarOpen })),
  toggleArtifact: () => set((s) => ({ artifactOpen: !s.artifactOpen })),
  openArtifact: (target) => set({ activeArtifact: target, activeMCPApp: null, artifactOpen: true }),
  openMCPApp: (target) => set({ activeMCPApp: target, activeArtifact: null, artifactOpen: true }),
  closeArtifact: () => set({ artifactOpen: false }),
  setSettingsTab: (tab) => set({ settingsTab: tab }),
  confirmDelete: (target) => set({ pendingDelete: target }),
  setCommandPaletteOpen: (open) => set({ commandPaletteOpen: open }),
}));
