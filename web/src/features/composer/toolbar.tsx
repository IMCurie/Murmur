import { cn } from "../../ui/cn";

/** The toolbar's controls: one height, one shape, one press. */
export const toolButton =
  "focus-ring inline-flex h-8 shrink-0 cursor-default items-center justify-center rounded-full transition-[background-color,color,scale] duration-150 ease-[var(--ease-out)] active:scale-[0.97]";

/** Three rising bars, as many filled as the level: how hard it thinks, at a glance. */
export function EffortMeter({ level, on = false }: { level: 1 | 2 | 3; on?: boolean }) {
  return (
    <span aria-hidden className="flex h-[11px] items-end gap-[2px]">
      {[5, 8, 11].map((h, i) => (
        <span
          key={h}
          style={{ height: h }}
          className={cn("w-[3px] rounded-[1px]", i < level ? (on ? "bg-accent" : "bg-current") : "bg-line-strong")}
        />
      ))}
    </span>
  );
}
