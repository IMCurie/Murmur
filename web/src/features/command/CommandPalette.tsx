import { Dialog } from "@base-ui/react/dialog";
import { Command } from "cmdk";
import {
  Download,
  Ghost,
  MessageSquare,
  PanelLeft,
  PanelRight,
  Pin,
  PinOff,
  Search,
  Settings,
  SquarePen,
  TextSearch,
} from "lucide-react";
import { useEffect, useState, type ComponentProps, type ReactNode } from "react";
import { api } from "../../bridge/client";
import type { SearchResult } from "../../bridge/mygo";
import { useSettingsStore } from "../../stores/settingsStore";
import { findConversation, useSidebarStore } from "../../stores/sidebarStore";
import { useUIStore, type SettingsTab } from "../../stores/uiStore";
import { modelLabel } from "../../ui/format";
import { termFilter } from "../../ui/cmdkFilter";
import { ModelIcon } from "../../ui/ProviderIcon";
import { exportChat, setChatPinned } from "../sidebar/chatActions";

const SETTINGS: Array<[SettingsTab, string]> = [
  ["providers", "Providers"],
  ["models", "Models"],
  ["mcp", "MCP Servers"],
  ["skills", "Skills"],
  ["search", "Web Search"],
  ["general", "General"],
];

const groupClass =
  "[&_[cmdk-group-heading]]:px-2.5 [&_[cmdk-group-heading]]:pb-1 [&_[cmdk-group-heading]]:pt-2.5 [&_[cmdk-group-heading]]:text-[11.5px] [&_[cmdk-group-heading]]:font-semibold [&_[cmdk-group-heading]]:text-fg-3";
const itemClass =
  "flex min-h-9 cursor-default select-none items-center gap-3 rounded-[9px] px-2.5 py-1.5 text-[13.5px] text-fg data-[selected=true]:bg-pressed";

const stripMarks = (s: string) => s.replace(/<\/?mark>/g, "");

function Item({ icon, children, shortcut, ...props }: { icon: ReactNode; children: ReactNode; shortcut?: string } & ComponentProps<typeof Command.Item>) {
  return (
    <Command.Item className={itemClass} {...props}>
      <span className="flex h-4 w-4 shrink-0 items-center justify-center text-fg-3 [&_svg]:h-4 [&_svg]:w-4">{icon}</span>
      <span className="min-w-0 flex-1 truncate">{children}</span>
      {shortcut && <kbd className="kbd ml-auto shrink-0">{shortcut}</kbd>}
    </Command.Item>
  );
}

/** ⌘K: run any command, switch model, jump to a chat, or search every message. */
export function CommandPalette({ onOpenSettings }: { onOpenSettings: (tab?: SettingsTab) => void }) {
  const open = useUIStore((s) => s.commandPaletteOpen);
  const setOpen = useUIStore((s) => s.setCommandPaletteOpen);
  const toggleSidebar = useUIStore((s) => s.toggleSidebar);
  const toggleArtifact = useUIStore((s) => s.toggleArtifact);

  const conversations = useSidebarStore((s) => s.conversations);
  const pinned = useSidebarStore((s) => s.pinned);
  const activeId = useSidebarStore((s) => s.activeConversationId);
  const isDraft = useSidebarStore((s) => s.isDraftConversation);
  const active = useSidebarStore((s) => findConversation(s, activeId));
  const selectConversation = useSidebarStore((s) => s.selectConversation);
  const startNewChat = useSidebarStore((s) => s.startNewChat);

  const providers = useSettingsStore((s) => s.providers);
  const modelsByProvider = useSettingsStore((s) => s.modelsByProvider);
  const setSelectedModel = useSettingsStore((s) => s.setSelectedModel);

  const [query, setQuery] = useState("");
  const [hits, setHits] = useState<SearchResult[]>([]);

  useEffect(() => {
    const q = query.trim();
    if (q.length < 2) {
      setHits([]);
      return;
    }
    let live = true;
    const timer = window.setTimeout(() => {
      api.conversations
        .search(q)
        .then((r) => live && setHits((r ?? []).slice(0, 8)))
        .catch(() => live && setHits([]));
    }, 150);
    return () => {
      live = false;
      window.clearTimeout(timer);
    };
  }, [query]);

  const close = () => {
    setOpen(false);
    setQuery("");
  };
  const run = (fn: () => void) => () => {
    close();
    fn();
  };

  const models = providers.flatMap((p) => (modelsByProvider[p.id] ?? []).filter((m) => m.enabled).map((m) => ({ m, p })));
  // The provider is named only where two providers serve a model of the same name.
  const sameName = new Map<string, number>();
  for (const { m } of models) sameName.set(modelLabel(m), (sameName.get(modelLabel(m)) ?? 0) + 1);
  const chats = [...pinned, ...conversations].slice(0, 30);
  const activePinned = pinned.some((c) => c.id === activeId);

  return (
    <Dialog.Root
      open={open}
      onOpenChange={(o) => {
        if (!o) close();
        else setOpen(true);
      }}
    >
      <Dialog.Portal>
        {/* Opened from the keyboard many times a day, so it appears and goes at once, as Spotlight does. */}
        <Dialog.Backdrop className="fixed inset-0 z-50 bg-black/15 dark:bg-black/45" />
        <Dialog.Popup
          data-testid="command-palette"
          aria-label="Command palette"
          className="fixed left-1/2 top-[16vh] z-50 w-[min(92vw,600px)] -translate-x-1/2 overflow-hidden rounded-[16px] bg-raised shadow-popover outline-none dark:bg-[#2f2f2f]"
        >
          <Command label="Command Palette" loop filter={termFilter}>
            <div className="flex items-center gap-3 border-b border-line px-4 py-3.5">
              <Search className="h-[18px] w-[18px] text-fg-3" />
              <Command.Input
                autoFocus
                value={query}
                onValueChange={setQuery}
                data-testid="command-input"
                placeholder="Search chats, models and commands"
                className="w-full bg-transparent text-[16px] tracking-[-0.01em] text-fg placeholder:text-fg-3 focus:outline-none"
              />
              <kbd className="kbd rounded-[5px] bg-sunken px-1.5 py-0.5">esc</kbd>
            </div>

            <Command.List className="max-h-[400px] scroll-py-2 overflow-y-auto p-2">
              <Command.Empty className="py-6 text-center text-[12.5px] text-fg-3">No matching commands.</Command.Empty>

              <Command.Group heading="Actions" className={groupClass}>
                <Item icon={<SquarePen />} shortcut="⌘N" onSelect={run(() => startNewChat())}>
                  New Chat
                </Item>
                <Item icon={<Ghost />} shortcut="⌘⇧N" onSelect={run(() => startNewChat({ temporary: true }))}>
                  New Temporary Chat
                </Item>
                {active && !isDraft && (
                  <>
                    <Item icon={<Download />} shortcut="⌘⇧E" onSelect={run(() => void exportChat(active.id))}>
                      Export Chat as Markdown…
                    </Item>
                    <Item icon={activePinned ? <PinOff /> : <Pin />} onSelect={run(() => void setChatPinned(active.id, !activePinned))}>
                      {activePinned ? "Unpin Chat" : "Pin Chat"}
                    </Item>
                  </>
                )}
                <Item icon={<PanelLeft />} shortcut="⌘\" onSelect={run(toggleSidebar)}>
                  Toggle Sidebar
                </Item>
                <Item icon={<PanelRight />} shortcut="⌘⇧\" onSelect={run(toggleArtifact)}>
                  Toggle Artifact Panel
                </Item>
              </Command.Group>

              {hits.length > 0 && (
                <Command.Group heading="Messages" className={groupClass} forceMount>
                  {hits.map((h) => (
                    <Item
                      key={`${h.conversationId}-${h.messageId}`}
                      value={`message ${h.messageId}`}
                      forceMount
                      icon={<TextSearch />}
                      onSelect={run(() => selectConversation(h.conversationId))}
                    >
                      <span className="block truncate">{h.title || "Untitled"}</span>
                      <span className="block truncate text-[12px] text-fg-3">{stripMarks(h.snippet)}</span>
                    </Item>
                  ))}
                </Command.Group>
              )}

              {chats.length > 0 && (
                <Command.Group heading="Chats" className={groupClass}>
                  {chats.map((c) => (
                    <Item key={c.id} value={`chat ${c.id}`} keywords={[c.title || "Untitled"]} icon={<MessageSquare />} onSelect={run(() => selectConversation(c.id))}>
                      {c.title || "Untitled"}
                    </Item>
                  ))}
                </Command.Group>
              )}

              {models.length > 0 && (
                <Command.Group heading="Switch Model" className={groupClass}>
                  {models.map(({ m, p }) => (
                    <Item
                      key={`${m.ref.provider}::${m.ref.model}`}
                      value={`model ${m.ref.provider}::${m.ref.model}`}
                      keywords={[modelLabel(m), m.ref.model, p.name, "model"]}
                      icon={<ModelIcon modelId={m.ref.model} providerKind={p.kind} />}
                      onSelect={run(() => setSelectedModel(m.ref))}
                    >
                      {modelLabel(m)}
                      {(sameName.get(modelLabel(m)) ?? 0) > 1 && <span className="ml-2 text-[11.5px] text-fg-3">{p.name}</span>}
                    </Item>
                  ))}
                </Command.Group>
              )}

              <Command.Group heading="Settings" className={groupClass}>
                {SETTINGS.map(([tab, label]) => (
                  <Item key={tab} value={`settings ${tab}`} keywords={[label, "settings"]} icon={<Settings />} onSelect={run(() => onOpenSettings(tab))}>
                    Settings: {label}
                  </Item>
                ))}
              </Command.Group>
            </Command.List>
          </Command>
        </Dialog.Popup>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
