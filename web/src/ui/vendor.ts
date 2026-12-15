/**
 * Which company a model or provider belongs to, for picking a logo and for
 * grouping long model lists (OpenRouter returns hundreds across vendors).
 */
export type Vendor =
  | "anthropic"
  | "openai"
  | "google"
  | "deepseek"
  | "openrouter"
  | "ollama"
  | "qwen"
  | "meta"
  | "mistral"
  | "xai"
  | "moonshot"
  | "zhipu"
  | "cohere"
  | "perplexity"
  | "microsoft"
  | "nvidia"
  | "minimax"
  | "amazon"
  | "bytedance"
  | "baichuan"
  | "yi"
  | "stepfun"
  | "tencent"
  | "ai21"
  | "nous"
  | "liquid"
  | "inflection"
  | "generic";

export const VENDOR_LABEL: Record<Vendor, string> = {
  anthropic: "Anthropic",
  openai: "OpenAI",
  google: "Google",
  deepseek: "DeepSeek",
  openrouter: "OpenRouter",
  ollama: "Ollama",
  qwen: "Qwen",
  meta: "Meta",
  mistral: "Mistral",
  xai: "xAI",
  moonshot: "Moonshot",
  zhipu: "Zhipu",
  cohere: "Cohere",
  perplexity: "Perplexity",
  microsoft: "Microsoft",
  nvidia: "NVIDIA",
  minimax: "MiniMax",
  amazon: "Amazon",
  bytedance: "ByteDance",
  baichuan: "Baichuan",
  yi: "01.AI",
  stepfun: "StepFun",
  tencent: "Tencent",
  ai21: "AI21",
  nous: "Nous Research",
  liquid: "Liquid",
  inflection: "Inflection",
  generic: "Other",
};

/** OpenRouter-style "vendor/model" prefixes. */
const PREFIX: Record<string, Vendor> = {
  anthropic: "anthropic",
  openai: "openai",
  google: "google",
  deepseek: "deepseek",
  qwen: "qwen",
  alibaba: "qwen",
  "meta-llama": "meta",
  meta: "meta",
  mistralai: "mistral",
  mistral: "mistral",
  "x-ai": "xai",
  xai: "xai",
  moonshotai: "moonshot",
  moonshot: "moonshot",
  "z-ai": "zhipu",
  zhipuai: "zhipu",
  thudm: "zhipu",
  cohere: "cohere",
  perplexity: "perplexity",
  microsoft: "microsoft",
  nvidia: "nvidia",
  minimax: "minimax",
  amazon: "amazon",
  bytedance: "bytedance",
  "bytedance-seed": "bytedance",
  baichuan: "baichuan",
  "01-ai": "yi",
  stepfun: "stepfun",
  "stepfun-ai": "stepfun",
  tencent: "tencent",
  ai21: "ai21",
  nousresearch: "nous",
  liquid: "liquid",
  inflection: "inflection",
  openrouter: "openrouter",
};

/** Model-name patterns, checked in order against the id without its prefix. */
const PATTERNS: Array<[RegExp, Vendor]> = [
  [/claude/, "anthropic"],
  [/^(gpt|chatgpt|o\d|codex|dall-e|whisper|tts-|text-embedding|davinci|babbage|omni-moderation|computer-use)/, "openai"],
  [/gemini|gemma|palm|learnlm|imagen|veo/, "google"],
  [/deepseek/, "deepseek"],
  [/qwen|qwq|qvq/, "qwen"],
  [/llama/, "meta"],
  [/mistral|mixtral|codestral|ministral|pixtral|magistral|devstral|voxtral/, "mistral"],
  [/grok/, "xai"],
  [/kimi|moonshot/, "moonshot"],
  [/glm|chatglm/, "zhipu"],
  [/command|aya/, "cohere"],
  [/sonar|pplx/, "perplexity"],
  [/phi-|wizardlm/, "microsoft"],
  [/nemotron/, "nvidia"],
  [/minimax|abab/, "minimax"],
  [/nova-|titan/, "amazon"],
  [/doubao|seed-/, "bytedance"],
  [/baichuan/, "baichuan"],
  [/^yi-/, "yi"],
  [/^step-/, "stepfun"],
  [/hunyuan/, "tencent"],
  [/jamba/, "ai21"],
  [/hermes/, "nous"],
  [/^lfm/, "liquid"],
];

const KIND_VENDOR: Record<string, Vendor> = {
  anthropic: "anthropic",
  openai: "openai",
  google: "google",
  deepseek: "deepseek",
  openrouter: "openrouter",
  ollama: "ollama",
};

/** The logo vendor of a provider kind; openai-compatible and unknown kinds are generic. */
export function providerVendor(kind: string): Vendor {
  return KIND_VENDOR[kind] ?? "generic";
}

/**
 * The vendor that made a model. Ollama tags ("llama3.2:3b") and OpenRouter ids
 * ("anthropic/claude-sonnet-4.5") both resolve; unknown ids fall back to the
 * provider kind's vendor.
 */
export function modelVendor(modelId: string, providerKind?: string): Vendor {
  const id = modelId.trim().toLowerCase();
  const slash = id.indexOf("/");
  if (slash > 0) {
    const prefix = id.slice(0, slash).replace(/^~/, "");
    const byPrefix = PREFIX[prefix];
    if (byPrefix) return byPrefix;
  }
  const name = slash >= 0 ? id.slice(id.lastIndexOf("/") + 1) : id;
  for (const [re, vendor] of PATTERNS) {
    if (re.test(name)) return vendor;
  }
  return providerKind ? providerVendor(providerKind) : "generic";
}
