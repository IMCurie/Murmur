import { ContextMenu as BaseContextMenu } from "@base-ui/react/context-menu";
import { Menu as BaseMenu } from "@base-ui/react/menu";
import { Check } from "lucide-react";
import type { ComponentProps, ReactNode } from "react";
import { cn } from "./cn";

export const Menu = BaseMenu;
export const ContextMenu = BaseContextMenu;

export const menuPopupClass =
  "macos-no-drag z-50 min-w-[200px] origin-[var(--transform-origin)] rounded-[11px] bg-raised p-[5px] text-[13px] text-fg shadow-popover outline-none transition-[opacity,transform] duration-150 ease-[var(--ease-out)] data-[ending-style]:duration-100 data-[ending-style]:scale-[0.97] data-[ending-style]:opacity-0 data-[starting-style]:scale-[0.97] data-[starting-style]:opacity-0 dark:bg-[#2b2b2a]";

export const menuItemClass =
  "flex h-[28px] cursor-default select-none items-center gap-2 rounded-[6px] px-2 outline-none data-[highlighted]:bg-accent data-[highlighted]:text-white [&[data-highlighted]_*]:text-white";

export function MenuPopup({
  children,
  className,
  align = "start",
  sideOffset = 6,
}: {
  children: ReactNode;
  className?: string;
  align?: "start" | "center" | "end";
  sideOffset?: number;
}) {
  return (
    <BaseMenu.Portal>
      <BaseMenu.Positioner align={align} sideOffset={sideOffset} className="z-50">
        <BaseMenu.Popup className={cn(menuPopupClass, className)}>{children}</BaseMenu.Popup>
      </BaseMenu.Positioner>
    </BaseMenu.Portal>
  );
}

export function MenuGroupLabel({ children }: { children: ReactNode }) {
  return (
    <BaseMenu.GroupLabel className="px-2 pb-1 pt-1.5 text-[11.5px] font-semibold text-fg-3">{children}</BaseMenu.GroupLabel>
  );
}

export function MenuRadioItem({ className, children, ...props }: ComponentProps<typeof BaseMenu.RadioItem>) {
  return (
    <BaseMenu.RadioItem className={cn(menuItemClass, "pl-[26px] relative", className)} {...props}>
      <BaseMenu.RadioItemIndicator className="absolute left-[7px] flex items-center">
        <Check className="h-3.5 w-3.5" strokeWidth={2.4} />
      </BaseMenu.RadioItemIndicator>
      {children}
    </BaseMenu.RadioItem>
  );
}

export function MenuSeparator() {
  return <BaseMenu.Separator className="mx-2 my-[5px] h-px bg-line" />;
}

/** The popup of a right-click menu, styled like MenuPopup and opened at the pointer. */
export function ContextMenuPopup({ children, className }: { children: ReactNode; className?: string }) {
  return (
    <BaseContextMenu.Portal>
      <BaseContextMenu.Positioner className="z-50">
        <BaseContextMenu.Popup className={cn(menuPopupClass, className)}>{children}</BaseContextMenu.Popup>
      </BaseContextMenu.Positioner>
    </BaseContextMenu.Portal>
  );
}
