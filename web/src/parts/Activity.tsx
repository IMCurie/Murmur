import { ChevronRight } from "lucide-react";
import { AnimatePresence, motion, useReducedMotion } from "motion/react";
import type { ReactNode } from "react";
import { cn } from "../ui/cn";

/**
 * One line in the reply's activity trail (thinking, skills, tool calls):
 * a quiet icon + label that expands into an indented detail panel.
 */
export function ActivityRow({
  icon,
  label,
  trailing,
  expanded,
  onToggle,
  children,
  testId,
  tone = "default",
}: {
  icon: ReactNode;
  label: ReactNode;
  trailing?: ReactNode;
  expanded?: boolean;
  onToggle?: () => void;
  children?: ReactNode;
  testId?: string;
  tone?: "default" | "danger";
}) {
  const expandable = Boolean(children && onToggle);
  // Reduce Motion: fade in at full height rather than sliding the rest of the reply down.
  const closed = useReducedMotion() ? { opacity: 0 } : { height: 0, opacity: 0 };
  return (
    <div data-testid={testId} data-activity-row className="my-1.5 first:mt-0">
      <button
        type="button"
        onClick={onToggle}
        disabled={!expandable}
        aria-expanded={expandable ? expanded : undefined}
        className={cn(
          "group/act -ml-1.5 flex max-w-full cursor-default items-center gap-2 rounded-[7px] px-1.5 py-1 text-left text-[13.5px] transition-colors disabled:cursor-default",
          tone === "danger" ? "text-danger" : "text-fg-2",
          expandable && "hover:bg-hover hover:text-fg",
        )}
      >
        <span className="flex h-4 w-4 shrink-0 items-center justify-center [&_svg]:h-[15px] [&_svg]:w-[15px]">{icon}</span>
        <span className="min-w-0 truncate">{label}</span>
        {trailing}
        {expandable && (
          <ChevronRight
            className={cn(
              "h-3.5 w-3.5 shrink-0 text-fg-4 transition-transform duration-200 ease-[var(--ease-out)] group-hover/act:text-fg-3",
              expanded && "rotate-90",
            )}
          />
        )}
      </button>
      <AnimatePresence initial={false}>
        {expandable && expanded && (
          <motion.div
            initial={closed}
            animate={{ height: "auto", opacity: 1 }}
            exit={closed}
            transition={{ type: "spring", bounce: 0, duration: 0.26 }}
            className="overflow-hidden"
          >
            <div className="ml-[7px] mt-1 mb-2 border-l border-line pl-[17px]">{children}</div>
          </motion.div>
        )}
      </AnimatePresence>
    </div>
  );
}

export function DetailBlock({ label, children }: { label?: string; children: ReactNode }) {
  return (
    <div className="mt-1.5 first:mt-0">
      {label && <div className="mb-1 text-[11.5px] font-medium text-fg-3">{label}</div>}
      <pre className="max-h-64 overflow-auto rounded-[10px] bg-code px-3 py-2.5 font-mono text-[12px] leading-[1.6] whitespace-pre-wrap break-all text-fg-2 shadow-[inset_0_0_0_1px_var(--border-subtle)]">
        {children}
      </pre>
    </div>
  );
}
