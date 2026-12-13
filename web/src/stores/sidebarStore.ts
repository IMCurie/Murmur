import { create } from "zustand";
import { api } from "../bridge/client";
import type { Conversation, ConversationChangedEvent, RunStateEvent, SearchResult } from "../bridge/mygo";
import { generateUUIDv7 } from "../bridge/uuid";

interface SidebarState {
  conversations: Conversation[];
  nextCursor: string;
  activeConversationId: string;
  isDraftConversation: boolean;
  runStates: Record<string, string>;
  searchQuery: string;
  searchResults: SearchResult[];
  searching: boolean;
  loading: boolean;
  loadConversations: () => Promise<void>;
  loadMore: () => Promise<void>;
  hydrateActiveStates: () => Promise<void>;
  selectConversation: (id: string) => void;
  startNewChat: () => string;
  markPersisted: (id: string) => void;
  renameConversation: (id: string, title: string) => Promise<void>;
  deleteConversation: (id: string) => Promise<void>;
  setSearchQuery: (query: string) => void;
  runSearch: (query: string) => Promise<void>;
  applyRunState: (evt: RunStateEvent) => void;
  applyConversationChanged: (evt: ConversationChangedEvent) => Promise<void>;
}

const PAGE_LIMIT = 50;

export const useSidebarStore = create<SidebarState>((set, get) => ({
  conversations: [],
  nextCursor: "",
  activeConversationId: generateUUIDv7(),
  isDraftConversation: true,
  runStates: {},
  searchQuery: "",
  searchResults: [],
  searching: false,
  loading: false,

  loadConversations: async () => {
    set({ loading: true });
    try {
      const page = await api.conversations.list("", PAGE_LIMIT);
      set({
        conversations: page.items ?? [],
        nextCursor: page.nextCursor ?? "",
        loading: false,
      });
    } catch {
      set({ loading: false });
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
    set({ activeConversationId: id, isDraftConversation: false });
  },

  startNewChat: () => {
    const id = generateUUIDv7();
    set({ activeConversationId: id, isDraftConversation: true });
    return id;
  },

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
    }));
  },

  deleteConversation: async (id: string) => {
    await api.conversations.delete(id);
    const state = get();
    const remaining = state.conversations.filter((c) => c.id !== id);
    const nextRunStates = { ...state.runStates };
    delete nextRunStates[id];

    if (state.activeConversationId === id) {
      const next = remaining[0];
      if (next) {
        set({
          conversations: remaining,
          runStates: nextRunStates,
          activeConversationId: next.id,
          isDraftConversation: false,
        });
      } else {
        set({
          conversations: remaining,
          runStates: nextRunStates,
          activeConversationId: generateUUIDv7(),
          isDraftConversation: true,
        });
      }
      return;
    }

    set({ conversations: remaining, runStates: nextRunStates });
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
      if (state.activeConversationId === evt.conversationId) {
        set({
          conversations: remaining,
          activeConversationId: remaining[0]?.id ?? generateUUIDv7(),
          isDraftConversation: !remaining[0],
        });
      } else {
        set({ conversations: remaining });
      }
      return;
    }
    await get().loadConversations();
  },
}));
