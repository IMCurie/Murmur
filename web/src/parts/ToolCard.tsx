import { AppWindow, Check, Loader2, ShieldAlert, Wrench, X } from "lucide-react";
import { useState } from "react";
import { Button } from "../ui/Button";
import { cn } from "../ui/cn";
import { ActivityRow, DetailBlock } from "./Activity";
import { ApprovalCard } from "./ApprovalCard";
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

export function describeTool(toolName: string): { server?: string; action: string } {
  const m = toolName.match(/^mcp__(.+?)__(.+)$/);
  const raw = m ? m[2]! : toolName;
  const words = raw.replace(/[_-]+/g, " ").trim();
  const action = words.charAt(0).toUpperCase() + words.slice(1);
  return { server: m ? m[1] : undefined, action };
}

export function ToolCard({ part, ctx }: ToolRendererProps) {
  const needsApproval = part.state === "approval-requested";
  const [expanded, setExpanded] = useState(part.state === "output-error");

  const isRunning = part.state === "input-streaming" || part.state === "input-available" || part.state === "approval-responded";
  const isError = part.state === "output-error";
  const denied = part.state === "output-denied";
  const { server, action } = describeTool(part.title || part.toolName);

  if (needsApproval && part.approval?.id) {
    return (
      <div data-testid={`tool-card-${part.toolName}`}>
        <ApprovalCard
          icon={<ShieldAlert />}
          title={server ? `Allow ${server} to ${action.toLowerCase()}?` : `Allow ${action.toLowerCase()}?`}
          approvalId={part.approval.id}
          onDecide={ctx.onApproveTool}
        >
          {part.input !== undefined && <DetailBlock>{formatJSON(part.input)}</DetailBlock>}
        </ApprovalCard>
      </div>
    );
  }

  const label = (
    <span className={isRunning ? "text-shimmer" : undefined}>
      {denied ? "Skipped: " : ""}
      <span className={cn(!isRunning && "text-fg")}>{action}</span>
      {server && <span className="ml-1.5 text-fg-3">{server}</span>}
    </span>
  );

  return (
    <ActivityRow
      testId={`tool-card-${part.toolName}`}
      tone={isError ? "danger" : "default"}
      icon={isRunning ? <Loader2 className="animate-spin text-fg-3" /> : isError ? <X /> : <Wrench />}
      label={label}
      trailing={
        <>
          {part.state === "output-available" && <Check className="h-3.5 w-3.5 shrink-0 text-success" />}
        </>
      }
      expanded={expanded}
      onToggle={() => setExpanded((v) => !v)}
    >
      <ToolDetails part={part} ctx={ctx} />
    </ActivityRow>
  );
}

/** What a tool was given and what it returned, with a way into an MCP app it offers. */
export function ToolDetails({ part, ctx }: ToolRendererProps) {
  const mcpApp = detectMCPAppTarget(part);
  return (
    <>
      {part.input !== undefined && <DetailBlock label="Input">{formatJSON(part.input)}</DetailBlock>}
      {part.output !== undefined && <DetailBlock label="Result">{formatJSON(part.output)}</DetailBlock>}
      {part.errorText && <ErrorNote>{part.errorText}</ErrorNote>}
      {mcpApp && (
        <Button
          variant="secondary"
          size="sm"
          className="mt-2"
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
          Open interactive app
        </Button>
      )}
    </>
  );
}

export function ErrorNote({ children }: { children: React.ReactNode }) {
  return (
    <div className="mt-1.5 rounded-[10px] bg-[color-mix(in_srgb,var(--danger)_8%,transparent)] px-3 py-2 text-[12.5px] text-danger">
      {children}
    </div>
  );
}
