import { mermaid } from "@streamdown/mermaid";
import {
  AlertTriangle,
  Check,
  ChevronLeft,
  ChevronRight,
  Code2,
  Copy,
  Download,
  Eye,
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

  return (
    <aside
      data-testid="artifact-panel"
      style={{ width: artifactWidth }}
      className="relative flex h-full shrink-0 flex-col border-l border-[var(--border-subtle)] bg-[var(--surface-main)]"
    >
      <div
        role="separator"
        aria-orientation="vertical"
        aria-label="Resize artifact panel"
        onMouseDown={() => {
          draggingRef.current = true;
          document.body.style.cursor = "col-resize";
        }}
        className="absolute inset-y-0 -left-1 z-20 w-2 cursor-col-resize hover:bg-[var(--mygo-accent)]/25"
      />

      <div className="flex h-[44px] shrink-0 items-center justify-between gap-2 border-b border-[var(--border-subtle)] px-3">
        <div className="min-w-0">
          <div className="truncate text-xs font-semibold text-[var(--text-primary)]">{currentTitle}</div>
          <div className="text-[10.5px] uppercase text-[var(--text-muted)]">
            {activeMCPApp ? "MCP App" : currentKind}
          </div>
        </div>

        <div className="flex shrink-0 items-center gap-1">
          <div className="inline-flex rounded-lg border border-[var(--border-subtle)] bg-[var(--surface-elevated)] p-0.5 text-[11px]">
            <button
              type="button"
              data-testid="artifact-tab-preview"
              onClick={() => setMode("preview")}
              className={cn(
                "inline-flex cursor-pointer items-center gap-1 rounded-md px-2 py-0.5 font-medium transition-colors",
                mode === "preview"
                  ? "bg-[var(--surface-main)] text-[var(--text-primary)] shadow-2xs"
                  : "text-[var(--text-secondary)]",
              )}
            >
              <Eye className="h-3 w-3" />
              Preview
            </button>
            <button
              type="button"
              data-testid="artifact-tab-code"
              onClick={() => setMode("code")}
              className={cn(
                "inline-flex cursor-pointer items-center gap-1 rounded-md px-2 py-0.5 font-medium transition-colors",
                mode === "code"
                  ? "bg-[var(--surface-main)] text-[var(--text-primary)] shadow-2xs"
                  : "text-[var(--text-secondary)]",
              )}
            >
              <Code2 className="h-3 w-3" />
              Code
            </button>
          </div>

          {!activeMCPApp && sortedVersions.length > 1 && (
            <div
              data-testid="artifact-version-switcher"
              className="inline-flex items-center gap-0.5 rounded-lg border border-[var(--border-subtle)] bg-[var(--surface-elevated)] px-1 py-0.5 text-[11px] text-[var(--text-secondary)]"
            >
              <button
                type="button"
                aria-label="Previous version"
                disabled={versionIdx <= 0}
                onClick={() => {
                  const prev = sortedVersions[versionIdx - 1];
                  if (prev) void handleSelectVersion(prev.version);
                }}
                className="cursor-pointer rounded p-0.5 hover:bg-black/5 disabled:opacity-35"
              >
                <ChevronLeft className="h-3 w-3" />
              </button>
              <span className="px-1 font-mono text-[10.5px]">
                v{selectedVersion} / v{sortedVersions[sortedVersions.length - 1]?.version}
              </span>
              <button
                type="button"
                aria-label="Next version"
                disabled={versionIdx === -1 || versionIdx >= sortedVersions.length - 1}
                onClick={() => {
                  const next = sortedVersions[versionIdx + 1];
                  if (next) void handleSelectVersion(next.version);
                }}
                className="cursor-pointer rounded p-0.5 hover:bg-black/5 disabled:opacity-35"
              >
                <ChevronRight className="h-3 w-3" />
              </button>
            </div>
          )}

          <Button variant="ghost" size="icon" onClick={() => void handleCopy()} title="Copy code" aria-label="Copy code">
            {copied ? <Check className="h-3.5 w-3.5 text-emerald-500" /> : <Copy className="h-3.5 w-3.5" />}
          </Button>
          <Button variant="ghost" size="icon" onClick={handleDownload} title="Save file" aria-label="Save file">
            <Download className="h-3.5 w-3.5" />
          </Button>
          <Button variant="ghost" size="icon" onClick={closeArtifact} title="Close panel" aria-label="Close panel">
            <X className="h-3.5 w-3.5" />
          </Button>
        </div>
      </div>

      {runtimeErrors.length > 0 && (
        <div
          data-testid="artifact-error-banner"
          className="flex items-start justify-between gap-2 border-b border-red-500/20 bg-red-500/10 px-3 py-2 text-xs text-red-700 dark:text-red-300"
        >
          <div className="flex min-w-0 items-start gap-2">
            <AlertTriangle className="mt-0.5 h-3.5 w-3.5 shrink-0" />
            <div className="min-w-0 break-words font-mono text-[11px]">{runtimeErrors[0]}</div>
          </div>
          <Button variant="danger" size="xs" onClick={handleAskToFix} className="shrink-0">
            <Wrench className="h-3 w-3" />
            Ask model to fix
          </Button>
        </div>
      )}

      <div className="min-h-0 flex-1 overflow-hidden">
        {loading ? (
          <div className="flex h-full items-center justify-center text-xs text-[var(--text-muted)]">
            Loading preview…
          </div>
        ) : !detail && !activeMCPApp ? (
          <div className="flex h-full items-center justify-center p-6 text-center text-xs text-[var(--text-muted)]">
            Select an Artifact card in the conversation to inspect or preview it here.
          </div>
        ) : mode === "code" ? (
          <pre
            data-testid="artifact-code-view"
            className="h-full overflow-auto bg-[var(--surface-elevated)] p-4 font-mono text-xs leading-relaxed text-[var(--text-primary)]"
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
            className="h-full w-full border-0 bg-white dark:bg-[#1c1c1e]"
          />
        )}
      </div>
    </aside>
  );
}
