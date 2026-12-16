import { Check, ExternalLink, FolderOpen, Globe, Loader2, Terminal, X } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";
import { api } from "../bridge/client";
import { Badge } from "../ui/Badge";
import { Button } from "../ui/Button";
import { ActivityRow, DetailBlock } from "./Activity";
import { ApprovalCard } from "./ApprovalCard";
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
  const [expanded, setExpanded] = useState(part.state === "output-error");

  const isRunning = part.state === "input-streaming" || part.state === "input-available" || part.state === "approval-responded";
  const isError = part.state === "output-error" || (part.state === "output-available" && (output.exitCode ?? 0) !== 0);

  if (needsApproval && part.approval?.id) {
    return (
      <div data-testid="command-card">
        <ApprovalCard
          icon={input.network ? <Globe /> : <Terminal />}
          title={input.network ? "Run this command with network access?" : "Run this command?"}
          approvalId={part.approval.id}
          onDecide={ctx.onApproveTool}
          allowSession={!input.network}
        >
          <DetailBlock>$ {input.command}</DetailBlock>
        </ApprovalCard>
      </div>
    );
  }

  return (
    <div data-testid="command-card">
      <ActivityRow
        tone={isError ? "danger" : "default"}
        icon={isRunning ? <Loader2 className="animate-spin text-fg-3" /> : isError ? <X /> : <Terminal />}
        label={
          <span className={isRunning ? "text-shimmer" : undefined}>
            {isRunning ? "Running " : part.state === "output-denied" ? "Skipped " : isError ? "Failed " : "Ran "}
            <code title={input.command} className="font-mono text-[12.5px] text-fg">{input.command || "command"}</code>
          </span>
        }
        trailing={
          <>
            {output.timedOut && <Badge tone="danger">Timed out</Badge>}
            {output.truncated && <Badge tone="neutral">Truncated</Badge>}
            {part.state === "output-available" && !isError && <Check className="h-3.5 w-3.5 shrink-0 text-success" />}
          </>
        }
        expanded={expanded}
        onToggle={() => setExpanded((v) => !v)}
      >
        <CommandOutputBlock part={part} />
      </ActivityRow>

      <ChangedFiles conversationId={ctx.conversationId} part={part} />
    </div>
  );
}

/** The command, what it printed and how it exited, in a terminal-like block. */
export function CommandOutputBlock({ part }: { part: ToolRendererProps["part"] }) {
  const input = (part.input && typeof part.input === "object" ? part.input : {}) as CommandInput;
  const output = (part.output && typeof part.output === "object" ? part.output : {}) as CommandOutput;
  const isRunning = part.state === "input-streaming" || part.state === "input-available" || part.state === "approval-responded";
  return (
    <>
        <div className="overflow-hidden rounded-[10px] bg-[#1d1d1c] font-mono text-[12px] leading-[1.6] text-[#e8e6e1] shadow-[inset_0_0_0_1px_rgba(255,255,255,0.06)]">
          <div className="border-b border-white/8 px-3 py-2 text-white/55">
            <span className="text-[#7fd6a4]">$</span> {input.command}
          </div>
          <pre className="max-h-64 overflow-auto px-3 py-2.5 whitespace-pre-wrap break-all">
            {output.stdout || (isRunning ? "" : <span className="text-white/35">No output</span>)}
            {output.stderr && <span className="text-[#ff8f86]">{(output.stdout ? "\n" : "") + output.stderr}</span>}
            {typeof output.exitCode === "number" && output.exitCode !== 0 && (
              <span className="mt-1 block text-[#ff8f86]">exit {output.exitCode}</span>
            )}
          </pre>
        </div>
        {part.errorText && (
          <div className="mt-1.5 rounded-[10px] bg-[color-mix(in_srgb,var(--danger)_8%,transparent)] px-3 py-2 text-[12.5px] text-danger">
            {part.errorText}
          </div>
        )}
    </>
  );
}

/** Files the command wrote, kept in view so they can be opened or revealed. */
export function ChangedFiles({ conversationId, part }: { conversationId: string; part: ToolRendererProps["part"] }) {
  const output = (part.output && typeof part.output === "object" ? part.output : {}) as CommandOutput;
  const changedFiles = Array.isArray(output.changedFiles) ? output.changedFiles : [];
  const handleOpenFile = async (relPath: string) => {
    try {
      await api.workspace.openFile(conversationId, relPath);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Failed to open file");
    }
  };

  const handleRevealFile = async (relPath: string) => {
    try {
      await api.workspace.revealFile(conversationId, relPath);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Failed to reveal file");
    }
  };

  if (changedFiles.length === 0) return null;
  return (
        <div className="mb-3 mt-2 flex flex-wrap gap-2">
          {changedFiles.map((file) => (
            <div
              key={file.path}
              className="group flex min-w-[220px] max-w-[320px] items-center gap-3 rounded-[12px] bg-raised p-2 pr-2.5 shadow-raised"
            >
              <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-[8px] bg-accent-soft text-[10px] font-bold text-accent">
                {fileExt(file.path)}
              </span>
              <span className="min-w-0 flex-1" title={file.path}>
                <span className="block truncate text-[13px] font-medium text-fg">{baseName(file.path)}</span>
                <span className="block truncate text-[11.5px] text-fg-3">
                  {[dirName(file.path), typeof file.size === "number" ? formatBytes(file.size) : ""].filter(Boolean).join(" · ")}
                </span>
              </span>
              <span className="flex shrink-0 items-center">
                <Button variant="ghost" size="icon" title="Open" aria-label="Open" onClick={() => void handleOpenFile(file.path)}>
                  <ExternalLink />
                </Button>
                <Button
                  variant="ghost"
                  size="icon"
                  title="Reveal in Finder"
                  aria-label="Reveal in Finder"
                  onClick={() => void handleRevealFile(file.path)}
                >
                  <FolderOpen />
                </Button>
              </span>
            </div>
          ))}
        </div>
  );
}

function baseName(p: string): string {
  return p.split("/").pop() || p;
}

function dirName(p: string): string {
  const parts = p.split("/");
  return parts.length > 1 ? parts.slice(0, -1).join("/") : "";
}

function fileExt(p: string): string {
  const m = baseName(p).match(/\.([a-z0-9]{1,4})$/i);
  return m ? m[1]! : "file";
}

function formatBytes(n: number): string {
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`;
  if (n < 1024 * 1024 * 1024) return `${(n / 1024 / 1024).toFixed(1)} MB`;
  return `${(n / 1024 / 1024 / 1024).toFixed(1)} GB`;
}
