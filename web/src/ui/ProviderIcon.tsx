import ai21 from "@lobehub/icons-static-svg/icons/ai21.svg";
import anthropic from "@lobehub/icons-static-svg/icons/anthropic.svg";
import baichuan from "@lobehub/icons-static-svg/icons/baichuan-color.svg";
import bytedance from "@lobehub/icons-static-svg/icons/doubao-color.svg";
import claude from "@lobehub/icons-static-svg/icons/claude-color.svg";
import cohere from "@lobehub/icons-static-svg/icons/cohere-color.svg";
import deepseek from "@lobehub/icons-static-svg/icons/deepseek-color.svg";
import github from "@lobehub/icons-static-svg/icons/github.svg";
import gemini from "@lobehub/icons-static-svg/icons/gemini-color.svg";
import hunyuan from "@lobehub/icons-static-svg/icons/hunyuan-color.svg";
import inflection from "@lobehub/icons-static-svg/icons/inflection.svg";
import liquid from "@lobehub/icons-static-svg/icons/liquid.svg";
import meta from "@lobehub/icons-static-svg/icons/meta-color.svg";
import microsoft from "@lobehub/icons-static-svg/icons/microsoft-color.svg";
import minimax from "@lobehub/icons-static-svg/icons/minimax-color.svg";
import mistral from "@lobehub/icons-static-svg/icons/mistral-color.svg";
import moonshot from "@lobehub/icons-static-svg/icons/moonshot.svg";
import nous from "@lobehub/icons-static-svg/icons/nousresearch.svg";
import nova from "@lobehub/icons-static-svg/icons/nova-color.svg";
import nvidia from "@lobehub/icons-static-svg/icons/nvidia-color.svg";
import ollama from "@lobehub/icons-static-svg/icons/ollama.svg";
import openai from "@lobehub/icons-static-svg/icons/openai.svg";
import openrouter from "@lobehub/icons-static-svg/icons/openrouter.svg";
import perplexity from "@lobehub/icons-static-svg/icons/perplexity-color.svg";
import qwen from "@lobehub/icons-static-svg/icons/qwen-color.svg";
import stepfun from "@lobehub/icons-static-svg/icons/stepfun-color.svg";
import xai from "@lobehub/icons-static-svg/icons/xai.svg";
import yi from "@lobehub/icons-static-svg/icons/yi-color.svg";
import zhipu from "@lobehub/icons-static-svg/icons/zhipu-color.svg";
import claudeMono from "@lobehub/icons-static-svg/icons/claude.svg";
import geminiMono from "@lobehub/icons-static-svg/icons/gemini.svg";
import deepseekMono from "@lobehub/icons-static-svg/icons/deepseek.svg";
import qwenMono from "@lobehub/icons-static-svg/icons/qwen.svg";
import metaMono from "@lobehub/icons-static-svg/icons/meta.svg";
import mistralMono from "@lobehub/icons-static-svg/icons/mistral.svg";
import zhipuMono from "@lobehub/icons-static-svg/icons/zhipu.svg";
import cohereMono from "@lobehub/icons-static-svg/icons/cohere.svg";
import perplexityMono from "@lobehub/icons-static-svg/icons/perplexity.svg";
import microsoftMono from "@lobehub/icons-static-svg/icons/microsoft.svg";
import nvidiaMono from "@lobehub/icons-static-svg/icons/nvidia.svg";
import minimaxMono from "@lobehub/icons-static-svg/icons/minimax.svg";
import novaMono from "@lobehub/icons-static-svg/icons/nova.svg";
import doubaoMono from "@lobehub/icons-static-svg/icons/doubao.svg";
import baichuanMono from "@lobehub/icons-static-svg/icons/baichuan.svg";
import yiMono from "@lobehub/icons-static-svg/icons/yi.svg";
import stepfunMono from "@lobehub/icons-static-svg/icons/stepfun.svg";
import hunyuanMono from "@lobehub/icons-static-svg/icons/hunyuan.svg";
import { Box } from "lucide-react";
import type { CSSProperties } from "react";
import { cn } from "./cn";
import { modelVendor, providerVendor, VENDOR_LABEL, type Vendor } from "./vendor";

/**
 * `mono` logos are single-color and drawn as a CSS mask filled with
 * currentColor, so they follow light and dark mode; the rest keep brand color.
 * Provider kinds use the company mark (Anthropic's "A\"); models use the
 * product mark (Claude's spark), which is how both are recognized.
 */
type Logo = { src: string; mono?: boolean };

const VENDOR_LOGO: Partial<Record<Vendor, Logo>> = {
  anthropic: { src: claude },
  openai: { src: openai, mono: true },
  google: { src: gemini },
  deepseek: { src: deepseek },
  openrouter: { src: openrouter, mono: true },
  ollama: { src: ollama, mono: true },
  qwen: { src: qwen },
  meta: { src: meta },
  mistral: { src: mistral },
  xai: { src: xai, mono: true },
  moonshot: { src: moonshot, mono: true },
  zhipu: { src: zhipu },
  cohere: { src: cohere },
  perplexity: { src: perplexity },
  microsoft: { src: microsoft },
  nvidia: { src: nvidia },
  minimax: { src: minimax },
  amazon: { src: nova },
  bytedance: { src: bytedance },
  baichuan: { src: baichuan },
  yi: { src: yi },
  stepfun: { src: stepfun },
  tencent: { src: hunyuan },
  ai21: { src: ai21, mono: true },
  nous: { src: nous, mono: true },
  liquid: { src: liquid, mono: true },
  inflection: { src: inflection, mono: true },
};

/** Single-color marks for the vendors drawn above in brand color: for lists where only the accent should carry color. */
const VENDOR_MONO: Partial<Record<Vendor, string>> = {
  anthropic: claudeMono,
  google: geminiMono,
  deepseek: deepseekMono,
  qwen: qwenMono,
  meta: metaMono,
  mistral: mistralMono,
  zhipu: zhipuMono,
  cohere: cohereMono,
  perplexity: perplexityMono,
  microsoft: microsoftMono,
  nvidia: nvidiaMono,
  minimax: minimaxMono,
  amazon: novaMono,
  bytedance: doubaoMono,
  baichuan: baichuanMono,
  yi: yiMono,
  stepfun: stepfunMono,
  tencent: hunyuanMono,
};

const PROVIDER_LOGO: Partial<Record<Vendor, Logo>> = {
  ...VENDOR_LOGO,
  anthropic: { src: anthropic, mono: true },
};

function Logo({ logo, label, className }: { logo: Logo | undefined; label: string; className?: string }) {
  const size = cn("inline-block h-4 w-4 shrink-0", className);
  if (!logo) return <Box aria-label={label} role="img" className={cn(size, "text-fg-3")} strokeWidth={1.75} />;
  if (logo.mono) {
    const style: CSSProperties = {
      maskImage: `url("${logo.src}")`,
      WebkitMaskImage: `url("${logo.src}")`,
      maskSize: "contain",
      WebkitMaskSize: "contain",
      maskRepeat: "no-repeat",
      WebkitMaskRepeat: "no-repeat",
      maskPosition: "center",
      WebkitMaskPosition: "center",
    };
    return <span role="img" aria-label={label} style={style} className={cn(size, "bg-current")} />;
  }
  return <img src={logo.src} alt={label} draggable={false} className={size} />;
}

/** The logo of a provider kind (anthropic, openrouter, openai-compatible, …). */
export function ProviderIcon({ kind, className }: { kind: string; className?: string }) {
  const vendor = providerVendor(kind);
  return <Logo logo={PROVIDER_LOGO[vendor]} label={VENDOR_LABEL[vendor]} className={className} />;
}

/**
 * The logo of the vendor that made a model, falling back to its provider's. `mono` draws it
 * in the current text color, for long lists where brand colors would compete with the accent.
 */
export function ModelIcon({
  modelId,
  providerKind,
  className,
  mono = false,
}: {
  modelId: string;
  providerKind?: string;
  className?: string;
  mono?: boolean;
}) {
  const vendor = modelVendor(modelId, providerKind);
  const logo = VENDOR_LOGO[vendor];
  const monoSrc = VENDOR_MONO[vendor];
  const drawn = mono && logo && !logo.mono && monoSrc ? { src: monoSrc, mono: true } : logo;
  return <Logo logo={drawn} label={VENDOR_LABEL[vendor]} className={className} />;
}

/** The logo of a vendor, as used for model sub-group headers. */
export function VendorIcon({ vendor, className }: { vendor: Vendor; className?: string }) {
  return <Logo logo={VENDOR_LOGO[vendor]} label={VENDOR_LABEL[vendor]} className={className} />;
}

/** The GitHub mark, for skills installed from a repository. */
export function GitHubIcon({ className }: { className?: string }) {
  return <Logo logo={{ src: github, mono: true }} label="GitHub" className={className} />;
}
