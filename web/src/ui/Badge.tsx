import { cva, type VariantProps } from "class-variance-authority";
import type { HTMLAttributes } from "react";
import { cn } from "./cn";

const badgeVariants = cva(
  "inline-flex items-center gap-1 rounded-md px-1.5 py-0.5 text-[11px] font-medium leading-tight",
  {
    variants: {
      tone: {
        neutral: "bg-black/5 dark:bg-white/10 text-[var(--text-secondary)]",
        accent: "bg-[color-mix(in_srgb,var(--mygo-accent)_14%,transparent)] text-[var(--mygo-accent)]",
        success: "bg-emerald-500/12 text-emerald-700 dark:text-emerald-400",
        warning: "bg-amber-500/14 text-amber-700 dark:text-amber-400",
        danger: "bg-red-500/12 text-red-700 dark:text-red-400",
      },
    },
    defaultVariants: {
      tone: "neutral",
    },
  },
);

export type BadgeProps = HTMLAttributes<HTMLSpanElement> & VariantProps<typeof badgeVariants>;

export function Badge({ className, tone, ...props }: BadgeProps) {
  return <span className={cn(badgeVariants({ tone }), className)} {...props} />;
}
