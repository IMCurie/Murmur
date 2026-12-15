import { describe, expect, it } from "vitest";
import { modelVendor, providerVendor } from "./vendor";

describe("modelVendor", () => {
  it.each([
    ["anthropic/claude-haiku-4.5", "openrouter", "anthropic"],
    ["claude-sonnet-4-5-20250929", "anthropic", "anthropic"],
    ["gpt-5.1", "openai", "openai"],
    ["o3-mini", "openai-compatible", "openai"],
    ["openai/gpt-oss-120b", "openrouter", "openai"],
    ["models/gemini-2.5-pro", "google", "google"],
    ["google/gemma-3-27b-it", "openrouter", "google"],
    ["deepseek-reasoner", "deepseek", "deepseek"],
    ["qwen/qwen3-235b-a22b", "openrouter", "qwen"],
    ["meta-llama/llama-4-maverick", "openrouter", "meta"],
    ["llama3.2:3b", "ollama", "meta"],
    ["mistralai/devstral-medium", "openrouter", "mistral"],
    ["x-ai/grok-4", "openrouter", "xai"],
    ["moonshotai/kimi-k2", "openrouter", "moonshot"],
    ["z-ai/glm-4.6", "openrouter", "zhipu"],
    ["~anthropic/claude-opus-latest", "openrouter", "anthropic"],
    ["openrouter/auto", "openrouter", "openrouter"],
    ["my-finetune", "ollama", "ollama"],
    ["mystery-model", "openai-compatible", "generic"],
  ])("%s via %s → %s", (id, kind, want) => {
    expect(modelVendor(id, kind)).toBe(want);
  });

  it("falls back to generic without a provider kind", () => {
    expect(modelVendor("unknown")).toBe("generic");
  });
});

describe("providerVendor", () => {
  it("maps known kinds and treats the rest as generic", () => {
    expect(providerVendor("openrouter")).toBe("openrouter");
    expect(providerVendor("openai-compatible")).toBe("generic");
  });
});
