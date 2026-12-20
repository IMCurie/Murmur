import { Check, ChevronRight, MoreHorizontal, PanelLeft, Search, Settings, SquarePen, X } from "lucide-react";
import { useEffect, useMemo, useState } from "react";
import { Virtuoso } from "react-virtuoso";
import { toast } from "sonner";
import type { Conversation } from "../../bridge/mygo";
import { useSettingsStore } from "../../stores/settingsStore";
import { useSidebarStore } from "../../stores/sidebarStore";
import { useUIStore } from "../../stores/uiStore";
import { Button } from "../../ui/Button";
import { cn } from "../../ui/cn";
import { ContextMenu, ContextMenuPopup, Menu, MenuPopup } from "../../ui/Menu";
import { ModelIcon } from "../../ui/ProviderIcon";
import { ConversationMenuItems } from "./chatActions";
import { buildRows } from "./groups";

const COLLAPSED_KEY = "murmur.sidebar.collapsed";

function loadCollapsed(): Set<string> {
  try {
    const raw = JSON.parse(localStorage.getItem(COLLAPSED_KEY) ?? "[]");
    return new Set(Array.isArray(raw) ? raw.filter((k): k is string => typeof k === "string") : []);
  } catch {
    return new Set();
  }
}

export interface SidebarProps {
  onOpenSettings: () => void;
}

export function Sidebar({ onOpenSettings }: SidebarProps) {
  const {
    conversations,
    pinned,
    activeConversationId,
    runStates,
    searchQuery,
    searchResults,
    searching,
    selectConversation,
    startNewChat,
    renameConversation,
    setSearchQuery,
    runSearch,
    loadMore,
    loaded,
  } = useSidebarStore();

  const toggleSidebar = useUIStore((s) => s.toggleSidebar);
  const providers = useSettingsStore((s) => s.providers);
  const [editingId, setEditingId] = useState<string | null>(null);
  const [editingTitle, setEditingTitle] = useState("");
  const [collapsed, setCollapsed] = useState(loadCollapsed);
  // Grouped against the current time whenever the lists change.
  const rows = useMemo(() => buildRows(pinned, conversations, new Date(), collapsed), [pinned, conversations, collapsed]);
  const providerKind = (id: string) => providers.find((p) => p.id === id)?.kind;

  const toggleGroup = (key: string) => {
    setCollapsed((prev) => {
      const next = new Set(prev);
      if (next.has(key)) next.delete(key);
      else next.add(key);
      localStorage.setItem(COLLAPSED_KEY, JSON.stringify([...next]));
      return next;
    });
  };

  const startRename = (conv: Conversation) => {
    setEditingId(conv.id);
    setEditingTitle(conv.title || "");
  };

  useEffect(() => {
    if (!searchQuery.trim()) return;
    const timer = window.setTimeout(() => {
      void runSearch(searchQuery);
    }, 180);
    return () => window.clearTimeout(timer);
  }, [searchQuery, runSearch]);

  const commitRename = async (id: string) => {
    const trimmed = editingTitle.trim();
    setEditingId(null);
    if (!trimmed) return;
    try {
      await renameConversation(id, trimmed);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Failed to rename conversation");
    }
  };

  return (
    <aside
      data-testid="sidebar"
      className="flex h-full w-[256px] shrink-0 flex-col select-none"
    >
      <div className="macos-drag flex h-[52px] shrink-0 items-center justify-end gap-0.5 pl-[84px] pr-2.5">
        <Button variant="ghost" size="icon" onClick={toggleSidebar} title="Hide Sidebar (⌘\)" aria-label="Toggle Sidebar">
          <PanelLeft />
        </Button>
        <Button
          variant="ghost"
          size="icon"
          data-testid="new-chat-btn"
          onClick={() => startNewChat()}
          title="New Chat (⌘N)"
          aria-label="New Chat"
        >
          <SquarePen />
        </Button>
      </div>

      <div className="px-3 pb-2">
        <label className="group relative flex items-center">
          <Search className="pointer-events-none absolute left-2.5 h-[14px] w-[14px] text-fg-3" />
          <input
            type="text"
            value={searchQuery}
            onChange={(e) => setSearchQuery(e.target.value)}
            placeholder="Search"
            aria-label="Search conversations"
            className="macos-no-drag h-[30px] w-full rounded-[8px] bg-[rgba(0,0,0,0.05)] pl-8 pr-7 text-[13px] text-fg outline-none transition-shadow placeholder:text-fg-3 focus:bg-raised focus:shadow-[0_0_0_3px_var(--accent-soft),0_0_0_1px_color-mix(in_srgb,var(--accent)_45%,transparent)] dark:bg-white/7 dark:focus:bg-white/8"
          />
          {searchQuery && (
            <button
              type="button"
              onClick={() => setSearchQuery("")}
              aria-label="Clear search"
              className="absolute right-2 rounded-full p-0.5 text-fg-3 transition-[color,scale] duration-150 ease-[var(--ease-out)] hover:text-fg active:scale-[0.97]"
            >
              <X className="h-3.5 w-3.5" />
            </button>
          )}
        </label>
      </div>

      <div className="min-h-0 flex-1 overflow-hidden">
        {searchQuery.trim() ? (
          <div className="h-full overflow-y-auto px-2 py-1">
            {searching ? (
              <div className="px-3 py-6 text-center text-[12px] text-fg-3">Searching…</div>
            ) : searchResults.length === 0 ? (
              <div className="px-3 py-6 text-center text-[12px] text-fg-3">No results for “{searchQuery.trim()}”</div>
            ) : (
              <div className="space-y-px">
                {searchResults.map((res) => (
                  <button
                    key={`${res.conversationId}-${res.messageId}`}
                    type="button"
                    onClick={() => {
                      selectConversation(res.conversationId);
                      setSearchQuery("");
                    }}
                    className="w-full cursor-default rounded-[8px] px-2.5 py-2 text-left transition-colors hover:bg-hover"
                  >
                    <div dir="auto" className="truncate text-[13px] font-medium text-fg">{res.title || "Untitled"}</div>
                    <div className="mt-0.5 line-clamp-2 text-[12px] leading-snug text-fg-2">{res.snippet}</div>
                  </button>
                ))}
              </div>
            )}
          </div>
        ) : (
          rows.length === 0 ? (
            loaded && <div className="px-4 py-8 text-center text-[12.5px] text-fg-3">No chats yet</div>
          ) : (
          <Virtuoso
            style={{ height: "100%" }}
            data={rows}
            endReached={() => void loadMore()}
            computeItemKey={(_i, row) => (row.kind === "header" ? `h:${row.key}` : `c:${row.conv.id}`)}
            itemContent={(index, row) => {
              if (row.kind === "header") {
                return (
                  <div className={cn("px-2.5 pb-0.5", index > 0 ? "pt-3" : "pt-1")}>
                    <button
                      type="button"
                      data-testid={`sidebar-group-${row.key}`}
                      aria-expanded={!row.collapsed}
                      onClick={() => toggleGroup(row.key)}
                      title={row.collapsed ? `${row.count} ${row.count === 1 ? "chat" : "chats"}` : undefined}
                      className="group/h flex h-6 w-full cursor-default items-center gap-1 rounded-[6px] px-2.5 text-left text-[11.5px] font-semibold text-fg-3 hover:text-fg-2"
                    >
                      <span className="truncate">{row.label}</span>
                      <ChevronRight
                        className={cn(
                          "ml-auto h-3 w-3 shrink-0 opacity-0 transition-transform duration-150 group-hover/h:opacity-100",
                          !row.collapsed && "rotate-90",
                          row.collapsed && "opacity-100",
                        )}
                      />
                    </button>
                  </div>
                );
              }

              const conv = row.conv;
              const isActive = conv.id === activeConversationId;
              const runState = runStates[conv.id];
              const isRunning = runState === "starting" || runState === "streaming" || runState === "running-tools";
              const needsApproval = runState === "awaiting-approval";
              const isEditing = editingId === conv.id;
              const items = (
                <ConversationMenuItems id={conv.id} title={conv.title} pinned={row.pinned} onRename={() => startRename(conv)} />
              );

              return (
                <div className="px-2.5 py-px">
                  <ContextMenu.Root>
                  <ContextMenu.Trigger
                    data-testid={`sidebar-conv-${conv.id}`}
                    data-active={isActive || undefined}
                    className={cn(
                      "group relative flex h-[30px] items-center rounded-[7px] text-[13px] data-[popup-open]:bg-hover",
                      isActive ? "bg-pressed text-fg" : "text-fg/85 hover:bg-hover",
                    )}
                  >
                    {isEditing ? (
                      <div className="flex flex-1 items-center gap-1 px-1">
                        <input
                          autoFocus
                          aria-label="Chat title"
                          value={editingTitle}
                          onChange={(e) => setEditingTitle(e.target.value)}
                          onBlur={() => void commitRename(conv.id)}
                          onKeyDown={(e) => {
                            if (e.key === "Enter") void commitRename(conv.id);
                            if (e.key === "Escape") setEditingId(null);
                          }}
                          className="h-[24px] flex-1 rounded-[5px] bg-raised px-1.5 text-[13px] text-fg shadow-[0_0_0_3px_var(--accent-soft),0_0_0_1px_color-mix(in_srgb,var(--accent)_45%,transparent)] outline-none"
                        />
                        <button
                          type="button"
                          aria-label="Save title"
                          onMouseDown={(e) => e.preventDefault()}
                          onClick={() => void commitRename(conv.id)}
                          className="rounded p-0.5 text-fg-2 hover:text-fg"
                        >
                          <Check className="h-3.5 w-3.5" />
                        </button>
                      </div>
                    ) : (
                      <>
                        <button
                          type="button"
                          // Selects as the mouse goes down, as Mail's and Finder's sidebars do; a
                          // Control-click is the context menu. Click covers the keyboard.
                          onPointerDown={(e) => {
                            if (e.button === 0 && !e.ctrlKey) selectConversation(conv.id);
                          }}
                          onClick={() => selectConversation(conv.id)}
                          className="flex h-full min-w-0 flex-1 cursor-default items-center gap-2 pl-2.5 pr-2 text-left group-hover:pr-8"
                        >
                          {conv.model ? (
                            <ModelIcon
                              modelId={conv.model.model}
                              providerKind={providerKind(conv.model.provider)}
                              mono
                              className={cn("h-3.5 w-3.5", isActive ? "text-fg-2" : "text-fg-3")}
                            />
                          ) : (
                            <span className="h-3.5 w-3.5 shrink-0" />
                          )}
                          <span dir="auto" title={conv.title || undefined} className="truncate">{conv.title || "Untitled"}</span>
                          {isRunning && (
                            <span
                              title="Generating…"
                              aria-label="Running"
                              className="ml-auto h-1.5 w-1.5 shrink-0 animate-pulse rounded-full bg-accent motion-reduce:animate-none"
                            />
                          )}
                          {needsApproval && (
                            <span
                              title="Waiting for your approval"
                              aria-label="Needs approval"
                              className="ml-auto h-1.5 w-1.5 shrink-0 rounded-full bg-warning group-hover:hidden"
                            />
                          )}
                        </button>

                        <Menu.Root>
                          <Menu.Trigger
                            aria-label={`More actions for ${conv.title || "Untitled"}`}
                            className="absolute right-1 hidden h-6 w-6 cursor-default items-center justify-center rounded-[5px] text-fg-3 hover:bg-hover hover:text-fg group-hover:flex data-[popup-open]:flex data-[popup-open]:bg-hover"
                          >
                            <MoreHorizontal className="h-3.5 w-3.5" />
                          </Menu.Trigger>
                          <MenuPopup className="min-w-[200px]">{items}</MenuPopup>
                        </Menu.Root>
                      </>
                    )}
                  </ContextMenu.Trigger>
                  <ContextMenuPopup className="min-w-[200px]">{items}</ContextMenuPopup>
                  </ContextMenu.Root>
                </div>
              );
            }}
          />
          )
        )}
      </div>

      <div className="px-2.5 pb-2.5 pt-1">
        <button
          type="button"
          data-testid="open-settings-btn"
          onClick={onOpenSettings}
          className="macos-no-drag flex h-[30px] w-full cursor-default items-center gap-2 rounded-[7px] px-2.5 text-[13px] text-fg-2 transition-colors hover:bg-hover hover:text-fg"
        >
          <Settings className="h-[15px] w-[15px]" />
          <span>Settings</span>
        </button>
      </div>
    </aside>
  );
}
