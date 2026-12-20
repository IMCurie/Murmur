import type { Conversation } from "../../bridge/mygo";

export interface DateGroup {
  key: string;
  label: string;
}

const DAY = 24 * 60 * 60 * 1000;
const monthName = new Intl.DateTimeFormat(undefined, { month: "long" });

function startOfDay(d: Date): number {
  return new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime();
}

/** The history group a chat last touched at `at` belongs in, like ChatGPT's and Claude's sidebars. */
export function dateGroup(at: Date, now: Date): DateGroup {
  // A missing or zero timestamp (an import that never had one) is not a real date in 1970.
  if (!(at.getTime() > 0)) return { key: "older", label: "Older" };
  const days = Math.round((startOfDay(now) - startOfDay(at)) / DAY);
  if (days <= 0) return { key: "today", label: "Today" };
  if (days === 1) return { key: "yesterday", label: "Yesterday" };
  if (days <= 7) return { key: "week", label: "Previous 7 Days" };
  if (days <= 30) return { key: "month", label: "Previous 30 Days" };
  if (at.getFullYear() === now.getFullYear()) {
    return { key: `m-${at.getMonth()}`, label: monthName.format(at) };
  }
  return { key: `y-${at.getFullYear()}`, label: String(at.getFullYear()) };
}

export type SidebarRow =
  | { kind: "header"; key: string; label: string; count: number; collapsed: boolean }
  | { kind: "conv"; conv: Conversation; pinned: boolean };

/**
 * Flattens pinned chats and the date-grouped history into one list of
 * headers and rows, for a single virtualized list. Collapsed groups keep
 * their header and drop their rows.
 */
export function buildRows(pinned: Conversation[], history: Conversation[], now: Date, collapsed: ReadonlySet<string>): SidebarRow[] {
  const rows: SidebarRow[] = [];
  const push = (key: string, label: string, convs: Conversation[], isPinned: boolean) => {
    const isCollapsed = collapsed.has(key);
    rows.push({ kind: "header", key, label, count: convs.length, collapsed: isCollapsed });
    if (!isCollapsed) for (const conv of convs) rows.push({ kind: "conv", conv, pinned: isPinned });
  };

  if (pinned.length > 0) push("pinned", "Pinned", pinned, true);

  // History arrives newest first, but a chat touched since the last page loaded, or a
  // clock-skewed one, can land out of order: gather by group so each has one header.
  const groups = new Map<string, { label: string; convs: Conversation[] }>();
  for (const conv of history) {
    const g = dateGroup(new Date(conv.updatedAt), now);
    const bucket = groups.get(g.key);
    if (bucket) bucket.convs.push(conv);
    else groups.set(g.key, { label: g.label, convs: [conv] });
  }
  const older = groups.get("older");
  groups.delete("older");
  for (const [key, g] of groups) push(key, g.label, g.convs, false);
  if (older) push("older", older.label, older.convs, false);
  return rows;
}
