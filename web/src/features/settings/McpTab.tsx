import { FileJson, KeyRound, Plus, RefreshCw, Terminal, Trash2 } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";
import type { MCPImportPreviewDTO, SaveMCPServerInput, ServerState } from "../../bridge/mygo";
import { useMCPStore } from "../../stores/mcpStore";
import { Badge } from "../../ui/Badge";
import { Button } from "../../ui/Button";
import { ModalDialog } from "../../ui/Dialog";

const STATE_TONE: Record<ServerState, "success" | "accent" | "warning" | "danger" | "neutral"> = {
  ready: "success",
  connecting: "accent",
  "needs-auth": "warning",
  failed: "danger",
  disabled: "neutral",
};

export function McpTab() {
  const {
    servers,
    toolPolicies,
    detectedImports,
    logsByServer,
    saveServer,
    deleteServer,
    reconnectServer,
    startOAuth,
    fetchLogs,
    setToolPolicy,
    previewImport,
    previewImportFile,
    importSelected,
  } = useMCPStore();

  const [transportKind, setTransportKind] = useState<"stdio" | "http">("stdio");
  const [serverId, setServerId] = useState("");
  const [serverName, setServerName] = useState("");
  const [command, setCommand] = useState("");
  const [argsText, setArgsText] = useState("");
  const [httpURL, setHttpURL] = useState("");
  const [httpAuthKind, setHttpAuthKind] = useState<"none" | "oauth" | "headers">("none");

  const [importJson, setImportJson] = useState("");
  const [importPreview, setImportPreview] = useState<MCPImportPreviewDTO[] | null>(null);
  const [selectedImportIds, setSelectedImportIds] = useState<Set<string>>(new Set());
  const [logModalServerId, setLogModalServerId] = useState<string | null>(null);

  const policyMap = new Map(toolPolicies.map((p) => [p.tool, p.mode]));

  const handleAddServer = async () => {
    const id = serverId.trim() || serverName.trim().toLowerCase().replace(/[^a-z0-9_-]+/g, "-");
    if (!id || !serverName.trim()) {
      toast.error("Server name and ID are required.");
      return;
    }

    const input: SaveMCPServerInput = {
      id,
      name: serverName.trim(),
      enabled: true,
      transport:
        transportKind === "stdio"
          ? {
              kind: "stdio",
              command: command.trim(),
              args: argsText
                .trim()
                .split(/\s+/)
                .filter(Boolean),
            }
          : {
              kind: "http",
              url: httpURL.trim(),
              auth: { kind: httpAuthKind },
            },
    };

    try {
      await saveServer(input);
      toast.success(`Saved MCP server "${input.name}"`);
      setServerId("");
      setServerName("");
      setCommand("");
      setArgsText("");
      setHttpURL("");
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Failed to save MCP server");
    }
  };

  const openImportPreview = (items: MCPImportPreviewDTO[]) => {
    setImportPreview(items);
    setSelectedImportIds(new Set(items.map((item) => item.server.id)));
  };

  const handlePreviewJson = async () => {
    if (!importJson.trim()) return;
    try {
      const items = await previewImport(importJson);
      openImportPreview(items);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Invalid mcpServers JSON");
    }
  };

  const handlePreviewFile = async (path: string) => {
    try {
      const items = await previewImportFile(path);
      openImportPreview(items);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Failed to preview import file");
    }
  };

  const handleConfirmImport = async () => {
    if (!importPreview) return;
    const chosen: SaveMCPServerInput[] = importPreview
      .filter((item) => selectedImportIds.has(item.server.id))
      .map((item) => ({
        id: item.server.id,
        name: item.server.name,
        enabled: true,
        transport: item.server.transport,
      }));
    if (chosen.length === 0) return;
    try {
      await importSelected(chosen);
      toast.success(`Imported ${chosen.length} MCP server(s)`);
      setImportPreview(null);
      setImportJson("");
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Import failed");
    }
  };

  const handleShowLogs = async (id: string) => {
    setLogModalServerId(id);
    try {
      await fetchLogs(id);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Failed to fetch logs");
    }
  };

  return (
    <div data-testid="settings-panel-mcp" className="space-y-5">
      <div>
        <h2 className="text-base font-semibold text-[var(--text-primary)]">MCP Servers</h2>
        <p className="mt-0.5 text-xs text-[var(--text-secondary)]">
          Manage persistent stdio and Streamable HTTP MCP servers, review imports before enabling, and set tool approval policies.
        </p>
      </div>

      {detectedImports.length > 0 && (
        <div className="space-y-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--surface-elevated)]/65 p-3.5">
          <div className="text-xs font-semibold text-[var(--text-primary)]">Detected Configurations</div>
          {detectedImports.map((det) => (
            <div key={det.path} className="flex items-center justify-between gap-2 text-xs">
              <div className="min-w-0">
                <div className="font-medium text-[var(--text-primary)]">
                  {det.source} ({det.serverCount} servers)
                </div>
                <div className="truncate font-mono text-[11px] text-[var(--text-muted)]">{det.path}</div>
              </div>
              <Button variant="secondary" size="xs" onClick={() => void handlePreviewFile(det.path)}>
                Preview Import
              </Button>
            </div>
          ))}
        </div>
      )}

      <div className="space-y-2">
        {servers.map((item) => {
          const st = item.status.state;
          return (
            <div
              key={item.server.id}
              data-testid={`mcp-server-${item.server.id}`}
              className="space-y-2.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--surface-elevated)]/55 p-3.5"
            >
              <div className="flex items-center justify-between gap-3">
                <div className="min-w-0">
                  <div className="flex items-center gap-2">
                    <span className="text-xs font-semibold text-[var(--text-primary)]">{item.server.name}</span>
                    <Badge tone={STATE_TONE[st] ?? "neutral"}>{st}</Badge>
                    <Badge tone="neutral">{item.server.transport.kind}</Badge>
                    <span className="text-[11px] text-[var(--text-muted)]">{item.toolCount} tools</span>
                  </div>
                  <div className="mt-0.5 truncate font-mono text-[11px] text-[var(--text-secondary)]">
                    {item.server.transport.kind === "stdio"
                      ? `${item.server.transport.command ?? ""} ${(item.server.transport.args ?? []).join(" ")}`.trim()
                      : item.server.transport.url}
                  </div>
                  {item.status.error && (
                    <div className="mt-1 text-[11px] text-red-600 dark:text-red-400">{item.status.error}</div>
                  )}
                </div>

                <div className="flex shrink-0 items-center gap-1">
                  {st === "needs-auth" && (
                    <Button
                      variant="primary"
                      size="xs"
                      onClick={() => {
                        void startOAuth(item.server.id)
                          .then(() => toast.info("Opened OAuth login in your browser."))
                          .catch((err) => toast.error(err instanceof Error ? err.message : "OAuth failed"));
                      }}
                    >
                      <KeyRound className="h-3 w-3" />
                      Login
                    </Button>
                  )}
                  <Button
                    variant="secondary"
                    size="xs"
                    onClick={() => void handleShowLogs(item.server.id)}
                  >
                    <Terminal className="h-3 w-3" />
                    Logs
                  </Button>
                  <Button
                    variant="ghost"
                    size="icon"
                    title="Reconnect"
                    aria-label="Reconnect server"
                    onClick={() => void reconnectServer(item.server.id)}
                  >
                    <RefreshCw className="h-3.5 w-3.5" />
                  </Button>
                  <Button
                    variant="ghost"
                    size="icon"
                    aria-label="Delete server"
                    onClick={() => void deleteServer(item.server.id)}
                    className="text-red-500 hover:bg-red-500/10"
                  >
                    <Trash2 className="h-3.5 w-3.5" />
                  </Button>
                </div>
              </div>

              {item.tools.length > 0 && (
                <div className="space-y-1 border-t border-[var(--border-subtle)] pt-2">
                  <div className="text-[10.5px] font-semibold uppercase tracking-wide text-[var(--text-muted)]">
                    Tool Approval Policies
                  </div>
                  {item.tools.map((tool) => {
                    const mode = policyMap.get(tool.qualifiedName) ?? "ask";
                    return (
                      <div key={tool.qualifiedName} className="flex items-center justify-between gap-2 text-xs">
                        <span className="truncate font-mono text-[11.5px] text-[var(--text-primary)]">
                          {tool.name}
                        </span>
                        <select
                          aria-label={`Policy for ${tool.name}`}
                          value={mode}
                          onChange={(e) => {
                            const next = e.target.value as "ask" | "auto";
                            void setToolPolicy(tool.qualifiedName, next);
                          }}
                          className="h-6 rounded border border-[var(--border-strong)] bg-[var(--surface-main)] px-1.5 text-[11px] text-[var(--text-primary)]"
                        >
                          <option value="ask">Ask every time</option>
                          <option value="auto">Auto-approve</option>
                        </select>
                      </div>
                    );
                  })}
                </div>
              )}
            </div>
          );
        })}
      </div>

      <div className="space-y-3 rounded-xl border border-[var(--border-strong)] bg-[var(--surface-main)] p-4">
        <div className="flex items-center gap-2 text-xs font-semibold text-[var(--text-primary)]">
          <FileJson className="h-4 w-4 text-[var(--mygo-accent)]" />
          <span>Import mcpServers JSON (Claude Desktop / Cursor format)</span>
        </div>
        <textarea
          data-testid="mcp-import-json-input"
          value={importJson}
          onChange={(e) => setImportJson(e.target.value)}
          rows={4}
          placeholder='{"mcpServers": {"filesystem": {"command": "npx", "args": ["-y", "@modelcontextprotocol/server-filesystem", "/tmp"]}}}'
          className="w-full rounded-lg border border-[var(--border-strong)] bg-[var(--surface-elevated)] p-2.5 font-mono text-xs text-[var(--text-primary)] focus:outline-none"
        />
        <div className="flex justify-end">
          <Button
            variant="secondary"
            size="sm"
            data-testid="mcp-preview-import-btn"
            disabled={!importJson.trim()}
            onClick={() => void handlePreviewJson()}
          >
            Preview Import
          </Button>
        </div>
      </div>

      <div className="space-y-3 rounded-xl border border-[var(--border-subtle)] bg-[var(--surface-main)] p-4">
        <h3 className="text-xs font-semibold text-[var(--text-primary)]">Add MCP Server Manually</h3>
        <div className="grid grid-cols-2 gap-3 text-xs">
          <label className="space-y-1">
            <span className="text-[var(--text-secondary)]">Transport</span>
            <select
              value={transportKind}
              onChange={(e) => setTransportKind(e.target.value as "stdio" | "http")}
              className="h-8 w-full rounded-lg border border-[var(--border-strong)] bg-[var(--surface-elevated)] px-2 text-xs"
            >
              <option value="stdio">stdio (local command)</option>
              <option value="http">Streamable HTTP (remote)</option>
            </select>
          </label>
          <label className="space-y-1">
            <span className="text-[var(--text-secondary)]">Name</span>
            <input
              type="text"
              value={serverName}
              onChange={(e) => setServerName(e.target.value)}
              placeholder="Filesystem"
              className="h-8 w-full rounded-lg border border-[var(--border-strong)] bg-[var(--surface-elevated)] px-2.5 text-xs"
            />
          </label>
        </div>

        {transportKind === "stdio" ? (
          <div className="grid grid-cols-2 gap-3 text-xs">
            <label className="space-y-1">
              <span className="text-[var(--text-secondary)]">Command</span>
              <input
                type="text"
                value={command}
                onChange={(e) => setCommand(e.target.value)}
                placeholder="npx"
                className="h-8 w-full rounded-lg border border-[var(--border-strong)] bg-[var(--surface-elevated)] px-2.5 font-mono text-xs"
              />
            </label>
            <label className="space-y-1">
              <span className="text-[var(--text-secondary)]">Arguments (space-separated)</span>
              <input
                type="text"
                value={argsText}
                onChange={(e) => setArgsText(e.target.value)}
                placeholder="-y @modelcontextprotocol/server-filesystem /tmp"
                className="h-8 w-full rounded-lg border border-[var(--border-strong)] bg-[var(--surface-elevated)] px-2.5 font-mono text-xs"
              />
            </label>
          </div>
        ) : (
          <div className="grid grid-cols-2 gap-3 text-xs">
            <label className="space-y-1">
              <span className="text-[var(--text-secondary)]">Endpoint URL</span>
              <input
                type="text"
                value={httpURL}
                onChange={(e) => setHttpURL(e.target.value)}
                placeholder="https://mcp.example.com/mcp"
                className="h-8 w-full rounded-lg border border-[var(--border-strong)] bg-[var(--surface-elevated)] px-2.5 font-mono text-xs"
              />
            </label>
            <label className="space-y-1">
              <span className="text-[var(--text-secondary)]">Authentication</span>
              <select
                value={httpAuthKind}
                onChange={(e) => setHttpAuthKind(e.target.value as "none" | "oauth" | "headers")}
                className="h-8 w-full rounded-lg border border-[var(--border-strong)] bg-[var(--surface-elevated)] px-2 text-xs"
              >
                <option value="none">None</option>
                <option value="oauth">OAuth 2.1</option>
                <option value="headers">Custom Headers</option>
              </select>
            </label>
          </div>
        )}

        <div className="flex justify-end">
          <Button variant="primary" size="sm" onClick={() => void handleAddServer()}>
            <Plus className="h-3.5 w-3.5" />
            Add Server
          </Button>
        </div>
      </div>

      <ModalDialog
        open={Boolean(importPreview)}
        onOpenChange={(open) => {
          if (!open) setImportPreview(null);
        }}
        title="Review MCP Servers Before Import"
        description="Importing stdio servers executes these commands locally. Inspect every command and argument carefully."
        className="w-[min(94vw,680px)]"
      >
        {importPreview && (
          <div data-testid="mcp-import-preview-table" className="space-y-3">
            <div className="max-h-72 overflow-auto rounded-lg border border-[var(--border-subtle)]">
              <table className="w-full border-collapse text-left text-xs">
                <thead className="bg-[var(--surface-elevated)] text-[11px] text-[var(--text-secondary)]">
                  <tr>
                    <th className="p-2">Select</th>
                    <th className="p-2">Server</th>
                    <th className="p-2">Command / URL</th>
                    <th className="p-2">Args / Env</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-[var(--border-subtle)]">
                  {importPreview.map((row) => {
                    const checked = selectedImportIds.has(row.server.id);
                    return (
                      <tr key={row.server.id}>
                        <td className="p-2">
                          <input
                            type="checkbox"
                            checked={checked}
                            onChange={(e) => {
                              const next = new Set(selectedImportIds);
                              if (e.target.checked) next.add(row.server.id);
                              else next.delete(row.server.id);
                              setSelectedImportIds(next);
                            }}
                          />
                        </td>
                        <td className="p-2 font-medium text-[var(--text-primary)]">{row.server.name}</td>
                        <td className="p-2 font-mono text-[11px] text-[var(--text-primary)]">
                          {row.command || row.url || row.server.transport.command || row.server.transport.url}
                        </td>
                        <td className="p-2 font-mono text-[11px] text-[var(--text-secondary)]">
                          {(row.args ?? row.server.transport.args ?? []).join(" ")}
                          {row.envKeys && row.envKeys.length > 0 && (
                            <div className="mt-0.5 text-[10px] text-amber-600 dark:text-amber-400">
                              env: {row.envKeys.join(", ")}
                            </div>
                          )}
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>

            <div className="flex justify-end gap-2">
              <Button variant="ghost" size="sm" onClick={() => setImportPreview(null)}>
                Cancel
              </Button>
              <Button
                variant="primary"
                size="sm"
                data-testid="mcp-confirm-import-btn"
                disabled={selectedImportIds.size === 0}
                onClick={() => void handleConfirmImport()}
              >
                Import Selected ({selectedImportIds.size})
              </Button>
            </div>
          </div>
        )}
      </ModalDialog>

      <ModalDialog
        open={Boolean(logModalServerId)}
        onOpenChange={(open) => {
          if (!open) setLogModalServerId(null);
        }}
        title={`MCP Stderr Logs (${logModalServerId ?? ""})`}
        className="w-[min(92vw,640px)]"
      >
        <pre className="max-h-80 overflow-auto rounded-lg bg-black/5 p-3 font-mono text-[11px] text-[var(--text-primary)] dark:bg-black/40">
          {(logModalServerId ? logsByServer[logModalServerId] : [])?.join("\n") || "No stderr output captured."}
        </pre>
      </ModalDialog>
    </div>
  );
}
