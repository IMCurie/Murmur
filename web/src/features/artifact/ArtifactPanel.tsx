import { mermaid } from "@streamdown/mermaid";
import {
  AlertTriangle,
  Check,
  ChevronLeft,
  ChevronRight,
  Code2,
  Copy,
  Download,
  Wrench,
  X,
} from "lucide-react";
import { useEffect, useMemo, useRef, useState } from "react";
import { toast } from "sonner";
import { api } from "../../bridge/client";
import type { ArtifactDetail, ArtifactKind, ArtifactVersion } from "../../bridge/mygo";
import { useUIStore } from "../../stores/uiStore";
import { Button } from "../../ui/Button";
import { cn } from "../../ui/cn";
import {
  ARTIFACT_SANDBOX_ATTR,
  artifactFileExtension,
  buildArtifactSrcDoc,
  buildMCPAppSrcDoc,
  type ArtifactErrorMessage,
} from "./sandbox";

export function ArtifactPanel() {
  const artifactOpen = useUIStore((s) => s.artifactOpen);
  const artifactWidth = useUIStore((s) => s.artifactWidth);
  const activeArtifact = useUIStore((s) => s.activeArtifact);
  const activeMCPApp = useUIStore((s) => s.activeMCPApp);
  const setArtifactWidth = useUIStore((s) => s.setArtifactWidth);
  const closeArtifact = useUIStore((s) => s.closeArtifact);
  const queueFixPrompt = useUIStore((s) => s.queueFixPrompt);

  const [mode, setMode] = useState<"preview" | "code">("preview");
  const [detail, setDetail] = useState<ArtifactDetail | null>(null);
  const [versions, setVersions] = useState<ArtifactVersion[]>([]);
  const [selectedVersion, setSelectedVersion] = useState<number>(1);
  const [mcpHtml, setMcpHtml] = useState<string>("");
  const [loading, setLoading] = useState(false);
  const [runtimeErrors, setRuntimeErrors] = useState<string[]>([]);
  const [copied, setCopied] = useState(false);
  const [mermaidSvg, setMermaidSvg] = useState<string | null>(null);

  const iframeRef = useRef<HTMLIFrameElement | null>(null);
  const draggingRef = useRef(false);

  useEffect(() => {
    if (!artifactOpen || !activeArtifact) return;
    let active = true;
    setLoading(true);
    setRuntimeErrors([]);

    const requestedVersion = activeArtifact.version ?? 0;

    Promise.all([
      api.artifacts.listVersions(activeArtifact.artifactId).catch(() => [] as ArtifactVersion[]),
      api.artifacts.get(activeArtifact.artifactId, requestedVersion),
    ])
      .then(([vers, det]) => {
        if (!active) return;
        setVersions(vers ?? []);
        setDetail(det);
        setSelectedVersion(det.version.version);
        setLoading(false);
      })
      .catch((err) => {
        if (!active) return;
        setLoading(false);
        toast.error(err instanceof Error ? err.message : "Failed to load artifact");
      });

    return () => {
      active = false;
    };
  }, [artifactOpen, activeArtifact]);

  useEffect(() => {
    if (!artifactOpen || !activeMCPApp) return;
    let active = true;
    setLoading(true);
    setRuntimeErrors([]);

    api.mcp
      .readResource(activeMCPApp.serverId, activeMCPApp.resourceUri)
      .then((res) => {
        if (!active) return;
        setMcpHtml(res.text ?? "");
        setLoading(false);
      })
      .catch((err) => {
        if (!active) return;
        setLoading(false);
        toast.error(err instanceof Error ? err.message : "Failed to load MCP App resource");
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
    const instance = mermaid.getMermaid({ startOnLoad: false, securityLevel: "strict" });
    instance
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

  useEffect(() => {
    const onMessage = (event: MessageEvent) => {
      const iframeWin = iframeRef.current?.contentWindow;
      if (!artifactOpen || mode !== "preview" || !iframeWin || event.source !== iframeWin) {
        return;
      }

      const data = event.data as Partial<ArtifactErrorMessage> & {
        jsonrpc?: string;
        id?: number | string;
        method?: string;
        params?: Record<string, unknown>;
      };
      if (!data || typeof data !== "object") return;

      if (data.source === "chatbot-artifact" && data.type === "runtime-error" && data.message) {
        setRuntimeErrors((prev) => (prev.includes(data.message!) ? prev : [...prev, data.message!]));
        return;
      }

      if (data.jsonrpc === "2.0" && data.id !== undefined && data.method && activeMCPApp) {
        const reply = (payload: Record<string, unknown>) => {
          iframeWin.postMessage({ jsonrpc: "2.0", id: data.id, ...payload }, "*");
        };

        if (data.method === "tools/call") {
          const toolName = String(data.params?.name ?? "");
          const args = data.params?.arguments ?? {};
          api.mcp
            .callTool(activeMCPApp.serverId, toolName, args)
            .then((result) => reply({ result }))
            .catch((err) => reply({ error: { code: -32000, message: err instanceof Error ? err.message : String(err) } }));
        } else if (data.method === "resources/read") {
          const uri = String(data.params?.uri ?? "");
          api.mcp
            .readResource(activeMCPApp.serverId, uri)
            .then((result) => reply({ result }))
            .catch((err) => reply({ error: { code: -32000, message: err instanceof Error ? err.message : String(err) } }));
        }
      }
    };

    window.addEventListener("message", onMessage);
    return () => window.removeEventListener("message", onMessage);
  }, [activeMCPApp, artifactOpen, mode]);

  useEffect(() => {
    const onMove = (e: MouseEvent) => {
      if (!draggingRef.current) return;
      const nextWidth = window.innerWidth - e.clientX;
      setArtifactWidth(nextWidth);
    };
    const onUp = () => {
      draggingRef.current = false;
      document.body.style.cursor = "";
    };
    window.addEventListener("mousemove", onMove);
    window.addEventListener("mouseup", onUp);
    return () => {
      window.removeEventListener("mousemove", onMove);
      window.removeEventListener("mouseup", onUp);
    };
  }, [setArtifactWidth]);

  const handleSelectVersion = async (versionNum: number) => {
    if (!activeArtifact) return;
    setRuntimeErrors([]);
    try {
      const det = await api.artifacts.get(activeArtifact.artifactId, versionNum);
      setDetail(det);
      setSelectedVersion(det.version.version);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Failed to switch version");
    }
  };

  const currentCode = activeMCPApp ? mcpHtml : (detail?.version.content ?? "");
  const currentKind: ArtifactKind = detail?.artifact.kind ?? activeArtifact?.kind ?? "html";
  const currentTitle = activeMCPApp?.title ?? detail?.artifact.title ?? activeArtifact?.title ?? "Artifact";

  const srcDoc = useMemo(() => {
    if (activeMCPApp) {
      return buildMCPAppSrcDoc(mcpHtml);
    }
    if (!detail) return "";
    if (currentKind === "mermaid" && mermaidSvg) {
      return buildArtifactSrcDoc("mermaid", mermaidSvg);
    }
    return buildArtifactSrcDoc(currentKind, detail.version.content);
  }, [activeMCPApp, mcpHtml, detail, currentKind, mermaidSvg]);

  const handleCopy = async () => {
    try {
      await navigator.clipboard.writeText(currentCode);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1500);
    } catch {
      toast.error("Copy unavailable");
    }
  };

  const handleDownload = () => {
    const ext = activeMCPApp ? "html" : artifactFileExtension(currentKind);
    const filename = `${currentTitle.toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "") || "artifact"}.${ext}`;
    const blob = new Blob([currentCode], { type: "text/plain;charset=utf-8" });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = filename;
    a.click();
    URL.revokeObjectURL(url);
  };

  const handleAskToFix = () => {
    const summary = runtimeErrors.join("\n");
    queueFixPrompt(
      `The artifact "${currentTitle}" hit a runtime error in the preview:\n\n\`\`\`\n${summary}\n\`\`\`\n\nPlease fix it using update_artifact.`,
    );
    setRuntimeErrors([]);
  };

  if (!artifactOpen) return null;

  const sortedVersions = [...versions].sort((a, b) => a.version - b.version);
  const versionIdx = sortedVersions.findIndex((v) => v.version === selectedVersion);

  const seg = (active: boolean) =>
    cn(
      "macos-no-drag inline-flex h-[24px] cursor-default items-center rounded-[6px] px-2.5 text-[12px] font-medium transition-[background-color,color,box-shadow] duration-150",
      active ? "bg-raised text-fg shadow-[0_0_0_0.5px_var(--border-strong),0_1px_2px_rgba(0,0,0,0.08)] dark:bg-white/14" : "text-fg-2 hover:text-fg",
    );

  return (
    <aside
      data-testid="artifact-panel"
      style={{ width: artifactWidth }}
      className="relative flex h-full shrink-0 flex-col py-1.5 pr-1.5"
    >
      <div
        role="separator"
        aria-orientation="vertical"
        aria-label="Resize artifact panel"
        onMouseDown={() => {
          draggingRef.current = true;
          document.body.style.cursor = "col-resize";
        }}
        className="group absolute inset-y-0 -left-1 z-20 flex w-3 cursor-col-resize justify-center"
      >
        <span className="my-auto h-10 w-1 rounded-full bg-[var(--border-strong)] opacity-0 transition-opacity group-hover:opacity-100" />
      </div>

      <div className="flex min-h-0 flex-1 flex-col overflow-hidden rounded-[12px] bg-main shadow-panel">
        <div className="macos-drag flex h-[46px] shrink-0 items-center justify-between gap-2 border-b border-line pl-4 pr-2">
          <div className="min-w-0 flex-1">
            <div className="truncate text-[13px] font-semibold tracking-[-0.01em] text-fg">{currentTitle}</div>
            <div className="truncate text-[11.5px] text-fg-3">
              {activeMCPApp ? "MCP app" : ({ html: "Interactive page", react: "React component", svg: "Image", mermaid: "Diagram", markdown: "Document" } as Record<string, string>)[currentKind] ?? currentKind}
            </div>
          </div>

          <div className="flex shrink-0 items-center gap-0.5">
            <div className="mr-1.5 inline-flex rounded-[8px] bg-sunken p-[2px]">
              <button type="button" data-testid="artifact-tab-preview" onClick={() => setMode("preview")} className={seg(mode === "preview")}>
                Preview
              </button>
              <button type="button" data-testid="artifact-tab-code" onClick={() => setMode("code")} className={seg(mode === "code")}>
                Code
              </button>
            </div>

            {!activeMCPApp && sortedVersions.length > 1 && (
              <div data-testid="artifact-version-switcher" className="inline-flex items-center text-[12px] text-fg-2">
                <Button
                  variant="ghost"
                  size="icon"
                  aria-label="Previous version"
                  title="Previous version"
                  disabled={versionIdx <= 0}
                  onClick={() => {
                    const prev = sortedVersions[versionIdx - 1];
                    if (prev) void handleSelectVersion(prev.version);
                  }}
                >
                  <ChevronLeft />
                </Button>
                <span className="tabular min-w-[34px] text-center">
                  v{selectedVersion}
                  <span className="text-fg-4">/{sortedVersions[sortedVersions.length - 1]?.version}</span>
                </span>
                <Button
                  variant="ghost"
                  size="icon"
                  aria-label="Next version"
                  title="Next version"
                  disabled={versionIdx === -1 || versionIdx >= sortedVersions.length - 1}
                  onClick={() => {
                    const next = sortedVersions[versionIdx + 1];
                    if (next) void handleSelectVersion(next.version);
                  }}
                >
                  <ChevronRight />
                </Button>
              </div>
            )}

            <Button variant="ghost" size="icon" onClick={() => void handleCopy()} title="Copy code" aria-label="Copy code">
              {copied ? <Check className="text-success" /> : <Copy />}
            </Button>
            <Button variant="ghost" size="icon" onClick={handleDownload} title="Save file" aria-label="Save file">
              <Download />
            </Button>
            <Button variant="ghost" size="icon" onClick={closeArtifact} title="Close panel" aria-label="Close panel">
              <X />
            </Button>
          </div>
        </div>

        {runtimeErrors.length > 0 && (
          <div
            data-testid="artifact-error-banner"
            className="flex items-center justify-between gap-3 border-b border-line bg-[color-mix(in_srgb,var(--danger)_7%,transparent)] px-4 py-2.5"
          >
            <div className="flex min-w-0 items-center gap-2.5 text-danger">
              <AlertTriangle className="h-4 w-4 shrink-0" />
              <div className="min-w-0 truncate font-mono text-[12px]">{runtimeErrors[0]}</div>
            </div>
            <Button variant="secondary" size="sm" onClick={handleAskToFix} className="shrink-0">
              <Wrench className="h-3.5 w-3.5" />
              Ask model to fix
            </Button>
          </div>
        )}

        <div className="min-h-0 flex-1 overflow-hidden">
          {loading ? (
            <div className="flex h-full items-center justify-center">
              <span className="text-shimmer text-[13px] font-medium">Loading preview…</span>
            </div>
          ) : !detail && !activeMCPApp ? (
            <div className="flex h-full flex-col items-center justify-center gap-2 p-8 text-center">
              <Code2 className="h-6 w-6 text-fg-4" />
              <div className="text-[13px] font-medium text-fg-2">Nothing open</div>
              <div className="max-w-[240px] text-[12px] leading-relaxed text-fg-3">
                Click an artifact in the conversation to preview it here.
              </div>
            </div>
          ) : mode === "code" ? (
            <pre
              data-testid="artifact-code-view"
              className="h-full overflow-auto bg-code px-5 py-4 font-mono text-[12.5px] leading-[1.65] text-fg"
            >
              {currentCode}
            </pre>
          ) : (
            <iframe
              ref={iframeRef}
              data-testid="artifact-sandbox-iframe"
              title={currentTitle}
              sandbox={ARTIFACT_SANDBOX_ATTR}
              referrerPolicy="no-referrer"
              srcDoc={srcDoc}
              className="h-full w-full border-0 bg-white dark:bg-[#1c1c1b]"
            />
          )}
        </div>
      </div>
    </aside>
  );
}
