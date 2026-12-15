import type { ModelRef } from "../../bridge/mygo";

const KEY = "murmur.recentModels";
const MAX = 5;

export const modelKey = (ref?: ModelRef | null) => (ref ? `${ref.provider}::${ref.model}` : "");

export function readRecentModels(): ModelRef[] {
  try {
    const raw: unknown = JSON.parse(localStorage.getItem(KEY) ?? "[]");
    if (!Array.isArray(raw)) return [];
    return raw.filter((r): r is ModelRef => typeof r?.provider === "string" && typeof r?.model === "string").slice(0, MAX);
  } catch {
    return [];
  }
}

/** Moves ref to the front of the recently used models. */
export function pushRecentModel(ref: ModelRef, current = readRecentModels()): ModelRef[] {
  const next = [ref, ...current.filter((r) => modelKey(r) !== modelKey(ref))].slice(0, MAX);
  try {
    localStorage.setItem(KEY, JSON.stringify(next));
  } catch {
    // Private mode or a full quota only costs the Recent group.
  }
  return next;
}
