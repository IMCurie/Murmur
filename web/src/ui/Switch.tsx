import { Switch as BaseSwitch } from "@base-ui/react/switch";
import { cn } from "./cn";

export interface SwitchProps {
  checked: boolean;
  onCheckedChange: (checked: boolean) => void;
  disabled?: boolean;
  "aria-label"?: string;
  className?: string;
}

export function Switch({ checked, onCheckedChange, disabled, "aria-label": ariaLabel, className }: SwitchProps) {
  return (
    <BaseSwitch.Root
      checked={checked}
      onCheckedChange={onCheckedChange}
      disabled={disabled}
      aria-label={ariaLabel}
      className={cn(
        "macos-no-drag focus-ring relative inline-flex h-[18px] w-8 shrink-0 cursor-default items-center rounded-full transition-colors duration-200 ease-out disabled:opacity-40",
        checked ? "bg-accent" : "bg-[rgba(0,0,0,0.14)] dark:bg-white/18",
        className,
      )}
    >
      <BaseSwitch.Thumb
        className={cn(
          "pointer-events-none block h-[14px] w-[14px] rounded-full shadow-[0_1px_2px_rgba(0,0,0,0.2),0_0_0_0.5px_rgba(0,0,0,0.06)] transition-transform duration-200 ease-[var(--ease-out)]",
          // White, unless the accent is nearly white itself and a white knob would vanish on it.
          checked ? "translate-x-[16px] bg-accent-knob" : "translate-x-[2px] bg-white",
        )}
      />
    </BaseSwitch.Root>
  );
}
