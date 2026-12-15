import { RefreshCw, Trash2 } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";
import type { MCPImportPreviewDTO, SaveMCPServerInput, ServerState } from "../../bridge/mygo";
import { useMCPStore } from "../../stores/mcpStore";
import { Button } from "../../ui/Button";
import { count } from "../../ui/format";
import { ModalDialog } from "../../ui/Dialog";
import { Menu, MenuSeparator, menuItemClass } from "../../ui/Menu";
import { codeInputProps, dangerItemClass, Group, GroupBody, GroupRow, RowMenu, SettingsHeader, StatusText } from "../../ui/Settings";

const STATE: Record<ServerState, { tone: "success" | "accent" | "warning" | "danger" | "neutral"; label: string }> = {
  ready: { tone: "success", label: "Connected" },
  connecting: { tone: "accent", label: "Connecting…" },
  "needs-auth": { tone: "warning", label: "Needs sign-in" },
  failed: { tone: "danger", label: "Failed" },
  disabled: { tone: "neutral", label: "Off" },
};

export function McpTab() {
  const { servers, deleteServer, reconnectServer, startOAuth, previewImport, importSelected, loaded } = useMCPStore();

  const [importJson, setImportJson] = useState("");
  const [importPreview, setImportPreview] = useState<MCPImportPreviewDTO[] | null>(null);
  const [selectedImportIds, setSelectedImportIds] = useState<Set<string>>(new Set());

  const handlePreviewJson = async () => {
    if (!importJson.trim()) return;
    try {
      const items = await previewImport(importJson);
      setImportPreview(items);
      setSelectedImportIds(new Set(items.map((item) => item.server.id)));
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Invalid mcpServers JSON");
    }
  };

  const handleConfirmImport = async () => {
    if (!importPreview) return;
    const chosen: SaveMCPServerInput[] = importPreview
      .filter((item) => selectedImportIds.has(item.server.id))
      .map((item) => ({ id: item.server.id, name: item.server.name, enabled: true, transport: item.server.transport }));
    if (chosen.length === 0) return;
    try {
      await importSelected(chosen);
      toast.success(`Imported ${count(chosen.length, "MCP server", "MCP servers")}`);
      setImportPreview(null);
      setImportJson("");
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Import failed");
    }
  };

  return (
    <div data-testid="settings-panel-mcp">
      <SettingsHeader title="MCP Servers" />

      {loaded && servers.length > 0 && (
        <Group title="Servers">
          {servers.map((item) => {
            const id = item.server.id;
            const state = STATE[item.status.state] ?? STATE.disabled;
            const transport = item.server.transport;
            const target =
              transport.kind === "stdio" ? `${transport.command ?? ""} ${(transport.args ?? []).join(" ")}`.trim() : transport.url;
            return (
              <GroupRow
                key={id}
                data-testid={`mcp-server-${id}`}
                title={item.server.name}
                hint={[item.server.name, item.status.error || target].filter(Boolean).join("\n")}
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
                      void startOAuth(id).catch((err) => toast.error(err instanceof Error ? err.message : "OAuth failed"));
                    }}
                  >
                    Sign In
                  </Button>
                )}
                <RowMenu label={`More actions for ${item.server.name}`}>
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
            );
          })}
        </Group>
      )}

      <Group title="Add Servers">
        <GroupBody>
          <textarea
            data-testid="mcp-import-json-input"
            aria-label="mcpServers JSON"
            {...codeInputProps}
            value={importJson}
            onChange={(e) => setImportJson(e.target.value)}
            rows={4}
            placeholder='{"mcpServers": {"filesystem": {"command": "npx", "args": ["-y", "@modelcontextprotocol/server-filesystem", "/tmp"]}}}'
            className="field block w-full resize-y rounded-[8px] p-2.5 font-mono text-[12px] text-fg"
          />
          <div className="flex justify-end">
            <Button
              variant="primary"
              size="sm"
              data-testid="mcp-preview-import-btn"
              disabled={!importJson.trim()}
              onClick={() => void handlePreviewJson()}
            >
              Review
            </Button>
          </div>
        </GroupBody>
      </Group>

      <ModalDialog
        open={Boolean(importPreview)}
        onOpenChange={(open) => {
          if (!open) setImportPreview(null);
        }}
        title="Import MCP Servers"
        className="w-[min(94vw,680px)]"
      >
        {importPreview && (
          <div data-testid="mcp-import-preview-table" className="space-y-3">
            <div className="max-h-72 overflow-auto rounded-[8px] border border-line">
              <table className="w-full border-collapse text-left text-[12.5px]">
                <tbody className="divide-y divide-[var(--border-subtle)]">
                  {importPreview.map((row) => (
                    <tr key={row.server.id}>
                      <td className="w-8 p-2">
                        <input
                          type="checkbox"
                          aria-label={`Import ${row.server.name}`}
                          checked={selectedImportIds.has(row.server.id)}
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
                        {row.command || row.url || row.server.transport.command || row.server.transport.url}{" "}
                        <span className="text-fg-2">{(row.args ?? row.server.transport.args ?? []).join(" ")}</span>
                        {row.envKeys && row.envKeys.length > 0 && (
                          <div className="mt-0.5 text-[10px] text-warning">env: {row.envKeys.join(", ")}</div>
                        )}
                      </td>
                    </tr>
                  ))}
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
                Import ({selectedImportIds.size})
              </Button>
            </div>
          </div>
        )}
      </ModalDialog>
    </div>
  );
}
