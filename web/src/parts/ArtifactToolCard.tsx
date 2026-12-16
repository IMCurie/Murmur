import type { ArtifactKind } from "../bridge/mygo";
import { countLines, findArtifactDraft } from "../features/artifact/draft";
import { useUIStore, type ArtifactDraft } from "../stores/uiStore";
import { ArtifactLine, ArtifactTile, kindLine, plural, useViewing } from "./ArtifactCard";
import { Elapsed } from "./Elapsed";
import { ToolCard } from "./ToolCard";
import type { ToolRendererProps } from "./types";

type Output = { artifactId?: string; version?: number; title?: string; kind?: ArtifactKind };
type Input = { title?: unknown; content?: unknown };

/** The draft of this call: the panel's copy if it has one, else read from the call itself. */
function useDraft({ part }: ToolRendererProps): ArtifactDraft | null {
  const stored = useUIStore((s) => (s.draft?.toolCallId === part.toolCallId ? s.draft : null));
  return (
    stored ??
    findArtifactDraft([{ role: "assistant", parts: [{ type: `tool-${part.toolName}`, state: "input-streaming", toolCallId: part.toolCallId, input: part.input }] }])
  );
}

/**
 * create_artifact as a card that appears in the reply the moment the model
 * starts writing and becomes the finished artifact in place; update_artifact
 * as one line, since the card above already shows the artifact. Failures and
 * approvals stay ordinary tool rows.
 */
export function ArtifactToolCard(props: ToolRendererProps) {
  const { part, ctx } = props;
  const updating = part.toolName === "update_artifact";
  const writing = part.state === "input-streaming" || part.state === "input-available";
  const draft = useDraft(props);
  const viewingDraft = useUIStore((s) => s.artifactOpen && s.activeDraftId === part.toolCallId);
  const openDraft = useUIStore((s) => s.openDraft);
  const out = (part.output && typeof part.output === "object" ? part.output : {}) as Output;
  const viewingSaved = useViewing(out.artifactId, out.version);

  if (!writing && part.state !== "output-available") return <ToolCard {...props} />;

  const input = (part.input && typeof part.input === "object" ? part.input : {}) as Input;
  const title = out.title || (typeof input.title === "string" ? input.title : "") || draft?.title || "";
  const kind = out.kind ?? draft?.kind;
  const active = writing ? viewingDraft : viewingSaved;
  const open = writing
    ? () => openDraft(part.toolCallId)
    : out.artifactId
      ? () => ctx.onOpenArtifact?.({ artifactId: out.artifactId!, version: out.version ?? 0, title, kind: kind ?? "html" })
      : undefined;

  if (updating) {
    const edits = draft?.edits ?? 0;
    return (
      <ArtifactLine
        testId={writing ? "artifact-streaming" : `artifact-update-${out.artifactId ?? part.toolCallId}`}
        writing={writing}
        active={active}
        title={title}
        kind={kind}
        onOpen={open}
        detail={
          writing ? (
            <span className="text-shimmer">{edits > 0 ? `Applying ${plural(edits, "edit")}` : draft?.content ? "Rewriting" : "Editing"}</span>
          ) : (
            `Updated to v${out.version ?? "?"}`
          )
        }
        trailing={writing ? <Elapsed className="ml-auto" /> : undefined}
      />
    );
  }

  if (writing) {
    const lines = draft?.content ? countLines(draft.content) : 0;
    return (
      <ArtifactTile
        testId="artifact-streaming"
        writing
        title={title}
        kind={kind}
        active={active}
        onOpen={open}
        sub={
          <>
            <span className="text-shimmer">{lines > 0 ? "Writing" : "Starting"}</span>
            {lines > 0 && ` · ${plural(lines, "line")}`}
            <Elapsed prefix=" · " />
          </>
        }
      />
    );
  }

  const lines = typeof input.content === "string" ? countLines(input.content) : 0;
  return (
    <ArtifactTile
      testId={`artifact-card-${out.artifactId ?? part.toolCallId}`}
      title={title}
      kind={kind}
      active={active}
      onOpen={open}
      sub={[kindLine(kind), lines > 0 ? plural(lines, "line") : "", (out.version ?? 1) > 1 ? `v${out.version}` : ""].filter(Boolean).join(" · ")}
    />
  );
}
