import { describe, expect, it } from "vitest";
import type { ModelInfo } from "../../bridge/mygo";
import { matchesModel } from "./ModelsTab";

const model = (id: string, displayName = ""): ModelInfo => ({
  ref: { provider: "openrouter", model: id },
  displayName,
  contextWindow: 0,
  caps: { vision: false, pdf: false, reasoning: false, tools: false, nativeWebSearch: false },
  enabled: false,
});

describe("matchesModel", () => {
  const haiku = model("anthropic/claude-haiku-4.5", "Anthropic: Claude Haiku 4.5");

  it("matches everything for an empty query", () => {
    expect(matchesModel(haiku, "  ")).toBe(true);
  });

  it("matches the display name and id, case-insensitively", () => {
    expect(matchesModel(haiku, "HAIKU")).toBe(true);
    expect(matchesModel(haiku, "anthropic/claude")).toBe(true);
  });

  it("requires every term", () => {
    expect(matchesModel(haiku, "claude 4.5")).toBe(true);
    expect(matchesModel(haiku, "claude opus")).toBe(false);
  });

  it("falls back to the id when there is no display name", () => {
    expect(matchesModel(model("llama3.2:3b"), "llama")).toBe(true);
  });
});
