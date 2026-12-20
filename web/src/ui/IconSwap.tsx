import type { ReactNode } from "react";
import { cn } from "./cn";

/**
 * Two icons in one place, crossfading as `on` flips (Copy → Check). A little blur and
 * scale blend them into one change instead of one icon cutting to another.
 */
export function IconSwap({ on, off, onIcon }: { on: boolean; off: ReactNode; onIcon: ReactNode }) {
  return (
    <span className="grid place-items-center [&>*]:col-start-1 [&>*]:row-start-1">
      <span aria-hidden={on || undefined} className={cn("icon-swap flex", on && "icon-swap-hidden")}>
        {off}
      </span>
      <span aria-hidden={!on || undefined} className={cn("icon-swap flex", !on && "icon-swap-hidden")}>
        {onIcon}
      </span>
    </span>
  );
}
