import { Sparkles } from "lucide-react";
import { ActivityRow } from "./Activity";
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
  const running = part.state === "input-streaming" || part.state === "input-available";

  return (
    <ActivityRow
      testId={`skill-chip-${name}`}
      icon={<Sparkles />}
      label={
        <span title={path ? `${name}: ${path}` : name} className={running ? "text-shimmer" : undefined}>
          {path ? "Read from skill: " : "Used skill: "}
          <span className="font-medium text-fg">{name}</span>
          {path ? <span className="ml-1.5 font-mono text-[12px] text-fg-3">{path}</span> : null}
        </span>
      }
    />
  );
}
