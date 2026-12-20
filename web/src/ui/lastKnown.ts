import { useEffect } from "react";

const PREFIX = "murmur.lastKnown.";

function read<T>(key: string): T | undefined {
  try {
    const raw = localStorage.getItem(PREFIX + key);
    return raw === null ? undefined : (JSON.parse(raw) as T);
  } catch {
    return undefined;
  }
}

/**
 * `value` once it is `known`; until then, what it was on the last visit. A control
 * that only appears once the backend answers would push its neighbours when it does,
 * so it lays out as it did last time and settles to the real value in place.
 */
export function useLastKnown<T>(key: string, value: T, known: boolean): T {
  const json = JSON.stringify(value) ?? "null";
  useEffect(() => {
    if (!known) return;
    try {
      localStorage.setItem(PREFIX + key, json);
    } catch {
      // Storage full or disabled: next launch lays out from the live value alone.
    }
  }, [key, json, known]);
  if (known) return value;
  const last = read<T>(key);
  return last === undefined ? value : last;
}
