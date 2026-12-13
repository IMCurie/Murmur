import { Check, MessageSquarePlus, Pencil, Search, Settings, Trash2, X } from "lucide-react";
import { useEffect, useMemo, useState } from "react";
import { Virtuoso } from "react-virtuoso";
import { toast } from "sonner";
import type { Conversation } from "../../bridge/mygo";
import { useSidebarStore } from "../../stores/sidebarStore";
import { Button } from "../../ui/Button";
import { cn } from "../../ui/cn";

type SidebarRow =
  | { kind: "header"; id: string; label: string }
  | { kind: "item"; id: string; conversation: Conversation };

function dateGroupLabel(isoDate: string): string {
  const date = new Date(isoDate);
  if (Number.isNaN(date.getTime())) return "Older";
  const now = new Date();
  const startOfToday = new Date(now.getFullYear(), now.getMonth(), now.getDate()).getTime();
  const ts = date.getTime();
  const dayMs = 24 * 60 * 60 * 1000;
  if (ts >= startOfToday) return "Today";
  if (ts >= startOfToday - dayMs) return "Yesterday";
  if (ts >= startOfToday - 7 * dayMs) return "Previous 7 Days";
  return "Older";
}

function buildGroupedRows(conversations: Conversation[]): SidebarRow[] {
  const rows: SidebarRow[] = [];
  let lastGroup = "";
  for (const conv of conversations) {
    const group = dateGroupLabel(conv.updatedAt || conv.createdAt);
    if (group !== lastGroup) {
      rows.push({ kind: "header", id: `hdr-${group}`, label: group });
      lastGroup = group;
    }
    rows.push({ kind: "item", id: conv.id, conversation: conv });
  }
  return rows;
}

export interface SidebarProps {
  onOpenSettings: () => void;
}

export function Sidebar({ onOpenSettings }: SidebarProps) {
  const {
    conversations,
    activeConversationId,
    runStates,
    searchQuery,
    searchResults,
    searching,
    selectConversation,
    startNewChat,
    renameConversation,
    deleteConversation,
    setSearchQuery,
    runSearch,
    loadMore,
  } = useSidebarStore();

  const [editingId, setEditingId] = useState<string | null>(null);
  const [editingTitle, setEditingTitle] = useState("");

  useEffect(() => {
    if (!searchQuery.trim()) return;
    const timer = window.setTimeout(() => {
      void runSearch(searchQuery);
    }, 180);
    return () => window.clearTimeout(timer);
  }, [searchQuery, runSearch]);

  const rows = useMemo(() => buildGroupedRows(conversations), [conversations]);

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

  const handleDelete = async (id: string) => {
    try {
      await deleteConversation(id);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Failed to delete conversation");
    }
  };

  return (
    <aside
      data-testid="sidebar"
      className="vibrancy-sidebar flex h-full w-[252px] shrink-0 flex-col border-r border-[var(--border-subtle)] select-none"
    >
      <div className="macos-drag flex h-[44px] shrink-0 items-center justify-end px-3 pl-[78px]">
        <Button
          variant="ghost"
          size="xs"
          data-testid="new-chat-btn"
          onClick={() => startNewChat()}
          title="New Chat (⌘N)"
          className="gap-1 text-[var(--text-primary)]"
        >
          <MessageSquarePlus className="h-3.5 w-3.5" />
          <span>New Chat</span>
        </Button>
      </div>

      <div className="px-2.5 pb-2">
        <div className="relative flex items-center">
          <Search className="pointer-events-none absolute left-2.5 h-3.5 w-3.5 text-[var(--text-muted)]" />
          <input
            type="text"
            value={searchQuery}
            onChange={(e) => setSearchQuery(e.target.value)}
            placeholder="Search chats..."
            aria-label="Search conversations"
            className="macos-no-drag h-8 w-full rounded-lg border border-[var(--border-subtle)] bg-[var(--surface-main)]/70 pl-8 pr-7 text-xs text-[var(--text-primary)] placeholder:text-[var(--text-muted)] focus:border-[var(--border-strong)] focus:outline-none"
          />
          {searchQuery && (
            <button
              type="button"
              onClick={() => setSearchQuery("")}
              aria-label="Clear search"
              className="absolute right-2 text-[var(--text-muted)] hover:text-[var(--text-primary)]"
            >
              <X className="h-3.5 w-3.5" />
            </button>
          )}
        </div>
      </div>

      <div className="min-h-0 flex-1 overflow-hidden px-1.5">
        {searchQuery.trim() ? (
          <div className="h-full overflow-y-auto px-1 py-1">
            {searching ? (
              <div className="px-2 py-4 text-center text-xs text-[var(--text-muted)]">Searching…</div>
            ) : searchResults.length === 0 ? (
              <div className="px-2 py-4 text-center text-xs text-[var(--text-muted)]">No matching conversations</div>
            ) : (
              <div className="space-y-1">
                {searchResults.map((res) => (
                  <button
                    key={`${res.conversationId}-${res.messageId}`}
                    type="button"
                    onClick={() => {
                      selectConversation(res.conversationId);
                      setSearchQuery("");
                    }}
                    className="w-full cursor-pointer rounded-lg px-2.5 py-2 text-left transition-colors hover:bg-black/5 dark:hover:bg-white/8"
                  >
                    <div className="truncate text-xs font-medium text-[var(--text-primary)]">
                      {res.title || "Untitled"}
                    </div>
                    <div className="mt-0.5 line-clamp-2 text-[11px] text-[var(--text-secondary)]">
                      {res.snippet}
                    </div>
                  </button>
                ))}
              </div>
            )}
          </div>
        ) : rows.length === 0 ? (
          <div className="px-3 py-8 text-center text-xs text-[var(--text-muted)]">
            No conversations yet.
            <br />
            Press ⌘N to start one.
          </div>
        ) : (
          <Virtuoso
            style={{ height: "100%" }}
            data={rows}
            endReached={() => void loadMore()}
            itemContent={(_index, row) => {
              if (row.kind === "header") {
                return (
                  <div className="px-2.5 pb-1 pt-3 text-[10.5px] font-semibold uppercase tracking-wider text-[var(--text-muted)]">
                    {row.label}
                  </div>
                );
              }

              const conv = row.conversation;
              const isActive = conv.id === activeConversationId;
              const runState = runStates[conv.id];
              const isRunning = runState === "starting" || runState === "streaming" || runState === "running-tools";
              const needsApproval = runState === "awaiting-approval";
              const isEditing = editingId === conv.id;

              return (
                <div
                  data-testid={`sidebar-conv-${conv.id}`}
                  className={cn(
                    "group relative mx-1 my-0.5 flex items-center justify-between gap-1 rounded-lg px-2 py-1.5 text-[13px] transition-colors",
                    isActive
                      ? "bg-black/8 font-medium text-[var(--text-primary)] dark:bg-white/12"
                      : "text-[var(--text-secondary)] hover:bg-black/5 hover:text-[var(--text-primary)] dark:hover:bg-white/6",
                  )}
                >
                  {isEditing ? (
                    <div className="flex flex-1 items-center gap-1">
                      <input
                        autoFocus
                        value={editingTitle}
                        onChange={(e) => setEditingTitle(e.target.value)}
                        onKeyDown={(e) => {
                          if (e.key === "Enter") void commitRename(conv.id);
                          if (e.key === "Escape") setEditingId(null);
                        }}
                        className="h-6 flex-1 rounded border border-[var(--border-strong)] bg-[var(--surface-main)] px-1.5 text-xs text-[var(--text-primary)] focus:outline-none"
                      />
                      <button
                        type="button"
                        aria-label="Save title"
                        onClick={() => void commitRename(conv.id)}
                        className="p-0.5 text-emerald-600 hover:text-emerald-500"
                      >
                        <Check className="h-3.5 w-3.5" />
                      </button>
                    </div>
                  ) : (
                    <>
                      <button
                        type="button"
                        onClick={() => selectConversation(conv.id)}
                        onDoubleClick={() => {
                          setEditingId(conv.id);
                          setEditingTitle(conv.title || "");
                        }}
                        className="flex min-w-0 flex-1 cursor-pointer items-center gap-1.5 text-left"
                      >
                        <span className="truncate">{conv.title || "Untitled Chat"}</span>
                      </button>

                      <div className="flex shrink-0 items-center gap-1">
                        {isRunning && (
                          <span
                            title="Generating…"
                            aria-label="Running"
                            className="inline-block text-xs text-[var(--mygo-accent)] animate-spin"
                          >
                            ◌
                          </span>
                        )}
                        {needsApproval && (
                          <span
                            title="Needs tool approval"
                            aria-label="Needs approval"
                            className="h-2 w-2 rounded-full bg-amber-500"
                          />
                        )}
                        <div className="hidden items-center gap-0.5 group-hover:flex">
                          <button
                            type="button"
                            aria-label="Rename conversation"
                            onClick={(e) => {
                              e.stopPropagation();
                              setEditingId(conv.id);
                              setEditingTitle(conv.title || "");
                            }}
                            className="rounded p-0.5 text-[var(--text-muted)] hover:bg-black/8 hover:text-[var(--text-primary)] dark:hover:bg-white/10"
                          >
                            <Pencil className="h-3 w-3" />
                          </button>
                          <button
                            type="button"
                            aria-label="Delete conversation"
                            onClick={(e) => {
                              e.stopPropagation();
                              void handleDelete(conv.id);
                            }}
                            className="rounded p-0.5 text-[var(--text-muted)] hover:bg-red-500/15 hover:text-red-500"
                          >
                            <Trash2 className="h-3 w-3" />
                          </button>
                        </div>
                      </div>
                    </>
                  )}
                </div>
              );
            }}
          />
        )}
      </div>

      <div className="border-t border-[var(--border-subtle)] p-2">
        <Button
          variant="ghost"
          size="sm"
          data-testid="open-settings-btn"
          onClick={onOpenSettings}
          className="w-full justify-start gap-2 text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
        >
          <Settings className="h-4 w-4" />
          <span>Settings</span>
          <kbd className="ml-auto text-[11px] text-[var(--text-muted)]">⌘,</kbd>
        </Button>
      </div>
    </aside>
  );
}
