import { mermaid } from "@streamdown/mermaid";
import { AlertTriangle, Check, ChevronLeft, Copy, Wrench, X } from "lucide-react";
import { useEffect, useLayoutEffect, useMemo, useRef, useState, type KeyboardEvent, type PointerEvent, type ReactNode } from "react";
import { toast } from "sonner";
import { api } from "../../bridge/client";
import type { ArtifactDetail, ArtifactKind } from "../../bridge/mygo";
import { ARTIFACT_WIDTH, useUIStore, type ArtifactDraft } from "../../stores/uiStore";
import { Badge } from "../../ui/Badge";
import { Button } from "../../ui/Button";
import { cn } from "../../ui/cn";
import { IconSwap } from "../../ui/IconSwap";
import { ChatOutputsView } from "../outputs/ChatOutputsView";
import { MAX_AUTO_FIX_ATTEMPTS } from "./autofix";
import { countLines, draftProgress } from "./draft";
import { isLivePreviewable, LivePreview } from "./LivePreview";
import { ARTIFACT_SANDBOX_ATTR, buildArtifactSrcDoc, buildMCPAppSrcDoc, isBreakingIssue, isPreviewMessage } from "./sandbox";

export function ArtifactPanel() {
  const artifactOpen = useUIStore((s) => s.artifactOpen);
  const activeArtifact = useUIStore((s) => s.activeArtifact);
  const activeMCPApp = useUIStore((s) => s.activeMCPApp);
  const closeArtifact = useUIStore((s) => s.closeArtifact);
  const showOutputs = useUIStore((s) => s.panelView === "outputs");
  const outputsBack = useUIStore((s) => s.outputsBack);
  const openOutputs = useUIStore((s) => s.openOutputs);
  const artifactWidth = useUIStore((s) => s.artifactWidth);
  const setArtifactWidth = useUIStore((s) => s.setArtifactWidth);
  const activeDraftId = useUIStore((s) => s.activeDraftId);
  const liveDraft = useUIStore((s) => (s.activeDraftId && s.draft?.toolCallId === s.activeDraftId ? s.draft : null));

  // Once the tool call stops streaming, keep its code on screen until the saved artifact replaces it.
  const lastDraftRef = useRef<ArtifactDraft | null>(null);
  if (liveDraft) lastDraftRef.current = liveDraft;
  else if (lastDraftRef.current?.toolCallId !== activeDraftId) lastDraftRef.current = null;
  const anyDraft = activeDraftId ? (liveDraft ?? lastDraftRef.current) : null;
  // Edits to a saved artifact play over its preview; new content is shown as code.
  const editing = Boolean(liveDraft && liveDraft.updating && !liveDraft.content);
  const draft = anyDraft && !(anyDraft.updating && !anyDraft.content) ? anyDraft : null;

  const previewFailure = useUIStore((s) => s.previewFailure);
  const fixing = useUIStore((s) => s.fixing);
  const reportPreview = useUIStore((s) => s.reportPreview);
  const requestFix = useUIStore((s) => s.requestFix);

  const [mode, setMode] = useState<"preview" | "code">("preview");
  const [resizing, setResizing] = useState(false);
  const dragRef = useRef<{ startX: number; startWidth: number } | null>(null);

  const [detail, setDetail] = useState<ArtifactDetail | null>(null);
  const [mcpHtml, setMcpHtml] = useState("");
  const [loading, setLoading] = useState(false);
  const [copied, setCopied] = useState(false);
  const [mermaidSvg, setMermaidSvg] = useState<string | null>(null);
  const [frameReady, setFrameReady] = useState(false);
  const iframeRef = useRef<HTMLIFrameElement | null>(null);

  // Each artifact opens on its preview, including one still being written.
  useEffect(() => {
    setMode("preview");
  }, [activeArtifact?.artifactId, activeArtifact?.version, activeMCPApp?.resourceUri, activeDraftId]);

  // What the reader last saw stays on screen until the next page has rendered over it:
  // the page being written until its saved version is up, and one version until the next.
  const handoffRef = useRef<{ content: string; kind?: ArtifactKind } | null>(null);
  if (draft?.content && isLivePreviewable(draft.kind)) handoffRef.current = { content: draft.content, kind: draft.kind };

  // A narrower window or a reopened sidebar must not squeeze the chat column out of view.
  const sidebarOpen = useUIStore((s) => s.sidebarOpen);
  useEffect(() => {
    const refit = () => setArtifactWidth(useUIStore.getState().artifactWidth);
    refit();
    window.addEventListener("resize", refit);
    return () => window.removeEventListener("resize", refit);
  }, [setArtifactWidth, sidebarOpen]);

  useEffect(() => {
    if (!artifactOpen || !activeArtifact) return;
    let active = true;
    setLoading(true);
    setFrameReady(false);
    api.artifacts
      .get(activeArtifact.artifactId, activeArtifact.version ?? 0)
      .then((det) => {
        if (active) setDetail(det);
      })
      .catch((err) => {
        if (active) toast.error(err instanceof Error ? err.message : "Failed to load artifact");
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [artifactOpen, activeArtifact]);

  useEffect(() => {
    if (!artifactOpen || !activeMCPApp) return;
    let active = true;
    setLoading(true);
    api.mcp
      .readResource(activeMCPApp.serverId, activeMCPApp.resourceUri)
      .then((res) => {
        if (active) setMcpHtml(res.text ?? "");
      })
      .catch((err) => {
        if (active) toast.error(err instanceof Error ? err.message : "Failed to load MCP App resource");
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [artifactOpen, activeMCPApp]);

  useEffect(() => {
    const kind = detail?.artifact.kind;
    const content = detail?.version.content;
    if (kind !== "mermaid" || !content) {
      setMermaidSvg(null);
      return;
    }
    let active = true;
    mermaid
      .getMermaid({ startOnLoad: false, securityLevel: "strict" })
      .render(`artifact-mermaid-${Date.now()}`, content)
      .then(({ svg }) => {
        if (active) setMermaidSvg(svg);
      })
      .catch(() => {
        if (active) setMermaidSvg(null);
      });
    return () => {
      active = false;
    };
  }, [detail?.artifact.kind, detail?.version.content]);

  // MCP apps call back into their server over JSON-RPC postMessage, and only from their own frame.
  useEffect(() => {
    if (!artifactOpen || !activeMCPApp) return;
    const onMessage = (event: MessageEvent) => {
      const iframeWin = iframeRef.current?.contentWindow;
      if (!iframeWin || event.source !== iframeWin) return;
      const data = event.data as { jsonrpc?: string; id?: number | string; method?: string; params?: Record<string, unknown> };
      if (!data || typeof data !== "object" || data.jsonrpc !== "2.0" || data.id === undefined || !data.method) return;

      const reply = (payload: Record<string, unknown>) => iframeWin.postMessage({ jsonrpc: "2.0", id: data.id, ...payload }, "*");
      const fail = (err: unknown) => reply({ error: { code: -32000, message: err instanceof Error ? err.message : String(err) } });

      if (data.method === "tools/call") {
        api.mcp
          .callTool(activeMCPApp.serverId, String(data.params?.name ?? ""), data.params?.arguments ?? {})
          .then((result) => reply({ result }))
          .catch(fail);
      } else if (data.method === "resources/read") {
        api.mcp
          .readResource(activeMCPApp.serverId, String(data.params?.uri ?? ""))
          .then((result) => reply({ result }))
          .catch(fail);
      }
    };
    window.addEventListener("message", onMessage);
    return () => window.removeEventListener("message", onMessage);
  }, [activeMCPApp, artifactOpen]);

  const currentCode = draft ? draft.content : activeMCPApp ? mcpHtml : (detail?.version.content ?? "");
  const currentKind: ArtifactKind = draft?.kind ?? detail?.artifact.kind ?? activeArtifact?.kind ?? "html";
  if (frameReady && !draft && detail && !activeMCPApp) {
    handoffRef.current = isLivePreviewable(currentKind) ? { content: currentCode, kind: currentKind } : null;
  }
  const currentTitle =
    (draft ? draft.title || "Untitled artifact" : null) ??
    activeMCPApp?.title ??
    detail?.artifact.title ??
    activeArtifact?.title ??
    "Artifact";

  const srcDoc = useMemo(() => {
    if (activeMCPApp) return buildMCPAppSrcDoc(mcpHtml);
    if (!detail) return "";
    if (currentKind === "mermaid" && mermaidSvg) return buildArtifactSrcDoc("mermaid", mermaidSvg);
    return buildArtifactSrcDoc(currentKind, detail.version.content);
  }, [activeMCPApp, mcpHtml, detail, currentKind, mermaidSvg]);

  // A heavy page takes a moment to lay out; show progress until the frame has loaded.
  const issuesRef = useRef<{ issues: string[]; console: string[]; checked: boolean }>({ issues: [], console: [], checked: false });
  // A new frame per document: a reused one keeps its window, and the old page's late
  // reports would be taken for the new one's.
  const frameKeyRef = useRef({ doc: "", key: 0 });
  // Keyed by version too: two versions can be identical, and the new one must still load.
  const docId = `${detail ? `${detail.artifact.id}@${detail.version.version}` : ""}\n${srcDoc}`;
  if (frameKeyRef.current.doc !== docId) frameKeyRef.current = { doc: docId, key: frameKeyRef.current.key + 1 };
  useEffect(() => {
    setFrameReady(false);
    issuesRef.current = { issues: [], console: [], checked: false };
  }, [docId]);

  // The preview reports what went wrong in it; once its checks after load have run,
  // the verdict goes to the store, where the thread decides whether to ask for a fix.
  useEffect(() => {
    if (!artifactOpen || activeMCPApp || !detail) return;
    const { id: artifactId, conversationId } = detail.artifact;
    const { version } = detail.version;
    const onMessage = (event: MessageEvent) => {
      if (event.source !== iframeRef.current?.contentWindow || !isPreviewMessage(event.data)) return;
      const st = issuesRef.current;
      const msg = event.data;
      if (msg.type === "preview-issue") {
        const breaking = isBreakingIssue(msg.kind);
        const list = breaking ? st.issues : st.console;
        if (!list.includes(msg.message) && list.length < 20) list.push(msg.message);
        // Before the checks finish, wait for them; afterwards only a new failure matters.
        if (!st.checked || !breaking) return;
      } else {
        st.checked = true;
      }
      reportPreview({
        artifactId,
        version,
        failure:
          st.issues.length > 0
            ? { conversationId, artifactId, version, title: detail.artifact.title, issues: [...st.issues], console: [...st.console] }
            : null,
      });
    };
    window.addEventListener("message", onMessage);
    return () => window.removeEventListener("message", onMessage);
  }, [artifactOpen, activeMCPApp, detail, reportPreview]);

  const handleCopy = async () => {
    try {
      await navigator.clipboard.writeText(currentCode);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1500);
    } catch {
      toast.error("Copy unavailable");
    }
  };

  const onResizeStart = (e: PointerEvent<HTMLDivElement>) => {
    if (e.button !== 0) return;
    e.preventDefault();
    e.currentTarget.setPointerCapture(e.pointerId);
    dragRef.current = { startX: e.clientX, startWidth: artifactWidth };
    setResizing(true);
  };
  const onResizeMove = (e: PointerEvent<HTMLDivElement>) => {
    const drag = dragRef.current;
    if (drag) setArtifactWidth(drag.startWidth + drag.startX - e.clientX);
  };
  const onResizeEnd = () => {
    dragRef.current = null;
    setResizing(false);
  };
  const onResizeKey = (e: KeyboardEvent<HTMLDivElement>) => {
    const step = e.shiftKey ? 64 : 16;
    if (e.key === "ArrowLeft") setArtifactWidth(artifactWidth + step);
    else if (e.key === "ArrowRight") setArtifactWidth(artifactWidth - step);
    else return;
    e.preventDefault();
  };

  if (!artifactOpen) return null;

  const writing = Boolean(liveDraft);
  const savedId = !activeMCPApp && detail ? detail.artifact.id : null;
  const fixingThis = savedId && fixing?.artifactId === savedId ? fixing : null;
  const failureThis =
    savedId && previewFailure?.artifactId === savedId && previewFailure.version === detail?.version.version ? previewFailure : null;
  const showing: "draft" | "loading" | "saved" | "empty" = draft
    ? "draft"
    : loading
      ? "loading"
      : detail || activeMCPApp
        ? "saved"
        : "empty";
  const draftPreviewable = Boolean(draft && isLivePreviewable(draft.kind));
  const view = showing === "draft" && !draftPreviewable ? "code" : mode;
  const live =
    view !== "preview"
      ? null
      : showing === "draft"
        ? draft!.content
          ? { content: draft!.content, kind: draft!.kind }
          : null
        : (showing === "loading" || showing === "saved") && !frameReady
          ? handoffRef.current
          : null;

  const seg = (active: boolean) =>
    cn(
      "macos-no-drag inline-flex h-[24px] cursor-default items-center rounded-[6px] px-2.5 text-[12px] font-medium transition-[background-color,color,box-shadow] duration-150 disabled:opacity-40",
      active ? "bg-raised text-fg shadow-[0_0_0_0.5px_var(--border-strong),0_1px_2px_rgba(0,0,0,0.08)] dark:bg-white/14" : "text-fg-2 enabled:hover:text-fg",
    );

  return (
    <aside
      data-testid="artifact-panel"
      style={{ width: artifactWidth }}
      className="relative flex h-full shrink-0 flex-col"
    >
      <div
        role="separator"
        tabIndex={0}
        aria-orientation="vertical"
        aria-label="Resize artifact panel"
        aria-valuenow={artifactWidth}
        aria-valuemin={ARTIFACT_WIDTH.min}
        title="Drag to resize · double-click to reset"
        data-testid="artifact-resize-handle"
        onPointerDown={onResizeStart}
        onPointerMove={onResizeMove}
        onPointerUp={onResizeEnd}
        onPointerCancel={onResizeEnd}
        onLostPointerCapture={onResizeEnd}
        onDoubleClick={() => setArtifactWidth(ARTIFACT_WIDTH.initial)}
        onKeyDown={onResizeKey}
        className="group macos-no-drag absolute inset-y-0 -left-1.5 z-20 flex w-3 cursor-col-resize justify-center outline-none"
      >
        <span
          className={cn(
            "my-auto h-10 w-1 rounded-full bg-[var(--border-strong)] opacity-0 transition-opacity group-hover:opacity-100 group-focus-visible:opacity-100",
            resizing && "opacity-100",
          )}
        />
      </div>

      <div className="relative flex min-h-0 flex-1 flex-col overflow-hidden border-l border-line bg-main">
        {/* Over the artifact, which stays loaded underneath for the way back. */}
        {showOutputs && <ChatOutputsView />}
        <div
          inert={showOutputs || undefined}
          className={cn("macos-drag relative flex h-[52px] shrink-0 items-center gap-2 border-b border-line pr-2", outputsBack ? "pl-2" : "pl-4")}
        >
          {outputsBack && (
            <Button variant="ghost" size="icon" onClick={openOutputs} title="Back to this chat" aria-label="Back to this chat" data-testid="artifact-panel-back">
              <ChevronLeft />
            </Button>
          )}
          <div className="flex min-w-0 flex-1 items-center gap-2">
            <div title={currentTitle} data-testid="artifact-panel-title" className="truncate text-[13px] leading-[1.3] font-semibold tracking-[-0.01em] text-fg">
              {currentTitle}
            </div>
            {draft && !writing && (
              <Badge tone="warning" data-testid="artifact-panel-unsaved">
                Not saved
              </Badge>
            )}
          </div>
          <div role="tablist" aria-label="View" className="mr-1 inline-flex shrink-0 rounded-[8px] bg-sunken p-[2px]">
            <button
              type="button"
              role="tab"
              aria-selected={view === "preview"}
              data-testid="artifact-tab-preview"
              disabled={showing === "draft" && !draftPreviewable}
              title={showing === "draft" && !draftPreviewable ? "This kind previews once it is saved" : undefined}
              onClick={() => setMode("preview")}
              className={seg(view === "preview")}
            >
              Preview
            </button>
            <button
              type="button"
              role="tab"
              aria-selected={view === "code"}
              data-testid="artifact-tab-code"
              onClick={() => setMode("code")}
              className={seg(view === "code")}
            >
              Code
            </button>
          </div>
          <Button variant="ghost" size="icon" onClick={() => void handleCopy()} disabled={!currentCode} title="Copy code" aria-label="Copy code">
            <IconSwap on={copied} off={<Copy />} onIcon={<Check className="text-success" />} />
          </Button>
          <Button variant="ghost" size="icon" onClick={closeArtifact} title="Close panel" aria-label="Close panel">
            <X />
          </Button>
          {writing && <span aria-hidden className="artifact-progress absolute inset-x-0 -bottom-px h-[2px]" />}
        </div>

        {showing === "saved" && !showOutputs && (fixingThis || failureThis) && (
          <PreviewBanner
            fixing={fixingThis}
            failure={failureThis}
            onFix={() => failureThis && requestFix(failureThis)}
          />
        )}

        <div inert={showOutputs || undefined} className="relative min-h-0 flex-1 overflow-hidden">
          {/* Under the saved preview, which renders over it once loaded. */}
          {live && <LivePreview key="live" content={live.content} kind={live.kind} className={cn("absolute inset-0", resizing && "pointer-events-none")} />}
          {showing === "draft" &&
            (!draft!.content ? (
              <PanelStatus busy={writing}>{writing ? `${draftProgress(draft!)}…` : "Nothing was written"}</PanelStatus>
            ) : (
              view === "code" && <CodeView code={draft!.content} live={writing} />
            ))}
          {showing === "loading" && !live && <PanelStatus busy>Loading artifact…</PanelStatus>}
          {showing === "empty" && <PanelStatus>Open an artifact from the conversation to see it here.</PanelStatus>}
          {showing === "saved" && view === "code" && <CodeView code={currentCode} />}
          {/* Stays mounted under the code view so a running page keeps its state. */}
          {showing === "saved" && (
            <>
              <iframe
                key={frameKeyRef.current.key}
                ref={iframeRef}
                data-testid="artifact-sandbox-iframe"
                title={currentTitle}
                sandbox={ARTIFACT_SANDBOX_ATTR}
                referrerPolicy="no-referrer"
                srcDoc={srcDoc}
                // Shown a frame after load, once it has painted, so nothing blank shows between pages.
                onLoad={() => {
                  const key = frameKeyRef.current.key;
                  requestAnimationFrame(() =>
                    requestAnimationFrame(() => {
                      if (frameKeyRef.current.key === key) setFrameReady(true);
                    }),
                  );
                }}
                className={cn(
                  "absolute inset-0 h-full w-full border-0 bg-white dark:bg-[#212121]",
                  !frameReady && "opacity-0",
                  editing && "opacity-60",
                  resizing && "pointer-events-none",
                  view === "code" && "hidden",
                )}
              />
              {view === "preview" && !frameReady && !live && (
                <div className="absolute inset-0">
                  <PanelStatus busy>Rendering preview…</PanelStatus>
                </div>
              )}
            </>
          )}
        </div>
      </div>
    </aside>
  );
}

function PreviewBanner({
  fixing,
  failure,
  onFix,
}: {
  fixing: { attempt: number; auto: boolean } | null;
  failure: { issues: string[] } | null;
  onFix: () => void;
}) {
  const first = failure?.issues[0];
  const more = failure ? failure.issues.length - 1 : 0;

  if (fixing) {
    return (
      <div
        data-testid="artifact-fix-banner"
        data-state="fixing"
        className="flex shrink-0 items-center gap-2.5 border-b border-line bg-[var(--accent-softer)] px-4 py-2 text-[12.5px]"
      >
        <span aria-hidden className="artifact-spinner h-3.5 w-3.5 shrink-0 rounded-full" />
        <span className="shrink-0 font-medium text-fg">Fixing the preview</span>
        {fixing.auto && (
          <span className="tabular shrink-0 text-fg-3">
            Attempt {fixing.attempt} of {MAX_AUTO_FIX_ATTEMPTS}
          </span>
        )}
        {first && <span className="min-w-0 truncate font-mono text-[11.5px] text-fg-3" title={first}>{first}</span>}
      </div>
    );
  }

  return (
    <div
      data-testid="artifact-fix-banner"
      data-state="failed"
      className="flex shrink-0 items-center gap-2.5 border-b border-line bg-[color-mix(in_srgb,var(--danger)_7%,transparent)] py-1.5 pr-2 pl-4 text-[12.5px]"
    >
      <AlertTriangle className="h-3.5 w-3.5 shrink-0 text-danger" />
      <span className="min-w-0 flex-1 truncate text-danger" title={failure?.issues.join("\n")}>
        <span className="font-medium">Preview failed</span>
        {first && <span className="font-mono text-[11.5px]"> · {first}</span>}
        {more > 0 && <span className="tabular text-fg-3"> +{more} more</span>}
      </span>
      <Button variant="primary" size="sm" onClick={onFix} className="shrink-0">
        <Wrench className="h-3.5 w-3.5" />
        Ask to fix
      </Button>
    </div>
  );
}

function PanelStatus({ busy = false, children }: { busy?: boolean; children: ReactNode }) {
  return (
    <div data-testid="artifact-panel-placeholder" className="flex h-full flex-col items-center justify-center gap-3 p-8 text-center">
      {busy && <span aria-hidden className="artifact-spinner h-5 w-5 rounded-full" />}
      <div className={cn("max-w-[260px] text-[12.5px] leading-relaxed text-fg-3", busy && "tabular")}>{children}</div>
    </div>
  );
}

/**
 * Source with line numbers. While it is still being written it follows the
 * newest line, unless the reader has scrolled up to look at something.
 */
function CodeView({ code, live = false }: { code: string; live?: boolean }) {
  const scrollRef = useRef<HTMLDivElement | null>(null);
  const followRef = useRef(true);
  const lines = useMemo(() => countLines(code), [code]);
  const gutter = useMemo(() => Array.from({ length: lines }, (_, i) => i + 1).join("\n"), [lines]);

  useLayoutEffect(() => {
    const el = scrollRef.current;
    if (live && el && followRef.current) el.scrollTop = el.scrollHeight;
  }, [code, live]);

  return (
    <div
      ref={scrollRef}
      data-testid="artifact-code-view"
      onScroll={(e) => {
        const el = e.currentTarget;
        followRef.current = el.scrollHeight - el.scrollTop - el.clientHeight < 48;
      }}
      className="h-full overflow-auto bg-code font-mono text-[12.5px] leading-[1.65]"
    >
      <div className="flex min-w-max py-4">
        <pre aria-hidden className="sticky left-0 shrink-0 bg-code pr-4 pl-4 text-right text-fg-3 select-none">
          {gutter}
        </pre>
        <pre data-testid="artifact-code" className="pr-6 whitespace-pre text-fg select-text">
          {code}
          {live && <span aria-hidden className="code-caret" />}
        </pre>
      </div>
    </div>
  );
}
