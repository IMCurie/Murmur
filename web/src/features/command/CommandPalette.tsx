import { Command } from "cmdk";
import {
  Cpu,
  MessageSquare,
  MessageSquarePlus,
  PanelLeft,
  PanelRight,
  Search,
  Settings,
} from "lucide-react";
import { useEffect } from "react";
import { useSettingsStore } from "../../stores/settingsStore";
import { useSidebarStore } from "../../stores/sidebarStore";
import { useUIStore } from "../../stores/uiStore";

export interface CommandPaletteProps {
  onOpenSettings: () => void;
}

export function CommandPalette({ onOpenSettings }: CommandPaletteProps) {
  const open = useUIStore((s) => s.commandPaletteOpen);
  const setOpen = useUIStore((s) => s.setCommandPaletteOpen);
  const toggleSidebar = useUIStore((s) => s.toggleSidebar);
  const toggleArtifact = useUIStore((s) => s.toggleArtifact);

  const conversations = useSidebarStore((s) => s.conversations);
  const selectConversation = useSidebarStore((s) => s.selectConversation);
  const startNewChat = useSidebarStore((s) => s.startNewChat);

  const modelsByProvider = useSettingsStore((s) => s.modelsByProvider);
  const setSelectedModel = useSettingsStore((s) => s.setSelectedModel);

  const enabledModels = Object.values(modelsByProvider)
    .flat()
    .filter((m) => m.enabled);

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
        e.preventDefault();
        setOpen(!open);
      } else if (e.key === "Escape" && open) {
        setOpen(false);
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [open, setOpen]);

  if (!open) return null;

  return (
    <div
      data-testid="command-palette"
      className="fixed inset-0 z-50 flex items-start justify-center bg-black/35 pt-[14vh] backdrop-blur-[2px]"
      onClick={() => setOpen(false)}
    >
      <div
        className="w-[min(92vw,540px)] overflow-hidden rounded-2xl border border-[var(--border-strong)] bg-[var(--surface-main)] shadow-2xl"
        onClick={(e) => e.stopPropagation()}
      >
        <Command label="Command Palette">
          <div className="flex items-center gap-2 border-b border-[var(--border-subtle)] px-3.5 py-2.5">
            <Search className="h-4 w-4 text-[var(--text-muted)]" />
            <Command.Input
              autoFocus
              placeholder="Jump to chat, switch model, or run command…"
              className="w-full bg-transparent text-sm text-[var(--text-primary)] placeholder:text-[var(--text-muted)] focus:outline-none"
            />
            <kbd className="rounded bg-black/6 px-1.5 py-0.5 text-[10px] text-[var(--text-muted)] dark:bg-white/10">
              ESC
            </kbd>
          </div>

          <Command.List className="max-h-80 overflow-y-auto p-1.5">
            <Command.Empty className="py-6 text-center text-xs text-[var(--text-muted)]">
              No matching commands.
            </Command.Empty>

            <Command.Group
              heading="Actions"
              className="[&_[cmdk-group-heading]]:px-2 [&_[cmdk-group-heading]]:py-1 [&_[cmdk-group-heading]]:text-[10.5px] [&_[cmdk-group-heading]]:font-semibold [&_[cmdk-group-heading]]:uppercase [&_[cmdk-group-heading]]:text-[var(--text-muted)]"
            >
              <Command.Item
                onSelect={() => {
                  startNewChat();
                  setOpen(false);
                }}
                className="flex cursor-pointer items-center gap-2 rounded-lg px-2.5 py-2 text-xs text-[var(--text-primary)] aria-selected:bg-black/6 dark:aria-selected:bg-white/10"
              >
                <MessageSquarePlus className="h-3.5 w-3.5 text-[var(--text-secondary)]" />
                <span>New Chat</span>
                <kbd className="ml-auto text-[10px] text-[var(--text-muted)]">⌘N</kbd>
              </Command.Item>
              <Command.Item
                onSelect={() => {
                  toggleSidebar();
                  setOpen(false);
                }}
                className="flex cursor-pointer items-center gap-2 rounded-lg px-2.5 py-2 text-xs text-[var(--text-primary)] aria-selected:bg-black/6 dark:aria-selected:bg-white/10"
              >
                <PanelLeft className="h-3.5 w-3.5 text-[var(--text-secondary)]" />
                <span>Toggle Sidebar</span>
                <kbd className="ml-auto text-[10px] text-[var(--text-muted)]">⌘\</kbd>
              </Command.Item>
              <Command.Item
                onSelect={() => {
                  toggleArtifact();
                  setOpen(false);
                }}
                className="flex cursor-pointer items-center gap-2 rounded-lg px-2.5 py-2 text-xs text-[var(--text-primary)] aria-selected:bg-black/6 dark:aria-selected:bg-white/10"
              >
                <PanelRight className="h-3.5 w-3.5 text-[var(--text-secondary)]" />
                <span>Toggle Artifact Panel</span>
                <kbd className="ml-auto text-[10px] text-[var(--text-muted)]">⌘⇧\</kbd>
              </Command.Item>
              <Command.Item
                onSelect={() => {
                  setOpen(false);
                  onOpenSettings();
                }}
                className="flex cursor-pointer items-center gap-2 rounded-lg px-2.5 py-2 text-xs text-[var(--text-primary)] aria-selected:bg-black/6 dark:aria-selected:bg-white/10"
              >
                <Settings className="h-3.5 w-3.5 text-[var(--text-secondary)]" />
                <span>Open Settings</span>
                <kbd className="ml-auto text-[10px] text-[var(--text-muted)]">⌘,</kbd>
              </Command.Item>
            </Command.Group>

            {enabledModels.length > 0 && (
              <Command.Group
                heading="Models"
                className="mt-1 [&_[cmdk-group-heading]]:px-2 [&_[cmdk-group-heading]]:py-1 [&_[cmdk-group-heading]]:text-[10.5px] [&_[cmdk-group-heading]]:font-semibold [&_[cmdk-group-heading]]:uppercase [&_[cmdk-group-heading]]:text-[var(--text-muted)]"
              >
                {enabledModels.map((model) => (
                  <Command.Item
                    key={`${model.ref.provider}:${model.ref.model}`}
                    value={`model ${model.displayName} ${model.ref.model} ${model.ref.provider}`}
                    onSelect={() => {
                      setSelectedModel(model.ref);
                      setOpen(false);
                    }}
                    className="flex cursor-pointer items-center gap-2 rounded-lg px-2.5 py-2 text-xs text-[var(--text-primary)] aria-selected:bg-black/6 dark:aria-selected:bg-white/10"
                  >
                    <Cpu className="h-3.5 w-3.5 text-[var(--text-secondary)]" />
                    <span className="truncate">{model.displayName}</span>
                    <span className="ml-auto text-[10.5px] text-[var(--text-muted)]">{model.ref.provider}</span>
                  </Command.Item>
                ))}
              </Command.Group>
            )}

            {conversations.length > 0 && (
              <Command.Group
                heading="Conversations"
                className="mt-1 [&_[cmdk-group-heading]]:px-2 [&_[cmdk-group-heading]]:py-1 [&_[cmdk-group-heading]]:text-[10.5px] [&_[cmdk-group-heading]]:font-semibold [&_[cmdk-group-heading]]:uppercase [&_[cmdk-group-heading]]:text-[var(--text-muted)]"
              >
                {conversations.slice(0, 20).map((conv) => (
                  <Command.Item
                    key={conv.id}
                    value={`chat ${conv.title} ${conv.id}`}
                    onSelect={() => {
                      selectConversation(conv.id);
                      setOpen(false);
                    }}
                    className="flex cursor-pointer items-center gap-2 rounded-lg px-2.5 py-2 text-xs text-[var(--text-primary)] aria-selected:bg-black/6 dark:aria-selected:bg-white/10"
                  >
                    <MessageSquare className="h-3.5 w-3.5 text-[var(--text-secondary)]" />
                    <span className="truncate">{conv.title || "Untitled Chat"}</span>
                  </Command.Item>
                ))}
              </Command.Group>
            )}
          </Command.List>
        </Command>
      </div>
    </div>
  );
}
