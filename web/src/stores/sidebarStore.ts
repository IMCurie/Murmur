import { create } from "zustand";
import { api } from "../bridge/client";
import type { Conversation, ConversationChangedEvent, RunStateEvent, SearchResult } from "../bridge/mygo";
import { generateUUIDv7 } from "../bridge/uuid";

interface SidebarState {
  conversations: Conversation[];
  /** Pinned chats, most recently pinned first; never also in `conversations`. */
  pinned: Conversation[];
  /** The active chat is temporary: kept out of history and deleted once left. */
  temporary: boolean;
  /** Instructions for the draft chat, sent with its first message. */
  draftSystemPrompt: string;
  nextCursor: string;
  activeConversationId: string;
  isDraftConversation: boolean;
  runStates: Record<string, string>;
  searchQuery: string;
  searchResults: SearchResult[];
  searching: boolean;
  loading: boolean;
  /** The first page of history has come back (or failed): until then, no chats means not yet known. */
  loaded: boolean;
  loadConversations: () => Promise<void>;
  loadMore: () => Promise<void>;
  hydrateActiveStates: () => Promise<void>;
  selectConversation: (id: string) => void;
  startNewChat: (opts?: { temporary?: boolean }) => string;
  setTemporary: (temporary: boolean) => void;
  setDraftSystemPrompt: (prompt: string) => void;
  setPinned: (id: string, pinned: boolean) => Promise<void>;
  exportConversation: (id: string) => Promise<string>;
  markPersisted: (id: string) => void;
  renameConversation: (id: string, title: string) => Promise<void>;
  deleteConversation: (id: string) => Promise<void>;
  setSearchQuery: (query: string) => void;
  runSearch: (query: string) => Promise<void>;
  applyRunState: (evt: RunStateEvent) => void;
  applyConversationChanged: (evt: ConversationChangedEvent) => Promise<void>;
}

const PAGE_LIMIT = 50;

/** A temporary chat that has been sent to is deleted as soon as it's left. */
function discardIfTemporary(state: Pick<SidebarState, "temporary" | "isDraftConversation" | "activeConversationId">) {
  if (state.temporary && !state.isDraftConversation) {
    void api.conversations.delete(state.activeConversationId).catch(() => {});
  }
}

/** Finds a conversation in the pinned or history lists. */
export function findConversation(state: Pick<SidebarState, "pinned" | "conversations">, id: string): Conversation | undefined {
  return state.pinned.find((c) => c.id === id) ?? state.conversations.find((c) => c.id === id);
}

export const useSidebarStore = create<SidebarState>((set, get) => ({
  conversations: [],
  pinned: [],
  temporary: false,
  draftSystemPrompt: "",
  nextCursor: "",
  activeConversationId: generateUUIDv7(),
  isDraftConversation: true,
  runStates: {},
  searchQuery: "",
  searchResults: [],
  searching: false,
  loading: false,
  loaded: false,

  loadConversations: async () => {
    set({ loading: true });
    try {
      const [page, pinned] = await Promise.all([
        api.conversations.list("", PAGE_LIMIT),
        api.conversations.listPinned().catch(() => get().pinned),
      ]);
      set({
        conversations: page.items ?? [],
        pinned: pinned ?? [],
        nextCursor: page.nextCursor ?? "",
        loading: false,
        loaded: true,
      });
    } catch {
      set({ loading: false, loaded: true });
    }
  },

  loadMore: async () => {
    const { nextCursor, conversations, loading } = get();
    if (!nextCursor || loading) return;
    set({ loading: true });
    try {
      const page = await api.conversations.list(nextCursor, PAGE_LIMIT);
      const seen = new Set(conversations.map((c) => c.id));
      const appended = (page.items ?? []).filter((c) => !seen.has(c.id));
      set({
        conversations: [...conversations, ...appended],
        nextCursor: page.nextCursor ?? "",
        loading: false,
      });
    } catch {
      set({ loading: false });
    }
  },

  hydrateActiveStates: async () => {
    try {
      const states = await api.chat.activeStates();
      set({ runStates: states ?? {} });
    } catch {
      set({ runStates: {} });
    }
  },

  selectConversation: (id: string) => {
    const state = get();
    if (id === state.activeConversationId) return;
    discardIfTemporary(state);
    set({ activeConversationId: id, isDraftConversation: false, temporary: false, draftSystemPrompt: "" });
  },

  startNewChat: (opts) => {
    const state = get();
    // ⌘N on an empty chat keeps it, only switching it in or out of temporary mode.
    if (state.isDraftConversation) {
      set({ temporary: Boolean(opts?.temporary) });
      return state.activeConversationId;
    }
    discardIfTemporary(state);
    const id = generateUUIDv7();
    set({ activeConversationId: id, isDraftConversation: true, temporary: Boolean(opts?.temporary), draftSystemPrompt: "" });
    return id;
  },

  setTemporary: (temporary) => {
    if (get().isDraftConversation) set({ temporary });
  },

  setDraftSystemPrompt: (prompt) => set({ draftSystemPrompt: prompt }),

  setPinned: async (id, pinned) => {
    await api.conversations.setPinned(id, pinned);
    await get().loadConversations();
  },

  exportConversation: (id) => api.conversations.exportMarkdown(id),

  markPersisted: (id: string) => {
    if (get().activeConversationId === id) {
      set({ isDraftConversation: false });
    }
  },

  renameConversation: async (id: string, title: string) => {
    const trimmed = title.trim();
    if (!trimmed) return;
    await api.conversations.rename(id, trimmed);
    set((state) => ({
      conversations: state.conversations.map((c) => (c.id === id ? { ...c, title: trimmed } : c)),
      pinned: state.pinned.map((c) => (c.id === id ? { ...c, title: trimmed } : c)),
    }));
  },

  deleteConversation: async (id: string) => {
    await api.conversations.delete(id);
    const state = get();
    const remaining = state.conversations.filter((c) => c.id !== id);
    const pinned = state.pinned.filter((c) => c.id !== id);
    const nextRunStates = { ...state.runStates };
    delete nextRunStates[id];

    if (state.activeConversationId === id) {
      const next = remaining[0];
      if (next) {
        set({
          conversations: remaining,
          pinned,
          runStates: nextRunStates,
          activeConversationId: next.id,
          isDraftConversation: false,
          temporary: false,
        });
      } else {
        set({
          conversations: remaining,
          pinned,
          runStates: nextRunStates,
          activeConversationId: generateUUIDv7(),
          isDraftConversation: true,
          temporary: false,
        });
      }
      return;
    }

    set({ conversations: remaining, pinned, runStates: nextRunStates });
  },

  setSearchQuery: (query: string) => {
    set({ searchQuery: query });
    if (!query.trim()) {
      set({ searchResults: [], searching: false });
    }
  },

  runSearch: async (query: string) => {
    const trimmed = query.trim();
    if (!trimmed) {
      set({ searchResults: [], searching: false });
      return;
    }
    set({ searching: true });
    try {
      const results = await api.conversations.search(trimmed);
      if (get().searchQuery.trim() === trimmed) {
        set({ searchResults: results ?? [], searching: false });
      }
    } catch {
      set({ searching: false });
    }
  },

  applyRunState: (evt: RunStateEvent) => {
    set((state) => {
      const next = { ...state.runStates };
      if (!evt.state || evt.state === "idle" || evt.state === "complete" || evt.state === "aborted" || evt.state === "error") {
        delete next[evt.conversationId];
      } else {
        next[evt.conversationId] = evt.state;
      }
      return { runStates: next };
    });
  },

  applyConversationChanged: async (evt: ConversationChangedEvent) => {
    if (evt.deleted) {
      const state = get();
      const remaining = state.conversations.filter((c) => c.id !== evt.conversationId);
      const pinned = state.pinned.filter((c) => c.id !== evt.conversationId);
      if (state.activeConversationId === evt.conversationId) {
        set({
          conversations: remaining,
          pinned,
          activeConversationId: remaining[0]?.id ?? generateUUIDv7(),
          isDraftConversation: !remaining[0],
          temporary: false,
        });
      } else {
        set({ conversations: remaining, pinned });
      }
      return;
    }
    await get().loadConversations();
  },
}));
