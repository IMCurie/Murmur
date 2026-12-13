import type { ReactNode } from "react";
import { Button } from "../ui/Button";
import type { ApprovalDecision } from "./types";

/** The one place the user decides whether a tool may run. */
export function ApprovalCard({
  icon,
  title,
  subtitle,
  approvalId,
  onDecide,
  allowSession = true,
  children,
}: {
  icon: ReactNode;
  title: ReactNode;
  subtitle?: ReactNode;
  approvalId: string;
  onDecide?: (decision: ApprovalDecision) => void;
  allowSession?: boolean;
  children?: ReactNode;
}) {
  return (
    <div className="rise-in my-3 overflow-hidden rounded-[16px] bg-raised shadow-composer">
      <div className="flex items-start gap-3 px-4 pt-4">
        <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-[9px] bg-[color-mix(in_srgb,var(--warning)_14%,transparent)] text-warning [&_svg]:h-4 [&_svg]:w-4">
          {icon}
        </span>
        <div className="min-w-0 pt-px">
          <div className="text-[14px] font-semibold tracking-[-0.01em] text-fg">{title}</div>
          {subtitle && <div className="mt-0.5 text-[12.5px] leading-relaxed text-fg-2">{subtitle}</div>}
        </div>
      </div>
      {children && <div className="px-4 pt-3">{children}</div>}
      <div data-testid="tool-approval-actions" className="mt-4 flex items-center justify-end gap-2 bg-elevated/60 px-4 py-3">
        <Button
          variant="ghost"
          size="md"
          onClick={() => onDecide?.({ approvalId, approved: false, reason: "Denied by user" })}
        >
          Deny
        </Button>
        {allowSession && (
          <Button variant="secondary" size="md" onClick={() => onDecide?.({ approvalId, approved: true, allowSession: true })}>
            Allow for this chat
          </Button>
        )}
        <Button variant="primary" size="md" onClick={() => onDecide?.({ approvalId, approved: true })}>
          Allow
        </Button>
      </div>
    </div>
  );
}
