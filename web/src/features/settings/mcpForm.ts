import type { MCPServerDTO, SaveMCPServerInput, ServerState } from "../../bridge/mygo";

export const MCP_STATE: Record<ServerState, { tone: "success" | "accent" | "warning" | "danger" | "neutral"; label: string }> = {
  ready: { tone: "success", label: "Connected" },
  connecting: { tone: "accent", label: "Connecting…" },
  "needs-auth": { tone: "warning", label: "Needs sign-in" },
  failed: { tone: "danger", label: "Failed" },
  disabled: { tone: "neutral", label: "Off" },
};

export type McpKind = "stdio" | "http" | "sse";
export type McpAuth = "none" | "headers" | "oauth";
export interface KeyValue {
  key: string;
  value: string;
}

/** Everything the server form edits, in the shape the inputs want. */
export interface McpFormState {
  kind: McpKind;
  name: string;
  id: string;
  command: string;
  /** One argument per line, so arguments that contain spaces survive. */
  args: string;
  cwd: string;
  env: KeyValue[];
  url: string;
  auth: McpAuth;
  headers: KeyValue[];
  autoApprove: boolean;
  enabled: boolean;
}

export const emptyForm = (): McpFormState => ({
  kind: "stdio",
  name: "",
  id: "",
  command: "",
  args: "",
  cwd: "",
  env: [],
  url: "",
  auth: "none",
  headers: [],
  autoApprove: false,
  enabled: true,
});

/**
 * Splits a pasted command line the way a POSIX shell would for simple cases:
 * whitespace separates words, single and double quotes group them, and a
 * backslash escapes the next character outside single quotes.
 */
export function splitCommandLine(line: string): string[] {
  const out: string[] = [];
  let cur = "";
  let started = false;
  let quote: '"' | "'" | null = null;
  for (let i = 0; i < line.length; i++) {
    const c = line[i]!;
    if (quote) {
      if (c === quote) quote = null;
      else if (c === "\\" && quote === '"' && i + 1 < line.length) cur += line[++i];
      else cur += c;
      continue;
    }
    if (c === '"' || c === "'") {
      quote = c;
      started = true;
    } else if (c === "\\" && i + 1 < line.length) {
      cur += line[++i];
      started = true;
    } else if (/\s/.test(c)) {
      if (started) out.push(cur);
      cur = "";
      started = false;
    } else {
      cur += c;
      started = true;
    }
  }
  if (started) out.push(cur);
  return out;
}

/** A server id from its name: "Tavily Search" → "tavily-search". Matches the backend's identifier rule. */
export function slugifyId(name: string): string {
  return name
    .normalize("NFKD")
    .replace(/[̀-ͯ]/g, "")
    .toLowerCase()
    .replace(/[^a-z0-9._-]+/g, "-")
    .replace(/-{2,}/g, "-")
    .replace(/^[._-]+|[._-]+$/g, "")
    .slice(0, 64);
}

export function uniqueServerId(base: string, taken: string[]): string {
  const root = base || "server";
  if (!taken.includes(root)) return root;
  for (let i = 2; ; i++) if (!taken.includes(`${root}-${i}`)) return `${root}-${i}`;
}

export const toPairs = (rec?: Record<string, string>): KeyValue[] =>
  Object.entries(rec ?? {}).map(([key, value]) => ({ key, value }));

/** Drops blank rows; a later duplicate key wins, as it would in a JSON object. */
export function fromPairs(rows: KeyValue[]): Record<string, string> | undefined {
  const out: Record<string, string> = {};
  for (const { key, value } of rows) {
    const k = key.trim();
    if (k) out[k] = value;
  }
  return Object.keys(out).length ? out : undefined;
}

export function formFromServer(server: MCPServerDTO): McpFormState {
  const t = server.transport;
  const kind: McpKind = t.kind === "sse" ? "sse" : t.kind === "http" ? "http" : "stdio";
  return {
    ...emptyForm(),
    kind,
    name: server.name,
    id: server.id,
    command: t.command ?? "",
    args: (t.args ?? []).join("\n"),
    cwd: t.cwd ?? "",
    env: toPairs(t.env),
    url: t.url ?? "",
    auth: (t.auth?.kind as McpAuth | undefined) ?? "none",
    headers: toPairs(t.auth?.headers),
    autoApprove: server.autoApprove,
    enabled: server.enabled,
  };
}

export function inputFromForm(f: McpFormState): SaveMCPServerInput {
  const base = { id: f.id.trim(), name: f.name.trim(), enabled: f.enabled, autoApprove: f.autoApprove };
  if (f.kind === "stdio") {
    return {
      ...base,
      transport: {
        kind: "stdio",
        command: f.command.trim(),
        args: f.args.split("\n").map((a) => a.trim()).filter(Boolean),
        env: fromPairs(f.env),
        cwd: f.cwd.trim() || undefined,
      },
    };
  }
  const headers = fromPairs(f.headers);
  const auth = f.auth === "headers" && !headers ? "none" : f.auth;
  return {
    ...base,
    transport: {
      kind: f.kind,
      url: f.url.trim(),
      auth: auth === "headers" ? { kind: "headers", headers } : { kind: auth },
    },
  };
}

/** The first problem that keeps the form from saving, or null. */
export function formProblem(f: McpFormState, takenIds: string[], isNew: boolean): string | null {
  if (!f.name.trim()) return "Name is required.";
  if (!/^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$/.test(f.id.trim())) return "ID must start with a letter or digit and use only letters, digits, . _ -";
  if (isNew && takenIds.includes(f.id.trim())) return "Another server uses this ID.";
  if (f.kind === "stdio") {
    if (!f.command.trim()) return "Command is required.";
    return null;
  }
  let url: URL;
  try {
    url = new URL(f.url.trim());
  } catch {
    return "Enter a full URL, like https://mcp.example.com/mcp";
  }
  if (url.protocol !== "https:" && url.protocol !== "http:") return "URL must start with https:// or http://";
  if (f.kind === "sse" && f.auth === "oauth") return "OAuth sign-in needs Streamable HTTP. Use headers for SSE servers.";
  return null;
}

/** Pretty placeholder for the JSON import box. */
export const IMPORT_PLACEHOLDER = `{
  "mcpServers": {
    "filesystem": {
      "command": "npx",
      "args": ["-y", "@modelcontextprotocol/server-memory"]
    },
    "tavily": {
      "url": "https://mcp.tavily.com/mcp/",
      "headers": { "Authorization": "Bearer tvly-…" }
    }
  }
}`;

/** Re-indents JSON, or returns null if it doesn't parse. */
export function formatJson(text: string): string | null {
  try {
    return JSON.stringify(JSON.parse(text), null, 2);
  } catch {
    return null;
  }
}
