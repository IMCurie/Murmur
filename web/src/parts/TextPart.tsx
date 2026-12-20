import { code } from "@streamdown/code";
import { createMathPlugin, type MathPlugin } from "@streamdown/math";
import { mermaid } from "@streamdown/mermaid";
import { useMemo, type AnchorHTMLAttributes, type ReactNode } from "react";
import { Streamdown, type Components } from "streamdown";
import { safeHttpUrl, type PartRendererProps, type SourceURLItem, type TextPartData } from "./types";

const CITATION_PREFIX = "https://citation.local/";

/**
 * Commands models write that KaTeX does not know. Without them the whole
 * formula fails, not just the one symbol.
 */
export const MATH_MACROS: Record<string, string> = {
  "\\Sha": "\\text{Ш}", // the Tate–Shafarevich group
};

const mathPlugin = withKatexOptions(createMathPlugin({ singleDollarTextMath: true }), { macros: MATH_MACROS });

/** The plugin hands its rehype options to KaTeX as they are, so macros go in beside them. */
function withKatexOptions(plugin: MathPlugin, extra: Record<string, unknown>): MathPlugin {
  const [rehype, options] = plugin.rehypePlugin as unknown as [unknown, Record<string, unknown>];
  return { ...plugin, rehypePlugin: [rehype, { ...options, ...extra }] as unknown as MathPlugin["rehypePlugin"] };
}
const streamdownPlugins = {
  code,
  math: mathPlugin,
  mermaid,
};

/**
 * Math written as \( \) or \[ \], as many models do, rewritten to the
 * dollar signs the renderer reads. Code is left as it is, a pair still being
 * written waits until it closes, and an escaped "\[1\]" stays a bracket.
 */
export function normalizeMath(markdown: string): string {
  if (!markdown.includes("\\(") && !markdown.includes("\\[")) return markdown;
  const segments = markdown.split(/(```[\s\S]*?```|`[^`\n]+`)/g);
  return segments
    .map((segment, index) => {
      if (index % 2 === 1) return segment;
      return segment
        .replace(/\\\[([\s\S]+?)\\\]/g, (whole, body: string, at: number, all: string) => {
          if (/^\d+$/.test(body)) return whole;
          // On a line of its own it is a display; inside a sentence it reads inline.
          const own = (at === 0 || all[at - 1] === "\n") && /^[ \t]*(\n|$)/.test(all.slice(at + whole.length));
          return own ? `$$\n${body.trim()}\n$$` : `$$${body.trim()}$$`;
        })
        .replace(/\\\(([^\n]+?)\\\)/g, (_whole, body: string) => `$${body.trim()}$`);
    })
    .join("");
}

export function injectCitationLinks(markdown: string, sources: SourceURLItem[]): string {
  if (!markdown || sources.length === 0) return markdown;

  const segments = markdown.split(/(```[\s\S]*?```|`[^`\n]+`)/g);
  return segments
    .map((segment, index) => {
      if (index % 2 === 1) return segment;
      return segment.replace(/\[(\d+)\](?!\()/g, (match, numStr: string) => {
        const idx = Number.parseInt(numStr, 10);
        if (!Number.isFinite(idx) || idx < 1 || idx > sources.length) {
          return match;
        }
        return `[${idx}](${CITATION_PREFIX}${idx})`;
      });
    })
    .join("");
}

function CitationBadge({ index, source }: { index: number; source: SourceURLItem }) {
  const safeHref = safeHttpUrl(source.url);
  const className =
    "ml-0.5 inline-flex h-[17px] min-w-[17px] -translate-y-[2px] items-center justify-center rounded-[5px] bg-sunken px-1 text-[11.5px] font-semibold text-fg-2 no-underline tabular";
  return safeHref ? (
    <a
      href={safeHref}
      target="_blank"
      rel="noopener noreferrer"
      title={source.title || source.url}
      data-testid={`citation-badge-${index}`}
      className={`${className} cursor-default transition-colors hover:bg-accent hover:text-accent-fg`}
    >
      {index}
    </a>
  ) : (
    <span data-testid={`citation-badge-${index}`} title={source.title || source.url} className={className}>
      {index}
    </span>
  );
}

export function TextPart({ part, ctx }: PartRendererProps<TextPartData>) {
  const processed = useMemo(
    () => injectCitationLinks(normalizeMath(part.text ?? ""), ctx.sources),
    [part.text, ctx.sources],
  );

  const components = useMemo<Components>(
    () => ({
      a: (props: AnchorHTMLAttributes<HTMLAnchorElement> & { children?: ReactNode }) => {
        const href = props.href ?? "";
        if (href.startsWith(CITATION_PREFIX)) {
          const idx = Number.parseInt(href.slice(CITATION_PREFIX.length), 10);
          const source = ctx.sources[idx - 1];
          if (source) {
            return <CitationBadge index={idx} source={source} />;
          }
        }
        const safeHref = safeHttpUrl(href);
        if (!safeHref) {
          return <span className="text-fg-2">{props.children}</span>;
        }
        return (
          <a
            {...props}
            href={safeHref}
            target="_blank"
            rel="noopener noreferrer"
            className="text-accent-text underline decoration-accent-ring underline-offset-2 hover:decoration-current"
          >
            {props.children}
          </a>
        );
      },
    }),
    [ctx.sources],
  );

  const streaming = ctx.isStreaming || part.state === "streaming";

  return (
    <div className="prose-chat min-w-0 break-words">
      <Streamdown
        mode={streaming ? "streaming" : "static"}
        isAnimating={streaming}
        plugins={streamdownPlugins}
        components={components}
        linkSafety={{ enabled: false }}
      >
        {processed}
      </Streamdown>
    </div>
  );
}
