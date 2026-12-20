import { expect, test, type Page } from "@playwright/test";

const CONV_BRANCH_ID = "01950000-0000-7000-8000-000000000101";
const USER_MSG_ID = "01950000-0000-7000-8000-000000000102";
const ASSISTANT_BRANCH_1 = "01950000-0000-7000-8000-000000000103";
const ASSISTANT_BRANCH_2 = "01950000-0000-7000-8000-000000000104";

const MALICIOUS_ARTIFACT_HTML = `<!doctype html>
<html>
<head><title>Malicious Probe</title></head>
<body>
  <div id="status">Running security probes...</div>
  <script>
    (async function runSecurityGauntlet() {
      const results = {
        parentDom: "unknown",
        mygoAccess: "unknown",
        fetchMygo: "unknown",
        fetchFile: "unknown",
        topNavigation: "unknown"
      };

      try {
        const title = window.parent.document.title;
        results.parentDom = "LEAKED:" + title;
      } catch (e) {
        results.parentDom = "blocked";
      }

      try {
        const ownMygo = typeof window.mygo !== "undefined" ? window.mygo : null;
        let parentMygo = null;
        try {
          parentMygo = window.parent.mygo || null;
        } catch (e) {
          parentMygo = null;
        }
        results.mygoAccess = (ownMygo || parentMygo) ? "LEAKED" : "blocked";
      } catch (e) {
        results.mygoAccess = "blocked";
      }

      try {
        const res = await fetch("mygo://localhost/");
        results.fetchMygo = "LEAKED:" + res.status;
      } catch (e) {
        results.fetchMygo = "blocked";
      }

      try {
        const res = await fetch("file:///etc/passwd");
        results.fetchFile = "LEAKED:" + res.status;
      } catch (e) {
        results.fetchFile = "blocked";
      }

      try {
        window.top.location = "https://example.com";
        results.topNavigation = "attempted";
      } catch (e) {
        results.topNavigation = "blocked";
      }

      window.parent.postMessage({ source: "security-gauntlet", results: results }, "*");
    })();
  </script>
</body>
</html>`;

async function installE2EBridge(
  page: Page,
  mode: "streaming" | "approval" | "gauntlet",
): Promise<void> {
  page.on("pageerror", (err) => {
    console.error("[pageerror]", err.message);
  });
  await page.addInitScript(
    ({ modeArg, maliciousHtml, convBranchId, userMsgId, branch1Id, branch2Id }) => {
      if (window !== window.top) return;
      const sendRequests: unknown[] = [];
      (window as unknown as { __SENT_REQUESTS__?: unknown[] }).__SENT_REQUESTS__ = sendRequests;

      function createLocalChannel() {
        let closed = false;
        const ch = {
          onmessage: null as ((v: unknown) => void) | null,
          onclose: null as (() => void) | null,
          get closed() {
            return closed;
          },
          push(value: unknown) {
            if (!closed && ch.onmessage) ch.onmessage(value);
          },
          close() {
            if (closed) return;
            closed = true;
            if (ch.onclose) ch.onclose();
          },
          [Symbol.asyncIterator]() {
            return {
              next: async () => ({ value: undefined, done: true }),
            };
          },
        };
        return ch;
      }

      const artifacts: Record<string, { artifact: unknown; versions: Array<{ version: number; content: string; createdAt: string; artifactId: string; messageId: string }> }> = {
        "art-demo": {
          artifact: {
            id: "art-demo",
            conversationId: convBranchId,
            kind: "html",
            title: "Interactive Counter",
          },
          versions: [
            {
              artifactId: "art-demo",
              version: 1,
              messageId: branch1Id,
              content: "<html><body><h1 id='art-h1'>Demo Artifact v1</h1></body></html>",
              createdAt: new Date().toISOString(),
            },
            {
              artifactId: "art-demo",
              version: 2,
              messageId: branch1Id,
              content: "<html><body><h1 id='art-h1'>Demo Artifact v2</h1></body></html>",
              createdAt: new Date().toISOString(),
            },
          ],
        },
        "art-gauntlet": {
          artifact: {
            id: "art-gauntlet",
            conversationId: convBranchId,
            kind: "html",
            title: "Malicious Security Gauntlet",
          },
          versions: [
            {
              artifactId: "art-gauntlet",
              version: 1,
              messageId: branch1Id,
              content: maliciousHtml,
              createdAt: new Date().toISOString(),
            },
          ],
        },
      };

      let activeBranchLeaf = branch1Id;
      const pinnedIds = new Set<string>();
      const mcpServers: Array<Record<string, unknown>> = [];

      const conversations = [
        {
          id: convBranchId,
          title: "Branched Architecture Chat",
          activeLeafId: branch1Id,
          createdAt: new Date().toISOString(),
          updatedAt: new Date().toISOString(),
        },
      ];

      function buildBranchDetail() {
        const isFirst = activeBranchLeaf === branch1Id;
        const activeAssistant = isFirst
          ? {
              id: branch1Id,
              conversationId: convBranchId,
              parentId: userMsgId,
              role: "assistant",
              parts: [
                { type: "text", text: "Branch one response." },
                ...(modeArg === "gauntlet"
                  ? [
                      {
                        type: "data-artifact",
                        data: {
                          artifactId: "art-gauntlet",
                          version: 1,
                          title: "Malicious Security Gauntlet",
                          kind: "html",
                        },
                      },
                    ]
                  : []),
              ],
              status: "complete",
              createdAt: new Date().toISOString(),
            }
          : {
              id: branch2Id,
              conversationId: convBranchId,
              parentId: userMsgId,
              role: "assistant",
              parts: [{ type: "text", text: "Branch two alternate response." }],
              status: "complete",
              createdAt: new Date().toISOString(),
            };

        return {
          conversation: { ...conversations[0], activeLeafId: activeBranchLeaf },
          model: { provider: "anthropic", model: "claude-sonnet-4-6" },
          messages: [
            {
              id: userMsgId,
              conversationId: convBranchId,
              parentId: null,
              role: "user",
              parts: [{ type: "text", text: "Compare two approaches" }],
              status: "complete",
              createdAt: new Date().toISOString(),
            },
            activeAssistant,
          ],
          branches: {
            [userMsgId]: {
              parentId: "",
              siblingIds: [userMsgId],
              currentIndex: 0,
              total: 1,
            },
            [activeAssistant.id]: {
              parentId: userMsgId,
              siblingIds: [branch1Id, branch2Id],
              currentIndex: isFirst ? 0 : 1,
              total: 2,
            },
          },
          runState: "idle",
        };
      }

      const bridge = {
        createChannel: createLocalChannel,
        isDesktop: () => false,
        health: { check: async () => ({ status: "ok", version: "0.1.0-test" }) },
        chat: {
          activeStates: async () => ({}),
          stop: async () => {},
          attach: async () => {},
          send: async (req: { trigger: string; skills?: string[]; approvals?: unknown[] }, out: ReturnType<typeof createLocalChannel>) => {
            sendRequests.push(req);
            const push = (chunk: unknown) => out.push(chunk);

            if (modeArg === "streaming") {
              push({ type: "start", messageId: "01950000-0000-7000-8000-000000000201" });
              push({ type: "reasoning-start", id: "r1" });
              push({ type: "reasoning-delta", id: "r1", delta: "Analyzing query and building artifact." });
              push({ type: "reasoning-end", id: "r1" });
              push({
                type: "source-url",
                sourceId: "src-1",
                url: "https://example.com/spec",
                title: "Desktop Spec Reference",
              });
              push({ type: "text-start", id: "t1" });
              push({
                type: "text-delta",
                id: "t1",
                delta: "Here is the formula $E = mc^2$ and reference [1].\n\n```ts\nconst ok = true;\n```",
              });
              push({ type: "text-end", id: "t1" });
              push({
                type: "data-artifact",
                id: "da-1",
                data: {
                  artifactId: "art-demo",
                  version: 2,
                  title: "Interactive Counter",
                  kind: "html",
                },
              });
              push({ type: "finish", finishReason: "stop" });
              return;
            }

            if (modeArg === "approval") {
              if (req.trigger === "submit") {
                push({ type: "start", messageId: "01950000-0000-7000-8000-000000000301" });
                push({
                  type: "tool-input-available",
                  toolCallId: "tc-skill",
                  toolName: "load_skill",
                  input: { name: req.skills?.[0] || "pdf-writer" },
                });
                push({
                  type: "tool-output-available",
                  toolCallId: "tc-skill",
                  output: { name: req.skills?.[0] || "pdf-writer", content: "Loaded" },
                });
                push({
                  type: "tool-input-available",
                  toolCallId: "tc-fs",
                  toolName: "mcp__filesystem__read_file",
                  input: { path: "/tmp/notes.md" },
                });
                push({
                  type: "tool-approval-request",
                  approvalId: "appr-e2e-1",
                  toolCallId: "tc-fs",
                });
                push({ type: "finish", finishReason: "tool-calls" });
                return;
              }

              if (req.trigger === "continue") {
                push({ type: "start", messageId: "01950000-0000-7000-8000-000000000301" });
                push({
                  type: "tool-output-available",
                  toolCallId: "tc-fs",
                  output: { content: "Approved file contents!" },
                });
                push({ type: "text-start", id: "t2" });
                push({ type: "text-delta", id: "t2", delta: "Done reading /tmp/notes.md." });
                push({ type: "text-end", id: "t2" });
                push({ type: "finish", finishReason: "stop" });
              }
            }
          },
        },
        conversations: {
          list: async () => ({ items: conversations.filter((c: { id: string }) => !pinnedIds.has(c.id)), nextCursor: "" }),
          listPinned: async () => conversations.filter((c: { id: string }) => pinnedIds.has(c.id)),
          setPinned: async (id: string, pinned: boolean) => {
            if (pinned) pinnedIds.add(id);
            else pinnedIds.delete(id);
          },
          exportMarkdown: async () => "/tmp/chat.md",
          get: async (id: string) => {
            if (id === convBranchId) return buildBranchDetail();
            return {
              conversation: {
                id,
                title: "New Chat",
                activeLeafId: null,
                createdAt: new Date().toISOString(),
                updatedAt: new Date().toISOString(),
              },
              messages: [],
              branches: {},
              runState: "idle",
            };
          },
          switchBranch: async (_id: string, leafId: string) => {
            activeBranchLeaf = leafId;
            return buildBranchDetail();
          },
          rename: async () => {},
          delete: async () => {},
          search: async () => [],
          updateSystemPrompt: async () => {},
        },
        providers: {
          list: async () => [
            { id: "anthropic", kind: "anthropic", name: "Anthropic", hasKey: true },
          ],
          listModels: async () => [
            {
              ref: { provider: "anthropic", model: "claude-sonnet-4-6" },
              displayName: "Claude Sonnet 4.6",
              contextWindow: 200000,
              caps: { vision: true, pdf: true, reasoning: true, tools: true, nativeWebSearch: true },
              enabled: true,
            },
            {
              ref: { provider: "anthropic", model: "claude-haiku-4-5" },
              displayName: "Claude Haiku 4.5",
              contextWindow: 200000,
              caps: { vision: true, pdf: true, reasoning: false, tools: true, nativeWebSearch: false },
              enabled: true,
            },
          ],
          save: async (input: Record<string, unknown>) => ({ ...input, hasKey: true }),
          delete: async () => {},
          validate: async () => {},
          setModelEnabled: async () => {},
          setModelsEnabled: async () => {},
        },
        mcp: {
          list: async () => mcpServers,
          listToolPolicies: async () => [],
          detectImports: async () => [{ source: "Claude Desktop", path: "/tmp/claude_desktop_config.json", serverCount: 2 }],
          previewImport: async (raw: string) => {
            const parsed = JSON.parse(raw) as { mcpServers?: Record<string, { command?: string; args?: string[]; env?: Record<string, string> }> };
            return Object.entries(parsed.mcpServers ?? {}).map(([name, cfg]) => ({
              server: {
                id: name,
                name,
                enabled: true,
                transport: { kind: "stdio", command: cfg.command, args: cfg.args ?? [] },
              },
              command: cfg.command,
              args: cfg.args ?? [],
              envKeys: Object.keys(cfg.env ?? {}),
            }));
          },
          previewImportFile: async () => [],
          importSelected: async (items: Array<{ id: string; name: string; enabled: boolean; transport: unknown }>) => {
            for (const s of items) {
              mcpServers.push({
                server: s,
                status: { serverId: s.id, state: "ready", toolCount: 1, updatedAt: new Date().toISOString() },
                toolCount: 1,
                tools: [],
              });
            }
            return items;
          },
          save: async (s: { id: string; name: string; enabled: boolean; transport: unknown }) => {
            (window as unknown as { __SAVED_MCP__?: unknown[] }).__SAVED_MCP__ = [
              ...((window as unknown as { __SAVED_MCP__?: unknown[] }).__SAVED_MCP__ ?? []),
              s,
            ];
            const existing = mcpServers.findIndex((m) => (m.server as { id: string }).id === s.id);
            const entry = {
              server: s,
              status: { serverId: s.id, state: "ready", toolCount: 2, updatedAt: new Date().toISOString() },
              toolCount: 2,
              tools: [],
            };
            if (existing >= 0) mcpServers[existing] = entry;
            else mcpServers.push(entry);
            return s;
          },
          delete: async () => {},
          reconnect: async () => {},
          logs: async () => ["server started"],
          setToolPolicy: async () => {},
          startOAuth: async () => "https://example.com/oauth",
          test: async (input: unknown) => ({ tools: [{ name: "search", qualifiedName: "mcp__demo__search", description: "Search the web", serverId: (input as { id: string }).id, serverName: "Demo", inputSchema: {} }, { name: "extract", qualifiedName: "mcp__demo__extract", description: "Extract page content", serverId: (input as { id: string }).id, serverName: "Demo", inputSchema: {} }], needsAuth: false }) as never,
          callTool: async () => ({ ok: true }),
          readResource: async () => ({ uri: "ui://demo", text: "<div>App</div>" }),
        },
        artifacts: {
          get: async (id: string, version: number) => {
            const rec = artifacts[id];
            const found =
              rec?.versions.find((v) => v.version === version) ?? rec?.versions[rec.versions.length - 1];
            return { artifact: rec?.artifact, version: found };
          },
          listByConversation: async () => [],
          listVersions: async (id: string) => artifacts[id]?.versions ?? [],
        },
        attachments: {
          addFiles: async () => [],
          pickFiles: async () => [],
          readDataURL: async () => "",
        },
        skills: {
          list: async () => ({
            skills: [
              {
                name: "pdf-writer",
                description: "Generate formatted PDF reports",
                dir: "/Users/test/.agents/skills/pdf-writer",
                source: "installed",
                enabled: true,
                hasScripts: true,
              },
            ],
            conflicts: [],
            linkedDirs: [],
            installedDir: "/Users/test/Library/Application Support/ai-chatbot/skills",
          }),
          detectFolders: async () => [],
          setEnabled: async () => {},
          previewInstall: async () => ({}),
          install: async () => ({}),
          searchSkillsSh: async () => [{ id: "acme/kit/pdf-tools", name: "pdf-tools", source: "acme/kit", installs: 1200 }],
          previewRemote: async (source: string) => ({
            source,
            url: "https://github.com/acme/kit",
            commit: "0123456789abcdef0123456789abcdef01234567",
            candidates: [
              {
                relPath: "skills/pdf-tools",
                installed: false,
                preview: {
                  skill: { name: "pdf-tools", description: "Work with PDFs", dir: "", source: "installed", enabled: true, hasScripts: false },
                  files: [],
                  hasScripts: false,
                },
              },
              {
                relPath: "skills/pdf-writer",
                installed: true,
                preview: {
                  skill: { name: "pdf-writer", description: "Generate formatted PDF reports", dir: "", source: "installed", enabled: true, hasScripts: true },
                  files: ["scripts/run.sh"],
                  hasScripts: true,
                },
              },
            ],
          }),
          installRemote: async (source: string, commit: string, relPaths: string[]) => {
            (window as unknown as { __REMOTE_INSTALL__?: unknown }).__REMOTE_INSTALL__ = { source, commit, relPaths };
            return {
              installed: [{ name: "pdf-tools", description: "Work with PDFs", dir: "/x/pdf-tools", source: "installed", enabled: true, hasScripts: false }],
              failed: [],
            };
          },
          uninstall: async () => {},
          addFolder: async () => {},
          removeFolder: async () => {},
          pickFolder: async () => "",
          pickInstallSource: async () => "",
          reveal: async () => {},
        },
        workspace: {
          openFile: async () => {},
          revealFile: async () => {},
        },
        settings: {
          get: async () => ({
            settings: {
              defaultModel: { provider: "anthropic", model: "claude-sonnet-4-6" },
              maxSteps: 20,
              runCommandEnabled: true,
              allowedReadPaths: [],
              linkedSkillDirs: [],
            },
            searchKeyConfigured: { tavily: false, exa: false, brave: false },
          }),
          update: async (input: { settings: unknown }) => ({
            settings: input.settings,
            searchKeyConfigured: { tavily: false, exa: false, brave: false },
          }),
          openSettingsWindow: async () => {},
        },
        events: {
          conversationChanged: () => () => {},
          runState: () => () => {},
          mcpStatus: () => () => {},
          modelsChanged: () => () => {},
          skillsChanged: () => () => {},
          settingsChanged: () => () => {},
          updateAvailable: () => () => {},
          uiAction: () => () => {},
        },
      };

      (window as unknown as { __CHATBOT_BRIDGE__?: unknown }).__CHATBOT_BRIDGE__ = bridge;
      (window as unknown as { mygo?: unknown }).mygo = { secretToken: "TOP-SECRET-BRIDGE" };
    },
    {
      modeArg: mode,
      maliciousHtml: MALICIOUS_ARTIFACT_HTML,
      convBranchId: CONV_BRANCH_ID,
      userMsgId: USER_MSG_ID,
      branch1Id: ASSISTANT_BRANCH_1,
      branch2Id: ASSISTANT_BRANCH_2,
    },
  );
}

test.describe("Murmur desktop E2E (WebKit)", () => {
  test("1. streams reasoning, Markdown/math/code, inline citation, and auto-opens sandboxed Artifact panel", async ({
    page,
  }) => {
    await installE2EBridge(page, "streaming");
    await page.goto("/");

    const input = page.getByTestId("composer-input");
    await input.fill("Explain mass-energy equivalence and build a demo artifact");
    await page.getByTestId("send-btn").click();

    // The thinking folds into one line once the answer is in; opened, it shows the thought.
    await page.getByTestId("worked-for").first().getByRole("button").click();
    await expect(page.getByTestId("thought-body").first()).toContainText("Analyzing query and building artifact.");
    const citation = page.getByTestId("citation-badge-1");
    await expect(citation).toBeVisible();
    await expect(citation).toHaveAttribute("href", "https://example.com/spec");

    const panel = page.getByTestId("artifact-panel");
    await expect(panel).toBeVisible();
    const iframe = page.getByTestId("artifact-sandbox-iframe");
    await expect(iframe).toHaveAttribute("sandbox", "allow-scripts");

    const frame = page.frameLocator('[data-testid="artifact-sandbox-iframe"]');
    await expect(frame.locator("#art-h1")).toHaveText("Demo Artifact v2");
  });

  test("2. handles skills, tool approval continuation, branch switching, and 6-tab Settings with MCP import preview", async ({
    page,
  }) => {
    await installE2EBridge(page, "approval");
    await page.goto("/");

    const input = page.getByTestId("composer-input");
    await input.fill("Read /tmp/notes.md");
    await page.getByTestId("send-btn").click();

    await page.getByTestId("worked-for").first().getByRole("button").click();
    await expect(page.getByTestId("work-turns").first()).toContainText(/Used skill\s*pdf-writer/);
    await expect(page.getByTestId("tool-approval-actions")).toBeVisible();
    await page.getByTestId("tool-approval-actions").getByRole("button", { name: "Allow", exact: true }).click();

    await expect(page.getByText("Done reading /tmp/notes.md.")).toBeVisible();

    const sent = await page.evaluate(
      () => (window as unknown as { __SENT_REQUESTS__?: Array<{ trigger: string; approvals?: unknown[] }> }).__SENT_REQUESTS__ ?? [],
    );
    expect(sent.some((r) => r.trigger === "continue" && Array.isArray(r.approvals) && r.approvals.length === 1)).toBe(true);

    await page.getByTestId(`sidebar-conv-${CONV_BRANCH_ID}`).click();
    await expect(page.getByText("Branch one response.")).toBeVisible();
    await page.getByRole("button", { name: "Next branch" }).click();
    await expect(page.getByText("Branch two alternate response.")).toBeVisible();

    // Pin the open chat from the header menu; it moves into the Pinned group.
    await page.getByTestId("chat-actions").click();
    await page.getByRole("menuitem", { name: "Pin" }).click();
    await expect(page.getByTestId("sidebar-group-pinned")).toBeVisible();

    // ⌘K opens the command palette; Escape closes it.
    await page.keyboard.press("ControlOrMeta+k");
    await expect(page.getByTestId("command-palette")).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(page.getByTestId("command-palette")).toHaveCount(0);

    // A temporary chat with instructions sends both with its first message.
    await page.getByTestId("new-chat-btn").click();
    await page.getByTestId("temporary-toggle").click();
    await expect(page.getByTestId("welcome-greeting")).toContainText("Temporary chat");
    await page.getByTestId("instructions-btn").click();
    await page.getByTestId("instructions-input").fill("Answer in one line.");
    await page.getByTestId("instructions-save").click();
    await page.getByTestId("composer-input").fill("A question I don't want kept");
    await page.getByTestId("send-btn").click();
    await expect
      .poll(async () =>
        page.evaluate(() => {
          const reqs = (window as unknown as { __SENT_REQUESTS__?: Array<{ temporary?: boolean; systemPrompt?: string }> }).__SENT_REQUESTS__ ?? [];
          const last = reqs[reqs.length - 1];
          return last ? { temporary: last.temporary, systemPrompt: last.systemPrompt } : null;
        }),
      )
      .toEqual({ temporary: true, systemPrompt: "Answer in one line." });

    await page.getByTestId("open-settings-btn").click();
    await expect(page.getByTestId("settings-view")).toBeVisible();

    for (const tab of ["providers", "models", "mcp", "skills", "search", "general"] as const) {
      await page.getByTestId(`settings-tab-${tab}`).click();
      await expect(page.getByTestId(`settings-panel-${tab}`)).toBeVisible();
    }

    await page.getByTestId("settings-tab-models").click();
    await page.getByTestId("models-search").fill("haiku");
    await expect(page.getByTestId("model-row-claude-haiku-4-5")).toBeVisible();
    await expect(page.getByTestId("model-row-claude-sonnet-4-6")).toHaveCount(0);
    await page.getByTestId("models-search").fill("");

    // Install a skill from GitHub: preview, keep the preselection, install the previewed commit.
    await page.getByTestId("settings-tab-skills").click();
    await page.getByTestId("skills-add-btn").click();
    await page.getByTestId("skills-add-github").click();
    await expect(page.getByTestId("skills-github-fetch")).toBeDisabled();
    await page.getByTestId("skills-github-input").fill("https://github.com/acme/kit");
    await page.getByTestId("skills-github-fetch").click();
    await expect(page.getByTestId("skills-remote-preview")).toContainText("0123456");
    await expect(page.getByLabel("Install pdf-tools")).toBeChecked();
    await expect(page.getByLabel("Install pdf-writer")).toBeDisabled();
    await page.getByTestId("skills-remote-install").click();
    await expect(page.getByTestId("skills-remote-preview")).toHaveCount(0);
    expect(await page.evaluate(() => (window as unknown as { __REMOTE_INSTALL__?: unknown }).__REMOTE_INSTALL__)).toEqual({
      source: "https://github.com/acme/kit",
      commit: "0123456789abcdef0123456789abcdef01234567",
      relPaths: ["skills/pdf-tools"],
    });

    await page.getByTestId("settings-tab-mcp").click();

    // Add a remote server by hand, with an auth header, and test it before saving.
    await page.getByTestId("mcp-add-btn").click();
    await expect(page.getByRole("menuitem", { name: /From Claude Desktop/ })).toBeVisible();
    await page.getByTestId("mcp-add-manual").click();
    await page.getByRole("radio", { name: "Streamable HTTP" }).click();
    await page.getByTestId("mcp-name-input").fill("Tavily Search");
    await expect(page.getByTestId("mcp-id-input")).toHaveValue("tavily-search");
    await page.getByTestId("mcp-url-input").fill("https://mcp.tavily.com/mcp/");
    await page.getByRole("radio", { name: "Headers" }).click();
    await page.getByLabel("Bearer … 1").fill("Bearer tvly-secret");
    await page.getByTestId("mcp-test-btn").click();
    await expect(page.getByTestId("mcp-test-result")).toContainText("extract");
    await page.getByTestId("mcp-save-btn").click();
    await expect(page.getByTestId("mcp-server-tavily-search")).toBeVisible();
    const saved = await page.evaluate(() => (window as unknown as { __SAVED_MCP__?: unknown[] }).__SAVED_MCP__ ?? []);
    expect(saved).toContainEqual({
      id: "tavily-search",
      name: "Tavily Search",
      enabled: true,
      autoApprove: false,
      transport: { kind: "http", url: "https://mcp.tavily.com/mcp/", auth: { kind: "headers", headers: { Authorization: "Bearer tvly-secret" } } },
    });

    // A pasted command line is split into command and arguments.
    await page.getByTestId("mcp-add-btn").click();
    await page.getByTestId("mcp-add-manual").click();
    await page.getByTestId("mcp-command-input").fill("npx -y @modelcontextprotocol/server-memory");
    await page.getByTestId("mcp-command-input").blur();
    await expect(page.getByTestId("mcp-command-input")).toHaveValue("npx");
    await expect(page.getByTestId("mcp-args-input")).toHaveValue("-y\n@modelcontextprotocol/server-memory");
    await page.getByRole("button", { name: "Cancel" }).click();

    await page.getByTestId("mcp-add-btn").click();
    await page.getByTestId("mcp-add-json").click();
    await page
      .getByTestId("mcp-import-json-input")
      .fill(
        JSON.stringify({
          mcpServers: {
            filesystem: { command: "npx", args: ["-y", "@modelcontextprotocol/server-filesystem", "/tmp"] },
          },
        }),
      );
    await page.getByTestId("mcp-preview-import-btn").click();

    const previewTable = page.getByTestId("mcp-import-preview-table");
    await expect(previewTable).toBeVisible();
    await expect(previewTable).toContainText("npx");
    await expect(previewTable).toContainText("@modelcontextprotocol/server-filesystem /tmp");

    await page.getByTestId("mcp-confirm-import-btn").click();
    await expect(page.getByTestId("mcp-server-filesystem")).toBeVisible();
  });

  test("4. title bar regions move the window: MyGo reads --app-region, since WebKit has no -webkit-app-region", async ({
    page,
  }) => {
    await installE2EBridge(page, "streaming");

    // MyGo's bridge (packages/bridge/src/bridge.ts) asks the pressed element for the
    // inherited --app-region, and only engines that support it for -webkit-app-region.
    const probe = () =>
      page.evaluate(() => {
        const regions = [...document.querySelectorAll<HTMLElement>(".macos-drag")];
        return {
          nativeSupported: CSS.supports("-webkit-app-region", "drag"),
          regions: regions.map((el) => {
            const r = el.getBoundingClientRect();
            const hit = document.elementFromPoint(r.left + 4, r.top + 4)!;
            return getComputedStyle(hit).getPropertyValue("--app-region").trim();
          }),
        };
      });

    await page.goto("/");
    await expect(page.getByTestId("composer-input")).toBeVisible();
    const chat = await probe();
    expect(chat.nativeSupported).toBe(false);
    expect(chat.regions.length).toBeGreaterThanOrEqual(2);
    expect(chat.regions).toEqual(chat.regions.map(() => "drag"));

    await page.getByTestId("open-settings-btn").click();
    await expect(page.getByTestId("settings-panel-providers")).toBeVisible();
    const settings = await probe();
    expect(settings.regions.length).toBeGreaterThanOrEqual(2);
    expect(settings.regions).toEqual(settings.regions.map(() => "drag"));
  });

  test("3. Artifact Sandbox Security Gauntlet blocks parent DOM, window.mygo, mygo://, file://, and top navigation in real WebKit", async ({
    page,
  }) => {
    await installE2EBridge(page, "gauntlet");

    await page.addInitScript(() => {
      if (window !== window.top) return;
      window.addEventListener("message", (ev) => {
        if (ev.data && ev.data.source === "security-gauntlet") {
          (window as unknown as { __GAUNTLET_RESULTS__?: unknown }).__GAUNTLET_RESULTS__ = ev.data.results;
        }
      });
    });

    await page.goto("/");
    const initialUrl = page.url();

    await page.getByTestId(`sidebar-conv-${CONV_BRANCH_ID}`).click();
    await page.getByTestId("artifact-card-art-gauntlet").click();

    const iframe = page.getByTestId("artifact-sandbox-iframe");
    await expect(iframe).toBeVisible();
    const sandboxAttr = await iframe.getAttribute("sandbox");
    expect(sandboxAttr).toBe("allow-scripts");
    expect(sandboxAttr).not.toContain("allow-same-origin");

    await page.waitForFunction(
      () => Boolean((window as unknown as { __GAUNTLET_RESULTS__?: unknown }).__GAUNTLET_RESULTS__),
      null,
      { timeout: 10_000 },
    );

    const results = await page.evaluate(
      () =>
        (window as unknown as {
          __GAUNTLET_RESULTS__?: {
            parentDom: string;
            mygoAccess: string;
            fetchMygo: string;
            fetchFile: string;
            topNavigation: string;
          };
        }).__GAUNTLET_RESULTS__,
    );

    expect(results?.parentDom).toBe("blocked");
    expect(results?.mygoAccess).toBe("blocked");
    expect(results?.fetchMygo).toBe("blocked");
    expect(results?.fetchFile).toBe("blocked");
    expect(results?.topNavigation).toBe("blocked");
    expect(page.url()).toBe(initialUrl);
  });
});
