import { Sparkles } from "lucide-react";
import type { ToolRendererProps } from "./types";

function extractSkillDetails(part: ToolRendererProps["part"]): { name: string; path?: string } {
  const input = (part.input && typeof part.input === "object" ? part.input : {}) as Record<string, unknown>;
  const output = (part.output && typeof part.output === "object" ? part.output : {}) as Record<string, unknown>;
  const name =
    (typeof input.name === "string" && input.name) ||
    (typeof output.name === "string" && output.name) ||
    part.toolName;
  const path = typeof input.path === "string" ? input.path : typeof output.path === "string" ? output.path : undefined;
  return { name, path };
}

export function SkillChip({ part }: ToolRendererProps) {
  const { name, path } = extractSkillDetails(part);

  return (
    <div
      data-testid={`skill-chip-${name}`}
      className="my-1.5 inline-flex items-center gap-1.5 rounded-full border border-[var(--border-subtle)] bg-[var(--surface-elevated)] px-2.5 py-1 text-xs text-[var(--text-secondary)]"
    >
      <Sparkles className="h-3 w-3 text-[var(--mygo-accent)]" />
      <span>
        Used skill: <strong className="font-medium text-[var(--text-primary)]">{name}</strong>
        {path ? <span className="ml-1 font-mono text-[11px] text-[var(--text-muted)]">({path})</span> : null}
      </span>
    </div>
  );
}
