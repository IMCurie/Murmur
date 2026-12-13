import { Code2, FileCode, GitBranch, Layers, Sparkles } from "lucide-react";
import type { ArtifactKind } from "../bridge/mygo";
import { Badge } from "../ui/Badge";
import type { ArtifactPartData, PartRendererProps } from "./types";

const KIND_ICONS: Record<ArtifactKind, typeof Code2> = {
  html: FileCode,
  react: Sparkles,
  svg: Layers,
  mermaid: GitBranch,
  markdown: Code2,
};

export function ArtifactCard({ part, ctx }: PartRendererProps<ArtifactPartData>) {
  const { artifactId, version, title, kind } = part.data;
  const Icon = KIND_ICONS[kind] ?? FileCode;

  return (
    <button
      type="button"
      data-testid={`artifact-card-${artifactId}`}
      onClick={() => ctx.onOpenArtifact?.({ artifactId, version, title, kind })}
      className="my-2 flex w-full max-w-md cursor-pointer items-center justify-between gap-3 rounded-xl border border-[var(--border-subtle)] bg-[var(--surface-elevated)] px-3.5 py-2.5 text-left transition-colors hover:border-[var(--border-strong)]"
    >
      <div className="flex min-w-0 items-center gap-2.5">
        <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-[color-mix(in_srgb,var(--mygo-accent)_14%,transparent)] text-[var(--mygo-accent)]">
          <Icon className="h-4 w-4" />
        </span>
        <div className="min-w-0">
          <div className="truncate text-[13px] font-medium text-[var(--text-primary)]">
            {title || "Untitled Artifact"}
          </div>
          <div className="mt-0.5 flex items-center gap-1.5 text-[11px] text-[var(--text-secondary)]">
            <span className="uppercase">{kind}</span>
            <span>·</span>
            <span>v{version}</span>
          </div>
        </div>
      </div>
      <Badge tone="accent">Open</Badge>
    </button>
  );
}
