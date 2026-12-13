import { ExternalLink, Globe, X } from "lucide-react";
import { safeHttpUrl, type SourceURLItem } from "../../parts/types";

export interface SourcesDrawerProps {
  sources: SourceURLItem[];
  onClose: () => void;
}

export function SourcesDrawer({ sources, onClose }: SourcesDrawerProps) {
  return (
    <div
      data-testid="sources-drawer"
      className="fixed inset-y-0 right-0 z-40 flex w-80 flex-col border-l border-[var(--border-strong)] bg-[var(--surface-main)] shadow-2xl"
    >
      <div className="flex h-11 items-center justify-between border-b border-[var(--border-subtle)] px-3.5">
        <div className="flex items-center gap-2 text-xs font-semibold text-[var(--text-primary)]">
          <Globe className="h-3.5 w-3.5 text-[var(--mygo-accent)]" />
          <span>Sources ({sources.length})</span>
        </div>
        <button
          type="button"
          onClick={onClose}
          aria-label="Close sources"
          className="rounded-md p-1 text-[var(--text-muted)] hover:bg-black/5 hover:text-[var(--text-primary)] dark:hover:bg-white/10"
        >
          <X className="h-4 w-4" />
        </button>
      </div>
      <div className="flex-1 space-y-2 overflow-y-auto p-3">
        {sources.map((src, idx) => {
          const safeHref = safeHttpUrl(src.url);
          const content = (
            <>
              <div className="flex items-center justify-between gap-2 text-[11px] text-[var(--text-muted)]">
                <span className="font-semibold text-[var(--mygo-accent)]">[{idx + 1}]</span>
                {safeHref && <ExternalLink className="h-3 w-3 shrink-0" />}
              </div>
              <div className="mt-1 line-clamp-2 text-xs font-medium text-[var(--text-primary)]">
                {src.title || src.url}
              </div>
              <div className="mt-0.5 truncate text-[11px] text-[var(--text-secondary)]">{src.url}</div>
            </>
          );

          if (!safeHref) {
            return (
              <div
                key={src.url}
                data-testid={`source-item-${idx + 1}`}
                className="block rounded-xl border border-[var(--border-subtle)] bg-[var(--surface-elevated)]/40 p-2.5 opacity-75"
              >
                {content}
              </div>
            );
          }

          return (
            <a
              key={src.url}
              href={safeHref}
              target="_blank"
              rel="noopener noreferrer"
              data-testid={`source-item-${idx + 1}`}
              className="block rounded-xl border border-[var(--border-subtle)] bg-[var(--surface-elevated)]/65 p-2.5 transition-colors hover:border-[var(--border-strong)]"
            >
              {content}
            </a>
          );
        })}
      </div>
    </div>
  );
}
