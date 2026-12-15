import { describe, expect, it } from "vitest";
import { withServer } from "./chatToolsStore";

describe("withServer", () => {
  it("switches servers off and back on per chat", () => {
    let s = withServer({}, "c1", "github", false);
    s = withServer(s, "c1", "github", false);
    s = withServer(s, "c1", "linear", false);
    expect(s).toEqual({ c1: ["github", "linear"] });
    s = withServer(s, "c1", "github", true);
    s = withServer(s, "c1", "linear", true);
    expect(s).toEqual({});
  });

  it("keeps the most recently changed chats", () => {
    let s = {};
    for (let i = 0; i < 205; i++) s = withServer(s, `c${i}`, "x", false);
    const keys = Object.keys(s);
    expect(keys).toHaveLength(200);
    expect(keys[0]).toBe("c5");
    expect(keys.at(-1)).toBe("c204");
  });
});
