import type { BridgeChannel, ChatbotBridge } from "../bridge/client";
import type { Conversation, ConversationDetail, MessageDTO, RemoteCandidate, SendRequest, SkillsShResult } from "../bridge/mygo";

const now = Date.now();
const ago = (minutes: number) => new Date(now - minutes * 60_000).toISOString();

const SONNET = { provider: "anthropic", model: "claude-sonnet-5-5" };

const GPT = { provider: "openai", model: "gpt-6" };
const DEEPSEEK = { provider: "openrouter", model: "deepseek/deepseek-v4" };
const QWEN = { provider: "openrouter", model: "qwen/qwen3.5-coder" };

const conversations = [
  { id: "c-sync", title: "Designing an offline-first sync engine", minutes: 4, model: SONNET },
  { id: "c-approval", title: "Read my project notes", minutes: 38, model: SONNET },
  { id: "c-empty", title: "Quarterly report as a .docx", minutes: 95, model: GPT },
  { id: "c-4", title: "Why is my SwiftUI list stuttering?", minutes: 60 * 26, model: GPT },
  { id: "c-5", title: "Kyoto itinerary, 4 days in November", minutes: 60 * 30, model: SONNET },
  { id: "c-6", title: "Explain CRDTs like I'm a backend dev", minutes: 60 * 24 * 3, model: DEEPSEEK },
  { id: "c-7", title: "Postgres partial index vs. generated column", minutes: 60 * 24 * 4, model: SONNET },
  { id: "c-8", title: "Draft a polite rejection email", minutes: 60 * 24 * 6, model: GPT },
  { id: "c-9", title: "Snake game with a neon look", minutes: 60 * 24 * 12, model: QWEN },
  { id: "c-10", title: "Translate the onboarding copy to Japanese", minutes: 60 * 24 * 20, model: SONNET },
  { id: "c-11", title: "Reading list: distributed systems classics", minutes: 60 * 24 * 70, model: GPT },
  { id: "c-12", title: "Tax questions for freelancers", minutes: 60 * 24 * 400, model: SONNET },
].map((c): Conversation => ({
  id: c.id,
  title: c.title,
  activeLeafId: null,
  model: c.model,
  createdAt: ago(c.minutes),
  updatedAt: ago(c.minutes),
}));

/** Pinned in demo mode; one starts pinned so the group shows. */
const pinnedIds = new Set<string>(["c-5"]);

function conv(id: string, activeLeafId: string | null = null): Conversation {
  const c = conversations.find((x) => x.id === id);
  return { id, title: c?.title ?? "New chat", createdAt: c?.createdAt ?? ago(0), updatedAt: c?.updatedAt ?? ago(0), activeLeafId };
}

const SYNC_ANSWER = `Short version: make the **server the source of order**, not the source of truth. Clients write to a local log, the server assigns a global sequence, and everyone replays the same log.

### The data shape

Every change is an operation with a client-generated id, so a retry never applies twice:

\`\`\`ts
type Op = {
  id: string;          // UUIDv7, generated on the device
  entity: string;      // "note:01J9…"
  patch: Patch;        // field-level, last-writer-wins per field
  hlc: string;         // hybrid logical clock
};
\`\`\`

### Trade-offs

| Approach | Conflict handling | Offline cost | When it fits |
| --- | --- | --- | --- |
| Server-ordered log | Deterministic replay | Small queue | Notes, tasks, CRMs |
| CRDT documents | Merges automatically | Larger state | Rich text, whiteboards |
| Last-write-wins rows | Silent overwrites | Tiny | Settings, preferences |

The convergence argument is simple: if every replica applies the same ops in the same order, the state after $n$ ops is identical, so $S_n = f(S_{n-1}, op_n)$ holds everywhere [1]. Figma's multiplayer post describes the same idea for their canvas [2].

> Keep the op log append-only. Compaction is a background job, never part of the write path.

I put a small interactive simulator next to this so you can watch two clients diverge and converge.`;

function syncDetail(): ConversationDetail {
  const user: MessageDTO = {
    id: "m-u1",
    conversationId: "c-sync",
    parentId: null,
    role: "user",
    parts: [{ type: "text", text: "I'm building a notes app that has to work offline. How should sync work so two devices never end up with different data?" }],
    status: "complete",
    createdAt: ago(5),
  };
  const assistant: MessageDTO = {
    id: "m-a1",
    conversationId: "c-sync",
    parentId: "m-u1",
    role: "assistant",
    model: SONNET,
    parts: [
      { type: "step-start" },
      {
        type: "reasoning",
        text: "The user wants convergence guarantees. The cleanest framing is a server-ordered operation log. I should compare it with CRDTs and LWW, show the op type, and check how the existing notes schema looks before recommending field-level patches.",
        state: "done",
      },
      { type: "source-url", sourceId: "s1", url: "https://www.inkandswitch.com/local-first/", title: "Local-first software — Ink & Switch" },
      { type: "source-url", sourceId: "s2", url: "https://www.figma.com/blog/how-figmas-multiplayer-technology-works/", title: "How Figma's multiplayer technology works" },
      {
        type: "tool-load_skill",
        toolCallId: "t-skill",
        state: "output-available",
        input: { name: "system-design" },
        output: { name: "system-design", content: "Loaded" },
      },
      {
        type: "tool-mcp__filesystem__read_file",
        toolCallId: "t-read",
        state: "output-available",
        input: { path: "~/code/notes/schema.sql" },
        output: { content: "create table notes (id text primary key, body text, updated_at integer);" },
      },
      { type: "step-start" },
      { type: "text", text: SYNC_ANSWER, state: "done" },
      {
        type: "data-artifact",
        data: { artifactId: "art-sim", version: 2, title: "Sync simulator", kind: "html" },
      },
    ],
    usage: { inputTokens: 18432, outputTokens: 1204 },
    status: "complete",
    createdAt: ago(4),
  };
  return {
    conversation: conv("c-sync", "m-a1"),
    model: SONNET,
    messages: [user, assistant],
    branches: {
      "m-a1": { parentId: "m-u1", siblingIds: ["m-a0", "m-a1"], currentIndex: 1, total: 2 },
    },
    runState: "idle",
  };
}

function approvalDetail(): ConversationDetail {
  return {
    conversation: conv("c-approval", "m-a2"),
    model: SONNET,
    messages: [
      {
        id: "m-u2",
        conversationId: "c-approval",
        parentId: null,
        role: "user",
        parts: [{ type: "text", text: "Summarize my project notes and turn the open questions into a checklist." }],
        status: "complete",
        createdAt: ago(39),
      },
      {
        id: "m-a2",
        conversationId: "c-approval",
        parentId: "m-u2",
        role: "assistant",
        model: SONNET,
        parts: [
          { type: "step-start" },
          { type: "text", text: "I'll read the notes file first, then run a quick word count to see how long it is.", state: "done" },
          {
            type: "tool-mcp__filesystem__read_file",
            toolCallId: "t-ap",
            state: "approval-requested",
            input: { path: "/Users/ada/Documents/project-notes.md" },
            approval: { id: "appr-1" },
          },
        ],
        status: "awaiting-approval",
        createdAt: ago(38),
      },
    ],
    branches: {},
    runState: "awaiting-approval",
  };
}

function docxDetail(): ConversationDetail {
  return {
    conversation: conv("c-empty", "m-a3"),
    model: SONNET,
    messages: [
      {
        id: "m-u3",
        conversationId: "c-empty",
        parentId: null,
        role: "user",
        parts: [{ type: "text", text: "Turn the Q3 numbers into a one-page report I can send to the board." }],
        status: "complete",
        createdAt: ago(96),
      },
      {
        id: "m-a3",
        conversationId: "c-empty",
        parentId: "m-u3",
        role: "assistant",
        model: SONNET,
        parts: [
          { type: "step-start" },
          { type: "tool-load_skill", toolCallId: "t-s3", state: "output-available", input: { name: "docx" }, output: { name: "docx" } },
          {
            type: "tool-run_command",
            toolCallId: "t-cmd",
            state: "output-available",
            input: { command: "python3 ~/.agents/skills/docx/scripts/build.py inputs/q3.csv --out q3-report.docx" },
            output: {
              stdout: "Parsed 4 sheets, 212 rows\nRendered 3 charts\nWrote q3-report.docx (48.2 KB)",
              exitCode: 0,
              changedFiles: [{ path: "q3-report.docx", size: 49357 }, { path: "charts/revenue.png", size: 81234 }],
            },
          },
          { type: "step-start" },
          {
            type: "text",
            text: "The report is ready. Revenue grew **18% quarter over quarter**, driven mostly by the annual plan. I kept it to one page and moved the regional breakdown into a chart.",
            state: "done",
          },
        ],
        usage: { inputTokens: 9120, outputTokens: 412 },
        status: "complete",
        createdAt: ago(95),
      },
    ],
    branches: {},
    runState: "idle",
  };
}

const SIM_HTML = `<!doctype html><html><head><style>
body{margin:0;font:14px -apple-system,system-ui;background:#0b0d12;color:#e7e9ee;display:grid;place-items:center;height:100vh}
.wrap{display:grid;grid-template-columns:1fr 1fr;gap:16px;width:min(560px,90vw)}
.card{background:#141821;border:1px solid #232937;border-radius:14px;padding:16px}
h3{margin:0 0 10px;font-size:12px;letter-spacing:.08em;text-transform:uppercase;color:#8b93a7}
.op{font:12px ui-monospace,Menlo;padding:6px 8px;border-radius:8px;background:#1b2130;margin:6px 0}
.ok{grid-column:1/-1;text-align:center;color:#7ee2a8;font-weight:600}
</style></head><body><div class="wrap">
<div class="card"><h3>Device A</h3><div class="op">#1 title = "Groceries"</div><div class="op">#3 body += "milk"</div></div>
<div class="card"><h3>Device B</h3><div class="op">#2 pinned = true</div><div class="op">#3 body += "milk"</div></div>
<div class="card ok">Converged · 3 ops · identical state</div></div></body></html>`;

const enabledModels = [
  { ref: SONNET, displayName: "Claude Sonnet 5.5", contextWindow: 400000, caps: { vision: true, pdf: true, reasoning: true, tools: true, nativeWebSearch: true }, enabled: true },
  { ref: { provider: "anthropic", model: "claude-opus-5-5" }, displayName: "Claude Opus 5.5", contextWindow: 400000, caps: { vision: true, pdf: true, reasoning: true, tools: true, nativeWebSearch: true }, enabled: true },
  { ref: { provider: "anthropic", model: "claude-haiku-5-5" }, displayName: "Claude Haiku 5.5", contextWindow: 200000, caps: { vision: true, pdf: true, reasoning: false, tools: true, nativeWebSearch: false }, enabled: true },
];

const openaiModels = [
  { ref: { provider: "openai", model: "gpt-6" }, displayName: "GPT-6", contextWindow: 400000, caps: { vision: true, pdf: true, reasoning: true, tools: true, nativeWebSearch: true }, enabled: true },
];

/** An OpenRouter-sized catalog: hundreds of models across vendors, a few enabled. */
const OPENROUTER_FAMILIES: Array<[string, string, string[]]> = [
  ["anthropic", "Anthropic", ["claude-opus-5.5", "claude-sonnet-5.5", "claude-haiku-5.5", "claude-opus-4.5", "claude-sonnet-4.5", "claude-haiku-4.5", "claude-3.7-sonnet"]],
  ["openai", "OpenAI", ["gpt-6", "gpt-5.1", "gpt-5.1-mini", "gpt-5-nano", "o4-mini", "o3", "gpt-4.1", "gpt-oss-120b", "gpt-oss-20b"]],
  ["google", "Google", ["gemini-3-pro", "gemini-2.5-pro", "gemini-2.5-flash", "gemini-2.5-flash-lite", "gemma-3-27b-it", "gemma-3-12b-it"]],
  ["deepseek", "DeepSeek", ["deepseek-v3.2", "deepseek-r1", "deepseek-chat-v3.1", "deepseek-r1-distill-llama-70b"]],
  ["qwen", "Qwen", ["qwen3-max", "qwen3-235b-a22b", "qwen3-coder", "qwen3-30b-a3b", "qwen-2.5-72b-instruct", "qwq-32b"]],
  ["meta-llama", "Meta", ["llama-4-maverick", "llama-4-scout", "llama-3.3-70b-instruct", "llama-3.1-405b-instruct", "llama-3.1-8b-instruct"]],
  ["mistralai", "Mistral", ["mistral-large-2411", "mistral-medium-3.1", "devstral-medium", "codestral-2508", "ministral-8b", "pixtral-large-2411"]],
  ["x-ai", "xAI", ["grok-4", "grok-4-fast", "grok-code-fast-1", "grok-3-mini"]],
  ["moonshotai", "MoonshotAI", ["kimi-k2", "kimi-k2-thinking", "kimi-dev-72b"]],
  ["z-ai", "Z.AI", ["glm-4.6", "glm-4.5", "glm-4.5-air"]],
  ["cohere", "Cohere", ["command-a", "command-r-plus-08-2024"]],
  ["perplexity", "Perplexity", ["sonar-pro", "sonar-reasoning-pro", "sonar-deep-research"]],
  ["nvidia", "NVIDIA", ["llama-3.3-nemotron-super-49b-v1.5", "nemotron-nano-9b-v2"]],
  ["minimax", "MiniMax", ["minimax-m2", "minimax-m1"]],
  ["amazon", "Amazon", ["nova-premier-v1", "nova-pro-v1", "nova-lite-v1"]],
  ["nousresearch", "Nous", ["hermes-4-405b", "hermes-4-70b"]],
];

export const openrouterModels = OPENROUTER_FAMILIES.flatMap(([prefix, vendor, ids]) =>
  ids.flatMap((id) =>
    ["", ":free", ":nitro"].map((variant) => {
      const model = `${prefix}/${id}${variant}`;
      const pretty = id.replace(/-/g, " ").replace(/\b\w/g, (c) => c.toUpperCase());
      return {
        ref: { provider: "openrouter", model },
        displayName: `${vendor}: ${pretty}${variant ? ` (${variant.slice(1)})` : ""}`,
        contextWindow: [32768, 131072, 200000, 1048576][id.length % 4]!,
        caps: { vision: id.length % 3 !== 0, pdf: false, reasoning: /o\d|r1|thinking|opus|sonnet|pro|gpt-5|grok-4/.test(id), tools: true, nativeWebSearch: false },
        enabled: variant === "" && ["claude-haiku-4.5", "gpt-5.1-mini", "gemini-2.5-flash"].includes(id),
      };
    }),
  ),
);

function channel<T>(): BridgeChannel<T> {
  let closed = false;
  const ch: BridgeChannel<T> & { push(v: T): void } = {
    onmessage: null,
    onclose: null,
    get closed() {
      return closed;
    },
    push(v: T) {
      if (!closed) ch.onmessage?.(v);
    },
    close() {
      if (closed) return;
      closed = true;
      ch.onclose?.();
    },
    [Symbol.asyncIterator]() {
      return { next: async () => ({ value: undefined as never, done: true }) };
    },
  };
  return ch;
}

const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms));

const SKILLS_SH: SkillsShResult[] = [
  { id: "vercel-labs/agent-skills/vercel-react-best-practices", name: "vercel-react-best-practices", source: "vercel-labs/agent-skills", installs: 990487 },
  { id: "vercel-labs/agent-skills/vercel-react-native-skills", name: "vercel-react-native-skills", source: "vercel-labs/agent-skills", installs: 311616 },
  { id: "anthropics/skills/pdf", name: "pdf", source: "anthropics/skills", installs: 154210 },
  { id: "anthropics/skills/frontend-design", name: "frontend-design", source: "anthropics/skills", installs: 98012 },
  { id: "vercel-labs/json-render/react", name: "react", source: "vercel-labs/json-render", installs: 23656 },
  { id: "someone-with-a-very-long-handle/an-equally-long-repository-name/react-testing-library-patterns-and-practices", name: "react-testing-library-patterns-and-practices", source: "someone-with-a-very-long-handle/an-equally-long-repository-name", installs: 7 },
];

const remoteSkill = (relPath: string, name: string, description: string, files: string[], extra: Partial<RemoteCandidate> = {}): RemoteCandidate => ({
  relPath,
  installed: false,
  preview: { skill: { name, description, dir: "", source: "installed", enabled: true, hasScripts: files.some((f) => f.startsWith("scripts/")) }, files, hasScripts: files.some((f) => f.startsWith("scripts/")) },
  ...extra,
});

const DEMO_REPO_SKILLS: RemoteCandidate[] = [
  remoteSkill("skills/react-best-practices", "vercel-react-best-practices", "React and Next.js performance optimization guidelines from Vercel Engineering.", ["AGENTS.md", "rules/async.md", "rules/bundle.md"], { installed: true }),
  remoteSkill("skills/react-native-skills", "vercel-react-native-skills", "Best practices for React Native and Expo apps: lists, animations, navigation and native modules.", ["rules/lists.md"]),
  remoteSkill("skills/deploy-to-vercel", "deploy-to-vercel", "Deploy the current project to Vercel and report the preview URL.", ["scripts/deploy.sh"]),
  remoteSkill("skills/web-design-guidelines", "web-design-guidelines", "Review UI code against web interface guidelines for accessibility, forms, motion and typography.", []),
  remoteSkill("skills/broken", "broken", "", [], { error: "skills: invalid skill: description is required" }),
];

const STREAM_TEXT =
  "Good question. A stutter in a SwiftUI `List` almost always comes from one of three places:\n\n1. **Identity churn.** If `id:` changes on every update, SwiftUI rebuilds rows instead of diffing them.\n2. **Heavy `body`.** Formatting dates or decoding images inside `body` runs on every scroll frame.\n3. **Unbounded images.** Decode thumbnails off the main thread and cache them by size.\n\nStart with Instruments' SwiftUI template and look for rows whose `body` count climbs while you scroll.";

async function streamReply(req: SendRequest, out: BridgeChannel<unknown>) {
  const push = (c: unknown) => (out as unknown as { push(v: unknown): void }).push(c);
  push({ type: "start", messageId: `m-${Math.random().toString(36).slice(2)}` });
  push({ type: "start-step" });
  push({ type: "reasoning-start", id: "r" });
  for (const w of "Three usual suspects: identity, body cost, image decoding. Lead with how to confirm.".split(" ")) {
    if (out.closed) return;
    push({ type: "reasoning-delta", id: "r", delta: `${w} ` });
    await sleep(60);
  }
  push({ type: "reasoning-end", id: "r" });
  push({ type: "text-start", id: "t" });
  const words = STREAM_TEXT.split(/(?<= )/);
  for (const w of words) {
    if (out.closed) return;
    push({ type: "text-delta", id: "t", delta: w });
    await sleep(req.trigger === "submit" ? 28 : 10);
  }
  push({ type: "text-end", id: "t" });
  push({ type: "finish-step" });
  push({ type: "finish", finishReason: "stop" });
  out.close();
}

export function createDemoBridge(): ChatbotBridge {
  return {
    createChannel: channel,
    isDesktop: () => false,
    health: { check: async () => ({ status: "ok", version: "0.1.0-demo" }) as never },
    chat: {
      activeStates: async () => ({ "c-approval": "awaiting-approval" }),
      attach: async () => {},
      stop: async () => {},
      send: (req, out) => streamReply(req, out),
    },
    conversations: {
      list: async () => ({ items: conversations.filter((c) => !pinnedIds.has(c.id)), nextCursor: "" }),
      listPinned: async () => conversations.filter((c) => pinnedIds.has(c.id)).map((c) => ({ ...c, pinnedAt: c.updatedAt })),
      setPinned: async (id, pinned) => {
        if (pinned) pinnedIds.add(id);
        else pinnedIds.delete(id);
      },
      exportMarkdown: async (id) => {
        await sleep(200);
        return `~/Downloads/${conversations.find((c) => c.id === id)?.title ?? "Chat"}.md`;
      },
      get: async (id) => {
        if (id === "c-sync") return syncDetail();
        if (id === "c-approval") return approvalDetail();
        if (id === "c-empty") return docxDetail();
        return { conversation: conv(id), model: SONNET, messages: [], branches: {}, runState: "idle" };
      },
      switchBranch: async () => syncDetail(),
      rename: async () => {},
      delete: async () => {},
      search: async () => [],
      updateSystemPrompt: async () => {},
    },
    providers: {
      list: async () => [
        { id: "anthropic", kind: "anthropic", name: "Anthropic", hasKey: true },
        { id: "openai", kind: "openai", name: "OpenAI", hasKey: true },
        { id: "openrouter", kind: "openrouter", name: "OpenRouter", hasKey: true },
        { id: "ollama", kind: "ollama", name: "Ollama", baseURL: "http://localhost:11434", hasKey: false },
      ],
      listModels: async (id) =>
        (id === "anthropic" ? enabledModels : id === "openai" ? openaiModels : id === "openrouter" ? openrouterModels : []) as never,
      save: async (input) => ({ ...(input as object), hasKey: true }) as never,
      delete: async () => {},
      validate: async () => {},
      setModelEnabled: async () => {},
      setModelsEnabled: async () => {},
    },
    mcp: {
      list: async () =>
        [
          {
            server: { id: "filesystem", name: "filesystem", enabled: true, transport: { kind: "stdio", command: "npx", args: ["-y", "@modelcontextprotocol/server-filesystem", "~/code"] } },
            status: { serverId: "filesystem", state: "ready", toolCount: 11, updatedAt: ago(1) },
            toolCount: 11,
            tools: ["read_file", "write_file", "list_directory", "search_files", "move_file"].map((name) => ({
              name,
              qualifiedName: `mcp__filesystem__${name}`,
            })),
          },
          {
            server: { id: "linear", name: "Linear", enabled: true, transport: { kind: "http", url: "https://mcp.linear.app/mcp", auth: { kind: "oauth" } } },
            status: { serverId: "linear", state: "needs-auth", toolCount: 0, updatedAt: ago(1) },
            toolCount: 0,
            tools: [],
          },
          {
            server: { id: "github", name: "GitHub", enabled: false, transport: { kind: "stdio", command: "github-mcp-server", args: ["stdio"] } },
            status: { serverId: "github", state: "disabled", toolCount: 0, updatedAt: ago(1) },
            toolCount: 0,
            tools: [],
          },
        ] as never,
      listToolPolicies: async () => [],
      detectImports: async () => [{ source: "Claude Desktop", path: "~/Library/Application Support/Claude/claude_desktop_config.json", serverCount: 3 }],
      previewImport: async () => [],
      previewImportFile: async () => [],
      importSelected: async () => [],
      save: async (s) => s as never,
      delete: async () => {},
      reconnect: async () => {},
      logs: async () => ["[filesystem] Secure MCP Filesystem Server running on stdio", "[filesystem] Allowed directories: ~/code"],
      setToolPolicy: async () => {},
      startOAuth: async () => "https://example.com/oauth",
      test: async (input: unknown) => ({ tools: [{ name: "search", qualifiedName: "mcp__demo__search", description: "Search the web", serverId: (input as { id: string }).id, serverName: "Demo", inputSchema: {} }, { name: "extract", qualifiedName: "mcp__demo__extract", description: "Extract page content", serverId: (input as { id: string }).id, serverName: "Demo", inputSchema: {} }], needsAuth: false }) as never,
      callTool: async () => ({}),
      readResource: async (_s, uri) => ({ uri, text: "" }),
    },
    artifacts: {
      get: async (id, version) => ({
        artifact: { id, conversationId: "c-sync", kind: "html", title: "Sync simulator" },
        version: { artifactId: id, version: version || 2, messageId: "m-a1", content: SIM_HTML, createdAt: ago(4) },
      }),
      listByConversation: async () => [],
      listVersions: async (id) => [1, 2].map((v) => ({ artifactId: id, version: v, messageId: "m-a1", content: SIM_HTML, createdAt: ago(4) })),
    },
    attachments: { addFiles: async () => [], pickFiles: async () => [], readDataURL: async () => "" },
    skills: {
      list: async () => ({
        skills: [
          { name: "docx", description: "Create and edit Word documents with tracked changes, tables and charts.", dir: "~/.agents/skills/docx", source: "linked", enabled: true, hasScripts: true, compatibility: "Requires python3" },
          { name: "system-design", description: "Structured approach to architecture questions: data shape first, then trade-offs.", dir: "~/Library/Application Support/ai-chatbot/skills/system-design", source: "installed", enabled: true, hasScripts: false },
          { name: "pdf", description: "Fill forms, merge, split and extract text from PDF files.", dir: "~/.agents/skills/pdf", source: "linked", enabled: false, hasScripts: true },
          { name: "brand-voice", description: "Rewrite copy in the company's tone of voice.", dir: "~/Library/Application Support/ai-chatbot/skills/brand-voice", source: "installed", enabled: true, hasScripts: false },
          {
            name: "vercel-react-best-practices",
            description: "React and Next.js performance optimization guidelines from Vercel Engineering.",
            dir: "~/Library/Application Support/ai-chatbot/skills/vercel-react-best-practices",
            source: "installed",
            enabled: true,
            hasScripts: false,
            origin: { source: "vercel-labs/agent-skills/skills/react-best-practices", url: "https://github.com/vercel-labs/agent-skills/tree/HEAD/skills/react-best-practices", commit: "18e8440f8e9eebe072fe1617bf19af957e942a97" },
          },
        ],
        conflicts: [],
        linkedDirs: ["~/.agents/skills"],
        installedDir: "~/Library/Application Support/ai-chatbot/skills",
      }),
      detectFolders: async () => ["~/.claude/skills"],
      setEnabled: async () => {},
      searchSkillsSh: async (q) => {
        await sleep(250);
        const t = q.toLowerCase();
        return SKILLS_SH.filter((r) => r.name.includes(t) || r.source.includes(t));
      },
      previewRemote: async (source) => {
        await sleep(500);
        const [repo, only] = source.split("@") as [string, string | undefined];
        const all = DEMO_REPO_SKILLS.filter((c) => !only || c.preview.skill.name === only || c.relPath.endsWith(`/${only}`));
        if (all.length === 0) throw new Error(`skills: invalid skill: no skill named "${only}" in ${repo}`);
        return { source, url: `https://github.com/${repo}`, commit: "18e8440f8e9eebe072fe1617bf19af957e942a97", candidates: all };
      },
      installRemote: async (_source, _commit, relPaths) => {
        await sleep(400);
        return { installed: DEMO_REPO_SKILLS.filter((c) => relPaths.includes(c.relPath)).map((c) => c.preview.skill), failed: [] };
      },
      previewInstall: async () => ({}) as never,
      install: async () => ({}) as never,
      uninstall: async () => {},
      addFolder: async () => {},
      removeFolder: async () => {},
      pickFolder: async () => "",
      pickInstallSource: async () => "",
      reveal: async () => {},
    },
    workspace: { openFile: async () => {}, revealFile: async () => {} },
    settings: {
      get: async () => ({
        settings: { defaultModel: SONNET, maxSteps: 20, runCommandEnabled: true, allowedReadPaths: [], linkedSkillDirs: ["~/.agents/skills"] },
        searchKeyConfigured: { tavily: true, exa: false, brave: false },
      }),
      update: async (input) => ({ settings: input.settings, searchKeyConfigured: { tavily: true, exa: false, brave: false } }),
      openSettingsWindow: async () => {},
    },
    events: {
      conversationChanged: () => () => {},
      runState: () => () => {},
      mcpStatus: () => () => {},
      modelsChanged: () => () => {},
      skillsChanged: () => () => {},
      updateAvailable: () => () => {},
      uiAction: () => () => {},
    },
  };
}
