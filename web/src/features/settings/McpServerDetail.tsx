import { CheckCircle2, ChevronRight, Copy, FolderOpen, Trash2, XCircle } from "lucide-react";
import { useEffect, useState } from "react";
import { toast } from "sonner";
import { api } from "../../bridge/client";
import type { MCPServerItem, ProbeResult } from "../../bridge/mygo";
import { useMCPStore } from "../../stores/mcpStore";
import { Button } from "../../ui/Button";
import { cn } from "../../ui/cn";
import { Segmented } from "../../ui/Controls";
import { count } from "../../ui/format";
import { KeyValueEditor } from "../../ui/KeyValueEditor";
import { Menu } from "../../ui/Menu";
import {
  codeInputProps,
  dangerItemClass,
  Field,
  formInputClass,
  Group,
  GroupBody,
  GroupRow,
  RowMenu,
  rowSelectClass,
  SettingsHeader,
  StatusText,
} from "../../ui/Settings";
import { Switch } from "../../ui/Switch";
import {
  emptyForm,
  formFromServer,
  MCP_STATE,
  formProblem,
  inputFromForm,
  slugifyId,
  splitCommandLine,
  uniqueServerId,
  type McpAuth,
  type McpFormState,
  type McpKind,
} from "./mcpForm";

type TestState = { state: "idle" } | { state: "testing" } | { state: "done"; result: ProbeResult } | { state: "error"; message: string };

export function McpServerDetail({
  item,
  initial,
  takenIds,
  onDone,
}: {
  /** The saved server being edited; absent when adding. */
  item?: MCPServerItem;
  /** Prefill for a new server (e.g. Duplicate). */
  initial?: McpFormState;
  takenIds: string[];
  onDone: () => void;
}) {
  const saveServer = useMCPStore((s) => s.saveServer);
  const deleteServer = useMCPStore((s) => s.deleteServer);
  const setServerEnabled = useMCPStore((s) => s.setServerEnabled);
  const testServer = useMCPStore((s) => s.testServer);
  const startOAuth = useMCPStore((s) => s.startOAuth);
  const isNew = !item;

  const [form, setForm] = useState<McpFormState>(() => (item ? formFromServer(item.server) : (initial ?? emptyForm())));
  const [idTouched, setIdTouched] = useState(!isNew || Boolean(initial));
  const [saving, setSaving] = useState(false);
  const [test, setTest] = useState<TestState>({ state: "idle" });
  const [showErrors, setShowErrors] = useState(false);

  const patch = (p: Partial<McpFormState>) => {
    setForm((f) => ({ ...f, ...p }));
    setTest({ state: "idle" });
  };
  const problem = formProblem(form, takenIds, isNew);

  const setName = (name: string) =>
    patch(idTouched ? { name } : { name, id: uniqueServerId(slugifyId(name), takenIds) });

  /** Pasting "npx -y @scope/server ~/dir" into Command fills Arguments too. */
  const settleCommand = () => {
    const words = splitCommandLine(form.command);
    if (words.length > 1 && !form.args.trim()) patch({ command: words[0]!, args: words.slice(1).join("\n") });
  };

  const handleSave = async () => {
    if (problem) {
      setShowErrors(true);
      return;
    }
    setSaving(true);
    try {
      await saveServer(inputFromForm(form));
      toast.success(isNew ? `Added ${form.name.trim()}` : `Saved ${form.name.trim()}`);
      onDone();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Failed to save server");
    } finally {
      setSaving(false);
    }
  };

  const handleTest = async () => {
    if (problem) {
      setShowErrors(true);
      return;
    }
    setTest({ state: "testing" });
    try {
      setTest({ state: "done", result: await testServer(inputFromForm(form)) });
    } catch (err) {
      setTest({ state: "error", message: err instanceof Error ? err.message : String(err) });
    }
  };

  const pickCwd = async () => {
    try {
      const dir = await api.skills.pickFolder();
      if (dir) patch({ cwd: dir });
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Couldn't open the folder picker");
    }
  };

  const state = item ? (MCP_STATE[item.status.state] ?? MCP_STATE.disabled) : null;

  return (
    <div data-testid="settings-panel-mcp">
      <SettingsHeader
        onBack={onDone}
        backLabel="MCP Servers"
        title={isNew ? "Add MCP Server" : item.server.name}
        action={
          item && (
            <>
              <Switch
                checked={item.server.enabled}
                aria-label={`Enable ${item.server.name}`}
                onCheckedChange={(v) => void setServerEnabled(item.server.id, v).catch((err) => toast.error(String(err)))}
              />
              <RowMenu label={`More actions for ${item.server.name}`}>
                <Menu.Item
                  className={dangerItemClass}
                  onClick={() =>
                    void deleteServer(item.server.id)
                      .then(onDone)
                      .catch((err) => toast.error(err instanceof Error ? err.message : "Delete failed"))
                  }
                >
                  <Trash2 className="h-4 w-4" />
                  Remove Server
                </Menu.Item>
              </RowMenu>
            </>
          )
        }
      />

      {item && state && (
        <div className="-mt-3 mb-5 flex items-center gap-2 text-[12px] text-fg-3">
          <StatusText tone={state.tone}>{state.label}</StatusText>
          {item.status.state === "ready" && <span>· {count(item.toolCount, "tool", "tools")}</span>}
          {item.status.error && <span className="min-w-0 truncate font-mono text-danger" title={item.status.error}>· {item.status.error}</span>}
          {item.status.state === "needs-auth" && (
            <Button
              variant="primary"
              size="xs"
              className="ml-auto"
              onClick={() => void startOAuth(item.server.id).catch((err) => toast.error(err instanceof Error ? err.message : "Sign-in failed"))}
            >
              Sign In
            </Button>
          )}
        </div>
      )}

      <Group title="Connection">
        <GroupBody className="space-y-4">
          <Field label="Type" group>
            <Segmented<McpKind>
              aria-label="Type"
              value={form.kind}
              onChange={(kind) => patch({ kind, auth: kind === "sse" && form.auth === "oauth" ? "none" : form.auth })}
              options={[
                { value: "stdio", label: "Local (stdio)" },
                { value: "http", label: "Streamable HTTP" },
                { value: "sse", label: "SSE" },
              ]}
            />
          </Field>

          <div className="grid grid-cols-2 gap-3">
            <Field label="Name" hint="How the server appears in Murmur.">
              <input
                data-testid="mcp-name-input"
                value={form.name}
                onChange={(e) => setName(e.target.value)}
                placeholder={form.kind === "stdio" ? "Filesystem" : "Tavily"}
                className={formInputClass}
                autoFocus={isNew && !initial}
              />
            </Field>
            <Field label="ID" hint={isNew ? "Prefixes tool names the model sees. Must be unique." : "Can't be changed after saving."}>
              <input
                data-testid="mcp-id-input"
                value={form.id}
                disabled={!isNew}
                onChange={(e) => {
                  setIdTouched(true);
                  patch({ id: e.target.value });
                }}
                placeholder="tavily"
                {...codeInputProps}
                className={cn(formInputClass, "font-mono disabled:opacity-60")}
              />
            </Field>
          </div>

          {form.kind === "stdio" ? (
            <>
              <Field label="Command" hint="Paste a whole command line and it's split into arguments.">
                <input
                  data-testid="mcp-command-input"
                  value={form.command}
                  onChange={(e) => patch({ command: e.target.value })}
                  onBlur={settleCommand}
                  onPaste={() => requestAnimationFrame(settleCommand)}
                  placeholder="npx"
                  {...codeInputProps}
                  className={cn(formInputClass, "font-mono")}
                />
              </Field>
              <Field label="Arguments" hint="One per line, so arguments with spaces need no quoting.">
                <textarea
                  data-testid="mcp-args-input"
                  value={form.args}
                  onChange={(e) => patch({ args: e.target.value })}
                  rows={Math.min(8, Math.max(3, form.args.split("\n").length + 1))}
                  placeholder={"-y\n@modelcontextprotocol/server-filesystem\n~/Desktop"}
                  {...codeInputProps}
                  className="field block w-full resize-y rounded-[8px] px-2.5 py-2 font-mono text-[12px] leading-[1.6] text-fg"
                />
              </Field>
              <Field label="Working Directory" hint="Optional. Relative paths in arguments resolve from here.">
                <div className="flex gap-1.5">
                  <input
                    value={form.cwd}
                    onChange={(e) => patch({ cwd: e.target.value })}
                    placeholder="~/code/my-server"
                    {...codeInputProps}
                    className={cn(formInputClass, "font-mono")}
                  />
                  <Button variant="secondary" size="md" onClick={() => void pickCwd()}>
                    <FolderOpen className="h-3.5 w-3.5" />
                    Choose…
                  </Button>
                </div>
              </Field>
            </>
          ) : (
            <>
              <Field label="URL">
                <input
                  data-testid="mcp-url-input"
                  value={form.url}
                  onChange={(e) => patch({ url: e.target.value })}
                  placeholder={form.kind === "sse" ? "https://mcp.example.com/sse" : "https://mcp.example.com/mcp"}
                  {...codeInputProps}
                  className={cn(formInputClass, "font-mono")}
                />
              </Field>
              <Field label="Authentication" group>
                <Segmented<McpAuth>
                  aria-label="Authentication"
                  value={form.auth}
                  onChange={(auth) =>
                    patch({ auth, headers: auth === "headers" && form.headers.length === 0 ? [{ key: "Authorization", value: "" }] : form.headers })
                  }
                  options={[
                    { value: "none", label: "None" },
                    { value: "headers", label: "Headers" },
                    ...(form.kind === "http" ? [{ value: "oauth" as const, label: "OAuth" }] : []),
                  ]}
                />
              </Field>
              {form.auth === "headers" && (
                <KeyValueEditor
                  data-testid="mcp-headers-editor"
                  rows={form.headers}
                  onChange={(headers) => patch({ headers })}
                  keyPlaceholder="Header"
                  valuePlaceholder="Bearer …"
                  addLabel="Add Header"
                />
              )}
              {form.auth === "oauth" && (
                <p className="text-[12px] text-fg-3">After saving, Murmur opens your browser to sign in. Tokens are kept in your Keychain.</p>
              )}
            </>
          )}
        </GroupBody>
      </Group>

      {form.kind === "stdio" && (
        <Group title="Environment Variables">
          <GroupBody>
            <KeyValueEditor
              data-testid="mcp-env-editor"
              rows={form.env}
              onChange={(env) => patch({ env })}
              keyPlaceholder="NAME"
              valuePlaceholder="value"
              addLabel="Add Variable"
            />
          </GroupBody>
        </Group>
      )}

      <Group title="Permissions">
        <GroupRow
          title="Run tools without asking"
          detail="Every tool from this server runs without approval, unless set otherwise below."
        >
          <Switch checked={form.autoApprove} aria-label="Run tools without asking" onCheckedChange={(autoApprove) => patch({ autoApprove })} />
        </GroupRow>
      </Group>

      <div className="mb-6 space-y-3">
        <div className="flex items-center gap-2">
          <Button data-testid="mcp-test-btn" variant="secondary" size="sm" disabled={test.state === "testing"} onClick={() => void handleTest()}>
            {test.state === "testing" ? "Connecting…" : "Test Connection"}
          </Button>
          {showErrors && problem ? <span className="min-w-0 truncate text-[12px] text-danger">{problem}</span> : <TestSummary test={test} />}
          <div className="ml-auto flex gap-2">
            <Button variant="ghost" size="sm" onClick={onDone}>
              Cancel
            </Button>
            <Button data-testid="mcp-save-btn" variant="primary" size="sm" disabled={saving} onClick={() => void handleSave()}>
              {saving ? "Saving…" : isNew ? "Add Server" : "Save"}
            </Button>
          </div>
        </div>
        {(test.state === "done" || test.state === "error") && <TestDetail test={test} />}
      </div>

      {item && item.tools.length > 0 && <ToolsGroup item={item} autoApprove={item.server.autoApprove} />}
      {item && item.server.transport.kind === "stdio" && <LogsGroup id={item.server.id} />}
    </div>
  );
}

function TestSummary({ test }: { test: TestState }) {
  if (test.state === "done" && !test.result.error)
    return (
      <span className="flex items-center gap-1 text-[12px] font-medium text-success">
        <CheckCircle2 className="h-3.5 w-3.5" />
        Connected · {count(test.result.tools.length, "tool", "tools")}
      </span>
    );
  if (test.state === "done" && test.result.needsAuth)
    return <span className="text-[12px] font-medium text-warning">Needs sign-in. Save, then choose Sign In.</span>;
  if (test.state === "done" || test.state === "error")
    return (
      <span className="flex items-center gap-1 text-[12px] font-medium text-danger">
        <XCircle className="h-3.5 w-3.5" />
        Couldn't connect
      </span>
    );
  return null;
}

function TestDetail({ test }: { test: Extract<TestState, { state: "done" } | { state: "error" }> }) {
  const error = test.state === "error" ? test.message : test.result.error;
  const logs = test.state === "done" ? (test.result.logs ?? []) : [];
  const tools = test.state === "done" ? test.result.tools : [];
  return (
    <div data-testid="mcp-test-result" className="overflow-hidden rounded-[10px] bg-raised shadow-raised dark:bg-white/[0.04]">
      {error && !(test.state === "done" && test.result.needsAuth) && (
        <pre className="max-h-40 overflow-auto whitespace-pre-wrap px-3.5 py-2.5 font-mono text-[11.5px] text-danger wrap-anywhere">{error}</pre>
      )}
      {tools.length > 0 && (
        <div className="max-h-56 divide-y divide-[var(--border-subtle)] overflow-auto">
          {tools.map((t) => (
            <div key={t.name} className="px-3.5 py-1.5">
              <div className="font-mono text-[12px] font-medium text-fg">{t.name}</div>
              {t.description && <div className="line-clamp-2 text-[11.5px] text-fg-3">{t.description}</div>}
            </div>
          ))}
        </div>
      )}
      {error && logs.length > 0 && (
        <pre className="max-h-40 overflow-auto border-t border-line px-3.5 py-2.5 font-mono text-[11px] text-fg-2">{logs.join("\n")}</pre>
      )}
    </div>
  );
}

function ToolsGroup({ item, autoApprove }: { item: MCPServerItem; autoApprove: boolean }) {
  const toolPolicies = useMCPStore((s) => s.toolPolicies);
  const setToolPolicy = useMCPStore((s) => s.setToolPolicy);
  const [open, setOpen] = useState(item.tools.length <= 8);
  const policy = new Map(toolPolicies.map((p) => [p.tool, p.mode]));
  return (
    <Group
      title={count(item.tools.length, "Tool", "Tools")}
      action={
        <button type="button" onClick={() => setOpen((v) => !v)} className="flex cursor-default items-center gap-0.5 text-[12px] text-fg-3 hover:text-fg">
          {open ? "Hide" : "Show"}
          <ChevronRight className={cn("h-3.5 w-3.5 transition-transform", open && "rotate-90")} />
        </button>
      }
    >
      {open ? (
        item.tools.map((tool) => (
          <GroupRow key={tool.qualifiedName} title={<span className="font-mono text-[12px]">{tool.name}</span>} detail={tool.description} hint={tool.description}>
            <select
              aria-label={`Policy for ${tool.name}`}
              value={policy.get(tool.qualifiedName) ?? (autoApprove ? "auto" : "ask")}
              onChange={(e) => void setToolPolicy(tool.qualifiedName, e.target.value as "ask" | "auto")}
              className={rowSelectClass}
            >
              <option value="ask">Ask</option>
              <option value="auto">Always allow</option>
            </select>
          </GroupRow>
        ))
      ) : (
        <div className="px-3.5 py-2.5 font-mono text-[11.5px] text-fg-3 wrap-anywhere">{item.tools.map((t) => t.name).join(" · ")}</div>
      )}
    </Group>
  );
}

function LogsGroup({ id }: { id: string }) {
  const fetchLogs = useMCPStore((s) => s.fetchLogs);
  const logs = useMCPStore((s) => s.logsByServer[id]);
  const [open, setOpen] = useState(false);
  useEffect(() => {
    if (open) void fetchLogs(id);
  }, [open, id, fetchLogs]);
  return (
    <Group
      title="Logs"
      action={
        <div className="flex items-center gap-2">
          {open && logs && logs.length > 0 && (
            <button
              type="button"
              aria-label="Copy logs"
              onClick={() => void navigator.clipboard.writeText(logs.join("\n")).then(() => toast.success("Copied logs"))}
              className="cursor-default text-fg-3 hover:text-fg"
            >
              <Copy className="h-3.5 w-3.5" />
            </button>
          )}
          <button type="button" onClick={() => setOpen((v) => !v)} className="flex cursor-default items-center gap-0.5 text-[12px] text-fg-3 hover:text-fg">
            {open ? "Hide" : "Show"}
            <ChevronRight className={cn("h-3.5 w-3.5 transition-transform", open && "rotate-90")} />
          </button>
        </div>
      }
    >
      {open ? (
        <pre className="max-h-64 overflow-auto px-3.5 py-2.5 font-mono text-[11px] leading-[1.55] text-fg-2">
          {logs === undefined ? "Loading…" : logs.length === 0 ? "No output yet." : logs.join("\n")}
        </pre>
      ) : (
        <div className="px-3.5 py-2.5 text-[12px] text-fg-3">The server's stderr, for diagnosing startup failures.</div>
      )}
    </Group>
  );
}

