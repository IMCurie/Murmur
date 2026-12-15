import { Popover as BasePopover } from "@base-ui/react/popover";
import type { ComponentProps, ReactNode } from "react";
import { cn } from "./cn";

export const Popover = BasePopover;

export const popoverPopupClass =
  "macos-no-drag z-50 origin-[var(--transform-origin)] rounded-[12px] bg-raised text-[13px] text-fg shadow-popover outline-none transition-[opacity,transform] duration-150 ease-[var(--ease-out)] data-[ending-style]:duration-100 data-[ending-style]:scale-[0.97] data-[ending-style]:opacity-0 data-[starting-style]:scale-[0.97] data-[starting-style]:opacity-0 dark:bg-[#2b2b2a]";

export function PopoverPopup({
  children,
  className,
  align = "start",
  side = "bottom",
  sideOffset = 6,
  initialFocus,
}: {
  children: ReactNode;
  className?: string;
  align?: "start" | "center" | "end";
  side?: "top" | "bottom";
  sideOffset?: number;
  initialFocus?: ComponentProps<typeof BasePopover.Popup>["initialFocus"];
}) {
  return (
    <BasePopover.Portal>
      <BasePopover.Positioner align={align} side={side} sideOffset={sideOffset} className="z-50">
        <BasePopover.Popup initialFocus={initialFocus} className={cn(popoverPopupClass, className)}>
          {children}
        </BasePopover.Popup>
      </BasePopover.Positioner>
    </BasePopover.Portal>
  );
}
