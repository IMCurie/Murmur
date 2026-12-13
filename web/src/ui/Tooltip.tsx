import { Tooltip as BaseTooltip } from "@base-ui/react/tooltip";
import type { ReactElement } from "react";

export const TooltipProvider = BaseTooltip.Provider;

/** "Hide Sidebar (⌘\)" → label "Hide Sidebar", shortcut "⌘\". */
function splitShortcut(text: string): [string, string | null] {
  const m = /^(.*?)\s*\(([⌘⌥⇧⌃][^)]*)\)$/.exec(text);
  return m ? [m[1]!, m[2]!] : [text, null];
}

export function Tip({
  label,
  children,
  side = "bottom",
}: {
  label: string;
  children: ReactElement;
  side?: "top" | "bottom" | "left" | "right";
}) {
  const [text, shortcut] = splitShortcut(label);
  return (
    <BaseTooltip.Root>
      <BaseTooltip.Trigger render={children} />
      <BaseTooltip.Portal>
        <BaseTooltip.Positioner side={side} sideOffset={6} className="z-[70]">
          <BaseTooltip.Popup className="flex origin-[var(--transform-origin)] items-center gap-2 rounded-[6px] bg-[#262523] px-2 py-[3px] text-[11.5px] font-medium text-white/95 shadow-[0_4px_12px_rgba(0,0,0,0.14)] transition-[opacity,transform] duration-[125ms] ease-[var(--ease-out)] data-[ending-style]:scale-[0.97] data-[ending-style]:opacity-0 data-[instant]:duration-0 data-[starting-style]:scale-[0.97] data-[starting-style]:opacity-0 dark:bg-[#3b3a38] dark:shadow-[0_0_0_0.5px_rgba(255,255,255,0.08),0_4px_12px_rgba(0,0,0,0.4)]">
            {text}
            {shortcut && <span className="tabular text-white/50">{shortcut}</span>}
          </BaseTooltip.Popup>
        </BaseTooltip.Positioner>
      </BaseTooltip.Portal>
    </BaseTooltip.Root>
  );
}
