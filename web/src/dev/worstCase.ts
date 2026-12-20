// Dev-only: realistic worst-case data for the ?demo bridge, picked with ?data=worst|empty|one|many.
// Each value is something a real user can produce, or the limit the backend enforces:
// generated titles are capped at 80 runes (internal/chat/title.go), renames have no cap,
// skill names are 1-64 lowercase chars (internal/skills/parse.go), qualified MCP tool
// names are capped at 64 (internal/mcp/names.go). Provider and server names have no cap.
import type { ChatbotBridge } from "../bridge/client";
import type { Conversation, ConversationDetail, MessageDTO } from "../bridge/mygo";

export const DATASETS = ["demo", "worst", "empty", "one", "many"] as const;
export type Dataset = (typeof DATASETS)[number];

export function currentDataset(): Dataset {
  const v = new URLSearchParams(window.location.search).get("data");
  return (DATASETS as readonly string[]).includes(v ?? "") ? (v as Dataset) : "demo";
}

const now = Date.now();
const ago = (minutes: number) => new Date(now - minutes * 60_000).toISOString();
const OPUS = { provider: "northwind-azure-eu", model: "claude-opus-5-5-enterprise-eu-west-1" };

// ---------- conversations ----------

const WORST_TITLES: Array<{ id: string; title: string; minutes: number }> = [
  { id: "w-long", title: "Plan the Wiśniewska-Kowalczyk family reunion in Kraków — venues, budget and a two-week itinerary for 38 guests", minutes: 2 },
  { id: "w-approval", title: "Konstantin Oberhauser-Wettstein: reconcile the Q3 SharePoint exports before the board meeting", minutes: 6 },
  { id: "w-unbreakable", title: "Benachrichtigungseinstellungen_Übersetzungsdatei_v12_final_REVIEWED.json", minutes: 9 },
  { id: "w-empty-title", title: "", minutes: 14 },
  { id: "w-j", title: "J", minutes: 20 },
  { id: "w-cjk", title: "王秀英的季度报告：营收、成本、人员变动与下一季度的招聘计划", minutes: 33 },
  { id: "w-rtl", title: "نور الهدى عبد الرحمن: خطة التسويق للربع الثالث", minutes: 60 * 3 },
  { id: "w-emoji", title: "👩🏽‍💻 Priya's 🦊 onboarding notes", minutes: 60 * 26 },
  { id: "w-escape", title: "Why does <script>alert(1)</script> render as &amp; **bold**?", minutes: 60 * 27 },
  { id: "w-newline", title: "Line one\nLine two of a pasted title", minutes: 60 * 24 * 2 },
  { id: "w-spaces", title: "   Sam   Lee   ", minutes: 60 * 24 * 3 },
  { id: "w-dup-1", title: "New chat", minutes: 60 * 24 * 5 },
  { id: "w-dup-2", title: "New chat", minutes: 60 * 24 * 5 },
  { id: "w-viet", title: "Đặng Thị Ngọc Hân — hợp đồng thuê nhà", minutes: 60 * 24 * 40 },
];

function convs(list: Array<{ id: string; title: string; minutes: number }>): Conversation[] {
  return list.map((c) => ({ id: c.id, title: c.title, activeLeafId: null, createdAt: ago(c.minutes), updatedAt: ago(c.minutes) }));
}

const worstConversations: Conversation[] = [
  ...convs(WORST_TITLES),
  // A zero timestamp and a future timestamp (clock skew between devices).
  { id: "w-epoch", title: "Imported from the old app", activeLeafId: null, createdAt: "1970-01-01T00:00:00Z", updatedAt: "1970-01-01T00:00:00Z" },
  { id: "w-future", title: "Clock skew from another Mac", activeLeafId: null, createdAt: ago(-60 * 24 * 3), updatedAt: ago(-60 * 24 * 3) },
];

const manyConversations: Conversation[] = Array.from({ length: 1284 }, (_, i) => ({
  id: `m-${i}`,
  title: i % 7 === 0 ? WORST_TITLES[i % WORST_TITLES.length]!.title || `Conversation ${i + 1}` : `Conversation ${i + 1}: notes on topic ${(i * 37) % 101}`,
  activeLeafId: null,
  createdAt: ago(i * 47),
  updatedAt: ago(i * 47),
}));

// ---------- the worst-case thread ----------

const LONG_URL = "https://example.com/workspaces/northwind-industries-holdings/projects/q3-launch/docs/9f8e7d6c5b4a4c3d8e2f1a0b9c8d7e6f?tab=comments&filter=unresolved&highlight=reconciliation";
const LONG_EMAIL = "bartholomew.fitzgerald@northwind-industries-holdings.example.com";

const WORST_ANSWER = `Here is what I found for ${LONG_EMAIL} — the export at ${LONG_URL} has 1,284 rows.

| Region | Owner | Revenue (EUR) | Δ QoQ | Notes |
| --- | --- | --- | --- | --- |
| Europe, Middle East and Africa | Aleksandra Wiśniewska-Kowalczyk | 12,345,678.90 | -42.5% | Reconciled against SharePoint export Q3-report-v12-final-REVIEWED-approved-by-legal.xlsx |
| 王秀英 | Jo | 0.00 | 142% | — |

\`\`\`sh
curl -sS -H "Authorization: Bearer $NORTHWIND_TOKEN" "${LONG_URL}&format=csv&columns=region,owner,revenue,delta,notes,reconciled_at,reconciled_by" | python3 -m csv_reconcile --strict --tolerance 0.0001
\`\`\`

Benachrichtigungseinstellungen-Übersetzungsdatei-für-das-Unternehmensportal-Version-zwölf is the file name the German team used [1].`;

function worstThread(): ConversationDetail {
  const user: MessageDTO = {
    id: "w-u1",
    conversationId: "w-long",
    parentId: null,
    role: "user",
    parts: [
      {
        type: "text",
        text: `Can you reconcile these? Send questions to ${LONG_EMAIL}.\n\n${LONG_URL}\n\nBenachrichtigungseinstellungenÜbersetzungsdateiFürDasUnternehmensportal`,
      },
      { type: "file", mediaType: "application/pdf", filename: "Q3 Board Deck — FINAL (revised) v12 [approved by legal].pdf", url: "file:///q3.pdf" },
      { type: "file", mediaType: "image/heic", filename: "IMG_20250914_183022_HDR_portrait_edited_edited.HEIC", url: "file:///missing.heic" },
      { type: "file", mediaType: "image/svg+xml", filename: "panorama-4000x200.svg", url: PANORAMA },
    ],
    status: "complete",
    createdAt: ago(3),
  };
  const assistant: MessageDTO = {
    id: "w-a1",
    conversationId: "w-long",
    parentId: "w-u1",
    role: "assistant",
    model: OPUS,
    parts: [
      { type: "step-start" },
      { type: "reasoning", text: THOUGHT_TEXT, state: "done" },
      // The app's summary of that thought: the backend's cap of 24 lines of 90 runes
      // (internal/chat/thoughts.go), an unbreakable path among them, and a long stall.
      { type: "data-thought", data: { index: 0, durationMs: 4_992_000, lines: THOUGHT_LINES, starts: THOUGHT_STARTS } },
      ...SOURCES,
      {
        type: "tool-load_skill",
        toolCallId: "w-skill",
        state: "output-available",
        input: { name: "customer-feedback-from-enterprise-onboarding-and-renewal-calls", path: "references/northwind-industries-holdings/renewal-playbook-2026-q3.md" },
        output: { name: "customer-feedback-from-enterprise-onboarding-and-renewal-calls" },
      },
      {
        type: "tool-mcp__sharepoint-northwind-eu__search_documents_by_metadata_and_text",
        toolCallId: "w-mcp",
        state: "output-available",
        providerExecuted: true,
        input: { query: LONG_URL },
        output: { results: 1284 },
      },
      {
        type: "tool-mcp__sharepoint-northwind-eu__export_list",
        toolCallId: "w-mcp-err",
        state: "output-error",
        input: { list: "Q3" },
        errorText: `TypeError: Cannot read properties of undefined (reading 'items') at ${LONG_URL}`,
      },
      {
        type: "tool-run_command",
        toolCallId: "w-cmd",
        state: "output-available",
        input: {
          description: "Download the unresolved reconciliation comments as CSV and reconcile them against the Q3 SharePoint export",
          command: `curl -sS "${LONG_URL}&format=csv" | python3 -m csv_reconcile --strict --tolerance 0.0001 --out ~/Documents/Northwind/Reconciliation/2026/Q3/output.xlsx`,
          network: true,
        },
        output: {
          stdout: `Fetched 1284 rows\n${"x".repeat(400)}`,
          stderr: "warning: 3 rows had mismatched currency codes",
          exitCode: 137,
          timedOut: true,
          truncated: true,
          changedFiles: [
            { path: "IMG_20250914_183022_HDR_portrait_edited_edited.HEIC", size: 1_288_490_188 },
            { path: "reports/northwind-industries-holdings/2026/q3/reconciliation/Q3 Board Deck — FINAL (revised) v12 [approved by legal].pdf", size: 0 },
            { path: "Makefile", size: 1 },
            { path: "out.x", size: 1023 },
          ],
        },
      },
      { type: "step-start" },
      { type: "text", text: WORST_ANSWER, state: "done" },
      {
        type: "data-artifact",
        data: { artifactId: "w-art", version: 128, title: "Wiśniewska-Kowalczyk family reunion — interactive seating chart for 38 guests across 6 tables", kind: "html" },
      },
    ],
    usage: { inputTokens: 1_284_301, outputTokens: 0 },
    status: "error",
    errorText: `Provider returned 529: {"type":"error","error":{"type":"overloaded_error","message":"Overloaded"},"request_id":"req_011CXyZ9f8e7d6c5b4a4c3d8e2f1a0b9c8d7e6f"} while calling ${LONG_URL}`,
    createdAt: ago(2),
  };
  return {
    conversation: { id: "w-long", title: WORST_TITLES[0]!.title, activeLeafId: "w-a1", createdAt: ago(2), updatedAt: ago(2) },
    model: OPUS,
    messages: [user, assistant],
    branches: { "w-a1": { parentId: "w-u1", siblingIds: Array.from({ length: 128 }, (_, i) => `w-a${i}`), currentIndex: 127, total: 128 } },
    runState: "idle",
  };
}

// One stretch of thinking per summary line; one quotes an unbreakable URL.
const THOUGHT_STRETCHES = Array.from({ length: 24 }, (_, i) =>
  i === 3
    ? `The export lives at ${LONG_URL} and I need the comments tab. `
    : i === 7
      ? "王秀英的数据里营收为零，需要确认是不是导出时丢了。".repeat(3)
      : `Step ${i + 1}: checking the reconciliation rows for currency mismatches before I compare totals. `,
);
const THOUGHT_TEXT = THOUGHT_STRETCHES.join("");
const THOUGHT_STARTS = THOUGHT_STRETCHES.reduce<number[]>((acc, _s, i) => [...acc, i === 0 ? 0 : acc[i - 1]! + Array.from(THOUGHT_STRETCHES[i - 1]!).length], []);
const THOUGHT_LINES = THOUGHT_STRETCHES.map((_, i) =>
  i === 0
    ? "Reconciling the Q3 SharePoint export against the unresolved comments thread for EMEA rows"
    : i === 3
      ? "~/Library/CloudStorage/OneDrive-NorthwindIndustriesHoldings/Shared_Documents/Q3/export.csv"
      : i === 7
        ? "王秀英的营收为零：确认导出时是否丢失了数据，还是该地区本季度确实没有收入"
        : i === 12
          ? "Ok"
          : `Checking reconciliation rows, part ${i + 1}`,
);

const PANORAMA =`data:image/svg+xml;utf8,${encodeURIComponent(
  '<svg xmlns="http://www.w3.org/2000/svg" width="4000" height="200"><rect width="4000" height="200" fill="#6b8fb3"/><text x="20" y="120" font-size="80" fill="white">4000 × 200 panorama</text></svg>',
)}`;

const SOURCES = [
  { type: "source-url", sourceId: "w1", url: LONG_URL, title: "Northwind Industries Holdings — Q3 launch workspace, reconciliation comments thread (unresolved, filtered by owner Aleksandra Wiśniewska-Kowalczyk)" },
  { type: "source-url", sourceId: "w2", url: "https://example.org/a", title: "" },
  { type: "source-url", sourceId: "w3", url: "javascript:alert(1)", title: "<b>Not a link</b> &amp;" },
  { type: "source-url", sourceId: "w4", url: LONG_URL, title: "The same URL, cited twice" },
  ...Array.from({ length: 10 }, (_, i) => ({ type: "source-url", sourceId: `w${i + 5}`, url: `https://ops.sub.department.region.example.test/${i}`, title: `Source ${i + 5}` })),
];

function worstApproval(): ConversationDetail {
  return {
    conversation: { id: "w-approval", title: WORST_TITLES[1]!.title, activeLeafId: "w-a2", createdAt: ago(6), updatedAt: ago(6) },
    model: OPUS,
    messages: [
      { id: "w-u2", conversationId: "w-approval", parentId: null, role: "user", parts: [{ type: "text", text: "J" }], status: "complete", createdAt: ago(7) },
      {
        id: "w-a2",
        conversationId: "w-approval",
        parentId: "w-u2",
        role: "assistant",
        model: OPUS,
        parts: [
          { type: "step-start" },
          {
            type: "tool-mcp__sharepoint-northwind-eu__search_documents_by_metadata_and_text",
            toolCallId: "w-ap1",
            state: "approval-requested",
            input: { path: "/Users/aleksandra.wisniewska-kowalczyk/Library/CloudStorage/OneDrive-NorthwindIndustriesHoldings/Shared Documents/Q3/Reconciliation/IMG_20250914_183022_HDR_portrait_edited_edited.HEIC" },
            approval: { id: "w-appr-1" },
          },
          {
            type: "tool-run_command",
            toolCallId: "w-ap2",
            state: "approval-requested",
            input: { command: `curl -sS "${LONG_URL}" | python3 -c "import sys,json;print(json.load(sys.stdin))"`, network: true },
            approval: { id: "w-appr-2" },
          },
        ],
        status: "awaiting-approval",
        createdAt: ago(6),
      },
    ],
    branches: {},
    runState: "awaiting-approval",
  };
}

// ---------- settings data ----------

const caps = { vision: true, pdf: true, reasoning: true, tools: true, nativeWebSearch: true };
const worstModels = [
  { ref: OPUS, displayName: "Claude Opus 5.5 (Thinking, 1M context) — Northwind Enterprise EU West", contextWindow: 1_000_000, caps, enabled: true },
  { ref: { provider: OPUS.provider, model: "claude-haiku-5-5" }, displayName: "", contextWindow: 0, caps: { vision: false, pdf: false, reasoning: false, tools: false, nativeWebSearch: false }, enabled: true },
  { ref: { provider: OPUS.provider, model: "gpt-6-mini" }, displayName: "J", contextWindow: 999, caps, enabled: true },
  { ref: { provider: OPUS.provider, model: "qwen" }, displayName: "Qwen3 235B A22B Instruct 2507 FP8 (via Northwind)", contextWindow: 1_048_576, caps, enabled: false },
];

const worstProviders = [
  { id: OPUS.provider, kind: "openai-compatible", name: "Northwind Industries Azure OpenAI (EU West, Production, Billing: Finance-Ops)", baseURL: "https://northwind-industries-holdings-eu-west-prod.openai.azure.example.com/openai/deployments/claude/v1", hasKey: false },
  { id: "ollama", kind: "ollama", name: "ollama", baseURL: "http://localhost:11434", hasKey: false },
  { id: "j", kind: "anthropic", name: "J", hasKey: true },
];

const worstMcp = [
  {
    server: {
      id: "sharepoint-northwind-eu",
      name: "SharePoint — Northwind Industries Holdings (EU West, read-only mirror)",
      enabled: true,
      transport: { kind: "stdio", command: "/Users/aleksandra.wisniewska-kowalczyk/.local/share/mise/installs/node/22.11.0/bin/npx", args: ["-y", "@northwind/sharepoint-mcp-server@3.12.0-beta.4", "--tenant", "northwind-industries-holdings.example.com", "--site", "Q3-Reconciliation"] },
    },
    status: { serverId: "sharepoint-northwind-eu", state: "failed", error: `spawn ENOENT: /Users/aleksandra.wisniewska-kowalczyk/.local/share/mise/installs/node/22.11.0/bin/npx exited with code 127 before the MCP handshake (see logs)`, toolCount: 87, updatedAt: ago(1) },
    toolCount: 87,
    tools: Array.from({ length: 87 }, (_, i) => ({ name: i === 0 ? "search_documents_by_metadata_and_full_text_with_permissions" : `tool_${i}`, qualifiedName: `mcp__sharepoint-northwind-eu__tool_${i}` })),
  },
  { server: { id: "j", name: "J", enabled: true, transport: { kind: "http", url: LONG_URL, auth: { kind: "oauth" } } }, status: { serverId: "j", state: "needs-auth", toolCount: 1, updatedAt: ago(1) }, toolCount: 1, tools: [{ name: "x", qualifiedName: "mcp__j__x" }] },
  { server: { id: "connecting", name: "Benachrichtigungseinstellungen", enabled: true, transport: { kind: "stdio", command: "uvx", args: [] } }, status: { serverId: "connecting", state: "connecting", toolCount: 0, updatedAt: ago(1) }, toolCount: 0, tools: [] },
];

const worstSkills = {
  skills: [
    {
      name: "customer-feedback-from-enterprise-onboarding-and-renewal-calls",
      description: "Summarize enterprise onboarding and renewal call transcripts into themes, quotes and follow-ups for the account team, with a separate section for anything legal should review before the renewal goes out.",
      dir: "/Users/aleksandra.wisniewska-kowalczyk/Library/CloudStorage/OneDrive-NorthwindIndustriesHoldings/agents/skills/customer-feedback-from-enterprise-onboarding-and-renewal-calls",
      source: "linked",
      enabled: true,
      hasScripts: true,
      compatibility: "Requires python3 ≥ 3.12, ffmpeg and a Northwind VPN connection",
      warnings: ["SKILL.md description is longer than 1024 characters and was cut", "scripts/transcribe.py is not executable"],
    },
    { name: "j", description: "", dir: "~/.agents/skills/j", source: "installed", enabled: false, hasScripts: false },
    { name: "docx", description: "Create and edit Word documents.", dir: "~/.agents/skills/docx", source: "linked", enabled: true, hasScripts: true },
  ],
  conflicts: [
    {
      name: "docx",
      winnerDir: "/Users/aleksandra.wisniewska-kowalczyk/Library/CloudStorage/OneDrive-NorthwindIndustriesHoldings/agents/skills/docx",
      winnerSource: "linked",
      shadowedDir: "/Users/aleksandra.wisniewska-kowalczyk/Library/Application Support/Murmur/skills/docx",
      shadowedSource: "installed",
    },
  ],
  linkedDirs: ["/Users/aleksandra.wisniewska-kowalczyk/Library/CloudStorage/OneDrive-NorthwindIndustriesHoldings/agents/skills", "~/.agents/skills"],
  installedDir: "~/Library/Application Support/Murmur/skills",
};

// ---------- apply ----------

export function applyDataset(base: ChatbotBridge, dataset: Dataset): ChatbotBridge {
  if (dataset === "demo") return base;
  const b: ChatbotBridge = { ...base, conversations: { ...base.conversations }, providers: { ...base.providers }, mcp: { ...base.mcp }, skills: { ...base.skills }, settings: { ...base.settings }, chat: { ...base.chat }, events: { ...base.events } };
  // The demo's pinned chat belongs to the demo data, not to these datasets.
  b.conversations.listPinned = async () => [];
  const emptyDetail = (id: string): ConversationDetail => ({ conversation: { id, title: "", activeLeafId: null, createdAt: ago(0), updatedAt: ago(0) }, messages: [], branches: {}, runState: "idle" });

  if (dataset === "empty") {
    b.conversations.list = async () => ({ items: [], nextCursor: "" });
    b.conversations.get = async (id) => emptyDetail(id);
    b.chat.activeStates = async () => ({});
    b.providers.list = async () => [];
    b.providers.listModels = async () => [];
    b.mcp.list = async () => [];
    b.mcp.detectImports = async () => [];
    b.skills.list = async () => ({ skills: [], conflicts: [], linkedDirs: [], installedDir: "~/Library/Application Support/Murmur/skills" });
    b.settings.get = async () => ({ settings: { maxSteps: 20, runCommandEnabled: false, allowedReadPaths: [], linkedSkillDirs: [] }, searchKeyConfigured: {} }) as never;
    return b;
  }

  if (dataset === "one") {
    const one = convs([{ id: "c-sync", title: "Designing an offline-first sync engine", minutes: 4 }]);
    b.conversations.list = async () => ({ items: one, nextCursor: "" });
    const getBase = base.conversations.get;
    b.conversations.get = async (id) => {
      const d = await getBase(id);
      if (id !== "c-sync") return d;
      const msgs = (d.messages ?? []).map((m) =>
        m.role === "assistant" ? { ...m, parts: (m.parts ?? []).filter((p, i, all) => (p as { type: string }).type !== "source-url" || all.findIndex((q) => (q as { type: string }).type === "source-url") === i), usage: { inputTokens: 1, outputTokens: 1 } } : m,
      );
      return { ...d, messages: msgs, branches: { "m-a1": { parentId: "m-u1", siblingIds: ["m-a1"], currentIndex: 0, total: 1 } } };
    };
    b.chat.activeStates = async () => ({});
    const listProviders = base.providers.list;
    b.providers.list = async () => (await listProviders()).slice(0, 1);
    const listModels = base.providers.listModels;
    b.providers.listModels = async (id) => (await listModels(id, false)).slice(0, 1);
    const listMcp = base.mcp.list;
    b.mcp.list = async () => (await listMcp()).slice(0, 1).map((s) => ({ ...s, toolCount: 1, tools: s.tools.slice(0, 1), status: { ...s.status, toolCount: 1 } }));
    b.mcp.detectImports = async () => [{ source: "Claude Desktop", path: "~/Library/Application Support/Claude/claude_desktop_config.json", serverCount: 1 }];
    const listSkills = base.skills.list;
    b.skills.list = async () => {
      const r = await listSkills();
      return { ...r, skills: r.skills.slice(0, 1) };
    };
    return b;
  }

  if (dataset === "many") {
    const PAGE = 50;
    b.conversations.list = async (cursor) => {
      const start = cursor ? Number(cursor) : 0;
      const items = manyConversations.slice(start, start + PAGE);
      return { items, nextCursor: start + PAGE < manyConversations.length ? String(start + PAGE) : "" };
    };
    const listModels = base.providers.listModels;
    b.providers.listModels = async (id) =>
      id === "openai"
        ? (Array.from({ length: 240 }, (_, i) => ({ ref: { provider: "openai", model: `model-${i}` }, displayName: `Model ${i + 1}`, contextWindow: 128_000, caps, enabled: true })) as never)
        : listModels(id, false);
    const listMcp = base.mcp.list;
    b.mcp.list = async () => {
      const list = await listMcp();
      const tools = Array.from({ length: 312 }, (_, i) => ({ name: `tool_${i}`, qualifiedName: `mcp__filesystem__tool_${i}` }));
      return list.map((s, i) => (i === 0 ? { ...s, tools, toolCount: tools.length, status: { ...s.status, toolCount: tools.length } } : s)) as never;
    };
    return b;
  }

  // worst
  // Pin the first (longest-titled) chat so the Pinned group gets the worst case too.
  b.conversations.listPinned = async () => worstConversations.slice(0, 1);
  b.conversations.list = async () => ({ items: worstConversations.slice(1), nextCursor: "" });
  b.conversations.get = async (id) => {
    if (id === "w-long") return worstThread();
    if (id === "w-approval") return worstApproval();
    const c = worstConversations.find((x) => x.id === id);
    return { ...emptyDetail(id), conversation: c ?? emptyDetail(id).conversation };
  };
  b.chat.activeStates = async () => ({ "w-long": "streaming", "w-approval": "awaiting-approval", "w-unbreakable": "awaiting-approval" });
  b.providers.list = async () => worstProviders as never;
  b.providers.listModels = async (id) => (id === OPUS.provider ? worstModels : []) as never;
  b.mcp.list = async () => worstMcp as never;
  b.mcp.detectImports = async () => [
    { source: "Claude Desktop", path: "~/Library/Application Support/Claude/claude_desktop_config.json", serverCount: 1 },
    { source: "Cursor (Northwind managed profile)", path: "/Users/aleksandra.wisniewska-kowalczyk/Library/Application Support/Cursor/User/globalStorage/northwind.managed-settings/mcp.json", serverCount: 0 },
  ];
  b.mcp.logs = async () => [`[sharepoint] ${"spawn ENOENT ".repeat(30)}`, LONG_URL];
  b.skills.list = async () => worstSkills as never;
  b.settings.get = async () =>
    ({
      settings: { defaultModel: OPUS, maxSteps: 20, runCommandEnabled: true, allowedReadPaths: [worstSkills.linkedDirs[0]], linkedSkillDirs: worstSkills.linkedDirs },
      searchKeyConfigured: { tavily: false, exa: false, brave: false },
    }) as never;
  b.artifacts = {
    ...base.artifacts,
    get: async (id, version) => {
      const d = await base.artifacts.get(id, version);
      return { ...d, artifact: { ...d.artifact, title: "Wiśniewska-Kowalczyk family reunion — interactive seating chart for 38 guests across 6 tables" }, version: { ...d.version, version: version || 128 } };
    },
    listVersions: async (id) => (await base.artifacts.listVersions(id)).concat(Array.from({ length: 126 }, (_, i) => ({ artifactId: id, version: i + 3, messageId: "w-a1", content: "", createdAt: ago(1) }))),
  };
  b.events.updateAvailable = (listener) => {
    const t = window.setTimeout(() => listener({ version: "1.0.0-beta.12+build.20261215.a1b2c3d" }), 400);
    return () => window.clearTimeout(t);
  };
  return b;
}

/** ?latency=ms delays every bridge call, so data arrives the way it does from a busy backend. */
export function withLatency(bridge: ChatbotBridge): ChatbotBridge {
  const ms = Number(new URLSearchParams(window.location.search).get("latency") ?? 0);
  if (!ms) return bridge;
  const wrap = (obj: Record<string, unknown>): Record<string, unknown> =>
    Object.fromEntries(
      Object.entries(obj).map(([k, v]) => {
        if (typeof v !== "function") return [k, v];
        return [
          k,
          (...args: unknown[]) => {
            const out = (v as (...a: unknown[]) => unknown)(...args);
            return out instanceof Promise ? new Promise((r) => setTimeout(() => r(out), ms)) : out;
          },
        ];
      }),
    );
  const out = { ...bridge } as unknown as Record<string, unknown>;
  for (const key of ["health", "chat", "conversations", "providers", "mcp", "artifacts", "attachments", "skills", "workspace", "settings"]) {
    out[key] = wrap(out[key] as Record<string, unknown>);
  }
  return out as unknown as ChatbotBridge;
}
