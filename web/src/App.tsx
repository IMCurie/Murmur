import { Command as CommandIcon, PanelLeft, PanelRight, Sparkles } from "lucide-react";
import { useCallback, useEffect, useState } from "react";
import { Toaster, toast } from "sonner";
import { api, syncMyGoThemePreferences } from "./bridge/client";
import type { ModelRef } from "./bridge/mygo";
import { ArtifactPanel } from "./features/artifact/ArtifactPanel";
import { CommandPalette } from "./features/command/CommandPalette";
import { SettingsView } from "./features/settings/SettingsView";
import { Sidebar } from "./features/sidebar/Sidebar";
import { ThreadView } from "./features/thread/ThreadView";
import { useMCPStore } from "./stores/mcpStore";
import { useSettingsStore } from "./stores/settingsStore";
import { useSidebarStore } from "./stores/sidebarStore";
import { useSkillsStore } from "./stores/skillsStore";
import { useUIStore, type SettingsTab } from "./stores/uiStore";
import { Badge } from "./ui/Badge";
import { Button } from "./ui/Button";

function encodeModelRef(ref?: ModelRef | null): string {
  if (!ref) return "";
  return `${ref.provider}::${ref.model}`;
}

function decodeModelRef(val: string): ModelRef | null {
  if (!val) return null;
  const idx = val.indexOf("::");
  if (idx === -1) return null;
  return { provider: val.slice(0, idx), model: val.slice(idx + 2) };
}

function isSettingsPathname(pathname: string): boolean {
  return pathname === "/settings" || pathname.startsWith("/settings/");
}

export function App() {
  const [routeIsSettings, setRouteIsSettings] = useState(() =>
    typeof window !== "undefined" ? isSettingsPathname(window.location.pathname) : false,
  );

  const sidebarOpen = useUIStore((s) => s.sidebarOpen);
  const artifactOpen = useUIStore((s) => s.artifactOpen);
  const updateAvailableVersion = useUIStore((s) => s.updateAvailableVersion);
  const toggleSidebar = useUIStore((s) => s.toggleSidebar);
  const toggleArtifact = useUIStore((s) => s.toggleArtifact);
  const setCommandPaletteOpen = useUIStore((s) => s.setCommandPaletteOpen);
  const setUpdateAvailableVersion = useUIStore((s) => s.setUpdateAvailableVersion);
  const setSettingsTab = useUIStore((s) => s.setSettingsTab);

  const activeConversationId = useSidebarStore((s) => s.activeConversationId);
  const isDraftConversation = useSidebarStore((s) => s.isDraftConversation);
  const loadConversations = useSidebarStore((s) => s.loadConversations);
  const hydrateActiveStates = useSidebarStore((s) => s.hydrateActiveStates);
  const startNewChat = useSidebarStore((s) => s.startNewChat);
  const selectConversation = useSidebarStore((s) => s.selectConversation);
  const applyRunState = useSidebarStore((s) => s.applyRunState);
  const applyConversationChanged = useSidebarStore((s) => s.applyConversationChanged);

  const hydrateSettings = useSettingsStore((s) => s.hydrate);
  const refreshModels = useSettingsStore((s) => s.refreshModels);
  const modelsByProvider = useSettingsStore((s) => s.modelsByProvider);
  const selectedModel = useSettingsStore((s) => s.selectedModel);
  const setSelectedModel = useSettingsStore((s) => s.setSelectedModel);

  const hydrateMCP = useMCPStore((s) => s.hydrate);
  const applyMCPStatus = useMCPStore((s) => s.applyMCPStatus);

  const hydrateSkills = useSkillsStore((s) => s.hydrate);

  const openSettings = useCallback(
    (tab?: SettingsTab) => {
      if (tab) setSettingsTab(tab);
      if (api.isDesktop()) {
        void api.settings.openSettingsWindow();
      } else {
        window.history.pushState({}, "", "/settings");
        setRouteIsSettings(true);
      }
    },
    [setSettingsTab],
  );

  const closeBrowserSettings = useCallback(() => {
    window.history.pushState({}, "", "/");
    setRouteIsSettings(false);
  }, []);

  useEffect(() => {
    const offTheme = syncMyGoThemePreferences();
    void Promise.all([
      hydrateSettings(),
      hydrateMCP(),
      hydrateSkills(),
      loadConversations(),
      hydrateActiveStates(),
    ]);

    const offs = [
      offTheme,
      api.events.conversationChanged((evt) => {
        void applyConversationChanged(evt);
      }),
      api.events.runState((evt) => {
        applyRunState(evt);
      }),
      api.events.mcpStatus((evt) => {
        applyMCPStatus(evt);
      }),
      api.events.modelsChanged((evt) => {
        if (evt.providerId) {
          void refreshModels(evt.providerId, false);
        } else {
          void hydrateSettings();
        }
      }),
      api.events.skillsChanged(() => {
        void hydrateSkills();
      }),
      api.events.updateAvailable((evt) => {
        if (evt.version) {
          setUpdateAvailableVersion(evt.version);
          toast.info(`Update ${evt.version} is available.`);
        }
      }),
      api.events.uiAction((evt) => {
        if (evt.action === "new-chat") startNewChat();
        else if (evt.action === "toggle-sidebar") toggleSidebar();
        else if (evt.action === "toggle-artifact") toggleArtifact();
        else if (evt.action === "open-command-palette") setCommandPaletteOpen(true);
        else if (evt.action === "open-conversation" && evt.conversationId) {
          selectConversation(evt.conversationId);
        }
      }),
    ];

    const onPopState = () => {
      setRouteIsSettings(isSettingsPathname(window.location.pathname));
    };
    window.addEventListener("popstate", onPopState);

    return () => {
      window.removeEventListener("popstate", onPopState);
      for (const off of offs) off();
    };
  }, [
    applyConversationChanged,
    applyMCPStatus,
    applyRunState,
    hydrateActiveStates,
    hydrateMCP,
    hydrateSettings,
    hydrateSkills,
    loadConversations,
    refreshModels,
    selectConversation,
    setCommandPaletteOpen,
    setUpdateAvailableVersion,
    startNewChat,
    toggleArtifact,
    toggleSidebar,
  ]);

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (!(e.metaKey || e.ctrlKey)) return;
      const key = e.key.toLowerCase();
      if (key === "n") {
        e.preventDefault();
        startNewChat();
      } else if (key === ",") {
        e.preventDefault();
        openSettings();
      } else if (key === "\\") {
        e.preventDefault();
        if (e.shiftKey) toggleArtifact();
        else toggleSidebar();
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [openSettings, startNewChat, toggleArtifact, toggleSidebar]);

  if (routeIsSettings) {
    return (
      <>
        <SettingsView onBack={api.isDesktop() ? undefined : closeBrowserSettings} />
        <Toaster position="bottom-right" richColors />
      </>
    );
  }

  const enabledModels = Object.values(modelsByProvider)
    .flat()
    .filter((m) => m.enabled);

  return (
    <div className="flex h-screen w-screen overflow-hidden bg-transparent text-[var(--text-primary)]">
      {sidebarOpen && <Sidebar onOpenSettings={() => openSettings()} />}

      <div className="flex min-w-0 flex-1 flex-col bg-[var(--surface-main)]">
        <header className="macos-drag flex h-[44px] shrink-0 items-center justify-between gap-2 border-b border-[var(--border-subtle)] px-3">
          <div className={`flex items-center gap-2 ${sidebarOpen ? "" : "pl-[72px]"}`}>
            <Button
              variant="ghost"
              size="icon"
              onClick={toggleSidebar}
              title="Toggle Sidebar (⌘\)"
              aria-label="Toggle Sidebar"
            >
              <PanelLeft className="h-4 w-4" />
            </Button>

            <select
              data-testid="model-selector"
              aria-label="Select model"
              value={encodeModelRef(selectedModel)}
              onChange={(e) => setSelectedModel(decodeModelRef(e.target.value))}
              className="macos-no-drag h-7 max-w-[260px] cursor-pointer rounded-lg border border-[var(--border-subtle)] bg-[var(--surface-elevated)] px-2 text-xs font-medium text-[var(--text-primary)] focus:border-[var(--border-strong)] focus:outline-none"
            >
              {enabledModels.length === 0 ? (
                <option value="">No models configured</option>
              ) : (
                enabledModels.map((m) => (
                  <option key={encodeModelRef(m.ref)} value={encodeModelRef(m.ref)}>
                    {m.displayName}
                  </option>
                ))
              )}
            </select>

            {updateAvailableVersion && (
              <Badge tone="accent" className="macos-no-drag">
                <Sparkles className="h-3 w-3" />
                Update {updateAvailableVersion}
              </Badge>
            )}
          </div>

          <div className="flex items-center gap-1">
            <Button
              variant="ghost"
              size="xs"
              data-testid="command-palette-trigger"
              onClick={() => setCommandPaletteOpen(true)}
              title="Command Palette (⌘K)"
              className="gap-1 text-[var(--text-secondary)]"
            >
              <CommandIcon className="h-3.5 w-3.5" />
              <kbd className="text-[11px]">⌘K</kbd>
            </Button>

            <Button
              variant={artifactOpen ? "secondary" : "ghost"}
              size="icon"
              data-testid="toggle-artifact-btn"
              onClick={toggleArtifact}
              title="Toggle Artifact Panel (⌘⇧\)"
              aria-label="Toggle Artifact Panel"
            >
              <PanelRight className="h-4 w-4" />
            </Button>
          </div>
        </header>

        <div className="flex min-h-0 flex-1 overflow-hidden">
          <ThreadView
            conversationId={activeConversationId}
            isDraft={isDraftConversation}
            onOpenSettingsTab={(tab) => openSettings(tab)}
          />
          <ArtifactPanel />
        </div>
      </div>

      <CommandPalette onOpenSettings={() => openSettings()} />
      <Toaster position="bottom-right" richColors />
    </div>
  );
}
