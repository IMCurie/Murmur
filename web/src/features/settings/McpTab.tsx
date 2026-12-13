import { ChevronRight, FileJson, Globe, Plus, RefreshCw, Terminal, Trash2 } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";
import type { MCPImportPreviewDTO, SaveMCPServerInput, ServerState } from "../../bridge/mygo";
import { useMCPStore } from "../../stores/mcpStore";
import { Badge } from "../../ui/Badge";
import { Button } from "../../ui/Button";
import { cn } from "../../ui/cn";
import { ModalDialog } from "../../ui/Dialog";
import { Menu, MenuSeparator, menuItemClass } from "../../ui/Menu";
import {
  dangerItemClass,
  formInputClass,
  formLabelClass,
  Group,
  GroupBody,
  GroupRow,
  IconTile,
  RowMenu,
  rowSelectClass,
  SettingsHeader,
  StatusText,
} from "../../ui/Settings";

const STATE: Record<ServerState, { tone: "success" | "accent" | "warning" | "danger" | "neutral"; label: string }> = {
  ready: { tone: "success", label: "Connected" },
  connecting: { tone: "accent", label: "Connecting…" },
  "needs-auth": { tone: "warning", label: "Needs sign-in" },
  failed: { tone: "danger", label: "Failed" },
  disabled: { tone: "neutral", label: "Off" },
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
  const [expanded, setExpanded] = useState<Set<string>>(new Set());

  const toggleTools = (id: string) =>
    setExpanded((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });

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
    <div data-testid="settings-panel-mcp">
      <SettingsHeader
        title="MCP Servers"
        description="Local stdio and remote Streamable HTTP servers that give the model tools. Review every import before it runs, and choose which tools ask first."
      />

      {detectedImports.length > 0 && (
        <Group title="Found on This Mac">
          {detectedImports.map((det) => (
            <GroupRow
              key={det.path}
              icon={<FileJson className="h-4 w-4 shrink-0 text-fg-3" />}
              title={det.source}
              tags={<Badge tone="neutral">{det.serverCount} servers</Badge>}
              detail={<span className="font-mono">{det.path}</span>}
            >
              <Button variant="secondary" size="sm" onClick={() => void handlePreviewFile(det.path)}>
                Preview Import
              </Button>
            </GroupRow>
          ))}
        </Group>
      )}

      <Group title="Servers">
        {servers.length === 0 && (
          <div className="px-4 py-7 text-center text-[12.5px] text-fg-3">No servers yet. Import a config or add one below.</div>
        )}
        {servers.map((item) => {
          const id = item.server.id;
          const state = STATE[item.status.state] ?? STATE.disabled;
          const transport = item.server.transport;
          const target =
            transport.kind === "stdio" ? `${transport.command ?? ""} ${(transport.args ?? []).join(" ")}`.trim() : transport.url;
          const open = expanded.has(id);
          return (
            <div key={id} data-testid={`mcp-server-${id}`}>
              <GroupRow
                icon={
                  <IconTile color={transport.kind === "stdio" ? "#3a3936" : "#3b82f6"}>
                    {transport.kind === "stdio" ? <Terminal /> : <Globe />}
                  </IconTile>
                }
                title={item.server.name}
                detail={
                  <>
                    <StatusText tone={state.tone}>{state.label}</StatusText>
                    {item.status.error ? (
                      <span className="text-danger"> · {item.status.error}</span>
                    ) : (
                      <span className="font-mono"> · {target}</span>
                    )}
                  </>
                }
              >
                {item.status.state === "needs-auth" && (
                  <Button
                    variant="primary"
                    size="sm"
                    onClick={() => {
                      void startOAuth(id)
                        .then(() => toast.info("Opened sign-in in your browser."))
                        .catch((err) => toast.error(err instanceof Error ? err.message : "OAuth failed"));
                    }}
                  >
                    Sign In
                  </Button>
                )}
                {item.tools.length > 0 && (
                  <Button
                    variant="ghost"
                    size="sm"
                    aria-expanded={open}
                    onClick={() => toggleTools(id)}
                    className="tabular text-fg-2"
                  >
                    {item.tools.length} tools
                    <ChevronRight
                      className={cn("h-3.5 w-3.5 transition-transform duration-150 ease-[var(--ease-out)]", open && "rotate-90")}
                    />
                  </Button>
                )}
                <RowMenu label={`More actions for ${item.server.name}`}>
                  <Menu.Item className={menuItemClass} onClick={() => void handleShowLogs(id)}>
                    <Terminal className="h-4 w-4 text-fg-3" />
                    Show Logs
                  </Menu.Item>
                  <Menu.Item aria-label="Reconnect server" className={menuItemClass} onClick={() => void reconnectServer(id)}>
                    <RefreshCw className="h-4 w-4 text-fg-3" />
                    Reconnect
                  </Menu.Item>
                  <MenuSeparator />
                  <Menu.Item aria-label="Delete server" className={dangerItemClass} onClick={() => void deleteServer(id)}>
                    <Trash2 className="h-4 w-4" />
                    Remove Server
                  </Menu.Item>
                </RowMenu>
              </GroupRow>

              {open &&
                item.tools.map((tool) => (
                  <div
                    key={tool.qualifiedName}
                    className="flex min-h-[36px] items-center gap-3 py-1 pl-[52px] pr-3.5 shadow-[inset_0_0.5px_0_var(--border-subtle)]"
                  >
                    <span className="min-w-0 flex-1 truncate font-mono text-[12px] text-fg-2">{tool.name}</span>
                    <select
                      aria-label={`Policy for ${tool.name}`}
                      value={policyMap.get(tool.qualifiedName) ?? "ask"}
                      onChange={(e) => void setToolPolicy(tool.qualifiedName, e.target.value as "ask" | "auto")}
                      className={rowSelectClass}
                    >
                      <option value="ask">Ask every time</option>
                      <option value="auto">Always allow</option>
                    </select>
                  </div>
                ))}
            </div>
          );
        })}
      </Group>

      <Group title="Import JSON" footer="Paste an mcpServers block from Claude Desktop or Cursor. Nothing runs until you confirm the preview.">
        <GroupBody>
          <textarea
            data-testid="mcp-import-json-input"
            aria-label="mcpServers JSON"
            value={importJson}
            onChange={(e) => setImportJson(e.target.value)}
            rows={4}
            placeholder='{"mcpServers": {"filesystem": {"command": "npx", "args": ["-y", "@modelcontextprotocol/server-filesystem", "/tmp"]}}}'
            className="field block w-full resize-y rounded-[8px] p-2.5 font-mono text-[12px] text-fg"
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
        </GroupBody>
      </Group>

      <Group title="Add a Server">
        <GroupBody>
          <div className="grid grid-cols-2 gap-3">
            <label className={formLabelClass}>
              <span>Name</span>
              <input
                type="text"
                value={serverName}
                onChange={(e) => setServerName(e.target.value)}
                placeholder="Filesystem"
                className={formInputClass}
              />
            </label>
            <label className={formLabelClass}>
              <span>Transport</span>
              <select
                value={transportKind}
                onChange={(e) => setTransportKind(e.target.value as "stdio" | "http")}
                className={formInputClass}
              >
                <option value="stdio">Local command (stdio)</option>
                <option value="http">Remote (Streamable HTTP)</option>
              </select>
            </label>
            {transportKind === "stdio" ? (
              <>
                <label className={formLabelClass}>
                  <span>Command</span>
                  <input
                    type="text"
                    value={command}
                    onChange={(e) => setCommand(e.target.value)}
                    placeholder="npx"
                    className={cn(formInputClass, "font-mono")}
                  />
                </label>
                <label className={formLabelClass}>
                  <span>Arguments</span>
                  <input
                    type="text"
                    value={argsText}
                    onChange={(e) => setArgsText(e.target.value)}
                    placeholder="-y @modelcontextprotocol/server-filesystem /tmp"
                    className={cn(formInputClass, "font-mono")}
                  />
                </label>
              </>
            ) : (
              <>
                <label className={formLabelClass}>
                  <span>Endpoint URL</span>
                  <input
                    type="text"
                    value={httpURL}
                    onChange={(e) => setHttpURL(e.target.value)}
                    placeholder="https://mcp.example.com/mcp"
                    className={cn(formInputClass, "font-mono")}
                  />
                </label>
                <label className={formLabelClass}>
                  <span>Authentication</span>
                  <select
                    value={httpAuthKind}
                    onChange={(e) => setHttpAuthKind(e.target.value as "none" | "oauth" | "headers")}
                    className={formInputClass}
                  >
                    <option value="none">None</option>
                    <option value="oauth">OAuth 2.1</option>
                    <option value="headers">Custom headers</option>
                  </select>
                </label>
              </>
            )}
          </div>
          <div className="flex justify-end">
            <Button variant="primary" size="sm" onClick={() => void handleAddServer()}>
              <Plus className="h-3.5 w-3.5" />
              Add Server
            </Button>
          </div>
        </GroupBody>
      </Group>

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
            <div className="max-h-72 overflow-auto rounded-[8px] border border-line">
              <table className="w-full border-collapse text-left text-[12.5px]">
                <thead className="bg-elevated text-[11.5px] text-fg-2">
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
                        <td className="p-2 font-medium text-fg">{row.server.name}</td>
                        <td className="p-2 font-mono text-[11.5px] text-fg">
                          {row.command || row.url || row.server.transport.command || row.server.transport.url}
                        </td>
                        <td className="p-2 font-mono text-[11.5px] text-fg-2">
                          {(row.args ?? row.server.transport.args ?? []).join(" ")}
                          {row.envKeys && row.envKeys.length > 0 && (
                            <div className="mt-0.5 text-[10px] text-warning">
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
        <pre className="max-h-80 overflow-auto rounded-[8px] bg-black/5 p-3 font-mono text-[11.5px] text-fg dark:bg-black/40">
          {(logModalServerId ? logsByServer[logModalServerId] : [])?.join("\n") || "No stderr output captured."}
        </pre>
      </ModalDialog>
    </div>
  );
}
