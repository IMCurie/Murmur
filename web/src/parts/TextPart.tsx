import { code } from "@streamdown/code";
import { createMathPlugin } from "@streamdown/math";
import { mermaid } from "@streamdown/mermaid";
import { ExternalLink } from "lucide-react";
import { useMemo, useState, type AnchorHTMLAttributes, type ReactNode } from "react";
import { Streamdown, type Components } from "streamdown";
import { safeHttpUrl, type PartRendererProps, type SourceURLItem, type TextPartData } from "./types";

const CITATION_PREFIX = "https://citation.local/";

const mathPlugin = createMathPlugin({ singleDollarTextMath: true });
const streamdownPlugins = {
  code,
  math: mathPlugin,
  mermaid,
};

function safeHostname(rawUrl: string): string {
  try {
    return new URL(rawUrl).hostname.replace(/^www\./, "");
  } catch {
    return rawUrl;
  }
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
  const [hovered, setHovered] = useState(false);
  const safeHref = safeHttpUrl(source.url);

  return (
    <span
      className="relative inline-block align-baseline"
      onMouseEnter={() => setHovered(true)}
      onMouseLeave={() => setHovered(false)}
    >
      {safeHref ? (
        <a
          href={safeHref}
          target="_blank"
          rel="noopener noreferrer"
          data-testid={`citation-badge-${index}`}
          className="ml-0.5 inline-flex h-[18px] min-w-[18px] -translate-y-[1px] items-center justify-center rounded-full bg-[color-mix(in_srgb,var(--mygo-accent)_14%,transparent)] px-1 text-[10.5px] font-semibold text-[var(--mygo-accent)] no-underline transition-colors hover:bg-[color-mix(in_srgb,var(--mygo-accent)_24%,transparent)]"
        >
          {index}
        </a>
      ) : (
        <span
          data-testid={`citation-badge-${index}`}
          className="ml-0.5 inline-flex h-[18px] min-w-[18px] -translate-y-[1px] items-center justify-center rounded-full bg-black/8 px-1 text-[10.5px] font-semibold text-[var(--text-muted)] dark:bg-white/10"
        >
          {index}
        </span>
      )}
      {hovered && (
        <span
          role="tooltip"
          className="pointer-events-none absolute bottom-full left-1/2 z-40 mb-1.5 w-64 -translate-x-1/2 rounded-lg border border-[var(--border-strong)] bg-[var(--surface-main)] p-2.5 text-left shadow-lg"
        >
          <span className="flex items-center gap-1 text-[11px] font-medium text-[var(--text-secondary)]">
            <ExternalLink className="h-3 w-3 shrink-0" />
            <span className="truncate">{safeHostname(safeHref ?? source.url)}</span>
          </span>
          <span className="mt-0.5 block line-clamp-2 text-xs font-medium text-[var(--text-primary)]">
            {source.title || source.url}
          </span>
        </span>
      )}
    </span>
  );
}

export function TextPart({ part, ctx }: PartRendererProps<TextPartData>) {
  const processed = useMemo(
    () => injectCitationLinks(part.text ?? "", ctx.sources),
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
          return <span className="text-[var(--text-secondary)]">{props.children}</span>;
        }
        return (
          <a
            {...props}
            href={safeHref}
            target="_blank"
            rel="noopener noreferrer"
            className="text-[var(--mygo-accent)] underline decoration-[color-mix(in_srgb,var(--mygo-accent)_40%,transparent)] underline-offset-2 hover:decoration-current"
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
