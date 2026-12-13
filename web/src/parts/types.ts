import type { ComponentType } from "react";
import type { ArtifactKind } from "../bridge/mygo";

export interface SourceURLItem {
  sourceId: string;
  url: string;
  title?: string;
}

export interface ApprovalDecision {
  approvalId: string;
  approved: boolean;
  reason?: string;
  allowSession?: boolean;
}

export interface PartRenderContext {
  conversationId: string;
  messageId: string;
  isStreaming: boolean;
  sources: SourceURLItem[];
  onApproveTool?: (decision: ApprovalDecision) => void;
  onOpenArtifact?: (artifact: { artifactId: string; version: number; title: string; kind: ArtifactKind }) => void;
  onOpenMCPApp?: (app: { serverId: string; resourceUri: string; title: string; toolName?: string }) => void;
}

export interface TextPartData {
  type: "text";
  text: string;
  state?: "streaming" | "done";
}

export interface ReasoningPartData {
  type: "reasoning";
  text: string;
  state?: "streaming" | "done";
}

export interface FilePartData {
  type: "file";
  mediaType: string;
  filename?: string;
  url: string;
}

export interface ArtifactPartData {
  type: "data-artifact";
  id?: string;
  data: {
    artifactId: string;
    version: number;
    title: string;
    kind: ArtifactKind;
  };
}

export interface NormalizedToolPart {
  toolName: string;
  toolCallId: string;
  state:
    | "input-streaming"
    | "input-available"
    | "approval-requested"
    | "approval-responded"
    | "output-available"
    | "output-error"
    | "output-denied";
  title?: string;
  input?: unknown;
  output?: unknown;
  errorText?: string;
  providerExecuted?: boolean;
  approval?: {
    id: string;
    approved?: boolean;
    reason?: string;
    requestReason?: string;
  };
}

export interface PartRendererProps<T = unknown> {
  part: T;
  ctx: PartRenderContext;
}

export interface ToolRendererProps {
  part: NormalizedToolPart;
  ctx: PartRenderContext;
}

export type PartRendererMap = Record<string, ComponentType<PartRendererProps<any>> | null>;
export type ToolRendererMap = Record<string, ComponentType<ToolRendererProps>>;

export function safeHttpUrl(raw: string | undefined): string | null {
  if (!raw) return null;
  try {
    const parsed = new URL(raw.trim());
    if (parsed.protocol === "http:" || parsed.protocol === "https:") {
      return parsed.href;
    }
    return null;
  } catch {
    return null;
  }
}

export function extractSources(parts: readonly unknown[]): SourceURLItem[] {
  const seen = new Set<string>();
  const out: SourceURLItem[] = [];
  for (const raw of parts) {
    if (!raw || typeof raw !== "object") continue;
    const p = raw as { type?: string; sourceId?: string; url?: string; title?: string };
    if (p.type === "source-url" && typeof p.url === "string" && p.url.length > 0) {
      if (seen.has(p.url)) continue;
      seen.add(p.url);
      out.push({
        sourceId: p.sourceId ?? String(out.length + 1),
        url: p.url,
        title: p.title,
      });
    }
  }
  return out;
}

export function normalizeToolPart(raw: unknown): NormalizedToolPart | null {
  if (!raw || typeof raw !== "object") return null;
  const obj = raw as Record<string, unknown>;
  const type = typeof obj.type === "string" ? obj.type : "";

  let toolName = "";
  if (type === "dynamic-tool") {
    toolName = typeof obj.toolName === "string" ? obj.toolName : "";
  } else if (type.startsWith("tool-") && type.length > 5) {
    toolName = type.slice(5);
  } else {
    return null;
  }

  if (!toolName) return null;

  return {
    toolName,
    toolCallId: typeof obj.toolCallId === "string" ? obj.toolCallId : "",
    state: (typeof obj.state === "string" ? obj.state : "input-available") as NormalizedToolPart["state"],
    title: typeof obj.title === "string" ? obj.title : undefined,
    input: obj.input,
    output: obj.output,
    errorText: typeof obj.errorText === "string" ? obj.errorText : undefined,
    providerExecuted: Boolean(obj.providerExecuted),
    approval:
      obj.approval && typeof obj.approval === "object"
        ? (obj.approval as NormalizedToolPart["approval"])
        : undefined,
  };
}
