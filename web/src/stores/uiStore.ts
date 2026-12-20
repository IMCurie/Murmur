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

/**
 * Whether the sidebar, a usable chat column and the narrowest panel fit side by side.
 * When they don't, the sidebar gives way to the panel instead of the chat being crushed.
 */
const fitsSidebarAndPanel = () => viewportWidth() >= SIDEBAR_WIDTH + MIN_CHAT_WIDTH + ARTIFACT_WIDTH.min;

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
  /** What the panel shows: the open artifact or app, or the chat's outputs. */
  panelView: "item" | "outputs";
  /** The artifact was opened from the outputs, so the panel offers a way back to them. */
  outputsBack: boolean;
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
  openArtifact: (target: ActiveArtifactTarget, opts?: { fromOutputs?: boolean }) => void;
  /** Shows the chat's outputs in the panel, or puts the panel away if they are showing. */
  toggleOutputs: () => void;
  openOutputs: () => void;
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

/** The panel opened, with the sidebar put away if the window can't hold both beside the chat. */
function withPanelOpen(s: Pick<UIState, "sidebarOpen">): Pick<UIState, "artifactOpen" | "sidebarOpen"> {
  return { artifactOpen: true, sidebarOpen: s.sidebarOpen && fitsSidebarAndPanel() };
}

export const useUIStore = create<UIState>((set) => ({
  sidebarOpen: true,
  artifactOpen: false,
  artifactWidth: ARTIFACT_WIDTH.initial,
  activeArtifact: null,
  panelView: "item",
  outputsBack: false,
  activeMCPApp: null,
  draft: null,
  activeDraftId: null,
  previewFailure: null,
  fixRequest: null,
  fixing: null,
  settingsTab: "providers",
  pendingDelete: null,
  commandPaletteOpen: false,

  // Asking for the sidebar back in a window too narrow for both puts the panel away.
  toggleSidebar: () =>
    set((s) => (!s.sidebarOpen && s.artifactOpen && !fitsSidebarAndPanel() ? { sidebarOpen: true, artifactOpen: false } : { sidebarOpen: !s.sidebarOpen })),
  toggleArtifact: () => set((s) => (s.artifactOpen ? { artifactOpen: false } : withPanelOpen(s))),
  // Also runs on every window resize: a window narrowed with the panel open hides the sidebar.
  setArtifactWidth: (width) =>
    set((s) => {
      const sidebarOpen = s.sidebarOpen && (!s.artifactOpen || fitsSidebarAndPanel());
      return { sidebarOpen, artifactWidth: clampArtifactWidth(width, viewportWidth(), sidebarOpen) };
    }),
  openArtifact: (target, opts) =>
    set((s) => ({
      activeArtifact: target,
      activeMCPApp: null,
      activeDraftId: null,
      panelView: "item",
      outputsBack: Boolean(opts?.fromOutputs),
      ...withPanelOpen(s),
    })),
  toggleOutputs: () =>
    set((s) => (s.artifactOpen && s.panelView === "outputs" ? { artifactOpen: false } : { panelView: "outputs", ...withPanelOpen(s) })),
  openOutputs: () => set((s) => ({ panelView: "outputs", ...withPanelOpen(s) })),
  openMCPApp: (target) =>
    set((s) => ({ activeMCPApp: target, activeArtifact: null, activeDraftId: null, panelView: "item", outputsBack: false, ...withPanelOpen(s) })),
  setDraft: (draft) => set({ draft }),
  openDraft: (toolCallId, artifact) =>
    set((s) => ({
      activeDraftId: toolCallId,
      activeArtifact: artifact ?? s.activeArtifact,
      activeMCPApp: null,
      panelView: "item",
      outputsBack: false,
      ...withPanelOpen(s),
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
