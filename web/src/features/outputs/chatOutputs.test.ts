import { describe, expect, it } from "vitest";
import { chatOutputs } from "./chatOutputs";

const saved = (artifactId: string, version: number, title = "Landing") => ({ type: "data-artifact", data: { artifactId, version, title, kind: "html" } });
const fetched = (url: string, title?: string, state = "output-available") => ({
  type: "tool-web_fetch",
  toolCallId: url,
  state,
  input: { url },
  output: { url, title, content: "…" },
});

describe("chatOutputs", () => {
  it("lists the artifacts saved, newest first, with how many versions this chat saved", () => {
    const out = chatOutputs([
      { role: "assistant", parts: [saved("landing", 1), saved("notes", 1, "Notes")] },
      { role: "assistant", parts: [saved("landing", 2, "Landing v2")] },
    ]);
    expect(out.artifacts).toEqual([
      { artifactId: "landing", title: "Landing v2", kind: "html", version: 2, versions: 2 },
      { artifactId: "notes", title: "Notes", kind: "html", version: 1, versions: 1 },
    ]);
  });

  it("gathers the pages read by site, once each, leaving out what could not be read", () => {
    const out = chatOutputs([
      {
        role: "assistant",
        parts: [
          fetched("https://www.a.dev/1", "One"),
          fetched("https://b.dev/x"),
          fetched("https://a.dev/2", "Two"),
          fetched("https://c.dev", undefined, "output-error"),
          { type: "source-url", sourceId: "s", url: "https://a.dev/1" },
        ],
      },
    ]);
    expect(out.sites).toEqual([
      { host: "a.dev", pages: [{ url: "https://www.a.dev/1", title: "One" }, { url: "https://a.dev/2", title: "Two" }] },
      { host: "b.dev", pages: [{ url: "https://b.dev/x", title: undefined }] },
    ]);
    expect(out.pages).toBe(3);
  });

  it("lists the files the user attached, not ones a reply sent", () => {
    const file = { type: "file", filename: "brief.png", mediaType: "image/png", url: "attachment://1" };
    const out = chatOutputs([
      { role: "user", parts: [{ type: "text", text: "See this" }, file] },
      { role: "assistant", parts: [{ ...file, filename: "out.png" }] },
    ]);
    expect(out.attachments).toEqual([{ filename: "brief.png", mediaType: "image/png" }]);
  });
});
