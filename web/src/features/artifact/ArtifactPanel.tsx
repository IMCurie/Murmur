import { mermaid } from "@streamdown/mermaid";
import { Check, Copy, X } from "lucide-react";
import { useEffect, useMemo, useRef, useState } from "react";
import { toast } from "sonner";
import { api } from "../../bridge/client";
import type { ArtifactDetail, ArtifactKind } from "../../bridge/mygo";
import { useUIStore } from "../../stores/uiStore";
import { Button } from "../../ui/Button";
import { ARTIFACT_SANDBOX_ATTR, buildArtifactSrcDoc, buildMCPAppSrcDoc } from "./sandbox";

export function ArtifactPanel() {
  const artifactOpen = useUIStore((s) => s.artifactOpen);
  const activeArtifact = useUIStore((s) => s.activeArtifact);
  const activeMCPApp = useUIStore((s) => s.activeMCPApp);
  const closeArtifact = useUIStore((s) => s.closeArtifact);

  const [detail, setDetail] = useState<ArtifactDetail | null>(null);
  const [mcpHtml, setMcpHtml] = useState("");
  const [loading, setLoading] = useState(false);
  const [copied, setCopied] = useState(false);
  const [mermaidSvg, setMermaidSvg] = useState<string | null>(null);
  const iframeRef = useRef<HTMLIFrameElement | null>(null);

  useEffect(() => {
    if (!artifactOpen || !activeArtifact) return;
    let active = true;
    setLoading(true);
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

  const currentCode = activeMCPApp ? mcpHtml : (detail?.version.content ?? "");
  const currentKind: ArtifactKind = detail?.artifact.kind ?? activeArtifact?.kind ?? "html";
  const currentTitle = activeMCPApp?.title ?? detail?.artifact.title ?? activeArtifact?.title ?? "Artifact";

  const srcDoc = useMemo(() => {
    if (activeMCPApp) return buildMCPAppSrcDoc(mcpHtml);
    if (!detail) return "";
    if (currentKind === "mermaid" && mermaidSvg) return buildArtifactSrcDoc("mermaid", mermaidSvg);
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

  if (!artifactOpen) return null;

  return (
    <aside data-testid="artifact-panel" className="flex h-full w-[540px] shrink-0 flex-col py-1.5 pr-1.5">
      <div className="flex min-h-0 flex-1 flex-col overflow-hidden rounded-[12px] bg-main shadow-panel">
        <div className="macos-drag flex h-[46px] shrink-0 items-center gap-2 border-b border-line pl-4 pr-2">
          <div title={currentTitle} className="min-w-0 flex-1 truncate text-[13px] font-semibold tracking-[-0.01em] text-fg">
            {currentTitle}
          </div>
          <Button variant="ghost" size="icon" onClick={() => void handleCopy()} title="Copy code" aria-label="Copy code">
            {copied ? <Check className="text-success" /> : <Copy />}
          </Button>
          <Button variant="ghost" size="icon" onClick={closeArtifact} title="Close panel" aria-label="Close panel">
            <X />
          </Button>
        </div>

        <div className="min-h-0 flex-1 overflow-hidden">
          {!loading && (detail || activeMCPApp) && (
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
