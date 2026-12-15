import { Check, PanelLeft, Pencil, Search, Settings, SquarePen, Trash2, X } from "lucide-react";
import { useEffect, useState } from "react";
import { Virtuoso } from "react-virtuoso";
import { toast } from "sonner";
import { useSidebarStore } from "../../stores/sidebarStore";
import { useUIStore } from "../../stores/uiStore";
import { Button } from "../../ui/Button";
import { cn } from "../../ui/cn";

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

  const toggleSidebar = useUIStore((s) => s.toggleSidebar);
  const [editingId, setEditingId] = useState<string | null>(null);
  const [editingTitle, setEditingTitle] = useState("");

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
            className="macos-no-drag h-[30px] w-full rounded-[8px] bg-[rgba(30,26,20,0.05)] pl-8 pr-7 text-[13px] text-fg outline-none transition-shadow placeholder:text-fg-3 focus:bg-raised focus:shadow-[0_0_0_3px_var(--accent-soft),0_0_0_1px_color-mix(in_srgb,var(--accent)_45%,transparent)] dark:bg-white/7 dark:focus:bg-white/8"
          />
          {searchQuery && (
            <button
              type="button"
              onClick={() => setSearchQuery("")}
              aria-label="Clear search"
              className="absolute right-2 rounded-full p-0.5 text-fg-3 transition-colors duration-150 hover:text-fg active:scale-[0.97]"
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
          <Virtuoso
            style={{ height: "100%" }}
            data={conversations}
            endReached={() => void loadMore()}
            itemContent={(_index, conv) => {
              const isActive = conv.id === activeConversationId;
              const runState = runStates[conv.id];
              const isRunning = runState === "starting" || runState === "streaming" || runState === "running-tools";
              const needsApproval = runState === "awaiting-approval";
              const isEditing = editingId === conv.id;

              return (
                <div className="px-2.5 py-px">
                  <div
                    data-testid={`sidebar-conv-${conv.id}`}
                    data-active={isActive || undefined}
                    className={cn(
                      "group relative flex h-[30px] items-center rounded-[7px] text-[13px] transition-colors duration-100",
                      isActive ? "bg-pressed text-fg" : "text-fg/85 hover:bg-hover",
                    )}
                  >
                    {isEditing ? (
                      <div className="flex flex-1 items-center gap-1 px-1">
                        <input
                          autoFocus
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
                          onClick={() => selectConversation(conv.id)}
                          className="flex h-full min-w-0 flex-1 cursor-default items-center gap-2 pl-2.5 pr-2 text-left group-hover:pr-14"
                        >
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

                        <div className="absolute inset-y-0 right-1 hidden items-center gap-px group-hover:flex">
                          <button
                            type="button"
                            aria-label="Rename conversation"
                            title="Rename"
                            onClick={(e) => {
                              e.stopPropagation();
                              setEditingId(conv.id);
                              setEditingTitle(conv.title || "");
                            }}
                            className="rounded-[5px] p-1 text-fg-3 hover:bg-hover hover:text-fg"
                          >
                            <Pencil className="h-3 w-3" />
                          </button>
                          <button
                            type="button"
                            aria-label="Delete conversation"
                            title="Delete"
                            onClick={(e) => {
                              e.stopPropagation();
                              void handleDelete(conv.id);
                            }}
                            className="rounded-[5px] p-1 text-fg-3 hover:bg-hover hover:text-danger"
                          >
                            <Trash2 className="h-3 w-3" />
                          </button>
                        </div>
                      </>
                    )}
                  </div>
                </div>
              );
            }}
          />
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
