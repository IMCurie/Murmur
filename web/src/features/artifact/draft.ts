import type { ArtifactKind } from "../../bridge/mygo";
import type { ArtifactDraft } from "../../stores/uiStore";

const ARTIFACT_TOOLS = new Set(["tool-create_artifact", "tool-update_artifact"]);
/** States in which the tool's input is still arriving or the tool is about to save it. */
const WRITING_STATES = new Set(["input-streaming", "input-available"]);
const KINDS = new Set<ArtifactKind>(["html", "react", "svg", "mermaid", "markdown"]);

type RawPart = {
  type?: string;
  state?: string;
  toolCallId?: string;
  input?: unknown;
  data?: { artifactId?: string; title?: string; kind?: ArtifactKind };
};

/**
 * The artifact the last message is writing, read from its create_artifact or
 * update_artifact tool call while that call's input is still streaming.
 * update_artifact names only the artifact, so its title and kind come from the
 * artifact's earlier card in the conversation.
 */
export function findArtifactDraft(messages: readonly { role: string; parts?: readonly unknown[] }[]): ArtifactDraft | null {
  const last = messages[messages.length - 1];
  if (!last || last.role !== "assistant") return null;

  const parts = (last.parts ?? []) as RawPart[];
  for (let i = parts.length - 1; i >= 0; i--) {
    const p = parts[i]!;
    if (!p.type || !ARTIFACT_TOOLS.has(p.type)) continue;
    if (!p.state || !WRITING_STATES.has(p.state) || !p.toolCallId) return null;

    const input = (p.input && typeof p.input === "object" ? p.input : {}) as Record<string, unknown>;
    const updating = p.type === "tool-update_artifact";
    const known = updating && typeof input.artifactId === "string" ? findArtifactCard(messages, input.artifactId) : undefined;
    const kind = typeof input.kind === "string" && KINDS.has(input.kind as ArtifactKind) ? (input.kind as ArtifactKind) : known?.kind;

    return {
      toolCallId: p.toolCallId,
      // Matched against a saved card, since a streaming id may still be cut short.
      artifactId: known ? (input.artifactId as string) : undefined,
      title: typeof input.title === "string" ? input.title : (known?.title ?? ""),
      kind,
      content: typeof input.content === "string" ? input.content : "",
      edits: Array.isArray(input.edits) ? input.edits.length : 0,
      updating,
    };
  }
  return null;
}

function findArtifactCard(messages: readonly { parts?: readonly unknown[] }[], artifactId: string) {
  for (let m = messages.length - 1; m >= 0; m--) {
    const parts = (messages[m]!.parts ?? []) as RawPart[];
    for (let i = parts.length - 1; i >= 0; i--) {
      const p = parts[i]!;
      if (p.type === "data-artifact" && p.data?.artifactId === artifactId) return p.data;
    }
  }
  return undefined;
}

export function countLines(text: string): number {
  if (!text) return 0;
  let n = 1;
  for (let i = 0; i < text.length; i++) if (text.charCodeAt(i) === 10) n++;
  return n;
}

export const KIND_LABEL: Record<ArtifactKind, string> = {
  html: "Web page",
  react: "React component",
  svg: "Image",
  mermaid: "Diagram",
  markdown: "Document",
};

/** "Writing · 115 lines", "Applying 3 edits", or "Starting" before any code has arrived. */
export function draftProgress(draft: Pick<ArtifactDraft, "content" | "edits" | "updating">): string {
  const lines = countLines(draft.content);
  if (lines > 0) return `${draft.updating ? "Rewriting" : "Writing"} · ${lines.toLocaleString()} ${lines === 1 ? "line" : "lines"}`;
  if (draft.edits > 0) return `Applying ${draft.edits.toLocaleString()} ${draft.edits === 1 ? "edit" : "edits"}`;
  return draft.updating ? "Preparing changes" : "Starting";
}
