import { describe, expect, it } from "vitest";
import { countLines, draftProgress, findArtifactDraft } from "./draft";

const user = { role: "user", parts: [{ type: "text", text: "hi" }] };

describe("findArtifactDraft", () => {
  it("reads the artifact being written from the last message's streaming tool call", () => {
    const draft = findArtifactDraft([
      user,
      {
        role: "assistant",
        parts: [
          { type: "text", text: "Building it." },
          { type: "tool-create_artifact", toolCallId: "c1", state: "input-streaming", input: { title: "Page", kind: "html", content: "<a>\n<b>" } },
        ],
      },
    ]);
    expect(draft).toEqual({ toolCallId: "c1", title: "Page", kind: "html", content: "<a>\n<b>", edits: 0, updating: false });
  });

  it("takes an updated artifact's title and kind from its earlier card", () => {
    const draft = findArtifactDraft([
      { role: "assistant", parts: [{ type: "data-artifact", data: { artifactId: "a1", version: 1, title: "Chart", kind: "react" } }] },
      user,
      { role: "assistant", parts: [{ type: "tool-update_artifact", toolCallId: "c2", state: "input-available", input: { artifactId: "a1", edits: [{}] } }] },
    ]);
    expect(draft).toMatchObject({ title: "Chart", kind: "react", edits: 1, updating: true });
  });

  it("is empty once the call is done, or when the reply has moved past it", () => {
    const done = { type: "tool-create_artifact", toolCallId: "c3", state: "output-available", input: { content: "x" } };
    expect(findArtifactDraft([user, { role: "assistant", parts: [done] }])).toBeNull();
    expect(findArtifactDraft([user])).toBeNull();
    expect(findArtifactDraft([user, { role: "assistant", parts: [{ type: "text", text: "no tools" }] }])).toBeNull();
  });

  it("ignores an unknown kind instead of passing it on", () => {
    const draft = findArtifactDraft([
      user,
      { role: "assistant", parts: [{ type: "tool-create_artifact", toolCallId: "c4", state: "input-streaming", input: { kind: "pdf" } }] },
    ]);
    expect(draft?.kind).toBeUndefined();
  });
});

describe("draft progress", () => {
  it("counts lines and describes what is happening", () => {
    expect(countLines("")).toBe(0);
    expect(countLines("a\nb\n")).toBe(3);
    expect(draftProgress({ content: "a", edits: 0, updating: false })).toBe("Writing · 1 line");
    expect(draftProgress({ content: "", edits: 0, updating: false })).toBe("Starting");
    expect(draftProgress({ content: "", edits: 0, updating: true })).toBe("Preparing changes");
  });
});
