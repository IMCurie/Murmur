import { ChevronRight, Code2, FileCode2, GitBranch, Layers, Sparkles } from "lucide-react";
import type { ArtifactKind } from "../bridge/mygo";
import type { ArtifactPartData, PartRendererProps } from "./types";

const KIND: Record<ArtifactKind, { icon: typeof Code2; label: string }> = {
  html: { icon: FileCode2, label: "Interactive page" },
  react: { icon: Sparkles, label: "React component" },
  svg: { icon: Layers, label: "Image" },
  mermaid: { icon: GitBranch, label: "Diagram" },
  markdown: { icon: Code2, label: "Document" },
};

export function ArtifactCard({ part, ctx }: PartRendererProps<ArtifactPartData>) {
  const { artifactId, version, title, kind } = part.data;
  const meta = KIND[kind] ?? KIND.html;
  const Icon = meta.icon;

  return (
    <button
      type="button"
      data-testid={`artifact-card-${artifactId}`}
      onClick={() => ctx.onOpenArtifact?.({ artifactId, version, title, kind })}
      className="focus-ring group my-4 flex w-full max-w-[440px] cursor-default items-center gap-3.5 rounded-[14px] bg-raised p-2.5 pr-4 text-left shadow-raised transition-[box-shadow,transform] duration-200 ease-out hover:-translate-y-px hover:shadow-composer active:translate-y-0 active:scale-[0.99]"
    >
      <span className="relative flex h-[52px] w-[52px] shrink-0 items-center justify-center overflow-hidden rounded-[10px] bg-sunken text-fg-2">
        <span className="absolute inset-x-2 top-2 h-1 rounded-full bg-[var(--border-strong)]" />
        <span className="absolute inset-x-2 top-4 h-1 w-6 rounded-full bg-[var(--border-subtle)]" />
        <Icon className="relative mt-3 h-[18px] w-[18px]" />
      </span>
      <span className="min-w-0 flex-1">
        <span className="block truncate text-[14px] font-semibold tracking-[-0.01em] text-fg">
          {title || "Untitled artifact"}
        </span>
        <span className="mt-0.5 block text-[12.5px] text-fg-3">
          {meta.label} · Version {version}
        </span>
      </span>
      <ChevronRight className="h-4 w-4 shrink-0 text-fg-4 transition-transform duration-200 group-hover:translate-x-0.5 group-hover:text-fg-2" />
    </button>
  );
}
