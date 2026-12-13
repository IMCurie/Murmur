import { ArrowUpRight, X } from "lucide-react";
import { safeHttpUrl, type SourceURLItem } from "../../parts/types";

export interface SourcesDrawerProps {
  sources: SourceURLItem[];
  onClose: () => void;
}

function hostname(url: string): string {
  try {
    return new URL(url).hostname.replace(/^www\./, "");
  } catch {
    return url;
  }
}

export function SourcesDrawer({ sources, onClose }: SourcesDrawerProps) {
  return (
    <div
      data-testid="sources-drawer"
      className="rise-in absolute inset-y-2 right-2 z-40 flex w-[320px] flex-col overflow-hidden rounded-[14px] bg-raised shadow-popover"
    >
      <div className="flex h-[46px] shrink-0 items-center justify-between pl-4 pr-2">
        <div className="text-[13px] font-semibold tracking-[-0.01em] text-fg">
          Sources <span className="ml-1 font-normal text-fg-3">{sources.length}</span>
        </div>
        <button
          type="button"
          aria-label="Close sources"
          onClick={onClose}
          className="focus-ring flex h-7 w-7 cursor-default items-center justify-center rounded-[7px] text-fg-3 hover:bg-hover hover:text-fg"
        >
          <X className="h-4 w-4" />
        </button>
      </div>
      <div className="flex-1 overflow-y-auto px-2 pb-2">
        {sources.map((src, idx) => {
          const safeHref = safeHttpUrl(src.url);
          const host = hostname(src.url);
          const content = (
            <>
              <span className="mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center rounded-[5px] bg-sunken text-[11.5px] font-semibold text-fg-2 tabular">
                {idx + 1}
              </span>
              <span className="min-w-0 flex-1">
                <span className="block line-clamp-2 text-[13px] font-medium leading-snug text-fg">{src.title || src.url}</span>
                <span className="mt-0.5 block truncate text-[12px] text-fg-3">{host}</span>
              </span>
              {safeHref && (
                <ArrowUpRight className="mt-0.5 h-3.5 w-3.5 shrink-0 text-fg-4 transition-colors group-hover:text-fg-2" />
              )}
            </>
          );
          const cls = "group flex items-start gap-3 rounded-[10px] px-2.5 py-2.5 transition-colors";

          return safeHref ? (
            <a
              key={src.url}
              href={safeHref}
              target="_blank"
              rel="noopener noreferrer"
              data-testid={`source-item-${idx + 1}`}
              className={`${cls} cursor-default hover:bg-hover`}
            >
              {content}
            </a>
          ) : (
            <div key={src.url} data-testid={`source-item-${idx + 1}`} className={`${cls} opacity-60`}>
              {content}
            </div>
          );
        })}
      </div>
    </div>
  );
}
