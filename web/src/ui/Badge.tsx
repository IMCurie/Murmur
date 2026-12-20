import { cva, type VariantProps } from "class-variance-authority";
import type { HTMLAttributes } from "react";
import { cn } from "./cn";

const badgeVariants = cva(
  "inline-flex shrink-0 items-center gap-1 whitespace-nowrap rounded-full px-2 py-[1px] text-[11.5px] font-medium leading-[18px] [&_svg]:h-3 [&_svg]:w-3 [&_svg]:shrink-0",
  {
    variants: {
      tone: {
        neutral: "bg-sunken text-fg-2",
        accent: "bg-accent-soft text-accent-text",
        success: "bg-[color-mix(in_srgb,var(--success)_12%,transparent)] text-success",
        warning: "bg-[color-mix(in_srgb,var(--warning)_14%,transparent)] text-warning",
        danger: "bg-[color-mix(in_srgb,var(--danger)_12%,transparent)] text-danger",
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
