# Murmur

<img src="resources/icon.png" width="96" alt="Murmur app icon">

Murmur is a macOS 13+ desktop AI chat client built with Go, MyGo (`v1.0.0-beta.12`), and React 19 in a single process. Go owns persistence, provider requests, tool execution, MCP connections, and secrets. React renders the desktop interface inside the macOS system WebView over generated TypeScript bindings and `mygo.Channel` streams.

The app was first called AI Chatbot. The repository, Go module path, bundle identifier (`dev.imcurie.aichatbot`) and URL scheme (`aichatbot://`) keep that name, so Keychain items and OAuth callbacks carry over. On first launch Murmur moves `~/Library/Application Support/AI Chatbot` to `~/Library/Application Support/Murmur` (`app/datadir.go`).

## Core capabilities

The application implements the following subsystems across `internal/`, `app/`, and `web/`.

| Area | Implemented capabilities | Key locations |
| --- | --- | --- |
| Multi-turn branching chat | Streaming responses over `mygo.Channel`, collapsible reasoning blocks, content-addressed image and PDF attachments, message editing and regeneration as tree branches, SQLite FTS5 search, and automatic title generation. | `internal/chat`, `internal/store`, `internal/attach`, `web/src/features/thread` |
| Providers | Seven provider kinds (`anthropic`, `openai`, `google`, `deepseek`, `openrouter`, `ollama`, `openai-compatible`) routed through four official SDK adapters (`anthropic-sdk-go`, `openai-go/v3`, `genai`). API keys live in macOS Keychain via `mygo.Secrets`. | `internal/provider`, `app/provider_service.go`, `web/src/features/settings` |
| Web search and citations | Provider-native web search for Anthropic, OpenAI Responses, and Gemini, plus fallback `web_search` (Tavily, Exa, or Brave) and `web_fetch` tools that emit `source-url` citations. | `internal/tools/websearch`, `internal/tools/webfetch`, `internal/provider` |
| Persistent MCP client | Long-lived connections via `modelcontextprotocol/go-sdk`, stdio and Streamable HTTP transports, OAuth 2.1 with `aichatbot://oauth/callback` deep links, `mcpServers` JSON import from Claude Desktop and Cursor, per-tool approval policies, stderr log capture, and MCP Apps `ui://` rendering. | `internal/mcp`, `app/mcp_service.go`, `web/src/features/artifact` |
| Sandboxed Artifacts | `create_artifact` and `update_artifact` tools for `html`, `react`, `svg`, `mermaid`, and `markdown` with version history. Content renders in an opaque-origin `iframe` (`sandbox="allow-scripts"`) with strict CSP and host `OnWillNavigate` blocking. | `internal/tools/artifact`, `app/artifact_service.go`, `web/src/features/artifact` |
| Agent Skills and command sandbox | `agentskills.io` discovery from installed and linked folders (`~/.agents/skills` and `~/.claude/skills` are detected and suggested in **Settings** via `SkillService.DetectFolders`), slash (`/`) invocation, `load_skill` and `read_skill_file` tools, and `run_command` execution inside macOS Seatbelt (`sandbox-exec`) with workspace-only writes and default network denial. | `internal/skills`, `internal/tools/skill`, `internal/tools/command`, `internal/sandbox` |

## Repository layout

Run `find . -maxdepth 3 -not -path '*/.git*' -not -path '*/node_modules*' -not -path './web/dist*' | sort` to inspect the live tree.

```text
.
├── .audit/
│   └── rewrite-decisions.tsv   # Append-only rewrite decision trail
├── .github/
│   └── workflows/
│       └── ci.yml              # macOS CI workflow
├── app/                        # MyGo service bindings, events, desktop windows, apptest suite
├── cmd/
│   ├── chatbot/                # Desktop application entrypoint
│   └── record/                 # CLI for recording live provider SSE fixtures
├── docs/
│   ├── design.md               # Architecture and interaction design
│   ├── development.md          # Developer workflows, testing, fixtures, and packaging
│   └── rewrite-prd.md          # Product requirements and technology selection
├── internal/
│   ├── attach/                 # Content-addressed attachment store
│   ├── chat/                   # RunManager, multi-step tool loop, approval continuation, titles
│   ├── domain/                 # Shared IDs, messages, parts, and configuration types
│   ├── mcp/                    # Persistent MCP manager, transports, OAuth 2.1, config import
│   ├── provider/               # Adapter registry and four official SDK adapters
│   │   ├── anthropic/
│   │   ├── core/
│   │   ├── gemini/
│   │   ├── openaichat/
│   │   └── openairesponses/
│   ├── sandbox/                # macOS Seatbelt policy generator and command runner
│   ├── secrets/                # SecretStore interface and in-memory test store
│   ├── shellenv/               # macOS login shell environment loader
│   ├── skills/                 # Agent Skills parser, catalog, and installer
│   ├── store/                  # SQLite WAL store, FTS5 search, embedded goose migrations
│   ├── stream/                 # AI SDK UIMessageChunk types and stream Assembler
│   └── tools/                  # Tool registry, approval policies, and five built-in tools
│       ├── artifact/
│       ├── command/
│       ├── skill/
│       ├── webfetch/
│       └── websearch/
├── testdata/
│   ├── fixtures/               # Recorded provider SSE exchanges and expected chunks
│   └── stream-contract.json    # Cross-language UIMessageChunk contract fixture
├── web/
│   ├── e2e/                    # Playwright WebKit E2E and Artifact sandbox security tests
│   └── src/
│       ├── bridge/             # Generated MyGo client (mygo.ts) and ChannelChatTransport
│       ├── features/           # artifact, command, composer, settings, sidebar, thread
│       ├── parts/              # Message part renderers and registry
│       ├── stores/             # Zustand UI state stores
│       └── ui/                 # Base UI components
├── go.mod
└── mygo.config.ts
```

## Prerequisites

Install these tools on macOS before building or running tests:

- macOS 13 or later
- Go 1.27.5 or later
- Node.js 24 or later
- pnpm 10 or later

## Quick start

1. Install frontend dependencies:

```bash
pnpm --dir web install
```

2. Build the frontend assets:

```bash
pnpm --dir web run build
```

3. Build the desktop binary:

```bash
CGO_ENABLED=0 go build ./cmd/chatbot
```

4. Launch the desktop binary in local fixture mode without live provider API keys:

```bash
MYGO_FRONTEND_DIST=web/dist CHATBOT_FIXTURE_MODE=1 ./chatbot
```

Passing `MYGO_FRONTEND_DIST=web/dist` serves the built frontend bundle from disk when you run a bare Go binary outside `mygo dev` or `mygo build`. In fixture mode, open **Settings**, save any provider entry, and refresh models so `fixture-chat` appears in the model selector.

## Run tests

Run the Go, frontend unit, and Playwright WebKit E2E suites from the repository root.

1. Run Go unit, race, `apptest`, and macOS Seatbelt tests:

```bash
go test -race ./...
```

2. Run frontend Vitest unit and stream contract tests:

```bash
pnpm --dir web run test
```

3. Install the Playwright WebKit browser once and run the E2E suite:

```bash
pnpm --dir web exec playwright install webkit
pnpm --dir web run test:e2e
```

## Documentation

- [Development guide](docs/development.md) for binding generation, test commands, SSE fixture recording, smoke mode, packaging, and architecture boundaries.
- [Product requirements](docs/rewrite-prd.md) for scope, dependency choices, and milestones.
- [Architecture design](docs/design.md) for window layout, data model, and runtime flows.
- [Rewrite decision trail](.audit/rewrite-decisions.tsv) for the append-only record of rewrite PRs, verification runs, and fixes.

## Manual acceptance and release prerequisites

Automated CI verifies Go tests, generated binding sync, frontend unit tests, and Playwright WebKit E2E tests including the Artifact sandbox security gauntlet. The following checks require user credentials outside CI:

- Live provider verification against Anthropic, OpenAI, Google, DeepSeek, OpenRouter, or a custom endpoint using your own API keys, plus a local Ollama server check.
- Live remote MCP OAuth 2.1 login and `aichatbot://oauth/callback` deep-link verification against an OAuth-protected MCP server.
- Apple Developer Program code signing, `xcrun notarytool` notarization, universal `.app` and `.dmg` packaging, and Gatekeeper verification on a clean Mac.
