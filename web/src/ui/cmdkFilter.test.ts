import { describe, expect, it } from "vitest";
import { termFilter } from "./cmdkFilter";

describe("termFilter", () => {
  it("needs every term as a substring of the value or keywords", () => {
    expect(termFilter("openrouter::google/gemini-2.5-flash", "gem", ["Gemini 2.5 Flash"])).toBe(1);
    expect(termFilter("openrouter::openai/gpt-5.1-mini", "gem", ["GPT 5.1 Mini"])).toBe(0);
    expect(termFilter("x", "flash GEMINI", ["Gemini 2.5 Flash"])).toBe(1);
    expect(termFilter("x", "  ", [])).toBe(1);
  });
});
