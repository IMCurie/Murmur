import { ChevronLeft, MoreHorizontal } from "lucide-react";
import type { ReactNode } from "react";
import { cn } from "./cn";
import { Menu, MenuPopup, menuItemClass } from "./Menu";

/** Compact controls that sit at the trailing edge of a GroupRow. */
export const rowSelectClass = "field h-7 max-w-[240px] rounded-[7px] pl-2.5 text-[12.5px] text-fg";
export const rowInputClass = "field h-7 rounded-[7px] px-2.5 text-[12.5px] text-fg";
/**
 * For fields that hold machine-read text (paths, commands, URLs, ids, JSON): macOS WebKit
 * autocorrects and spellchecks text inputs by default, turning `npx` into "nix" and underlining paths.
 */
export const codeInputProps = { autoCorrect: "off", autoCapitalize: "none", spellCheck: false } as const;
/** Full-width inputs inside a GroupBody form. */
export const formInputClass = "field h-8 w-full rounded-[8px] px-2.5 text-[12.5px] text-fg";
export const formLabelClass = "block space-y-1 text-[12.5px] text-fg-3";
export const dangerItemClass = cn(menuItemClass, "text-danger data-[highlighted]:bg-danger");

/** macOS System Settings building blocks: a page header, and inset groups of hairline-separated rows. */
export function SettingsHeader({
  title,
  action,
  icon,
  onBack,
  backLabel,
}: {
  title: ReactNode;
  action?: ReactNode;
  icon?: ReactNode;
  /** Drill-in pages show a back chevron, as System Settings does for a selected item. */
  onBack?: () => void;
  backLabel?: string;
}) {
  return (
    <div className="mb-5">
      {onBack && (
        <button
          type="button"
          onClick={onBack}
          className="focus-ring -ml-1.5 mb-1.5 flex h-6 cursor-default items-center gap-0.5 rounded-[6px] pl-0.5 pr-2 text-[12.5px] font-medium text-fg-2 transition-colors hover:bg-hover hover:text-fg"
        >
          <ChevronLeft className="h-4 w-4" />
          {backLabel ?? "Back"}
        </button>
      )}
      <div className="flex items-start justify-between gap-4">
        <h2 className="flex min-w-0 items-center gap-2.5 text-[20px] font-semibold tracking-[-0.022em] text-fg">
          {icon}
          <span className="min-w-0 truncate">{title}</span>
        </h2>
        {action && <div className="flex shrink-0 items-center gap-1.5 pt-0.5">{action}</div>}
      </div>
    </div>
  );
}

export function Group({
  title,
  action,
  children,
  className,
}: {
  title?: string;
  action?: ReactNode;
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
    </section>
  );
}

export function GroupRow({
  icon,
  title,
  tags,
  detail,
  hint,
  children,
  className,
  ...rest
}: {
  icon?: ReactNode;
  title: ReactNode;
  /** Full text of the title and detail, shown on hover since both truncate. */
  hint?: string;
  /** Badges after the title, which keep their width while the title truncates. */
  tags?: ReactNode;
  detail?: ReactNode;
  children?: ReactNode;
  className?: string;
  "data-testid"?: string;
  "aria-hidden"?: boolean;
}) {
  return (
    <div className={cn("flex min-h-[44px] items-center gap-3 px-3.5 py-2", className)} {...rest}>
      {icon}
      <div className="min-w-0 flex-1" title={hint}>
        <div className="flex min-w-0 items-center gap-1.5">
          <span className="truncate text-[13px] font-medium text-fg">{title}</span>
          {tags}
        </div>
        {detail && <div className="truncate text-[11.5px] text-fg-3">{detail}</div>}
      </div>
      {children && <div className="flex shrink-0 items-center gap-1">{children}</div>}
    </div>
  );
}

/** The padded body of a Group that holds a form rather than rows. */
export function GroupBody({ children, className }: { children: ReactNode; className?: string }) {
  return <div className={cn("space-y-3 p-4", className)}>{children}</div>;
}

/** The trailing "…" menu of a GroupRow, for secondary and destructive actions. */
export function RowMenu({ label, children }: { label: string; children: ReactNode }) {
  return (
    <Menu.Root>
      <Menu.Trigger
        aria-label={label}
        className="focus-ring macos-no-drag flex h-7 w-7 cursor-default items-center justify-center rounded-[7px] text-fg-3 transition-colors hover:bg-hover hover:text-fg data-[popup-open]:bg-pressed data-[popup-open]:text-fg"
      >
        <MoreHorizontal className="h-4 w-4" />
      </Menu.Trigger>
      <MenuPopup align="end">{children}</MenuPopup>
    </Menu.Root>
  );
}

const DOT_COLOR = {
  success: "var(--success)",
  accent: "var(--accent)",
  warning: "var(--warning)",
  danger: "var(--danger)",
  neutral: "var(--text-faint)",
} as const;

/** A status light with its label, as System Settings shows a service's state. */
export function StatusText({ tone, children }: { tone: keyof typeof DOT_COLOR; children: ReactNode }) {
  return (
    <span className="inline-flex items-center gap-1.5">
      <span className="h-[7px] w-[7px] shrink-0 rounded-full" style={{ background: DOT_COLOR[tone] }} />
      {children}
    </span>
  );
}

/** A labelled form field with an optional hint or error under it. */
export function Field({
  label,
  hint,
  error,
  group,
  children,
}: {
  label: string;
  hint?: ReactNode;
  error?: string;
  /** For controls that name themselves (segmented controls, editors): no wrapping <label>. */
  group?: boolean;
  children: ReactNode;
}) {
  const Tag = group ? "div" : "label";
  return (
    <Tag className="block min-w-0 space-y-1 text-[12.5px]">
      <span className="block font-medium text-fg-2">{label}</span>
      {children}
      {error ? <span className="block text-[11.5px] text-danger">{error}</span> : hint && <span className="block text-[11.5px] text-fg-3">{hint}</span>}
    </Tag>
  );
}
