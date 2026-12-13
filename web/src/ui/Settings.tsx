import type { ReactNode } from "react";
import { cn } from "./cn";

/** macOS System Settings building blocks: a page header, and inset groups of hairline-separated rows. */
export function SettingsHeader({ title, description }: { title: string; description?: ReactNode }) {
  return (
    <div className="mb-5">
      <h2 className="text-[20px] font-semibold tracking-[-0.022em] text-fg">{title}</h2>
      {description && <p className="mt-1 max-w-[520px] text-[12.5px] leading-relaxed text-fg-3">{description}</p>}
    </div>
  );
}

export function Group({
  title,
  action,
  footer,
  children,
  className,
}: {
  title?: string;
  action?: ReactNode;
  footer?: ReactNode;
  children: ReactNode;
  className?: string;
}) {
  return (
    <section className={cn("mb-6", className)}>
      {(title || action) && (
        <div className="mb-1.5 flex h-6 items-center justify-between px-1">
          {title && <h3 className="text-[12.5px] font-semibold text-fg-2">{title}</h3>}
          {action}
        </div>
      )}
      <div className="overflow-hidden rounded-[10px] bg-raised shadow-raised [&>*+*]:shadow-[inset_0_0.5px_0_var(--border-strong)] dark:bg-white/[0.04]">
        {children}
      </div>
      {footer && <p className="mt-1.5 px-1 text-[11.5px] leading-relaxed text-fg-3">{footer}</p>}
    </section>
  );
}

export function GroupRow({
  icon,
  title,
  detail,
  children,
  className,
  ...rest
}: {
  icon?: ReactNode;
  title: ReactNode;
  detail?: ReactNode;
  children?: ReactNode;
  className?: string;
  "data-testid"?: string;
}) {
  return (
    <div className={cn("flex min-h-[48px] items-center gap-3 px-3.5 py-2", className)} {...rest}>
      {icon}
      <div className="min-w-0 flex-1">
        <div className="truncate text-[13px] font-medium text-fg">{title}</div>
        {detail && <div className="truncate text-[11.5px] text-fg-3">{detail}</div>}
      </div>
      {children && <div className="flex shrink-0 items-center gap-1">{children}</div>}
    </div>
  );
}

/** A 26px rounded tile, like the app icons in System Settings. */
export function IconTile({ color, children }: { color: string; children: ReactNode }) {
  return (
    <span
      className="flex h-[26px] w-[26px] shrink-0 items-center justify-center rounded-[7px] text-[12px] font-semibold text-white shadow-[inset_0_0_0_0.5px_rgba(0,0,0,0.12),0_1px_1px_rgba(0,0,0,0.08)] [&_svg]:h-[14px] [&_svg]:w-[14px]"
      style={{ background: `linear-gradient(180deg, color-mix(in srgb, ${color} 80%, white), ${color})` }}
    >
      {children}
    </span>
  );
}
