import { cva, type VariantProps } from "class-variance-authority";
import type { ButtonHTMLAttributes } from "react";
import { cn } from "./cn";
import { Tip } from "./Tooltip";

const buttonVariants = cva(
  "macos-no-drag focus-ring inline-flex shrink-0 cursor-default select-none items-center justify-center gap-1.5 whitespace-nowrap rounded-[7px] font-medium transition-[background-color,color,box-shadow,scale] duration-150 ease-[var(--ease-out)] active:scale-[0.97] disabled:pointer-events-none disabled:opacity-40 [&_svg]:shrink-0",
  {
    variants: {
      variant: {
        primary:
          "bg-accent text-accent-fg shadow-[inset_0_1px_0_rgba(255,255,255,0.18),0_1px_2px_rgba(0,0,0,0.12)] hover:brightness-[1.06] active:brightness-95",
        secondary:
          "bg-raised text-fg shadow-[0_0_0_0.5px_var(--border-strong),0_1px_2px_rgba(0,0,0,0.05)] hover:bg-elevated dark:bg-white/8",
        ghost: "text-fg-2 hover:bg-hover hover:text-fg active:bg-pressed",
        danger: "text-danger hover:bg-[color-mix(in_srgb,var(--danger)_10%,transparent)]",
      },
      size: {
        xs: "h-6 px-2 text-[12px]",
        sm: "h-7 px-2.5 text-[12.5px]",
        md: "h-8 px-3 text-[13px]",
        icon: "h-7 w-7 p-0 [&_svg]:h-[15px] [&_svg]:w-[15px]",
      },
    },
    defaultVariants: {
      variant: "secondary",
      size: "md",
    },
  },
);

export type ButtonProps = ButtonHTMLAttributes<HTMLButtonElement> & VariantProps<typeof buttonVariants>;

/** Icon buttons turn their `title` into a styled tooltip instead of the slow native one. */
export function Button({ className, variant, size, type = "button", title, ...props }: ButtonProps) {
  const button = (
    <button
      type={type}
      title={size === "icon" ? undefined : title}
      className={cn(buttonVariants({ variant, size }), className)}
      {...props}
    />
  );
  return size === "icon" && title ? <Tip label={title}>{button}</Tip> : button;
}
