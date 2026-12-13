import { AppWindow, Check, ChevronRight, Loader2, ShieldAlert, Wrench, X } from "lucide-react";
import { useState } from "react";
import { Badge } from "../ui/Badge";
import { Button } from "../ui/Button";
import { cn } from "../ui/cn";
import type { NormalizedToolPart, ToolRendererProps } from "./types";

function formatJSON(value: unknown): string {
  if (typeof value === "string") return value;
  try {
    return JSON.stringify(value, null, 2);
  } catch {
    return String(value);
  }
}

function detectMCPAppTarget(part: NormalizedToolPart): { serverId: string; resourceUri: string; title: string } | null {
  const out = part.output;
  if (!out || typeof out !== "object") return null;
  const obj = out as Record<string, unknown>;
  const meta = (obj._meta ?? obj.meta) as Record<string, unknown> | undefined;
  const ui = meta?.ui as Record<string, unknown> | undefined;
  const uri =
    (typeof ui?.resourceUri === "string" && ui.resourceUri) ||
    (typeof obj.resourceUri === "string" && obj.resourceUri.startsWith("ui://") ? obj.resourceUri : "");
  if (!uri) return null;

  const match = part.toolName.match(/^mcp__([^_]+)__/);
  const serverId = (typeof obj.serverId === "string" && obj.serverId) || (match ? match[1]! : "");
  if (!serverId) return null;

  return {
    serverId,
    resourceUri: uri,
    title: part.title || part.toolName,
  };
}

export function ToolCard({ part, ctx }: ToolRendererProps) {
  const needsApproval = part.state === "approval-requested";
  const [expanded, setExpanded] = useState(needsApproval || part.state === "output-error");

  const isRunning = part.state === "input-streaming" || part.state === "input-available" || part.state === "approval-responded";
  const isError = part.state === "output-error";
  const mcpApp = detectMCPAppTarget(part);

  return (
    <div
      data-testid={`tool-card-${part.toolName}`}
      className="my-2 overflow-hidden rounded-xl border border-[var(--border-subtle)] bg-[var(--surface-elevated)]/70"
    >
      <button
        type="button"
        onClick={() => setExpanded((v) => !v)}
        className="flex w-full cursor-pointer items-center justify-between gap-2 px-3 py-2 text-left text-xs"
      >
        <span className="flex min-w-0 items-center gap-2">
          <ChevronRight
            className={cn("h-3.5 w-3.5 shrink-0 text-[var(--text-muted)] transition-transform", expanded && "rotate-90")}
          />
          <Wrench className="h-3.5 w-3.5 shrink-0 text-[var(--text-secondary)]" />
          <span className="truncate font-mono text-[12px] font-medium text-[var(--text-primary)]">
            {part.title || part.toolName}
          </span>
          {part.providerExecuted && <Badge tone="neutral">Native</Badge>}
        </span>

        <span className="flex shrink-0 items-center gap-1.5">
          {needsApproval && (
            <Badge tone="warning">
              <ShieldAlert className="h-3 w-3" />
              Needs approval
            </Badge>
          )}
          {isRunning && <Loader2 className="h-3.5 w-3.5 animate-spin text-[var(--mygo-accent)]" />}
          {part.state === "output-available" && <Check className="h-3.5 w-3.5 text-emerald-500" />}
          {part.state === "output-denied" && <Badge tone="neutral">Denied</Badge>}
          {isError && <X className="h-3.5 w-3.5 text-red-500" />}
        </span>
      </button>

      {(expanded || needsApproval) && (
        <div className="space-y-2.5 border-t border-[var(--border-subtle)] px-3 py-2.5 text-xs">
          {part.input !== undefined && (
            <div>
              <div className="mb-1 text-[10.5px] font-medium uppercase tracking-wide text-[var(--text-muted)]">
                Arguments
              </div>
              <pre className="max-h-48 overflow-auto rounded-lg bg-black/5 p-2 font-mono text-[11.5px] text-[var(--text-primary)] dark:bg-black/35">
                {formatJSON(part.input)}
              </pre>
            </div>
          )}

          {needsApproval && part.approval?.id && (
            <div data-testid="tool-approval-actions" className="flex flex-wrap items-center gap-2 pt-0.5">
              <Button
                variant="primary"
                size="xs"
                onClick={() => ctx.onApproveTool?.({ approvalId: part.approval!.id, approved: true })}
              >
                Allow
              </Button>
              <Button
                variant="secondary"
                size="xs"
                onClick={() =>
                  ctx.onApproveTool?.({
                    approvalId: part.approval!.id,
                    approved: true,
                    allowSession: true,
                  })
                }
              >
                Allow for this chat
              </Button>
              <Button
                variant="danger"
                size="xs"
                onClick={() =>
                  ctx.onApproveTool?.({
                    approvalId: part.approval!.id,
                    approved: false,
                    reason: "Denied by user",
                  })
                }
              >
                Deny
              </Button>
            </div>
          )}

          {part.output !== undefined && (
            <div>
              <div className="mb-1 text-[10.5px] font-medium uppercase tracking-wide text-[var(--text-muted)]">
                Result
              </div>
              <pre className="max-h-56 overflow-auto rounded-lg bg-black/5 p-2 font-mono text-[11.5px] text-[var(--text-primary)] dark:bg-black/35">
                {formatJSON(part.output)}
              </pre>
            </div>
          )}

          {mcpApp && (
            <div>
              <Button
                variant="secondary"
                size="xs"
                onClick={() =>
                  ctx.onOpenMCPApp?.({
                    serverId: mcpApp.serverId,
                    resourceUri: mcpApp.resourceUri,
                    title: mcpApp.title,
                    toolName: part.toolName,
                  })
                }
              >
                <AppWindow className="h-3.5 w-3.5" />
                Open Interactive App
              </Button>
            </div>
          )}

          {part.errorText && (
            <div className="rounded-lg bg-red-500/10 px-2.5 py-1.5 text-red-600 dark:text-red-400">
              {part.errorText}
            </div>
          )}
        </div>
      )}
    </div>
  );
}
