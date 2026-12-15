import { ChevronRight, Code2, FileCode2, GitBranch, Layers, Sparkles } from "lucide-react";
import type { ArtifactKind } from "../bridge/mygo";
import type { ArtifactPartData, PartRendererProps } from "./types";

const KIND_ICON: Record<ArtifactKind, typeof Code2> = {
  html: FileCode2,
  react: Sparkles,
  svg: Layers,
  mermaid: GitBranch,
  markdown: Code2,
};

export function ArtifactCard({ part, ctx }: PartRendererProps<ArtifactPartData>) {
  const { artifactId, version, title, kind } = part.data;
  const Icon = KIND_ICON[kind] ?? KIND_ICON.html;

  return (
    <button
      type="button"
      data-testid={`artifact-card-${artifactId}`}
      onClick={() => ctx.onOpenArtifact?.({ artifactId, version, title, kind })}
      className="focus-ring group my-4 flex w-full max-w-[440px] cursor-default items-center gap-3.5 rounded-[14px] bg-raised p-2.5 pr-4 text-left shadow-raised transition-[box-shadow,transform] duration-150 ease-[var(--ease-out)] hover:shadow-composer active:scale-[0.99]"
    >
      <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-[10px] bg-sunken text-fg-2">
        <Icon className="h-[18px] w-[18px]" />
      </span>
      <span title={title || undefined} className="min-w-0 flex-1 truncate text-[14px] font-semibold tracking-[-0.01em] text-fg">
        {title || "Untitled artifact"}
      </span>
      {version > 1 && <span className="tabular shrink-0 text-[12.5px] text-fg-3">v{version}</span>}
      <ChevronRight className="h-4 w-4 shrink-0 text-fg-4 transition-[color,transform] duration-150 ease-[var(--ease-out)] group-hover:translate-x-0.5 group-hover:text-fg-2" />
    </button>
  );
}
