import { create } from "zustand";

const KEY = "murmur.chatTools";
/** Remember switches for this many chats; older ones fall back to "all on". */
const MAX_CHATS = 200;

type DisabledByChat = Record<string, string[]>;

function load(): DisabledByChat {
  try {
    const raw: unknown = JSON.parse(localStorage.getItem(KEY) ?? "{}");
    if (!raw || typeof raw !== "object" || Array.isArray(raw)) return {};
    const out: DisabledByChat = {};
    for (const [id, list] of Object.entries(raw)) {
      if (Array.isArray(list)) out[id] = list.filter((s): s is string => typeof s === "string");
    }
    return out;
  } catch {
    return {};
  }
}

function save(state: DisabledByChat) {
  try {
    localStorage.setItem(KEY, JSON.stringify(state));
  } catch {
    // Quota or private mode: the switches just won't survive a restart.
  }
}

/** Removes `serverId` from (enabled) or adds it to (disabled) a chat's list, newest chats last. */
export function withServer(state: DisabledByChat, chatId: string, serverId: string, enabled: boolean): DisabledByChat {
  const { [chatId]: current = [], ...rest } = state;
  const next = enabled ? current.filter((s) => s !== serverId) : [...new Set([...current, serverId])];
  const entries = Object.entries(rest);
  if (next.length > 0) entries.push([chatId, next]);
  return Object.fromEntries(entries.slice(-MAX_CHATS));
}

interface ChatToolsState {
  /** MCP servers switched off per chat; every server is on by default. */
  disabled: DisabledByChat;
  setServerEnabled: (chatId: string, serverId: string, enabled: boolean) => void;
}

export const useChatToolsStore = create<ChatToolsState>((set, get) => ({
  disabled: load(),
  setServerEnabled: (chatId, serverId, enabled) => {
    const disabled = withServer(get().disabled, chatId, serverId, enabled);
    save(disabled);
    set({ disabled });
  },
}));

const NONE: string[] = [];

export const disabledServersFor = (chatId: string) => useChatToolsStore.getState().disabled[chatId] ?? NONE;

export function useDisabledServers(chatId: string): string[] {
  return useChatToolsStore((s) => s.disabled[chatId] ?? NONE);
}
