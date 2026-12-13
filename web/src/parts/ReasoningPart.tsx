import NumberFlow from "@number-flow/react";
import { ChevronRight, Sparkles } from "lucide-react";
import { AnimatePresence, motion } from "motion/react";
import { useEffect, useRef, useState } from "react";
import { cn } from "../ui/cn";
import type { PartRendererProps, ReasoningPartData } from "./types";

export function ReasoningPart({ part, ctx }: PartRendererProps<ReasoningPartData>) {
  const isStreaming = part.state === "streaming" || (ctx.isStreaming && part.state !== "done");
  const [expanded, setExpanded] = useState(isStreaming);
  const startRef = useRef<number>(Date.now());
  const [elapsedSec, setElapsedSec] = useState(0);

  useEffect(() => {
    if (!isStreaming) return;
    const interval = window.setInterval(() => {
      setElapsedSec(Math.max(1, Math.round((Date.now() - startRef.current) / 1000)));
    }, 500);
    return () => window.clearInterval(interval);
  }, [isStreaming]);

  useEffect(() => {
    if (isStreaming) {
      setExpanded(true);
    }
  }, [isStreaming]);

  if (!part.text && !isStreaming) {
    return null;
  }

  return (
    <div
      data-testid="reasoning-part"
      className="my-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--surface-elevated)]/65"
    >
      <button
        type="button"
        onClick={() => setExpanded((v) => !v)}
        className="flex w-full cursor-pointer items-center gap-2 px-3 py-2 text-left text-xs font-medium text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
      >
        <ChevronRight
          className={cn("h-3.5 w-3.5 shrink-0 transition-transform duration-150", expanded && "rotate-90")}
        />
        <Sparkles className={cn("h-3.5 w-3.5 shrink-0", isStreaming && "animate-pulse text-[var(--mygo-accent)]")} />
        <span>{isStreaming ? "Thinking" : "Thought"}</span>
        {elapsedSec > 0 && (
          <span className="inline-flex items-center gap-0.5 text-[var(--text-muted)]">
            (<NumberFlow value={elapsedSec} />s)
          </span>
        )}
      </button>

      <AnimatePresence initial={false}>
        {expanded && (
          <motion.div
            initial={{ height: 0, opacity: 0 }}
            animate={{ height: "auto", opacity: 1 }}
            exit={{ height: 0, opacity: 0 }}
            transition={{ duration: 0.18, ease: "easeOut" }}
            className="overflow-hidden"
          >
            <div className="border-t border-[var(--border-subtle)] px-3 py-2.5 text-xs leading-relaxed whitespace-pre-wrap text-[var(--text-secondary)]">
              {part.text}
            </div>
          </motion.div>
        )}
      </AnimatePresence>
    </div>
  );
}
