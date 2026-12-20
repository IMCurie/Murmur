import { describe, expect, it } from "vitest";
import type { Conversation } from "../../bridge/mygo";
import { buildRows, dateGroup } from "./groups";

const now = new Date(2026, 11, 15, 9, 30); // Tue Dec 15 2026, 09:30 local
const at = (y: number, m: number, d: number, h = 12) => new Date(y, m, d, h);
const conv = (id: string, updated: Date): Conversation => ({
  id,
  title: id,
  activeLeafId: null as unknown as string,
  createdAt: updated.toISOString(),
  updatedAt: updated.toISOString(),
});

describe("dateGroup", () => {
  it("buckets by calendar day, not 24-hour windows", () => {
    expect(dateGroup(at(2026, 11, 15, 0), now).key).toBe("today");
    expect(dateGroup(at(2026, 11, 14, 23), now).key).toBe("yesterday");
    expect(dateGroup(at(2026, 11, 9), now).key).toBe("week");
    expect(dateGroup(at(2026, 11, 8), now).key).toBe("week");
    expect(dateGroup(at(2026, 11, 7), now).key).toBe("month");
    expect(dateGroup(at(2026, 10, 20), now).key).toBe("month");
    expect(dateGroup(at(2026, 2, 3), now)).toEqual({ key: "m-2", label: new Intl.DateTimeFormat(undefined, { month: "long" }).format(at(2026, 2, 3)) });
    expect(dateGroup(at(2024, 5, 1), now)).toEqual({ key: "y-2024", label: "2024" });
  });

  it("treats clock skew into the future as today", () => {
    expect(dateGroup(at(2026, 11, 16), now).key).toBe("today");
  });

  it("files a zero or unreadable timestamp under Older, not 1970", () => {
    expect(dateGroup(new Date(0), now)).toEqual({ key: "older", label: "Older" });
    expect(dateGroup(new Date("not a date"), now)).toEqual({ key: "older", label: "Older" });
  });
});

describe("buildRows", () => {
  const history = [conv("a", at(2026, 11, 15)), conv("b", at(2026, 11, 15, 8)), conv("c", at(2026, 11, 14)), conv("d", at(2025, 0, 1))];

  it("puts pinned first, then one header per date run", () => {
    const rows = buildRows([conv("p", at(2020, 0, 1))], history, now, new Set());
    expect(rows.map((r) => (r.kind === "header" ? `#${r.label}:${r.count}` : r.conv.id))).toEqual([
      "#Pinned:1",
      "p",
      "#Today:2",
      "a",
      "b",
      "#Yesterday:1",
      "c",
      "#2025:1",
      "d",
    ]);
    expect(rows[1]).toMatchObject({ kind: "conv", pinned: true });
    expect(rows[3]).toMatchObject({ kind: "conv", pinned: false });
  });

  it("keeps a collapsed group's header and hides its rows", () => {
    const rows = buildRows([], history, now, new Set(["today"]));
    expect(rows[0]).toMatchObject({ kind: "header", key: "today", collapsed: true, count: 2 });
    expect(rows[1]).toMatchObject({ kind: "header", key: "yesterday" });
  });

  it("gives each group one header when history arrives out of order", () => {
    const rows = buildRows([], [conv("e", new Date(0)), ...history, conv("f", at(2026, 11, 16))], now, new Set());
    expect(rows.map((r) => (r.kind === "header" ? `#${r.label}:${r.count}` : r.conv.id))).toEqual([
      "#Today:3",
      "a",
      "b",
      "f",
      "#Yesterday:1",
      "c",
      "#2025:1",
      "d",
      "#Older:1",
      "e",
    ]);
  });

  it("renders nothing for no chats", () => {
    expect(buildRows([], [], now, new Set())).toEqual([]);
  });
});
