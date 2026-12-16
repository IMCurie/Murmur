import { act, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { useUIStore } from "../stores/uiStore";
import { renderAssistantParts, segmentParts, summarizeSteps, thoughtNow, thoughtTitle } from "./ActivityGroup";
import type { PartRenderContext } from "./types";

const ctx: PartRenderContext = { conversationId: "c", messageId: "m", isStreaming: false, sources: [] };
const thought = { type: "reasoning", text: "Deciding which format suits the page. Then the layout.", state: "done" };
const fetch = { type: "tool-web_fetch", toolCallId: "f", state: "output-available", input: { url: "https://www.example.com/docs" }, output: "ok" };
const search = { type: "tool-web_search", toolCallId: "s", state: "output-available", input: { query: "letters" }, output: [] };
const create = {
  type: "tool-create_artifact",
  toolCallId: "c1",
  state: "output-available",
  input: { title: "Landing", content: "<p>" },
  output: { artifactId: "landing", version: 1, title: "Landing", kind: "html" },
};
const card = (id: string, version: number) => ({ type: "data-artifact", data: { artifactId: id, version, title: "Old", kind: "html" } });
const text = (t: string) => ({ type: "text", text: t });

function show(parts: unknown[], busy = false, c: PartRenderContext = ctx) {
  return render(<>{renderAssistantParts(parts, "m", c, busy)}</>);
}
afterEach(() => useUIStore.setState({ artifactOpen: false, draft: null, activeDraftId: null, activeArtifact: null }));
const header = () => screen.getAllByTestId("activity-group").at(-1)!.querySelector("button")!;

describe("segmentParts", () => {
  it("groups thinking and tools, and keeps text, artifacts and approvals in the flow", () => {
    const approval = { type: "tool-run_command", toolCallId: "r", state: "approval-requested", approval: { id: "ap" } };
    const segs = segmentParts([{ type: "step-start" }, thought, fetch, text("\n"), search, create, card("landing", 1), text("Done."), approval]);
    expect(segs.map((s) => (s.kind === "group" ? `group:${s.parts.length}` : (s.raw as { type: string }).type))).toEqual([
      "group:3",
      "tool-create_artifact",
      "text",
      "tool-run_command",
    ]);
  });
});

describe("what a step says", () => {
  it("titles a thought by its heading or first sentence, and moves on live only at a new heading", () => {
    expect(thoughtTitle(thought.text)).toBe("Deciding which format suits the page.");
    expect(thoughtTitle("**Planning the layout**\n\nA hero, then cards.")).toBe("Planning the layout");
    expect(thoughtNow("First this. Then that. And half a")).toBe("First this. Then that.");
    expect(thoughtNow("**One**\nx.\n**Two**\ny")).toBe("Two");
    expect(thoughtNow("no full sentence yet")).toBe("");
    // A URL's dots do not end a sentence, and the URL reads short.
    expect(thoughtTitle("The user wants a landing page for https://github.com/IMCurie/Murmur. Let me fetch the repo to understand what it is.")).toBe(
      "The user wants a landing page for github.com/IMCurie/Murmur.",
    );
    // A short opening takes the next sentence, so the line says what happens.
    expect(thoughtTitle("The user ref'd the repo. Let me build a landing page. It's a macOS client.")).toBe(
      "The user ref'd the repo. Let me build a landing page.",
    );
    expect(thoughtTitle("ID collision. Retry with a different id.")).toBe("ID collision. Retry with a different id.");
    expect(thoughtTitle("用户想要一个落地页。先抓取仓库看看。")).toBe("用户想要一个落地页。先抓取仓库看看。");
    expect(thoughtTitle("Version 1.2 of the API is out")).toBe("Version 1.2 of the API is out");
    expect(thoughtNow("Short one. And then a second that is still being")).toBe("Short one.");
  });

  it("sums up several tool calls", () => {
    expect(summarizeSteps([thought, fetch, { ...fetch, toolCallId: "g" }, search])).toBe("Fetched 2 pages, searched the web");
    expect(summarizeSteps([{ type: "tool-mcp__linear__list_issues", state: "output-available" }])).toBe("Used linear");
  });
});

describe("ActivityGroup", () => {
  it("shows thinking as one line that follows the thought, then folds to its title", () => {
    const { rerender } = show([{ ...thought, text: "Planning the page. Weighing a single file. Or two", state: "streaming" }], true);
    expect(header().textContent).toBe("Planning the page. Weighing a single file.");
    rerender(<>{renderAssistantParts([{ ...thought, text: "Planning the page. Weighing a single file. Or two. Or three.", state: "streaming" }], "m", ctx, true)}</>);
    expect(header().textContent).toBe("Planning the page. Weighing a single file.");
    expect(screen.getByTestId("activity-group").querySelector(".working-dots")).toBeTruthy();

    rerender(<>{renderAssistantParts([thought, text("Answer")], "m", ctx, false)}</>);
    expect(header().textContent).toBe("Deciding which format suits the page.");
    expect(header().getAttribute("aria-expanded")).toBe("false");
    fireEvent.click(header());
    expect(screen.getByTestId("activity-group").textContent).toContain("Then the layout.");
  });

  it("says what a running tool is doing", () => {
    show([thought, { ...fetch, state: "input-available" }], true);
    expect(header().textContent).toContain("Fetching");
    expect(header().textContent).toContain("example.com/docs");
  });

  it("counts the seconds a tool has been running", () => {
    vi.useFakeTimers();
    try {
      show([{ type: "tool-web_fetch", toolCallId: "w", state: "input-available", input: { url: "https://a.dev" } }], true);
      act(() => vi.advanceTimersByTime(3200));
      expect(header().textContent).toContain("3s");
    } finally {
      vi.useRealTimers();
    }
  });

  it("names a single finished step and opens it straight to its detail", () => {
    show([fetch]);
    expect(header().textContent).toBe("Fetchedexample.com/docs");
    fireEvent.click(header());
    expect(screen.queryByTestId("step-web_fetch")).toBeNull();
    expect(screen.getByTestId("activity-group").textContent).toContain("Result");
  });

  it("lists several steps in a box, each opening to its detail", () => {
    show([thought, fetch, search]);
    expect(header().textContent).toBe("Fetched a page, searched the web");
    fireEvent.click(header());
    expect(screen.getByTestId("step-thought").textContent).toBe("Deciding which format suits the page.");
    fireEvent.click(screen.getByTestId("step-web_fetch").querySelector("button")!);
    expect(screen.getByTestId("step-web_fetch").textContent).toContain("Result");
  });

  it("says it is still working when a reply goes quiet after its text, until more arrives", () => {
    vi.useFakeTimers();
    try {
      const { rerender } = show([thought, text("I will build it.")], true);
      expect(screen.queryByTestId("still-working")).toBeNull();
      act(() => vi.advanceTimersByTime(1600));
      expect(screen.getByTestId("still-working").textContent).toContain("Working");
      act(() => vi.advanceTimersByTime(3000));
      expect(screen.getByTestId("still-working").textContent).toContain("3s");

      rerender(<>{renderAssistantParts([thought, text("I will build it. Now")], "m", ctx, true)}</>);
      expect(screen.queryByTestId("still-working")).toBeNull();
      rerender(<>{renderAssistantParts([thought, text("I will build it. Now")], "m", ctx, false)}</>);
      act(() => vi.advanceTimersByTime(5000));
      expect(screen.queryByTestId("still-working")).toBeNull();
    } finally {
      vi.useRealTimers();
    }
  });

  it("shows dots before anything has arrived", () => {
    show([{ type: "step-start" }], true);
    expect(screen.getByTestId("activity-group").textContent).toBe("Thinking");
  });
});

describe("nothing said twice", () => {
  it("shows a short thought in full, with nothing to open", () => {
    show([{ type: "reasoning", state: "done", text: "I need to understand the repo before I can design a landing page for it, so I'll fetch it first." }]);
    const g = screen.getByTestId("activity-group");
    expect(g.textContent).toBe("I need to understand the repo before I can design a landing page for it, so I'll fetch it first.");
    expect(g.querySelector("button")).toBeNull();
  });

  it("sums up a tool and a thought instead of repeating the tool above its own row", () => {
    show([fetch, { type: "reasoning", state: "done", text: "The page is going to be in Chinese." }]);
    expect(header().textContent).toBe("Fetched a page");
    fireEvent.click(header());
    expect(screen.getAllByTestId("step-web_fetch")).toHaveLength(1);
    const t = screen.getByTestId("step-thought");
    expect(t.textContent).toBe("The page is going to be in Chinese.");
    expect(t.querySelector("button")).toBeNull();
  });
});

describe("artifacts in a reply", () => {
  it("draws each artifact where its tool call is, with the text after it", () => {
    show([thought, create, card("landing", 1), text("Made it.")]);
    const c = screen.getByTestId("artifact-card-landing");
    expect(screen.getAllByTestId("artifact-card-landing")).toHaveLength(1);
    expect(c.textContent).toContain("Code · HTML · 1 line");
    expect(c.compareDocumentPosition(screen.getByText("Made it.")) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });

  it("still shows a saved artifact the reply has no tool call for", () => {
    show([text("Here."), card("legacy", 2)]);
    expect(screen.getByTestId("artifact-card-legacy").textContent).toContain("v2");
  });

  it("does not say it is still working under a card that is being written", () => {
    vi.useFakeTimers();
    try {
      show([text("Building."), { type: "tool-create_artifact", toolCallId: "t1", state: "input-streaming", input: { title: "L", content: "<p>" } }], true);
      act(() => vi.advanceTimersByTime(3000));
      expect(screen.queryByTestId("still-working")).toBeNull();
    } finally {
      vi.useRealTimers();
    }
  });
});
