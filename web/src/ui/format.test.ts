import { describe, expect, it } from "vitest";
import { greeting, relativeTime } from "./format";

describe("relativeTime", () => {
  const now = new Date(2026, 11, 15, 12).getTime();
  const ago = (s: number) => new Date(now - s * 1000).toISOString();
  it("rounds to the largest sensible unit", () => {
    expect(relativeTime(ago(10), now)).toBe("just now");
    expect(relativeTime(ago(5 * 60), now)).toMatch(/5 minutes ago/);
    expect(relativeTime(ago(3 * 3600), now)).toMatch(/3 hours ago/);
    expect(relativeTime(ago(86400), now)).toMatch(/yesterday|1 day ago/);
    expect(relativeTime(ago(21 * 86400), now)).toMatch(/3 weeks ago/);
  });
  it("survives a bad date", () => {
    expect(relativeTime("nope", now)).toBe("");
  });
});

describe("greeting", () => {
  it("follows the time of day", () => {
    expect(greeting(new Date(2026, 0, 1, 7))).toBe("Good morning");
    expect(greeting(new Date(2026, 0, 1, 13))).toBe("Good afternoon");
    expect(greeting(new Date(2026, 0, 1, 21))).toBe("Good evening");
    expect(greeting(new Date(2026, 0, 1, 2))).toBe("Good evening");
  });
});
