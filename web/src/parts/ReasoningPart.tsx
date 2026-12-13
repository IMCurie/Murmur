import { Lightbulb } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { ActivityRow } from "./Activity";
import type { PartRendererProps, ReasoningPartData } from "./types";

export function ReasoningPart({ part, ctx }: PartRendererProps<ReasoningPartData>) {
  const isStreaming = part.state === "streaming" || (ctx.isStreaming && part.state !== "done");
  const [expanded, setExpanded] = useState(false);
  const startRef = useRef<number>(Date.now());
  const [elapsedSec, setElapsedSec] = useState(0);

  useEffect(() => {
    if (!isStreaming) return;
    const interval = window.setInterval(() => {
      setElapsedSec(Math.max(1, Math.round((Date.now() - startRef.current) / 1000)));
    }, 500);
    return () => window.clearInterval(interval);
  }, [isStreaming]);

  if (!part.text && !isStreaming) {
    return null;
  }

  const label = isStreaming ? (
    <span className="text-shimmer font-medium">Thinking…</span>
  ) : elapsedSec > 0 ? (
    `Thought for ${elapsedSec}s`
  ) : (
    "Thought process"
  );

  return (
    <ActivityRow
      testId="reasoning-part"
      icon={<Lightbulb />}
      label={label}
      expanded={expanded || isStreaming}
      onToggle={() => setExpanded((v) => !v)}
    >
      <div className="max-h-80 overflow-y-auto pr-2 text-[13.5px] leading-[1.65] whitespace-pre-wrap text-fg-2">
        {part.text}
      </div>
    </ActivityRow>
  );
}
