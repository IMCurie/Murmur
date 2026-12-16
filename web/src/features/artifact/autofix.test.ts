import { describe, expect, it } from "vitest";
import { buildFixPrompt, failureKey, isFixPrompt, type PreviewFailure } from "./autofix";

const failure: PreviewFailure = {
  conversationId: "c",
  artifactId: "landing",
  version: 2,
  title: "Landing",
  issues: ["Uncaught ReferenceError: x is not defined (line 3:1)", "The page rendered nothing visible."],
  console: ["boom"],
};

describe("fix prompts", () => {
  it("names the artifact and version, lists the problems, and asks for update_artifact", () => {
    const text = buildFixPrompt(failure);
    expect(text).toContain('artifactId "landing", version 2');
    expect(text).toContain("- Uncaught ReferenceError: x is not defined (line 3:1)");
    expect(text).toContain("- The page rendered nothing visible.");
    expect(text).toContain("Console errors:\n\n- boom");
    expect(text).toContain('update_artifact on artifactId "landing"');
    expect(isFixPrompt(text)).toBe(true);
    expect(isFixPrompt("Please fix the preview")).toBe(false);
  });

  it("caps a long list of problems", () => {
    const text = buildFixPrompt({ ...failure, issues: Array.from({ length: 9 }, (_, i) => `e${i}`), console: [] });
    expect(text).toContain("- e5");
    expect(text).not.toContain("- e6");
    expect(text).toContain("…and 3 more");
    expect(text).not.toContain("Console errors");
  });

  it("keys a failure by artifact version", () => {
    expect(failureKey(failure)).toBe("landing@2");
  });
});
