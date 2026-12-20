import { PanelLeft, SquarePen } from "lucide-react";
import { useCallback, useEffect, useState } from "react";
import { Toaster, toast } from "sonner";
import { api, syncMyGoThemePreferences } from "./bridge/client";
import { ArtifactPanel } from "./features/artifact/ArtifactPanel";
import { CommandPalette } from "./features/command/CommandPalette";
import { ModelPicker } from "./features/model/ModelPicker";
import { SettingsView } from "./features/settings/SettingsView";
import { DeleteChatDialog, exportChat } from "./features/sidebar/chatActions";
import { Sidebar } from "./features/sidebar/Sidebar";
import { ChatHeaderActions } from "./features/thread/ChatHeaderActions";
import { ThreadView } from "./features/thread/ThreadView";
import { useMCPStore } from "./stores/mcpStore";
import { useSettingsStore } from "./stores/settingsStore";
import { useSidebarStore } from "./stores/sidebarStore";
import { useSkillsStore } from "./stores/skillsStore";
import { useUIStore, type SettingsTab } from "./stores/uiStore";
import { applyAccent } from "./ui/accent";
import { Button } from "./ui/Button";

/** ⌘⇧E: export the open chat, if it has been saved. */
function exportActiveChat() {
  const { activeConversationId, isDraftConversation } = useSidebarStore.getState();
  if (isDraftConversation) {
    toast.info("Send a message first; there's nothing to export yet.");
    return;
  }
  void exportChat(activeConversationId);
}

function isSettingsPathname(pathname: string): boolean {
  return pathname === "/settings" || pathname.startsWith("/settings/");
}

export function App() {
  const [routeIsSettings, setRouteIsSettings] = useState(() =>
    typeof window !== "undefined" ? isSettingsPathname(window.location.pathname) : false,
  );

  const sidebarOpen = useUIStore((s) => s.sidebarOpen);
  const toggleSidebar = useUIStore((s) => s.toggleSidebar);
  const toggleArtifact = useUIStore((s) => s.toggleArtifact);
  const setSettingsTab = useUIStore((s) => s.setSettingsTab);
  const setCommandPaletteOpen = useUIStore((s) => s.setCommandPaletteOpen);

  const activeConversationId = useSidebarStore((s) => s.activeConversationId);
  const isDraftConversation = useSidebarStore((s) => s.isDraftConversation);
  const loadConversations = useSidebarStore((s) => s.loadConversations);
  const hydrateActiveStates = useSidebarStore((s) => s.hydrateActiveStates);
  const startNewChat = useSidebarStore((s) => s.startNewChat);
  const selectConversation = useSidebarStore((s) => s.selectConversation);
  const applyRunState = useSidebarStore((s) => s.applyRunState);
  const applyConversationChanged = useSidebarStore((s) => s.applyConversationChanged);

  const hydrateSettings = useSettingsStore((s) => s.hydrate);
  const reloadSettings = useSettingsStore((s) => s.reloadSettings);
  const refreshModels = useSettingsStore((s) => s.refreshModels);
  const settingsLoaded = useSettingsStore((s) => s.loaded);
  const accent = useSettingsStore((s) => s.settings.accent);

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
      // The settings window saved: the main window takes the change, the accent with it.
      api.events.settingsChanged(() => {
        void reloadSettings().catch(() => {});
      }),
      api.events.updateAvailable((evt) => {
        if (evt.version) toast.info(`Update ${evt.version} is available.`);
      }),
      api.events.uiAction((evt) => {
        if (evt.action === "new-chat") startNewChat();
        else if (evt.action === "new-temporary-chat") startNewChat({ temporary: true });
        else if (evt.action === "export-chat") exportActiveChat();
        else if (evt.action === "command-palette") setCommandPaletteOpen(!useUIStore.getState().commandPaletteOpen);
        else if (evt.action === "toggle-sidebar") toggleSidebar();
        else if (evt.action === "toggle-artifact") toggleArtifact();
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
    reloadSettings,
    selectConversation,
    setCommandPaletteOpen,
    startNewChat,
    toggleArtifact,
    toggleSidebar,
  ]);

  // Until settings load, the accent painted at launch stands; then the saved one takes over.
  useEffect(() => {
    if (settingsLoaded) applyAccent(accent);
  }, [accent, settingsLoaded]);

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (!(e.metaKey || e.ctrlKey)) return;
      const key = e.key.toLowerCase();
      if (key === "n") {
        e.preventDefault();
        startNewChat(e.shiftKey ? { temporary: true } : undefined);
      } else if (key === "k") {
        e.preventDefault();
        setCommandPaletteOpen(!useUIStore.getState().commandPaletteOpen);
      } else if (key === "e" && e.shiftKey) {
        e.preventDefault();
        exportActiveChat();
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
  }, [openSettings, setCommandPaletteOpen, startNewChat, toggleArtifact, toggleSidebar]);

  if (routeIsSettings) {
    return (
      <>
        <SettingsView onBack={api.isDesktop() ? undefined : closeBrowserSettings} />
        <AppToaster />
      </>
    );
  }

  return (
    <div className="vibrancy-sidebar flex h-screen w-screen overflow-hidden text-fg">
      {sidebarOpen && <Sidebar onOpenSettings={() => openSettings()} />}

      <div
        className={`flex min-w-0 flex-1 flex-col overflow-hidden bg-main ${sidebarOpen ? "border-l border-line" : ""}`}
      >
        <header className="macos-drag flex h-10 shrink-0 items-center gap-0.5 px-2">
          <div className={`flex min-w-0 flex-1 items-center gap-0.5 ${sidebarOpen ? "" : "pl-[70px]"}`}>
            {!sidebarOpen && (
              <>
                <Button variant="ghost" size="icon" onClick={toggleSidebar} title="Show Sidebar (⌘\)" aria-label="Toggle Sidebar">
                  <PanelLeft />
                </Button>
                <Button variant="ghost" size="icon" onClick={() => startNewChat()} title="New Chat (⌘N)" aria-label="New Chat">
                  <SquarePen />
                </Button>
              </>
            )}
            <ModelPicker onManageModels={() => openSettings(useSettingsStore.getState().providers.length ? "models" : "providers")} />
          </div>
          <ChatHeaderActions />
        </header>

        <div className="flex min-h-0 flex-1 overflow-hidden">
          <ThreadView conversationId={activeConversationId} isDraft={isDraftConversation} onOpenSettings={openSettings} />
        </div>
      </div>
      <ArtifactPanel />
      <CommandPalette onOpenSettings={openSettings} />
      <DeleteChatDialog />
      <AppToaster />
    </div>
  );
}

function AppToaster() {
  return (
    <Toaster
      position="bottom-center"
      offset={20}
      toastOptions={{
        classNames: {
          toast:
            "!rounded-[12px] !border-0 !bg-raised !text-fg !shadow-popover !text-[13px] !py-3 !px-3.5 !gap-2.5 !font-sans",
          description: "!text-fg-2",
          success: "[&_[data-icon]]:!text-success",
          error: "[&_[data-icon]]:!text-danger",
          warning: "[&_[data-icon]]:!text-warning",
          info: "[&_[data-icon]]:!text-accent-text",
        },
      }}
    />
  );
}
