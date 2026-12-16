import { ArrowUpRight, Atom, FileText, Globe, Image, Workflow, type LucideIcon } from "lucide-react";
import type { ReactNode } from "react";
import type { ArtifactKind } from "../bridge/mygo";
import { KIND_LABEL } from "../features/artifact/draft";
import { useUIStore } from "../stores/uiStore";
import { cn } from "../ui/cn";
import type { ArtifactPartData, PartRendererProps } from "./types";

const KIND_ICON: Record<ArtifactKind, LucideIcon> = {
  html: Globe,
  react: Atom,
  svg: Image,
  mermaid: Workflow,
  markdown: FileText,
};

/** "Code · HTML": what sort of thing the artifact is, and in what. */
const KIND_LINE: Record<ArtifactKind, string> = {
  html: "Code · HTML",
  react: "Code · React",
  svg: "Image · SVG",
  mermaid: "Diagram · Mermaid",
  markdown: "Document · Markdown",
};

export function kindLabel(kind: ArtifactKind | undefined): string {
  return kind ? (KIND_LABEL[kind] ?? kind) : "Artifact";
}

export function kindLine(kind: ArtifactKind | undefined): string {
  return kind ? (KIND_LINE[kind] ?? kindLabel(kind)) : "Artifact";
}

export function ArtifactIcon({ kind, className }: { kind?: ArtifactKind; className?: string }) {
  const Icon = KIND_ICON[kind ?? "html"] ?? Globe;
  return <Icon className={className} strokeWidth={1.6} />;
}

export const plural = (n: number, word: string) => `${n.toLocaleString()} ${word}${n === 1 ? "" : "s"}`;

/** Whether the panel shows this saved artifact at this version. */
export function useViewing(artifactId: string | undefined, version: number | undefined): boolean {
  return useUIStore(
    (s) =>
      Boolean(artifactId) &&
      s.artifactOpen &&
      !s.activeDraftId &&
      s.activeArtifact?.artifactId === artifactId &&
      (s.activeArtifact?.version ?? 0) === (version ?? 0),
  );
}

const ACTIVE_RING = "shadow-[0_0_0_1px_color-mix(in_srgb,var(--accent)_50%,transparent)]";

/**
 * The artifact as a raised tile like a file you could open, from the moment
 * the model starts writing it: a spinner and a running bar while it is
 * written, then what it is. The one the panel shows takes the accent, the way
 * a selected item does.
 */
export function ArtifactTile({
  title,
  kind,
  sub,
  writing = false,
  active = false,
  onOpen,
  testId,
}: {
  title: string;
  kind?: ArtifactKind;
  sub: ReactNode;
  writing?: boolean;
  active?: boolean;
  onOpen?: () => void;
  testId?: string;
}) {
  return (
    <button
      type="button"
      data-testid={testId}
      data-state={writing ? "writing" : "ready"}
      aria-busy={writing || undefined}
      aria-current={active || undefined}
      aria-label={`Open ${title || "artifact"}`}
      onClick={onOpen}
      disabled={!onOpen}
      className={cn(
        "focus-ring group relative my-3 flex w-full max-w-[440px] cursor-default items-center gap-3 overflow-hidden rounded-[14px] bg-raised p-2.5 pr-3.5 text-left dark:bg-white/[0.04]",
        "transition-shadow duration-150 ease-[var(--ease-out)]",
        active
          ? `${ACTIVE_RING} enabled:hover:shadow-[0_0_0_1px_color-mix(in_srgb,var(--accent)_50%,transparent),0_6px_18px_-8px_rgba(30,26,20,0.2)]`
          : "shadow-[0_0_0_0.5px_var(--border-strong),0_1px_2px_rgba(30,26,20,0.04)] enabled:hover:shadow-[0_0_0_0.5px_var(--border-strong),0_6px_18px_-8px_rgba(30,26,20,0.2)]",
      )}
    >
      <span
        className={cn(
          "flex h-11 w-11 shrink-0 items-center justify-center rounded-[10px] shadow-[inset_0_0_0_0.5px_var(--border-subtle)] transition-colors duration-150",
          active ? "bg-accent-soft text-accent" : "bg-sunken text-fg-2",
        )}
      >
        {writing ? (
          <span aria-hidden className="artifact-spinner h-[18px] w-[18px] rounded-full" />
        ) : (
          <ArtifactIcon kind={kind} className="h-[19px] w-[19px]" />
        )}
      </span>
      <span className="min-w-0 flex-1">
        <span title={title || undefined} className="block truncate text-[14.5px] leading-[1.35] font-medium tracking-[-0.006em] text-fg">
          {title || (writing ? "Untitled artifact" : "Artifact")}
        </span>
        <span className="tabular mt-0.5 block truncate text-[12.5px] leading-[1.35] text-fg-3">{sub}</span>
      </span>
      {active ? (
        <span className="shrink-0 text-[12.5px] text-accent">In panel</span>
      ) : (
        !writing && <ArrowUpRight className="h-4 w-4 shrink-0 text-fg-4 transition-colors duration-150 group-hover:text-fg-2" />
      )}
      {writing && <span aria-hidden className="artifact-progress absolute inset-x-0 bottom-0 h-[2px]" />}
    </button>
  );
}

/** A later change to an artifact the reply already shows: one quiet line, not a second card. */
export function ArtifactLine({
  title,
  kind,
  detail,
  writing = false,
  active = false,
  onOpen,
  testId,
  trailing,
}: {
  title: string;
  kind?: ArtifactKind;
  detail: ReactNode;
  writing?: boolean;
  active?: boolean;
  onOpen?: () => void;
  testId?: string;
  trailing?: ReactNode;
}) {
  return (
    <button
      type="button"
      data-testid={testId}
      data-state={writing ? "writing" : "ready"}
      aria-busy={writing || undefined}
      aria-current={active || undefined}
      onClick={onOpen}
      disabled={!onOpen}
      className={cn(
        "focus-ring group my-3 flex w-full max-w-[440px] cursor-default items-center gap-2.5 rounded-[11px] bg-raised px-3 py-2 text-left text-[13.5px] dark:bg-white/[0.04]",
        "transition-shadow duration-150",
        active ? ACTIVE_RING : "shadow-[0_0_0_0.5px_var(--border-strong)] enabled:hover:shadow-[0_0_0_0.5px_var(--border-strong),0_4px_12px_-6px_rgba(30,26,20,0.18)]",
      )}
    >
      {writing ? (
        <span aria-hidden className="artifact-spinner h-3.5 w-3.5 shrink-0 rounded-full" />
      ) : (
        <ArtifactIcon kind={kind} className={cn("h-4 w-4 shrink-0", active ? "text-accent" : "text-fg-3")} />
      )}
      <span className="min-w-0 truncate font-medium text-fg">{title || "Artifact"}</span>
      <span className="tabular min-w-0 shrink-0 truncate text-fg-3">· {detail}</span>
      {trailing}
    </button>
  );
}

/** A saved artifact the reply has no tool call for: its card stands alone, at the end. */
export function ArtifactCard({ part, ctx }: PartRendererProps<ArtifactPartData>) {
  const { artifactId, version, title, kind } = part.data;
  const active = useViewing(artifactId, version);
  return (
    <ArtifactTile
      testId={`artifact-card-${artifactId}`}
      title={title}
      kind={kind}
      active={active}
      sub={`${kindLine(kind)}${version > 1 ? ` · v${version}` : ""}`}
      onOpen={() => ctx.onOpenArtifact?.({ artifactId, version, title, kind })}
    />
  );
}
