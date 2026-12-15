import { Lightbulb } from "lucide-react";
import { useState } from "react";
import { ActivityRow } from "./Activity";
import type { PartRendererProps, ReasoningPartData } from "./types";

export function ReasoningPart({ part, ctx }: PartRendererProps<ReasoningPartData>) {
  const isStreaming = part.state === "streaming" || (ctx.isStreaming && part.state !== "done");
  const [expanded, setExpanded] = useState(false);

  if (!part.text && !isStreaming) return null;

  return (
    <ActivityRow
      testId="reasoning-part"
      icon={<Lightbulb />}
      label={isStreaming ? <span className="text-shimmer font-medium">Thinking…</span> : "Thought"}
      expanded={expanded}
      onToggle={() => setExpanded((v) => !v)}
    >
      <div className="max-h-80 overflow-y-auto pr-2 text-[13.5px] leading-[1.65] whitespace-pre-wrap text-fg-2">
        {part.text}
      </div>
    </ActivityRow>
  );
}
