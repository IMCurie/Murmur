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
      className="fixed inset-0 z-50 flex items-start justify-center bg-black/15 pt-[16vh] dark:bg-black/45"
      onClick={() => setOpen(false)}
    >
      <div
        className="w-[min(92vw,600px)] overflow-hidden rounded-[16px] bg-raised shadow-popover dark:bg-[#2a2a29]"
        onClick={(e) => e.stopPropagation()}
      >
        <Command label="Command Palette">
          <div className="flex items-center gap-3 border-b border-line px-4 py-3.5">
            <Search className="h-[18px] w-[18px] text-fg-3" />
            <Command.Input
              autoFocus
              placeholder="Search chats, models and commands"
              className="w-full bg-transparent text-[16px] tracking-[-0.01em] text-fg placeholder:text-fg-3 focus:outline-none"
            />
            <kbd className="kbd rounded-[5px] bg-sunken px-1.5 py-0.5">esc</kbd>
          </div>

          <Command.List className="max-h-[380px] scroll-py-2 overflow-y-auto p-2">
            <Command.Empty className="py-6 text-center text-[12.5px] text-fg-3">
              No matching commands.
            </Command.Empty>

            <Command.Group
              heading="Actions"
              className="[&_[cmdk-group-heading]]:px-2.5 [&_[cmdk-group-heading]]:pb-1 [&_[cmdk-group-heading]]:pt-2 [&_[cmdk-group-heading]]:text-[11.5px] [&_[cmdk-group-heading]]:font-semibold [&_[cmdk-group-heading]]:text-fg-3"
            >
              <Command.Item
                onSelect={() => {
                  startNewChat();
                  setOpen(false);
                }}
                className="flex h-9 cursor-default items-center gap-3 rounded-[9px] px-2.5 text-[13.5px] text-fg aria-selected:bg-accent aria-selected:text-white [&[aria-selected=true]_*]:!text-white"
              >
                <MessageSquarePlus className="h-4 w-4 text-fg-3" />
                <span>New Chat</span>
                <kbd className="kbd ml-auto">⌘N</kbd>
              </Command.Item>
              <Command.Item
                onSelect={() => {
                  toggleSidebar();
                  setOpen(false);
                }}
                className="flex h-9 cursor-default items-center gap-3 rounded-[9px] px-2.5 text-[13.5px] text-fg aria-selected:bg-accent aria-selected:text-white [&[aria-selected=true]_*]:!text-white"
              >
                <PanelLeft className="h-4 w-4 text-fg-3" />
                <span>Toggle Sidebar</span>
                <kbd className="kbd ml-auto">⌘\</kbd>
              </Command.Item>
              <Command.Item
                onSelect={() => {
                  toggleArtifact();
                  setOpen(false);
                }}
                className="flex h-9 cursor-default items-center gap-3 rounded-[9px] px-2.5 text-[13.5px] text-fg aria-selected:bg-accent aria-selected:text-white [&[aria-selected=true]_*]:!text-white"
              >
                <PanelRight className="h-4 w-4 text-fg-3" />
                <span>Toggle Artifact Panel</span>
                <kbd className="kbd ml-auto">⌘⇧\</kbd>
              </Command.Item>
              <Command.Item
                onSelect={() => {
                  setOpen(false);
                  onOpenSettings();
                }}
                className="flex h-9 cursor-default items-center gap-3 rounded-[9px] px-2.5 text-[13.5px] text-fg aria-selected:bg-accent aria-selected:text-white [&[aria-selected=true]_*]:!text-white"
              >
                <Settings className="h-4 w-4 text-fg-3" />
                <span>Open Settings</span>
                <kbd className="kbd ml-auto">⌘,</kbd>
              </Command.Item>
            </Command.Group>

            {enabledModels.length > 0 && (
              <Command.Group
                heading="Models"
                className="mt-1 [&_[cmdk-group-heading]]:px-2.5 [&_[cmdk-group-heading]]:pb-1 [&_[cmdk-group-heading]]:pt-2 [&_[cmdk-group-heading]]:text-[11.5px] [&_[cmdk-group-heading]]:font-semibold [&_[cmdk-group-heading]]:text-fg-3"
              >
                {enabledModels.map((model) => (
                  <Command.Item
                    key={`${model.ref.provider}:${model.ref.model}`}
                    value={`model ${model.displayName} ${model.ref.model} ${model.ref.provider}`}
                    onSelect={() => {
                      setSelectedModel(model.ref);
                      setOpen(false);
                    }}
                    className="flex h-9 cursor-default items-center gap-3 rounded-[9px] px-2.5 text-[13.5px] text-fg aria-selected:bg-accent aria-selected:text-white [&[aria-selected=true]_*]:!text-white"
                  >
                    <Cpu className="h-4 w-4 text-fg-3" />
                    <span className="truncate">{model.displayName}</span>
                    <span className="ml-auto text-[11.5px] text-fg-3">{model.ref.provider}</span>
                  </Command.Item>
                ))}
              </Command.Group>
            )}

            {conversations.length > 0 && (
              <Command.Group
                heading="Conversations"
                className="mt-1 [&_[cmdk-group-heading]]:px-2.5 [&_[cmdk-group-heading]]:pb-1 [&_[cmdk-group-heading]]:pt-2 [&_[cmdk-group-heading]]:text-[11.5px] [&_[cmdk-group-heading]]:font-semibold [&_[cmdk-group-heading]]:text-fg-3"
              >
                {conversations.slice(0, 20).map((conv) => (
                  <Command.Item
                    key={conv.id}
                    value={`chat ${conv.title} ${conv.id}`}
                    onSelect={() => {
                      selectConversation(conv.id);
                      setOpen(false);
                    }}
                    className="flex h-9 cursor-default items-center gap-3 rounded-[9px] px-2.5 text-[13.5px] text-fg aria-selected:bg-accent aria-selected:text-white [&[aria-selected=true]_*]:!text-white"
                  >
                    <MessageSquare className="h-4 w-4 text-fg-3" />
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
