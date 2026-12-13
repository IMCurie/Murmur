# Development guide

This guide covers day-to-day commands for building, testing, recording provider fixtures, running fixture smoke mode, and packaging macOS releases of AI Chatbot.

## Regenerate TypeScript bindings

Whenever you change exported methods, request structs, or events in `app/`, regenerate `web/src/bridge/mygo.ts` directly from Go.

```bash
MYGO_GENERATE=web/src/bridge/mygo.ts CGO_ENABLED=0 go run ./cmd/chatbot
```

When `MYGO_GENERATE` is set, `cmd/chatbot/main.go` binds `app.NewPlaceholderRuntime` and exits after writing the generated TypeScript file without opening a database or window.

Confirm that the committed bindings match the Go definitions:

```bash
git diff --exit-code web/src/bridge/mygo.ts
```

CI runs this exact check on every pull request and fails when `web/src/bridge/mygo.ts` is out of date.

## Run Go tests and checks

Run static analysis across all Go packages:

```bash
CGO_ENABLED=0 go vet ./...
```

Run the full Go test suite with the race detector and no test caching:

```bash
go test -count=1 -race ./...
```

Run the MyGo `apptest` integration suite in `app/`, which exercises all bound services, typed events, and desktop lifecycle hooks through `apptest.Run`:

```bash
go test -count=1 -race ./app/...
```

Run the live macOS Seatbelt (`sandbox-exec`) isolation tests in `internal/sandbox/`:

```bash
go test -count=1 -v ./internal/sandbox/...
```

Run the Seatbelt tests from a normal macOS shell, not inside another sandboxed environment. macOS blocks nested `sandbox-exec` profile transitions.

Confirm that `internal/` does not import `github.com/egoist/mygo`:

```bash
grep -rn '"github.com/egoist/mygo' internal/
```

That command must print nothing.

Verify that both Go binaries compile cleanly:

```bash
CGO_ENABLED=0 go build ./cmd/chatbot ./cmd/record
```

## Run frontend unit and Playwright WebKit E2E tests

Install locked frontend dependencies:

```bash
pnpm --dir web install --frozen-lockfile
```

Run TypeScript type checking and the Vitest suite, including the `testdata/stream-contract.json` contract test:

```bash
pnpm --dir web run typecheck
pnpm --dir web run test
```

Build the production frontend bundle that `vite preview` serves during E2E tests:

```bash
pnpm --dir web run build
```

Install the Playwright WebKit browser once on your machine, then run the WebKit E2E suite in `web/e2e/app.spec.ts`:

```bash
pnpm --dir web exec playwright install webkit
pnpm --dir web run test:e2e
```

The Playwright suite tests streaming chat, conversation branching, tool approval continuation, and five Artifact sandbox security checks inside WebKit.

## Record real provider SSE fixtures

Use `cmd/record` to proxy a live provider API call, capture the raw HTTP response and Server-Sent Events stream, and save expected `stream.Chunk` output under `testdata/fixtures/<provider>/<scenario>/`.

`cmd/record/main.go` accepts these flags:

| Flag | Default | Description |
| --- | --- | --- |
| `-provider` | (required) | One of `anthropic`, `openairesponses`, `openaichat`, or `gemini`. |
| `-scenario` | `plain-text` | One of `plain-text`, `reasoning`, `web-search`, `tool-call`, `multi-step-tool`, or `image-input`. |
| `-model` | Per-provider default | Override the default model ID (`claude-sonnet-4-5-20250929`, `gpt-4.1-mini`, `deepseek-chat`, or `gemini-2.5-flash`). |
| `-base-url` | Per-provider default | Override the upstream base URL. |
| `-api-key` | Environment variable | API key. When omitted, `cmd/record` reads `ANTHROPIC_API_KEY`, `OPENAI_API_KEY`, `DEEPSEEK_API_KEY` or `OPENAI_API_KEY`, or `GEMINI_API_KEY` or `GOOGLE_API_KEY`. |
| `-out` | `testdata/fixtures` | Output directory for recorded fixtures. |

Single-step recordings write `response.sse`, `meta.json`, and `expected_chunks.json`. Multi-step tool recordings write `step_1.sse`, `step_1.meta.json`, `step_2.sse`, `step_2.meta.json`, and `expected_chunks.json`.

Example command for recording an Anthropic reasoning fixture:

```bash
ANTHROPIC_API_KEY=your-key go run ./cmd/record -provider anthropic -scenario reasoning
```

Re-run the adapter fixture tests after recording:

```bash
go test -count=1 ./internal/provider/...
```

## Run fixture smoke mode and local development

Start the desktop app with `MYGO_FRONTEND_DIST=web/dist` and `CHATBOT_FIXTURE_MODE=1` to exercise the full MyGo window, SQLite persistence, attachments, and tool loop without live API keys:

```bash
pnpm --dir web run build
MYGO_FRONTEND_DIST=web/dist CHATBOT_FIXTURE_MODE=1 CGO_ENABLED=0 go run ./cmd/chatbot
```

Passing `MYGO_FRONTEND_DIST=web/dist` tells MyGo to serve the built assets from disk instead of returning `404 No frontend` on a bare Go binary. In fixture mode, open **Settings**, save any provider entry, and refresh models so `fixture-chat` appears in the model selector.

In fixture mode, `app/fixture_adapter.go` exposes a `fixture-chat` model with deterministic prompts:

- Any ordinary prompt echoes `Fixture response: <prompt>`.
- Including `create artifact` calls `create_artifact` with a sample HTML card.
- Including `run command` calls `run_command` with `echo fixture`.
- Including `slow` streams 20 delayed chunks so you can test mid-stream cancellation.

To run the app with Vite hot reload during UI work, start the pinned MyGo CLI:

```bash
go run github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.12 dev
```

## Package, sign, and notarize a universal macOS release

Release builds use the pinned `mygo` CLI (`v1.0.0-beta.12`) and `mygo.config.ts`, which writes `darwin/universal` artifacts to `build/darwin-universal/`.

1. Install the pinned `mygo` CLI:

```bash
go install github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.12
```

2. Build an ad-hoc signed universal `.app` and `.dmg` for local testing without Apple notarization:

```bash
mygo build -platform darwin/universal -sign - -skip-notarize
```

3. For public distribution, store Apple Developer Program notary credentials in your macOS Keychain:

```bash
xcrun notarytool store-credentials notary --apple-id "<apple-id>" --team-id "<team-id>" --password "<app-specific-password>"
```

4. Add `signingIdentity` and `notarize: { keychainProfile: "notary" }` under `macos` in `mygo.config.ts`, then build, sign, notarize, and staple the universal `.app` and `.dmg`:

```bash
mygo build -platform darwin/universal -sign "Developer ID Application: <Your Name> (<TEAMID>)"
```

5. Verify the signature and Gatekeeper assessment before shipping:

```bash
codesign --verify --deep --strict "build/darwin-universal/AI Chatbot.app"
spctl --assess --type execute --verbose "build/darwin-universal/AI Chatbot.app"
```

Do not enable Mac App Store App Sandbox entitlements on the bundle. `internal/sandbox` launches nested `sandbox-exec` subprocesses for `run_command`, which requires direct distribution outside the Mac App Store.

## Architecture boundaries

Keep dependencies flowing in one direction across the three layers.

| Layer | Allowed dependencies | Forbidden dependencies or state | Responsibilities | Enforcement |
| --- | --- | --- | --- | --- |
| `internal/` | Go standard library, official provider and MCP SDKs, `modernc.org/sqlite`, `goose`, `yaml/v3` | Any import of `github.com/egoist/mygo` | Domain types, SQLite store, attachments, provider adapters, chat `RunManager`, MCP manager, skills, built-in tools, and Seatbelt sandbox. | CI `grep -rn '"github.com/egoist/mygo' internal/` check |
| `app/` | `internal/*`, `github.com/egoist/mygo` | Business logic duplicated from `internal/` | Validate IPC inputs, map Go errors, wire `mygo.Secrets`, desktop windows, menus, deep links, bind services via `mygo.Bind`, and broadcast `mygo.Event` updates. | `app/apptest_main_test.go` and `MYGO_GENERATE` diff check |
| `web/` | Generated `web/src/bridge/mygo.ts`, `mygo-runtime`, `ai`, `@ai-sdk/react`, React UI packages | Direct Go internals, or storing chat history, settings, or API keys in `localStorage` | React 19 views, Zustand UI-only state, `ChannelChatTransport`, and the opaque-origin Artifact and MCP Apps `iframe` sandbox. | `pnpm --dir web run typecheck`, Vitest, and Playwright WebKit E2E |
