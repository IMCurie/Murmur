import { ChevronRight, Copy, FileJson, Plus, RefreshCw, Trash2, Wand2 } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";
import type { MCPImportPreviewDTO, MCPServerItem, SaveMCPServerInput } from "../../bridge/mygo";
import { useMCPStore } from "../../stores/mcpStore";
import { Button } from "../../ui/Button";
import { ModalDialog } from "../../ui/Dialog";
import { count } from "../../ui/format";
import { Menu, MenuGroupLabel, MenuPopup, MenuSeparator, menuItemClass } from "../../ui/Menu";
import { codeInputProps, dangerItemClass, Group, GroupRow, RowMenu, SettingsHeader, StatusText } from "../../ui/Settings";
import { Switch } from "../../ui/Switch";
import { formatJson, formFromServer, IMPORT_PLACEHOLDER, MCP_STATE, uniqueServerId, type McpFormState } from "./mcpForm";
import { McpServerDetail } from "./McpServerDetail";

type View = { kind: "list" } | { kind: "new"; initial?: McpFormState } | { kind: "edit"; id: string };

const targetOf = (item: MCPServerItem) => {
  const t = item.server.transport;
  return t.kind === "stdio" ? [t.command, ...(t.args ?? [])].filter(Boolean).join(" ") : (t.url ?? "");
};

export function McpTab() {
  const servers = useMCPStore((s) => s.servers);
  const loaded = useMCPStore((s) => s.loaded);
  const detectedImports = useMCPStore((s) => s.detectedImports);
  const deleteServer = useMCPStore((s) => s.deleteServer);
  const reconnectServer = useMCPStore((s) => s.reconnectServer);
  const setServerEnabled = useMCPStore((s) => s.setServerEnabled);
  const startOAuth = useMCPStore((s) => s.startOAuth);
  const previewImport = useMCPStore((s) => s.previewImport);
  const previewImportFile = useMCPStore((s) => s.previewImportFile);
  const [view, setView] = useState<View>({ kind: "list" });
  const [importOpen, setImportOpen] = useState(false);
  const [preview, setPreview] = useState<MCPImportPreviewDTO[] | null>(null);
  const takenIds = servers.map((s) => s.server.id);

  if (view.kind !== "list") {
    const item = view.kind === "edit" ? servers.find((s) => s.server.id === view.id) : undefined;
    return (
      <McpServerDetail
        key={view.kind === "edit" ? view.id : "new"}
        item={item}
        initial={view.kind === "new" ? view.initial : undefined}
        takenIds={takenIds}
        onDone={() => setView({ kind: "list" })}
      />
    );
  }

  const importFile = async (path: string) => {
    try {
      const items = await previewImportFile(path);
      if (items.length === 0) toast.info("No servers found in that file");
      else setPreview(items);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Couldn't read that file");
    }
  };

  const duplicate = (item: MCPServerItem) => {
    const form = formFromServer(item.server);
    setView({
      kind: "new",
      initial: { ...form, name: `${form.name} Copy`, id: uniqueServerId(`${form.id}-copy`, takenIds) },
    });
  };

  return (
    <div data-testid="settings-panel-mcp">
      <SettingsHeader
        title="MCP Servers"
        action={
          <Menu.Root>
            <Menu.Trigger
              data-testid="mcp-add-btn"
              className="focus-ring macos-no-drag inline-flex h-7 cursor-default items-center gap-1.5 rounded-[7px] bg-accent px-2.5 text-[12.5px] font-medium text-white shadow-[inset_0_1px_0_rgba(255,255,255,0.18),0_1px_2px_rgba(0,0,0,0.12)] hover:brightness-[1.06]"
            >
              <Plus className="h-3.5 w-3.5" />
              Add Server
            </Menu.Trigger>
            <MenuPopup align="end" className="min-w-[240px]">
              <Menu.Item data-testid="mcp-add-manual" className={menuItemClass} onClick={() => setView({ kind: "new" })}>
                <Wand2 className="h-4 w-4 text-fg-3" />
                Add Manually…
              </Menu.Item>
              <Menu.Item data-testid="mcp-add-json" className={menuItemClass} onClick={() => setImportOpen(true)}>
                <FileJson className="h-4 w-4 text-fg-3" />
                Import JSON…
              </Menu.Item>
              {detectedImports.length > 0 && (
                <Menu.Group>
                  <MenuSeparator />
                  <MenuGroupLabel>Found on This Mac</MenuGroupLabel>
                  {detectedImports.map((d) => (
                    <Menu.Item key={d.path} className={menuItemClass} onClick={() => void importFile(d.path)}>
                      <Copy className="h-4 w-4 text-fg-3" />
                      <span className="min-w-0 flex-1 truncate">From {d.source}</span>
                      <span className="tabular text-[11.5px] opacity-60">{d.serverCount}</span>
                    </Menu.Item>
                  ))}
                </Menu.Group>
              )}
            </MenuPopup>
          </Menu.Root>
        }
      />

      {loaded && servers.length === 0 ? (
        <div className="flex flex-col items-center gap-2 rounded-[10px] bg-raised px-6 py-8 text-center shadow-raised dark:bg-white/[0.04]">
          <div className="text-[13px] font-medium text-fg">No servers yet</div>
          <p className="max-w-[360px] text-[12.5px] text-fg-3">
            MCP servers give models tools: files, search, issue trackers and more. Add one by hand, or paste the JSON from a server's README.
          </p>
          <div className="mt-2 flex gap-2">
            <Button variant="secondary" size="sm" onClick={() => setImportOpen(true)}>
              Import JSON…
            </Button>
            <Button variant="primary" size="sm" onClick={() => setView({ kind: "new" })}>
              Add Manually…
            </Button>
          </div>
        </div>
      ) : (
        servers.length > 0 && (
          <Group>
            {servers.map((item) => {
              const id = item.server.id;
              const state = MCP_STATE[item.status.state] ?? MCP_STATE.disabled;
              const target = targetOf(item);
              return (
                <div key={id} className="flex items-center gap-1 pr-2 transition-colors has-[>button:hover]:bg-hover">
                  <button
                    type="button"
                    data-testid={`mcp-server-${id}`}
                    onClick={() => setView({ kind: "edit", id })}
                    className="min-w-0 flex-1 cursor-default text-left"
                  >
                    <GroupRow
                      title={item.server.name}
                      hint={[item.server.name, item.status.error || target].filter(Boolean).join("\n")}
                      tags={item.server.autoApprove && <span className="rounded-[4px] bg-hover px-1 text-[10.5px] font-medium text-fg-3">Auto</span>}
                      detail={
                        <>
                          <StatusText tone={state.tone}>
                            {item.status.state === "ready" ? count(item.toolCount, "tool", "tools") : state.label}
                          </StatusText>
                          {item.status.error ? (
                            <span className="text-danger"> · {item.status.error}</span>
                          ) : (
                            <span className="font-mono"> · {target}</span>
                          )}
                        </>
                      }
                    >
                      <ChevronRight className="h-4 w-4 text-fg-3" />
                    </GroupRow>
                  </button>
                  {item.status.state === "needs-auth" && (
                    <Button
                      variant="primary"
                      size="sm"
                      onClick={() => void startOAuth(id).catch((err) => toast.error(err instanceof Error ? err.message : "OAuth failed"))}
                    >
                      Sign In
                    </Button>
                  )}
                  <Switch
                    checked={item.server.enabled}
                    aria-label={`Enable ${item.server.name}`}
                    onCheckedChange={(v) => void setServerEnabled(id, v).catch((err) => toast.error(err instanceof Error ? err.message : String(err)))}
                  />
                  <RowMenu label={`More actions for ${item.server.name}`}>
                    <Menu.Item aria-label="Reconnect server" className={menuItemClass} onClick={() => void reconnectServer(id)}>
                      <RefreshCw className="h-4 w-4 text-fg-3" />
                      Reconnect
                    </Menu.Item>
                    <Menu.Item className={menuItemClass} onClick={() => duplicate(item)}>
                      <Copy className="h-4 w-4 text-fg-3" />
                      Duplicate…
                    </Menu.Item>
                    <MenuSeparator />
                    <Menu.Item aria-label="Delete server" className={dangerItemClass} onClick={() => void deleteServer(id)}>
                      <Trash2 className="h-4 w-4" />
                      Remove Server
                    </Menu.Item>
                  </RowMenu>
                </div>
              );
            })}
          </Group>
        )
      )}

      <ImportJsonDialog
        open={importOpen}
        onClose={() => setImportOpen(false)}
        onPreview={async (json) => {
          const items = await previewImport(json);
          setImportOpen(false);
          setPreview(items);
        }}
      />
      <ImportPreviewDialog preview={preview} onClose={() => setPreview(null)} />
    </div>
  );
}

function ImportJsonDialog({
  open,
  onClose,
  onPreview,
}: {
  open: boolean;
  onClose: () => void;
  onPreview: (json: string) => Promise<void>;
}) {
  const [json, setJson] = useState("");
  const [error, setError] = useState<string | null>(null);

  const review = async () => {
    setError(null);
    try {
      await onPreview(json);
      setJson("");
    } catch (err) {
      setError(err instanceof Error ? err.message : "Invalid JSON");
    }
  };

  return (
    <ModalDialog open={open} onOpenChange={(o) => !o && onClose()} title="Import MCP Servers" className="w-[min(94vw,600px)]">
      <div className="space-y-3">
        <p className="text-[12.5px] text-fg-3">
          Paste the <code className="font-mono text-[12px]">mcpServers</code> block from a server's README, Claude Desktop, Cursor or VS Code.
        </p>
        <textarea
          data-testid="mcp-import-json-input"
          aria-label="mcpServers JSON"
          {...codeInputProps}
          value={json}
          onChange={(e) => {
            setJson(e.target.value);
            setError(null);
          }}
          onPaste={(e) => {
            // Pasted JSON is often minified; lay it out so it can be checked.
            const text = e.clipboardData.getData("text");
            const pretty = !json.trim() && formatJson(text);
            if (pretty) {
              e.preventDefault();
              setJson(pretty);
            }
          }}
          rows={14}
          wrap="off"
          placeholder={IMPORT_PLACEHOLDER}
          className="field block w-full resize-y rounded-[8px] p-3 font-mono text-[12px] leading-[1.55] text-fg placeholder:text-fg-4"
        />
        {error && <div className="font-mono text-[12px] text-danger wrap-anywhere">{error}</div>}
        <div className="flex items-center gap-2">
          <Button
            variant="ghost"
            size="sm"
            disabled={!json.trim()}
            onClick={() => {
              const pretty = formatJson(json);
              if (pretty) setJson(pretty);
              else setError("That isn't valid JSON yet.");
            }}
          >
            Format
          </Button>
          <div className="ml-auto flex gap-2">
            <Button variant="ghost" size="sm" onClick={onClose}>
              Cancel
            </Button>
            <Button data-testid="mcp-preview-import-btn" variant="primary" size="sm" disabled={!json.trim()} onClick={() => void review()}>
              Review
            </Button>
          </div>
        </div>
      </div>
    </ModalDialog>
  );
}

function ImportPreviewDialog({ preview, onClose }: { preview: MCPImportPreviewDTO[] | null; onClose: () => void }) {
  const importSelected = useMCPStore((s) => s.importSelected);
  const [selected, setSelected] = useState<Set<string> | null>(null);
  const chosenIds = selected ?? new Set((preview ?? []).map((p) => p.server.id));

  const confirm = async () => {
    if (!preview) return;
    const chosen: SaveMCPServerInput[] = preview
      .filter((p) => chosenIds.has(p.server.id))
      .map((p) => ({ id: p.server.id, name: p.server.name, enabled: true, autoApprove: false, transport: p.server.transport }));
    if (chosen.length === 0) return;
    try {
      await importSelected(chosen);
      toast.success(`Imported ${count(chosen.length, "MCP server", "MCP servers")}`);
      setSelected(null);
      onClose();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Import failed");
    }
  };

  return (
    <ModalDialog
      open={Boolean(preview)}
      onOpenChange={(o) => {
        if (!o) {
          setSelected(null);
          onClose();
        }
      }}
      title="Review Servers"
      className="w-[min(94vw,640px)]"
    >
      {preview && (
        <div data-testid="mcp-import-preview-table" className="space-y-3">
          <div className="max-h-80 divide-y divide-[var(--border-subtle)] overflow-auto rounded-[8px] border border-line">
            {preview.map((row) => {
              const t = row.server.transport;
              const target = t.kind === "stdio" ? [t.command, ...(t.args ?? [])].join(" ") : t.url;
              return (
                <label key={row.server.id} className="flex cursor-default items-start gap-2.5 px-3 py-2.5">
                  <input
                    type="checkbox"
                    className="mt-0.5"
                    aria-label={`Import ${row.server.name}`}
                    checked={chosenIds.has(row.server.id)}
                    onChange={(e) => {
                      const next = new Set(chosenIds);
                      if (e.target.checked) next.add(row.server.id);
                      else next.delete(row.server.id);
                      setSelected(next);
                    }}
                  />
                  <div className="min-w-0 flex-1">
                    <div className="flex items-center gap-1.5">
                      <span className="text-[13px] font-medium text-fg">{row.server.name}</span>
                      <span className="rounded-[4px] bg-hover px-1 font-mono text-[10.5px] text-fg-3">{t.kind}</span>
                    </div>
                    <div className="font-mono text-[11.5px] text-fg-2 wrap-anywhere">{target}</div>
                    {row.envKeys && row.envKeys.length > 0 && (
                      <div className="mt-0.5 font-mono text-[11px] text-fg-3">env: {row.envKeys.join(", ")}</div>
                    )}
                    {row.warnings?.map((w) => (
                      <div key={w} className="mt-0.5 text-[11.5px] text-warning">
                        {w}
                      </div>
                    ))}
                  </div>
                </label>
              );
            })}
          </div>
          <div className="flex justify-end gap-2">
            <Button variant="ghost" size="sm" onClick={onClose}>
              Cancel
            </Button>
            <Button data-testid="mcp-confirm-import-btn" variant="primary" size="sm" disabled={chosenIds.size === 0} onClick={() => void confirm()}>
              Import {chosenIds.size}
            </Button>
          </div>
        </div>
      )}
    </ModalDialog>
  );
}
