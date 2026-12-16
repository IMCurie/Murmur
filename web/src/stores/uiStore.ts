import { create } from "zustand";
import type { ArtifactKind } from "../bridge/mygo";
import type { PreviewFailure } from "../features/artifact/autofix";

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

export const ARTIFACT_WIDTH = { min: 320, initial: 540 } as const;

/** Narrowest the chat column may get while the artifact panel is open. */
const MIN_CHAT_WIDTH = 380;
/** Sidebar.tsx's width. */
const SIDEBAR_WIDTH = 256;

/** Keeps the panel at least `min` wide and leaves the chat column room beside it. */
export function clampArtifactWidth(width: number, viewport: number, sidebarOpen: boolean): number {
  const max = Math.max(ARTIFACT_WIDTH.min, viewport - MIN_CHAT_WIDTH - (sidebarOpen ? SIDEBAR_WIDTH : 0));
  return Math.round(Math.min(max, Math.max(ARTIFACT_WIDTH.min, width)));
}

const viewportWidth = () => (typeof window === "undefined" ? Infinity : window.innerWidth);

/** An artifact the model is still writing: its create_artifact or update_artifact input so far. */
export interface ArtifactDraft {
  toolCallId: string;
  title: string;
  kind?: ArtifactKind;
  content: string;
  /** The artifact update_artifact is changing; unset for a new one. */
  artifactId?: string;
  /** update_artifact may send find-and-replace edits instead of a whole new content. */
  edits: number;
  updating: boolean;
}

interface UIState {
  sidebarOpen: boolean;
  artifactOpen: boolean;
  artifactWidth: number;
  activeArtifact: ActiveArtifactTarget | null;
  activeMCPApp: ActiveMCPAppTarget | null;
  /** The artifact being written right now, if any. */
  draft: ArtifactDraft | null;
  /** The panel shows the draft with this tool call id instead of a saved artifact. */
  activeDraftId: string | null;
  /** The last broken preview the panel saw; cleared when that artifact previews cleanly. */
  previewFailure: PreviewFailure | null;
  /** A fix the user asked for from the panel, waiting for the thread to send it. */
  fixRequest: PreviewFailure | null;
  /** The artifact the model has been asked to fix and has not yet updated. */
  fixing: { artifactId: string; attempt: number; auto: boolean } | null;
  settingsTab: SettingsTab;
  /** A chat waiting for delete confirmation. */
  pendingDelete: { id: string; title: string } | null;
  commandPaletteOpen: boolean;
  toggleSidebar: () => void;
  toggleArtifact: () => void;
  setArtifactWidth: (width: number) => void;
  openArtifact: (target: ActiveArtifactTarget) => void;
  openMCPApp: (target: ActiveMCPAppTarget) => void;
  setDraft: (draft: ArtifactDraft | null) => void;
  openDraft: (toolCallId: string, artifact?: ActiveArtifactTarget) => void;
  reportPreview: (result: { artifactId: string; version: number; failure: PreviewFailure | null }) => void;
  requestFix: (failure: PreviewFailure | null) => void;
  setFixing: (fixing: UIState["fixing"]) => void;
  closeArtifact: () => void;
  setSettingsTab: (tab: SettingsTab) => void;
  confirmDelete: (target: { id: string; title: string } | null) => void;
  setCommandPaletteOpen: (open: boolean) => void;
}

export const useUIStore = create<UIState>((set) => ({
  sidebarOpen: true,
  artifactOpen: false,
  artifactWidth: ARTIFACT_WIDTH.initial,
  activeArtifact: null,
  activeMCPApp: null,
  draft: null,
  activeDraftId: null,
  previewFailure: null,
  fixRequest: null,
  fixing: null,
  settingsTab: "providers",
  pendingDelete: null,
  commandPaletteOpen: false,

  toggleSidebar: () => set((s) => ({ sidebarOpen: !s.sidebarOpen })),
  toggleArtifact: () => set((s) => ({ artifactOpen: !s.artifactOpen })),
  setArtifactWidth: (width) => set((s) => ({ artifactWidth: clampArtifactWidth(width, viewportWidth(), s.sidebarOpen) })),
  openArtifact: (target) => set({ activeArtifact: target, activeMCPApp: null, activeDraftId: null, artifactOpen: true }),
  openMCPApp: (target) => set({ activeMCPApp: target, activeArtifact: null, activeDraftId: null, artifactOpen: true }),
  setDraft: (draft) => set({ draft }),
  openDraft: (toolCallId, artifact) =>
    set((s) => ({
      activeDraftId: toolCallId,
      activeArtifact: artifact ?? s.activeArtifact,
      activeMCPApp: null,
      artifactOpen: true,
    })),
  reportPreview: ({ artifactId, version, failure }) =>
    set((s) => {
      if (failure) return { previewFailure: failure };
      const prev = s.previewFailure;
      return prev && prev.artifactId === artifactId && prev.version <= version ? { previewFailure: null } : {};
    }),
  requestFix: (failure) => set({ fixRequest: failure }),
  setFixing: (fixing) => set({ fixing }),
  closeArtifact: () => set({ artifactOpen: false }),
  setSettingsTab: (tab) => set({ settingsTab: tab }),
  confirmDelete: (target) => set({ pendingDelete: target }),
  setCommandPaletteOpen: (open) => set({ commandPaletteOpen: open }),
}));
