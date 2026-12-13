import { Check, ChevronRight, ExternalLink, FolderOpen, Globe, Loader2, ShieldAlert, Terminal, X } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";
import { api } from "../bridge/client";
import { Badge } from "../ui/Badge";
import { Button } from "../ui/Button";
import { cn } from "../ui/cn";
import type { ToolRendererProps } from "./types";

interface CommandInput {
  command?: string;
  network?: boolean;
  timeoutSeconds?: number;
}

interface WorkspaceFileItem {
  path: string;
  size?: number;
}

interface CommandOutput {
  stdout?: string;
  stderr?: string;
  exitCode?: number;
  changedFiles?: WorkspaceFileItem[];
  truncated?: boolean;
  timedOut?: boolean;
}

export function CommandCard({ part, ctx }: ToolRendererProps) {
  const input = (part.input && typeof part.input === "object" ? part.input : {}) as CommandInput;
  const output = (part.output && typeof part.output === "object" ? part.output : {}) as CommandOutput;
  const needsApproval = part.state === "approval-requested";
  const [expanded, setExpanded] = useState(needsApproval || part.state === "output-error");

  const isRunning = part.state === "input-streaming" || part.state === "input-available" || part.state === "approval-responded";
  const isError = part.state === "output-error" || (part.state === "output-available" && (output.exitCode ?? 0) !== 0);
  const changedFiles = Array.isArray(output.changedFiles) ? output.changedFiles : [];

  const handleOpenFile = async (relPath: string) => {
    try {
      await api.workspace.openFile(ctx.conversationId, relPath);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Failed to open file");
    }
  };

  const handleRevealFile = async (relPath: string) => {
    try {
      await api.workspace.revealFile(ctx.conversationId, relPath);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Failed to reveal file");
    }
  };

  return (
    <div
      data-testid="command-card"
      className="my-2 overflow-hidden rounded-xl border border-[var(--border-subtle)] bg-[var(--surface-elevated)]/70"
    >
      <button
        type="button"
        onClick={() => setExpanded((v) => !v)}
        className="flex w-full cursor-pointer items-center justify-between gap-2 px-3 py-2 text-left text-xs"
      >
        <span className="flex min-w-0 items-center gap-2">
          <ChevronRight className={cn("h-3.5 w-3.5 shrink-0 text-[var(--text-muted)] transition-transform", expanded && "rotate-90")} />
          <Terminal className="h-3.5 w-3.5 shrink-0 text-[var(--text-secondary)]" />
          <code className="truncate font-mono text-[12px] text-[var(--text-primary)]">
            {input.command || "run_command"}
          </code>
          {input.network && (
            <Badge tone="warning">
              <Globe className="h-2.5 w-2.5" />
              Network
            </Badge>
          )}
        </span>

        <span className="flex shrink-0 items-center gap-1.5">
          {output.truncated && <Badge tone="warning">Truncated</Badge>}
          {output.timedOut && <Badge tone="danger">Timed out</Badge>}
          {needsApproval && (
            <Badge tone="warning">
              <ShieldAlert className="h-3 w-3" />
              Approval
            </Badge>
          )}
          {isRunning && <Loader2 className="h-3.5 w-3.5 animate-spin text-[var(--mygo-accent)]" />}
          {part.state === "output-available" && !isError && <Check className="h-3.5 w-3.5 text-emerald-500" />}
          {part.state === "output-denied" && <Badge tone="neutral">Denied</Badge>}
          {isError && <X className="h-3.5 w-3.5 text-red-500" />}
        </span>
      </button>

      {(expanded || needsApproval) && (
        <div className="space-y-2.5 border-t border-[var(--border-subtle)] px-3 py-2.5 text-xs">
          {input.command && (
            <pre className="overflow-x-auto rounded-lg bg-black/5 p-2 font-mono text-[11.5px] text-[var(--text-primary)] dark:bg-black/35">
              $ {input.command}
            </pre>
          )}

          {needsApproval && part.approval?.id && (
            <div className="flex flex-wrap items-center gap-2 pt-0.5">
              <Button
                variant="primary"
                size="xs"
                onClick={() => ctx.onApproveTool?.({ approvalId: part.approval!.id, approved: true })}
              >
                Allow
              </Button>
              {!input.network && (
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
              )}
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

          {output.stdout && (
            <div>
              <div className="mb-1 text-[10.5px] font-medium uppercase tracking-wide text-[var(--text-muted)]">
                stdout
              </div>
              <pre className="max-h-56 overflow-auto rounded-lg bg-black/5 p-2 font-mono text-[11.5px] text-[var(--text-primary)] dark:bg-black/35">
                {output.stdout}
              </pre>
            </div>
          )}

          {output.stderr && (
            <div>
              <div className="mb-1 text-[10.5px] font-medium uppercase tracking-wide text-red-500">
                stderr
              </div>
              <pre className="max-h-48 overflow-auto rounded-lg bg-red-500/8 p-2 font-mono text-[11.5px] text-red-700 dark:text-red-300">
                {output.stderr}
              </pre>
            </div>
          )}

          {part.errorText && (
            <div className="rounded-lg bg-red-500/10 px-2.5 py-1.5 text-red-600 dark:text-red-400">
              {part.errorText}
            </div>
          )}

          {changedFiles.length > 0 && (
            <div className="space-y-1.5">
              <div className="text-[10.5px] font-medium uppercase tracking-wide text-[var(--text-muted)]">
                Workspace Files
              </div>
              <div className="space-y-1">
                {changedFiles.map((file) => (
                  <div
                    key={file.path}
                    className="flex items-center justify-between gap-2 rounded-lg border border-[var(--border-subtle)] bg-[var(--surface-main)] px-2.5 py-1.5"
                  >
                    <span className="truncate font-mono text-[11.5px] text-[var(--text-primary)]">
                      {file.path}
                    </span>
                    <div className="flex shrink-0 items-center gap-1">
                      <Button variant="ghost" size="xs" onClick={() => void handleOpenFile(file.path)}>
                        <ExternalLink className="h-3 w-3" />
                        Open
                      </Button>
                      <Button variant="ghost" size="xs" onClick={() => void handleRevealFile(file.path)}>
                        <FolderOpen className="h-3 w-3" />
                        Reveal in Finder
                      </Button>
                    </div>
                  </div>
                ))}
              </div>
            </div>
          )}
        </div>
      )}
    </div>
  );
}
