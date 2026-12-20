import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { useUIStore } from "../stores/uiStore";
import { countWork, formatDuration, renderAssistantParts, segmentParts, thoughtInfos, thoughtNow, thoughtTitle } from "./ActivityGroup";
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
/** The line the reply's work folds into. */
const line = () => screen.getByTestId("worked-for").querySelector("button")!;
const openWork = () => fireEvent.click(line());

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
});

describe("the work line while the reply works", () => {
  it("opens to the rounds while it works, and folds once the answer is being written", () => {
    const answer = text("Here is the plan.\n\nFirst, the layout.");
    const { rerender } = show([thought, search, { ...fetch, state: "input-available" }], true);
    expect(line().getAttribute("aria-expanded")).toBe("true");
    expect(line().textContent).toBe("Working1 search1 page");
    expect(line().querySelector(".text-shimmer")?.textContent).toBe("Working");
    expect(screen.getByTestId("work-turn").getAttribute("data-live")).toBe("true");

    // A short sentence after the work may be the model saying what it does next.
    rerender(<>{renderAssistantParts([thought, search, fetch, text("Now the prices.")], "m", ctx, true)}</>);
    expect(line().getAttribute("aria-expanded")).toBe("true");

    rerender(<>{renderAssistantParts([thought, search, fetch, answer], "m", ctx, true)}</>);
    expect(line().getAttribute("aria-expanded")).toBe("false");
    // Folded, the line says where the work got to.
    expect(line().textContent).toBe("Deciding which format suits the page.1 search1 page");

    rerender(<>{renderAssistantParts([thought, search, fetch, answer], "m", ctx, false)}</>);
    expect(line().textContent).toBe("Worked1 search1 page");
    expect(line().querySelector(".text-shimmer")).toBeNull();
    expect(line().getAttribute("aria-expanded")).toBe("false");
  });

  it("stays as the user left it", () => {
    const { rerender } = show([thought, { ...search, state: "input-available" }], true);
    openWork();
    expect(line().getAttribute("aria-expanded")).toBe("false");
    rerender(<>{renderAssistantParts([thought, search, { ...fetch, state: "input-available" }], "m", ctx, true)}</>);
    expect(line().getAttribute("aria-expanded")).toBe("false");
  });

  /** Folds the open line, so it says the stage. */
  const fold = () => {
    openWork();
    return line().textContent;
  };

  it("folded, says the stage it is in, in the model's words, with what the work has done so far", () => {
    show([thought, search, { ...fetch, state: "input-available" }], true);
    expect(fold()).toBe("Deciding which format suits the page.1 search1 page");
  });

  it("moves on to the last thing the model said on its way, which is what it does next", () => {
    const said = text("Both sources agree on an ordered log. Next, your **schema**, at https://github.com/a/b/.");
    show([thought, search, said, { ...fetch, state: "input-available" }], true);
    expect(fold()).toContain("Next, your schema, at github.com/a/b.");
    expect(line().textContent).not.toContain("Both sources");
  });

  it("keeps a short last sentence with the one before it, so it reads on its own", () => {
    show([thought, search, text("Apple's talk covers this directly. Reading it first."), { ...fetch, state: "input-available" }], true);
    expect(fold()).toContain("Apple's talk covers this directly. Reading it first.");
  });

  it("follows a thought's newest note over what came before it", () => {
    const notes = { type: "data-thought", data: { index: 0, lines: ["正在挑选通勤双肩包"] } };
    show([text("我先查一下。"), search, { ...thought, state: "streaming" }, notes], true);
    expect(fold()).toContain("正在挑选通勤双肩包");
  });

  it("puts a call in a few words before the model has said anything", () => {
    show([{ ...fetch, state: "input-available" }], true);
    expect(fold()).toBe("Reading example.com1 page");
  });

  it("counts the time the reply has worked, in minutes once past one", () => {
    vi.useFakeTimers();
    try {
      show([{ type: "tool-web_fetch", toolCallId: "w", state: "input-available", input: { url: "https://a.dev" } }], true);
      act(() => vi.advanceTimersByTime(3200));
      expect(line().textContent).toContain("3s");
      act(() => vi.advanceTimersByTime(69_000));
      expect(line().textContent).toContain("1m 12s");
    } finally {
      vi.useRealTimers();
    }
  });

  it("says it is still working when an answer goes quiet, until more arrives", () => {
    vi.useFakeTimers();
    try {
      const answer = "Here is the plan.\n\nFirst,";
      const { rerender } = show([thought, text(answer)], true);
      expect(screen.queryByTestId("still-working")).toBeNull();
      act(() => vi.advanceTimersByTime(1600));
      expect(screen.getByTestId("still-working").textContent).toContain("Working");
      act(() => vi.advanceTimersByTime(3000));
      expect(screen.getByTestId("still-working").textContent).toContain("3s");

      rerender(<>{renderAssistantParts([thought, text(`${answer} build`)], "m", ctx, true)}</>);
      expect(screen.queryByTestId("still-working")).toBeNull();
      rerender(<>{renderAssistantParts([thought, text(`${answer} build`)], "m", ctx, false)}</>);
      act(() => vi.advanceTimersByTime(5000));
      expect(screen.queryByTestId("still-working")).toBeNull();
    } finally {
      vi.useRealTimers();
    }
  });

  it("says Working once while a line on the way goes quiet before its calls", () => {
    vi.useFakeTimers();
    try {
      // Grok says a line before each call, then goes quiet while the call is written.
      show([thought, search, text("Let me check the official repository.")], true);
      act(() => vi.advanceTimersByTime(5000));
      expect(screen.queryByTestId("still-working")).toBeNull();
      expect(screen.getAllByText("Working")).toHaveLength(1);
    } finally {
      vi.useRealTimers();
    }
  });

  it("still says it is working after a first line, before there is any work to fold", () => {
    vi.useFakeTimers();
    try {
      show([text("I will build it.")], true);
      act(() => vi.advanceTimersByTime(1600));
      expect(screen.getByTestId("still-working").textContent).toContain("Working");
    } finally {
      vi.useRealTimers();
    }
  });

  it("shows dots before anything has arrived", () => {
    show([{ type: "step-start" }], true);
    expect(screen.getByTestId("worked-for").textContent).toBe("Thinking");
  });
});

describe("the work, in rounds", () => {
  const found = {
    ...search,
    output: { query: "letters", results: [{ title: "Letter forms", url: "https://a.dev/1" }, { title: "B", url: "https://b.dev" }] },
  };
  const read = (id: string, url: string, state = "output-available") => ({ ...fetch, toolCallId: id, state, input: { url } });
  const step = { type: "step-start" };
  const turns = () => screen.getAllByTestId("work-turn");
  const title = (t: HTMLElement) => t.querySelector("[data-testid='turn-title']")!;
  const under = (t: HTMLElement) => t.querySelector("[data-testid='turn-evidence']")?.textContent ?? "";

  it("titles a round by what the model said, with what it used under the title, one item per site", () => {
    show([step, thought, text("Let me look it up."), found, step, read("f1", "https://a.dev/1"), read("f2", "https://a.dev/2"), fetch, text("Done.")]);
    openWork();
    // The read step has nothing of its own to say, so it joins the round that planned it.
    expect(turns()).toHaveLength(1);
    expect(title(turns()[0]!).textContent).toBe("Let me look it up");
    expect(screen.getByTestId("search-item").textContent).toBe("letters");
    // Each site leads with its letter mark, and says how many pages when more than one.
    expect(screen.getAllByTestId("read-site").map((s) => s.textContent)).toEqual(["aa.dev2", "eexample.com"]);
  });

  it("starts a new round each time the model thinks or speaks again", () => {
    show([thought, text("First the docs."), fetch, { ...thought, text: "**Comparing sources**\n\nThey agree." }, found, text("Done.")]);
    openWork();
    expect(turns().map((t) => title(t).textContent)).toEqual(["First the docs", "Comparing sources"]);
  });

  it("titles a round with nothing to name it by its calls, and never by the raw opening of a thought", () => {
    show([step, found, step, read("f1", "https://a.dev/1"), step, { ...search, toolCallId: "s2", input: { query: "more" } }, step, { ...search, toolCallId: "s3", input: { query: "again" } }, text("Done.")]);
    openWork();
    // Searches one by one are one round; a read between them is its own.
    expect(turns().map((t) => title(t).textContent)).toEqual(["Searchedletters", "Readaa.dev", "Searchedmore, again"]);
    expect(under(turns()[0]!)).toBe("");

    cleanup();
    show([thought, fetch, text("Done.")]);
    openWork();
    expect(title(turns()[0]!).textContent).toBe("Readeexample.com");
  });

  it("titles a round by the app's note on its thinking over the thinking's own headings", () => {
    const notes = { type: "data-thought", data: { index: 0, lines: ["正在比较候选"], durationMs: 24_000 } };
    show([{ ...thought, text: "**Comparing picks**\n\nTomtoc fits." }, notes, found, text("Done.")]);
    openWork();
    expect(title(turns()[0]!).textContent).toBe("正在比较候选");
    // A long think before the calls is part of what the round did.
    expect(under(turns()[0]!)).toBe("24sletters");
  });

  it("opens a round to its thinking, the results of its searches and the details of its other calls", () => {
    const tool = { type: "tool-mcp__linear__list_issues", toolCallId: "l", state: "output-available", input: {}, output: "ok" };
    show([thought, text("Let me look it up. Then the issues."), found, tool, text("Done.")]);
    openWork();
    const t = turns()[0]!;
    expect(t.textContent).not.toContain("Letter forms");
    fireEvent.click(title(t));
    expect(screen.getByTestId("thought-body").textContent).toContain("Then the layout.");
    expect(t.textContent).toContain("letters · 2 results");
    expect(t.textContent).toContain("Letter forms");
    expect(t.textContent).toContain("Result");
  });

  it("does not say the model's words twice when they are the title", () => {
    show([text("Let me look it up."), found, text("Done.")]);
    openWork();
    fireEvent.click(title(turns()[0]!));
    expect(turns()[0]!.querySelector(".work-note")).toBeNull();
  });

  it("keeps a page that could not be read, struck through", () => {
    show([thought, text("Reading."), read("bad", "https://down.dev", "output-error"), fetch, text("Done.")]);
    openWork();
    const failed = screen.getAllByTestId("read-site")[0]!;
    expect(failed.textContent).toBe("ddown.dev");
    expect(failed.getAttribute("title")).toBe("Couldn't open https://down.dev");
    expect(failed.querySelector(".line-through")).toBeTruthy();
  });

  it("tells an artifact as an item that opens it, while its card stays in view", () => {
    const onOpenArtifact = vi.fn();
    show([thought, text("Writing it."), create, card("landing", 1), search, text("Made it.")], false, { ...ctx, onOpenArtifact });
    expect(screen.getAllByTestId("artifact-card-landing")).toHaveLength(1);
    openWork();
    const made = screen.getByTestId("step-create_artifact");
    expect(made.textContent).toBe("Landing");
    expect(made.getAttribute("title")).toBe("Created · HTML");
    fireEvent.click(made);
    expect(onOpenArtifact).toHaveBeenCalledWith({ artifactId: "landing", version: 1, title: "Landing", kind: "html" });
    expect(screen.getAllByTestId("artifact-card-landing")).toHaveLength(1);
  });

  it("shows the round going on: its title and calls shimmer, with the last lines of its thinking under them", () => {
    const live = { ...thought, state: "streaming", text: "Weighing the options. The first is lighter." };
    show([step, thought, text("Reading."), read("f1", "https://a.dev/1"), step, live], true);
    const [done, now] = turns();
    expect(done!.getAttribute("data-live")).toBeNull();
    expect(done!.querySelector("[data-testid='read-site'] .text-shimmer")).toBeNull();
    expect(now!.getAttribute("data-live")).toBe("true");
    expect(title(now!).textContent).toBe("Thinking");
    expect(title(now!).querySelector(".text-shimmer")).toBeTruthy();
    expect(screen.getByTestId("turn-excerpt").textContent).toBe("Weighing the options. The first is lighter.");

    cleanup();
    show([thought, text("Reading."), read("f1", "https://a.dev/1", "input-available")], true);
    expect(screen.getByTestId("read-site").querySelector(".text-shimmer")).toBeTruthy();
    // A round going on has nothing to open yet.
    expect(title(turns()[0]!).tagName).toBe("DIV");
  });

  it("keeps a call waiting for approval in view, out of the fold", () => {
    const asking = { type: "tool-run_command", toolCallId: "r", state: "approval-requested", input: { command: "ls" }, approval: { id: "ap" } };
    show([thought, asking, fetch], true, { ...ctx, onApproveTool: vi.fn() });
    expect(screen.getByRole("button", { name: "Allow" })).toBeTruthy();
  });
});

describe("thought notes and time", () => {
  const notes = (index: number, lines: string[], durationMs?: number, starts?: number[]) => ({
    type: "data-thought",
    id: `thought-${index}`,
    data: { index, lines, durationMs, starts },
  });

  it("matches notes to thoughts by their order among the reasoning parts", () => {
    const parts = [{ type: "step-start" }, thought, text("a"), notes(1, ["Second"]), { ...thought, text: "Two." }, notes(0, ["First"], 4200)];
    const infos = thoughtInfos(parts);
    expect(infos.get(1)).toEqual({ lines: ["First"], durationMs: 4200, sources: undefined });
    expect(infos.get(4)).toEqual({ lines: ["Second"], durationMs: undefined, sources: undefined });
    expect(segmentParts(parts).map((s) => s.kind)).toEqual(["group", "part", "group"]);
  });

  it("says how long it thought", () => {
    expect(formatDuration(400)).toBe("a moment");
    expect(formatDuration(4200)).toBe("4s");
    expect(formatDuration(72_000)).toBe("1m 12s");
    expect(formatDuration(120_000)).toBe("2m");
    expect(formatDuration(3_600_000)).toBe("1h");
    expect(formatDuration(4_992_000)).toBe("1h 23m");
  });

  it("cuts each note's stretch of thinking by code points, and drops starts that do not fit", () => {
    const zh = { type: "reasoning", state: "done", text: "先想一想😀。再定结构。最后写。" };
    expect(thoughtInfos([zh, notes(0, ["想", "定", "写"], 0, [0, 6, 11])]).get(0)?.sources).toEqual(["先想一想😀。", "再定结构。", "最后写。"]);
    expect(thoughtInfos([zh, notes(0, ["想", "定"], 0, [0])]).get(0)?.sources).toBeUndefined();
    expect(thoughtInfos([zh, notes(0, ["想", "定"], 0, [5, 2])]).get(0)?.sources).toBeUndefined();
    expect(thoughtInfos([zh, notes(0, ["想", "定"], 0, [0, 99])]).get(0)?.sources).toBeUndefined();
  });

  it("says how long a reply that only thought thought, and opens straight to the thinking, each note over its stretch", () => {
    show([thought, notes(0, ["正在挑格式", "正在排版"], 4200, [0, 38]), text("Answer")]);
    expect(line().textContent).toBe("Thought for 4s");
    openWork();
    expect(screen.queryByTestId("work-turn")).toBeNull();
    const body = screen.getByTestId("thought-body");
    expect(body.textContent).toBe("正在挑格式Deciding which format suits the page.正在排版Then the layout.");
  });

  it("cuts a thought at its own headings when the app has no notes on it", () => {
    show([{ ...thought, text: "**Planning**\nA hero.\n**Styling**\nWarm colors." }, notes(0, [], 2000), text("Answer")]);
    expect(line().textContent).toBe("Thought for 2s");
    openWork();
    expect(screen.getByTestId("thought-body").textContent).toBe("PlanningA hero.StylingWarm colors.");
  });

  it("titles a round of thinking alone by how long it took", () => {
    show([thought, notes(0, [], 9000), fetch, { ...thought, text: "Now the answer." }, notes(1, [], 3000), text("Answer")]);
    openWork();
    expect(screen.getAllByTestId("turn-title").map((t) => t.textContent)).toEqual(["Readeexample.com", "Thought for 3s"]);
  });

  it("follows the newest note while it thinks", () => {
    const live = { ...thought, state: "streaming" };
    const { rerender } = show([live], true);
    expect(screen.getByTestId("turn-title").textContent).toBe("Thinking");
    rerender(<>{renderAssistantParts([live, notes(0, ["正在规划结构"])], "m", ctx, true)}</>);
    expect(screen.getByTestId("turn-title").textContent).toBe("正在规划结构");
  });

  it("says when the model keeps its reasoning to itself, with nothing to open", () => {
    show([{ type: "reasoning", state: "done", text: "" }, notes(0, [], 18_000), text("Because.")]);
    const worked = screen.getByTestId("worked-for");
    expect(worked.querySelector("button")).toBeNull();
    expect(worked.textContent).toBe("Thought for 18sThis model doesn’t share its reasoning");
  });

  it("reads a command the model described as what it does", () => {
    show([{ type: "tool-run_command", toolCallId: "r1", state: "output-available", input: { description: "Clone the repo and list its files", command: "git clone x && ls" }, output: { stdout: "", exitCode: 0 } }]);
    expect(screen.getByTestId("work-counts").textContent).toBe("1 command");
    openWork();
    expect(screen.getByTestId("step-run_command").textContent).toBe("Clone the repo and list its files");
  });
});

describe("nothing said twice", () => {
  it("counts what the work did instead of naming its first step again", () => {
    show([fetch, { type: "reasoning", state: "done", text: "The page is going to be in Chinese." }]);
    expect(line().textContent).toBe("Worked1 page");
    openWork();
    expect(screen.getAllByTestId("read-site")).toHaveLength(1);
  });

  it("counts searches, pages, artifacts and commands, leaving out what failed", () => {
    const failed = { ...fetch, toolCallId: "x", state: "output-error" };
    const update = { ...create, type: "tool-update_artifact", toolCallId: "u1" };
    expect(countWork([thought, search, fetch, failed, create, update])).toEqual({ searches: 1, pages: 1, artifacts: 1, commands: 0 });
    expect(countWork([create, card("landing", 1), card("old", 3)]).artifacts).toBe(2);
  });
});

describe("artifacts in a reply", () => {
  it("draws each artifact once, after the answer", () => {
    show([thought, create, card("landing", 1), text("Made it.")]);
    const c = screen.getByTestId("artifact-card-landing");
    expect(screen.getAllByTestId("artifact-card-landing")).toHaveLength(1);
    expect(c.textContent).toBe("Landing");
    expect(c.compareDocumentPosition(screen.getByText("Made it.")) & Node.DOCUMENT_POSITION_PRECEDING).toBeTruthy();
  });

  it("puts an artifact made inside the work after the answer too", () => {
    show([thought, create, search, text("Here it is.")]);
    const c = screen.getByTestId("artifact-card-landing");
    expect(c.compareDocumentPosition(screen.getByText("Here it is.")) & Node.DOCUMENT_POSITION_PRECEDING).toBeTruthy();
  });

  it("still shows a saved artifact the reply has no tool call for", () => {
    show([text("Here."), card("legacy", 2)]);
    expect(screen.getByTestId("artifact-card-legacy").getAttribute("aria-label")).toBe("Open Old");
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

describe("a finished reply's work", () => {
  it("keeps the artifacts the work made in view", () => {
    render(<>{renderAssistantParts([thought, fetch, create, search, text("Here it is.")], "m", ctx, false, 9_000)}</>);
    expect(screen.getByTestId("worked-for").textContent).toContain("Worked for 9s");
    expect(screen.getAllByText("Landing").length).toBeGreaterThan(0);
  });

  it("says how long the reply worked and what it did", () => {
    render(<>{renderAssistantParts([thought, fetch, text("Let me write it."), search, create, text("Here it is.")], "m", ctx, false, 145_000)}</>);
    expect(line().textContent).toBe("Worked for 2m 25s1 search1 page1 artifact");
  });
});
