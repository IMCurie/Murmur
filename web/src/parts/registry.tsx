import type { ReactNode } from "react";
import { ArtifactCard } from "./ArtifactCard";
import { ArtifactToolCard } from "./ArtifactToolCard";
import { CommandCard } from "./CommandCard";
import { FilePart } from "./FilePart";
import { ReasoningPart } from "./ReasoningPart";
import { SkillChip } from "./SkillChip";
import { TextPart } from "./TextPart";
import { ToolCard } from "./ToolCard";
import {
  normalizeToolPart,
  type PartRenderContext,
  type PartRendererMap,
  type ToolRendererMap,
} from "./types";

export const partRenderers = {
  text: TextPart,
  reasoning: ReasoningPart,
  "source-url": null,
  file: FilePart,
  "data-artifact": ArtifactCard,
  "step-start": null,
} satisfies PartRendererMap;

export const toolRenderers = {
  load_skill: SkillChip,
  read_skill_file: SkillChip,
  run_command: CommandCard,
  create_artifact: ArtifactToolCard,
  update_artifact: ArtifactToolCard,
} satisfies ToolRendererMap;

export function renderMessagePart(rawPart: unknown, key: string, ctx: PartRenderContext): ReactNode {
  if (!rawPart || typeof rawPart !== "object") {
    return null;
  }

  const part = rawPart as { type?: string };
  const type = part.type;
  if (!type) return null;

  if (type in partRenderers) {
    const Renderer = partRenderers[type as keyof typeof partRenderers];
    if (!Renderer) return null;
    return <Renderer key={key} part={rawPart as never} ctx={ctx} />;
  }

  const normalizedTool = normalizeToolPart(rawPart);
  if (normalizedTool) {
    const ToolComponent =
      toolRenderers[normalizedTool.toolName as keyof typeof toolRenderers] ?? ToolCard;
    return <ToolComponent key={key} part={normalizedTool} ctx={ctx} />;
  }

  return null;
}
