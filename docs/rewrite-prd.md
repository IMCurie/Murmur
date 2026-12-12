# ai-chatbot 重写 PRD

日期 2026-12-12。基线代码为 `main@e21ea8d`，最后一次提交在 2025-09-28。

## 1. 目标

做一个 macOS 桌面 AI 对话客户端，体验对标 Claude Desktop。暂时只支持 macOS 13 以上，不做网页版，也不做 Windows 和 Linux。后端用 Go，界面用 React，两者跑在同一个 MyGo 应用进程里。核心能力有五项：

- 流畅的多轮对话，包括推理过程、附件、编辑和重新生成。
- 接入多家模型 Provider，支持用户自带 Key，也支持本地模型。
- 联网搜索，由模型自己决定何时搜、搜几次，回答里带引用。
- MCP 和 Artifact。MCP 要支持本地 stdio 服务和带 OAuth 的远程服务。Artifact 指在沙箱里预览模型生成的网页、React 组件、SVG 和图表。
- 技能。兼容 Agent Skills 开放规范，可以直接使用 Claude Code 等客户端的技能目录；技能里的脚本在本机沙箱里执行。

衡量标准是一个用户装好应用、填一个 Key、导入已有的 `mcpServers` 配置，五分钟内能完成"搜索 + 调 MCP 工具 + 产出可预览网页"的完整一轮对话。

## 2. 结论

建议重写，不建议在现有代码上迁移。现有代码约 6.7k 行，问题不在依赖版本，而在几个基础假设上。

- 形态是 Next.js Web 应用。它无法启动本地 stdio MCP 进程，也无法安全保存 Key。
- Key 每次请求都随 body 发到服务端。
- 消息只持久化纯文本，工具调用和搜索来源刷新后丢失。
- 搜索是"先搜再塞进 system prompt"的预处理，模型不能主动搜索。
- Artifact 完全没有实现。

这些都是数据模型和运行位置层面的问题，换依赖版本修不好。可复用的只有对 Provider 和 MCP 配置项的产品理解，代码本身没有保留价值。

## 3. 现状诊断

| 领域 | 现状 | 证据 | 影响 |
| --- | --- | --- | --- |
| Key 安全 | AES 密钥硬编码为常量，等于明文 | `lib/store.ts:108` | 任何能读 localStorage 的脚本都能解出 Key |
| Key 传输 | 每次请求把所有 Key 放进 body 发给 `/api/chat` | `app/api/chat/route.ts:66-73` | 部署到公网后 Key 经过你的服务器 |
| 持久化 | zustand `persist` 存 localStorage；`ChatMessage` 只有 `content: string` | `lib/store.ts:9-14`、`components/chat.tsx:144-158` | 工具调用、来源、推理在刷新后丢失。中途中止的回复不保存 |
| 搜索 | 前端先调 Tavily，用用户原句作查询词，再把结果拼进 system prompt | `components/chat.tsx:170`、`app/api/chat/route.ts:262-306` | 模型不能改写查询，不能多轮搜索，不需要搜时也会搜 |
| MCP 传输 | 只支持 Streamable HTTP 和 SSE，不支持 stdio，没有 OAuth | `lib/mcp-client.ts:9-12,70` | 大多数现成 MCP 服务是本地 stdio 进程，用不了 |
| MCP 连接 | 每条消息都重新连接、重新拉工具列表，回复结束后关闭 | `app/api/chat/route.ts:308-325` | 每轮多出握手延迟，有状态的服务无法使用 |
| 工具循环 | `stepCountIs(4)`，`maxDuration = 30` 秒，没有工具审批 | `app/api/chat/route.ts:76,371` | 稍长的 agent 任务会被截断。危险工具直接执行 |
| Artifact | 未实现 | 全仓库无 iframe 或 sandbox 相关代码 | 核心目标缺失 |
| Provider | 5 家写死在 `switch` 中，没有通用 OpenAI 兼容入口，没有模型能力元数据 | `app/api/chat/route.ts:153-245`、`lib/models.ts` | 接不了 Ollama、DeepSeek、LM Studio。无法按能力开关图片和推理 |
| 推理与多模态 | 未实现 | README Roadmap | 主流模型都有推理输出和图片输入 |
| 代码结构 | 两个超大文件 | `components/api-settings-dialog.tsx` 1513 行，`lib/store.ts` 1015 行 | 改一处容易牵动全身 |
| 工程 | 没有测试和 CI；`next lint` 在 Next.js 16 已移除 | `package.json` | 无回归保障 |

## 4. 一年间的外部变化

这些变化直接影响设计选择。

- **AI SDK 7**（2026-06）。前端的 `useChat` 和 UI 消息流协议是这次方案的前后端数据格式。7.x 增加了工具审批、消息排队和 MCP Apps 渲染。
- **MCP 规范 2026-07-28**。协议改为无状态，去掉 initialize 握手和 `Mcp-Session-Id`。远程服务正式成为 OAuth 2.1 资源服务器。HTTP+SSE 传输被标记为废弃。stdio 继续支持。
- **MCP Apps**（2026-01 成为官方扩展）。工具可以通过 `ui://` 资源返回 HTML，由客户端在沙箱 iframe 中渲染。Claude 和 ChatGPT 都已支持。它和 Artifact 用的是同一种渲染机制。
- **Provider 原生搜索**。Anthropic、OpenAI（Responses API）、Gemini 都提供在服务端执行的搜索工具，结果带来源，不需要客户端执行。
- **Go 的 AI 生态成熟了**。OpenAI、Anthropic、Google 都有官方 Go SDK，官方 MCP Go SDK 是 Tier 1 SDK。桌面端有了 MyGo（2026-09 发布）。
- **Agent Skills 成为开放规范**（agentskills.io）。一个技能是一个带 `SKILL.md` 的目录，可以附带脚本和参考资料，客户端按需把它加载进上下文。同一个技能目录可以在 Claude Code 和其他支持这个规范的客户端之间共用。
- **UI 组件**。base-ui 提供无样式、可访问的基础组件。流式 Markdown 有 Streamdown。Vercel 的 AI Elements 演示了如何把消息、推理、工具调用、来源映射成组件，可以作为参考。

## 5. 架构决策

### 5.1 一个进程，三层代码

整个应用是一个 MyGo 程序：

- **`internal/`**：纯 Go 业务代码，包括模型调用、工具循环、MCP、存储。它不引用 MyGo，可以脱离窗口直接用 `go test` 测试。
- **`app/`**：把 `internal/` 的能力包装成 MyGo 服务，用 `mygo.Bind` 暴露给界面。这一层很薄，只做参数转换。
- **`web/`**：React 界面，由 `mygo.SetFrontend` 嵌进二进制，在系统 WebView 里运行。

界面和 Go 之间的接口由 `mygo generate` 从 Go 代码生成带类型的 TS 客户端。不需要 HTTP 服务、端口、token、OpenAPI，也不需要手写类型。

### 5.2 对话流用 MyGo Channel

对话流的数据格式仍然采用 AI SDK 的 UI 消息流部件，例如 `text-delta`、`reasoning-delta`、`tool-input-available`、`source-url`。这样前端可以直接用 `useChat`。传输通道改用 MyGo 的 `Channel`：

```go
// Send 启动一次回复并订阅它的输出。Run 的生命周期独立于这次调用，见 design.md 5.1。
func (s *ChatService) Send(ctx context.Context, req SendRequest, out *mygo.Channel[UIMessageChunk]) error
```

前端写一个约 50 行的 `ChatTransport`，用 `mygo.channel()` 接收部件，转成 `ReadableStream<UIMessageChunk>` 交给 `useChat`，并把 `useChat` 的 `AbortSignal` 传给调用。

**原型验证结果**（2026-12-12，macOS，MyGo v1.0.0-beta.12，Go 1.27.3，WKWebView）。原型代码在 `/private/tmp/claude-501/s/211232996210/scratchpad/proto-mygo-chan/main.go`，是一次性代码。

| 检查项 | 结果 |
| --- | --- |
| Go 每 300ms 向 `Channel` 发一个 UI 消息流部件 | 页面在 4、303、604、905、1206ms 各收到一块，没有缓冲 |
| 页面用 `AbortController` 取消调用 | Go 侧 `ctx` 立即取消，第 1 块之后停止发送；页面收到 AbortError |

`Channel` 有 1 MiB 的背压窗口，部件按顺序到达。

### 5.3 选型依据：GitHub 热度和维护情况

以下数据于 2026-12-12 通过 GitHub API 查询。

| 用途 | 项目 | Star | 最新版本 | 许可证 | 结论 |
| --- | --- | --- | --- | --- | --- |
| 桌面壳 | egoist/mygo | 8.2k | v1.0.0-beta.12，项目创建于 2026-09-26 | MIT | **采用** |
| 桌面壳 | wailsapp/wails | 37.3k | v3.1.0（2026-11-01） | MIT | 后备 |
| LLM 框架 | cloudwego/eino（字节跳动） | 13.8k | v0.9.23 | Apache-2.0 | 不采用，见下文 |
| LLM 框架 | tmc/langchaingo | 9.8k | v0.1.16 | MIT | 不采用，设计较旧 |
| LLM 框架 | google/adk-go | 9.1k | v2.9.2 | Apache-2.0 | 不采用，偏多 agent 编排，主要针对 Gemini |
| LLM 网关 | maximhq/bifrost | 10.4k | | Apache-2.0 | 不采用，统一成 OpenAI 格式会丢掉各家特有能力 |
| MCP | modelcontextprotocol/go-sdk（官方） | 5.5k | v1.9.1（2026-12-07） | | **采用** |
| MCP | mark3labs/mcp-go | 9.3k | v1.9.0 | MIT | 备选 |
| 官方 SDK | openai/openai-go、anthropics/anthropic-sdk-go、googleapis/go-genai | 3.6k、1.3k、1.2k | | Apache-2.0 | **采用** |

**桌面壳选 MyGo。**

- 托盘、文件对话框、通知、全局快捷键、启动 stdio MCP 子进程都在 Go 里，和后端同一个进程。`mygo.Secrets` 把 Key 存进 macOS 钥匙串，已实测：写入、读取、删除正常，没有弹出授权框，超过 2560 字节时返回明确错误。
- 类型化绑定、`Channel` 流式和取消，正好满足"Go 后端加 React 界面"的需要，见 5.2。
- 自带 `.app` 打包、DMG、代码签名、公证，以及带增量更新的自动更新和 Sparkle 风格的更新窗口。
- iframe 永远不能调用 Go，这条规则正好用来隔离 Artifact 和 MCP Apps。
- 只有一个二进制，用系统 WebView。早先的 loopback 原型编译出来是 17 MB（macOS arm64，未压缩）。

MyGo 还在 beta，API 可能变化。应对办法是 `internal/` 不引用 MyGo，MyGo 只出现在 `app/` 和 `cmd/` 中。

**LLM 层直接用官方 SDK，不用 Eino 这类框架。** 理由有四条：

1. **只有 4 种协议。** P0 的 7 家 Provider 里，DeepSeek、OpenRouter、Ollama 和自定义兼容服务都使用 OpenAI Chat Completions 协议。要写的适配只有 Anthropic Messages、OpenAI Responses、OpenAI Chat Completions 和 Gemini 这 4 个，分别用 `anthropic-sdk-go`、`openai-go` 和 `go-genai`。
2. **少一层数据转换。** 应用的核心数据格式是 `UIMessage` 部件，数据库存它，界面也显示它。用框架时要经过"`UIMessage` → 框架消息 → Provider"和"Provider → 框架消息 → `UIMessage`"两次转换。直接用 SDK 时每个方向只转一次。
3. **各家特有能力不丢。** Claude 推理的签名和被遮蔽的推理块、原生搜索的引用、prompt 缓存，都是这个产品要做好的地方。框架把它们放进扩展字段，最终仍要按 Provider 解开，统一抽象帮不上忙。
4. **少一个变动源。** Eino 还在 v0.9.x。官方 SDK 只随各家 API 变化。

工具循环（调模型、执行工具、拼回结果、再调模型）由 `internal/chat` 自己实现，估计一两百行。4 个适配器各约 400 行，这是估计。

**MCP 用官方 go-sdk。** 它已完整支持 2026-07-28 规范和 OAuth 客户端。MCP 工具的输入是 JSON Schema，各家的工具定义也直接接受 JSON Schema，转换很简单，不需要框架。

### 5.4 为什么界面用 React，不用 MyGo 原生 UI

MyGo 的 `ui` 包可以完全用 Go 写界面，由 MyGo 在 GPU 上绘制。只做桌面版时，它是认真考虑过的方案。我把官方 `markdown-chat` 示例编译运行并截图（2026-12-12，macOS），结果如下：

- 表格、引用、链接、任务列表、删除线、行内代码、代码块和中英文混排渲染正常，流式输出流畅。
- 数学公式没有排版。`$$A = \pi r^2$$` 显示成等宽字体的 TeX 原文。文档说明 `Options.Math` 只能渲染独立成行的公式块，而且要自己提供渲染器；行内公式始终显示 TeX 原文。Go 没有成熟的 TeX 排版库。
- Mermaid 图表同样需要自己实现渲染。

模型回复里经常出现公式和图表，显示成原文会让人觉得应用坏了。Artifact 本来就要用 WebView，React 生态里 KaTeX、Mermaid、shiki、Streamdown 都是成熟的现成方案。所以界面用 React。代价是多一种语言，但 `mygo generate` 会自动生成前后端接口类型，这个代价不大。

MyGo 原生 UI 支持公式排版以后，可以重新评估全部用 Go。

### 5.5 Go 后端和 TS 全栈的取舍

| | TS 全栈（Electron + AI SDK Core） | Go 后端（MyGo + 官方 SDK） |
| --- | --- | --- |
| LLM 层 | AI SDK Core 成熟，各家能力都已对齐成统一部件 | 自己写 4 个协议适配器和工具循环，直接输出 UI 消息流部件 |
| 前后端接口 | 同一语言 | `mygo generate` 生成 TS 客户端 |
| MCP Apps | 官方 TS 实现 | 宿主桥接在前端，仍用 TS。后端只需读 `ui://` 资源，go-sdk 支持 |
| 安装包 | Electron 约 100 MB 以上 | 系统 WebView，一个二进制约 20 MB |
| 渲染引擎 | Chromium | WKWebView，即 Safari 的内核。只需针对这一种测试 |

Go 方案多出的主要工作是 `internal/provider` 下的 4 个适配器，它们把各家的流式事件直接转成 UI 消息流部件。这是整个后端最关键的代码，必须有完整的测试。

## 6. 核心数据模型

先定数据结构，再写逻辑。以下用 TS 写，因为它就是界面和 Go 之间的数据格式。Go 结构体与之一一对应，`mygo generate` 从 Go 结构体生成这些 TS 类型。消息部件沿用 AI SDK `UIMessage` 的格式，以 JSON 存进 SQLite。

```ts
type ConversationId = string & { __brand: "ConversationId" };
type MessageId = string & { __brand: "MessageId" };

interface Conversation {
	id: ConversationId;
	title: string;
	modelRef: ModelRef;            // 最近一次使用的模型
	systemPrompt?: string;
	activeLeafId: MessageId | null; // 当前分支的末端
	createdAt: number;
	updatedAt: number;
}

// 消息是树，不是数组。编辑或重新生成会新建兄弟节点。
interface StoredMessage {
	id: MessageId;
	conversationId: ConversationId;
	parentId: MessageId | null;
	role: "user" | "assistant" | "system";
	parts: UIMessage["parts"];      // text, reasoning, file, source-url, tool-*, data-artifact
	modelRef?: ModelRef;
	usage?: { inputTokens: number; outputTokens: number };
	status: "streaming" | "complete" | "aborted" | "error";
	createdAt: number;
}

interface ModelRef { providerId: ProviderId; modelId: string }

interface ProviderConfig {
	id: ProviderId;
	kind: "anthropic" | "openai" | "google" | "deepseek" | "openrouter" | "ollama" | "openai-compatible";
	name: string;
	baseURL?: string;
	headers?: Record<string, string>;
	// Key 不在这里。它存在 mygo.Secrets 中，键名为 provider:<id>。
}

interface ModelInfo {
	ref: ModelRef;
	displayName: string;
	contextWindow: number;
	capabilities: { vision: boolean; pdf: boolean; reasoning: boolean; tools: boolean; nativeWebSearch: boolean };
}

type McpServerConfig =
	| { id: string; name: string; transport: "stdio"; command: string; args: string[]; env?: Record<string, string> }
	| { id: string; name: string; transport: "http"; url: string; auth: "none" | "oauth" | { headers: Record<string, string> } };

interface McpToolPolicy {
	serverId: string;
	toolName: string;
	enabled: boolean;
	approval: "always-ask" | "auto";
}

interface Artifact {
	id: string;
	conversationId: ConversationId;
	kind: "html" | "react" | "svg" | "mermaid" | "markdown";
	title: string;
	versions: Array<{ messageId: MessageId; content: string; createdAt: number }>;
}
```

几个关键决定：

- 消息存完整 `parts`，状态里区分 `aborted` 和 `error`。现有代码只存文本、丢弃中止的回复，这一点必须从根上改掉。
- 消息用 `parentId` 组成树。编辑和重新生成都不覆盖旧内容。
- Key 不进 SQLite，也不下发给界面。界面只知道某个 Provider "已配置 Key"。
- MCP 配置用判别联合。Go 侧在 JSON 解码时校验，非法组合在入口处直接拒绝。
- 只有一个本地用户，表里不放 `userId`。以后要做多设备同步时再加。

## 7. 架构

界面布局、模块划分、数据结构、关键流程和接口见 [design.md](design.md)。

## 8. 功能需求

优先级定义：P0 是第一个可用版本必须有的，P1 是正式版要有的，P2 视情况。

### 8.1 对话

| 优先级 | 需求 | 验收 |
| --- | --- | --- |
| P0 | 流式输出，支持停止。停止后已生成内容保存为 `aborted` | 中途停止后重启应用，内容还在；Go 日志显示模型请求已取消 |
| P0 | 推理过程折叠展示，显示耗时 | Claude 和 OpenAI 推理模型都能看到推理块 |
| P0 | Markdown、代码高亮、数学公式（行内和块级）、Mermaid，流式渲染不闪烁 | 长代码块流式输出时没有布局跳动；行内公式正确排版 |
| P0 | 编辑用户消息、重新生成回复，生成分支并可切换 | 一条消息下可以在 3 个分支间切换 |
| P0 | 会话列表、自动生成标题、删除、重命名 | |
| P1 | 图片和 PDF 附件，支持拖放，按模型能力自动开关 | 不支持视觉的模型上传图片时给出明确提示 |
| P1 | 会话全文搜索 | SQLite FTS5 |
| P1 | 每个会话可设 system prompt；token 用量显示 | |
| P2 | 项目（共享 system prompt 和文件的会话分组） | |

### 8.2 Provider

| 优先级 | 需求 | 验收 |
| --- | --- | --- |
| P0 | Anthropic、OpenAI、Google、DeepSeek、OpenRouter、Ollama、OpenAI 兼容（自定义 baseURL） | 用 Ollama 本地模型完成一次对话 |
| P0 | Key 存进 `mygo.Secrets`，填写时做一次真实连通性校验 | SQLite 文件和界面拿到的数据中都找不到 Key |
| P0 | 模型列表从 Provider 接口拉取，可手动启用或隐藏 | |
| P1 | 模型能力元数据（上下文、视觉、推理、工具、原生搜索）。来源可选 models.dev 这类公开目录，加用户手动覆盖 | 选择模型后，附件和搜索按钮按能力显示 |
| P1 | 通义千问、xAI | |
| P1 | 推理强度、温度等参数按模型显示 | |
| P2 | 同一问题多模型并排对比 | |

### 8.3 联网搜索

搜索改成工具，由模型决定是否调用。

| 优先级 | 需求 | 验收 |
| --- | --- | --- |
| P0 | 模型支持原生搜索时，用 Provider 原生搜索工具 | Claude 和 GPT 回复中出现可点击的引用 |
| P0 | 不支持时，提供统一的 `web_search` 工具，后端可选 Tavily、Exa 或 Brave，用户自带 Key | Ollama 模型也能搜索 |
| P0 | 引用来自 `source-url` 部件，行内角标可点击并用系统浏览器打开，侧栏列出所有来源 | 重启后引用还在 |
| P1 | `web_fetch` 工具读取指定网页正文 | |
| P1 | 输入框开关"允许搜索"，关闭时不注册搜索工具 | |

### 8.4 MCP

| 优先级 | 需求 | 验收 |
| --- | --- | --- |
| P0 | stdio 和 Streamable HTTP。旧 SSE 只做兼容，不做新功能 | 本地 filesystem 服务和一个远程服务同时可用 |
| P0 | 应用启动时建立连接并常驻，断线自动重连，不再每条消息重连 | 第二轮对话没有额外连接延迟 |
| P0 | 直接粘贴或导入 `mcpServers` JSON（Claude Desktop 和 Cursor 使用的格式） | 粘贴现有配置即可用 |
| P0 | 工具调用审批，按工具设置"每次询问"或"自动执行" | 默认每次询问，审批卡片显示参数 |
| P0 | 工具调用卡片显示参数、结果、耗时、错误 | |
| P1 | 远程服务 OAuth 2.1 登录流程，用系统浏览器完成授权，通过深链接回到应用 | 连一个需要 OAuth 的公开 MCP 服务 |
| P1 | MCP Apps，渲染 `ui://` 资源 | 见 8.5 |
| P1 | 服务状态页，显示 stderr 日志 | stdio 服务启动失败时能看到原因 |
| P2 | MCP Resources 和 Prompts | |

工具循环上限改为可配置，默认 20 步。

### 8.5 Artifact

Artifact 和 MCP Apps 共用同一个沙箱渲染器。两者都是"一段不可信的 HTML，在隔离环境里渲染，通过 postMessage 和宿主通信"，没有理由做两套。渲染器在 React 界面里实现，Go 只负责保存内容和读取 `ui://` 资源。

| 优先级 | 需求 | 验收 |
| --- | --- | --- |
| P0 | 模型通过 `create_artifact` 和 `update_artifact` 工具产出内容，类型有 html、svg、mermaid、markdown | 让模型写一个小游戏，右侧面板直接可玩 |
| P0 | 沙箱。iframe 使用 `sandbox="allow-scripts"`，不加 `allow-same-origin`，因此是不透明来源，并设置 CSP。MyGo 保证 iframe 不能调用 Go。主窗口用 `OnWillNavigate` 拒绝跳转到前端以外的地址 | 安全测试：Artifact 内脚本无法读取父页面 DOM、调用 Go 方法、读取自定义协议的响应、访问本地文件、让主窗口跳转 |
| P0 | 代码和预览两个视图，可复制、另存为文件 | |
| P1 | React 组件 Artifact，预置常用库（React、Tailwind、图表库），离线可用 | 断网时 React Artifact 也能渲染 |
| P1 | 版本历史，每次 `update_artifact` 生成新版本，可前后切换 | |
| P1 | MCP Apps 复用同一渲染器，按 `@modelcontextprotocol/ext-apps` 的消息协议桥接 | |
| P2 | 在系统浏览器中打开 | |

### 8.6 技能

设计见 [design.md](design.md) 5.8 和 5.9。

| 优先级 | 需求 | 验收 |
| --- | --- | --- |
| P0 | 支持 Agent Skills 规范，分层加载：系统提示里只放目录，`load_skill` 加载说明，`read_skill_file` 读资源 | 装一个只有说明的技能，问相关问题时模型自己加载它 |
| P0 | 安装 zip 或文件夹，安装前先预览；可以启用、停用，卸载时移到废纸篓 | |
| P0 | 在输入框里用 `/` 指定技能 | 指定后，回复里显示"已使用技能" |
| P1 | 关联外部技能文件夹（`~/.agents/skills`、`~/.claude/skills`）。原地读取，默认停用，修改实时生效 | 在编辑器里改 `SKILL.md`，下一轮对话就生效 |
| P1 | `run_command` 在 Seatbelt 沙箱里执行技能脚本：只能写会话工作区，默认断网，每次询问；产出的文件可以直接打开 | 用一个带 Python 脚本的技能生成 docx，并在 Finder 中打开 |

### 8.7 应用

| 优先级 | 需求 |
| --- | --- |
| P0 | macOS 13 以上；Apple 芯片和 Intel 通用二进制（`darwin/universal`）；签名、公证、DMG 打包 |
| P1 | 自动更新；全局快捷键唤起；菜单栏图标；系统代理支持；深色模式和系统强调色跟随系统 |
| P2 | 菜单栏快速提问小窗；数据导出和导入；多设备同步 |

## 9. 技术选型

| 层 | 选择 | 说明 |
| --- | --- | --- |
| 仓库 | 一个 Go module，界面在 `web/` 目录 | `cmd/chatbot`、`app/`、`internal/`、`web/` |
| 桌面壳 | MyGo，需要 Go 1.27.3 以上，运行要求 macOS 13 以上 | 见 5.3 |
| 前后端接口 | `mygo.Bind` 加 `mygo generate` 生成的 TS 客户端；对话流用 `mygo.Channel` | 见 5.2 |
| LLM | 官方 SDK：`anthropic-sdk-go`、`openai-go`、`go-genai` | 4 个协议适配器，见 5.3 |
| UI 消息流 | 适配器直接输出 | 部件格式对齐 `@ai-sdk/react` 当前版本 |
| MCP | 官方 `modelcontextprotocol/go-sdk` | 工具的 JSON Schema 直接转成各家的工具定义 |
| 技能 | 自己实现扫描和加载；YAML 用 `go.yaml.in/yaml/v3` 解析 | 规范很小，不需要额外的库 |
| 命令沙箱 | macOS 自带的 `sandbox-exec`（Seatbelt） | 每次调用生成一份策略，见 design.md 5.9 |
| 存储 | SQLite（`modernc.org/sqlite`，不需要 cgo）+ sqlc + goose 迁移 | 数据库文件放在 `mygo.App.Path` 返回的数据目录 |
| 密钥 | `mygo.Secrets` | 单条上限 2560 字节 |
| 界面框架 | Vite、React 19、Tailwind 4、`@ai-sdk/react` | 开发时用 `mygo dev` 加 Vite 热更新 |
| 基础组件 | base-ui | 对话框、弹出层、菜单、选择器。聊天组件基于它自己写，AI Elements 只作参考，不引入 shadcn/ui |
| 命令面板 | cmdk | ⌘K 切换会话、模型和命令 |
| 提示消息 | Sonner | |
| 动画 | motion | 消息出现、推理块折叠、Artifact 面板、分支切换。简单悬停和淡入用 CSS 过渡 |
| 流式 Markdown | Streamdown，内含 shiki、KaTeX、Mermaid | |
| 长列表 | react-virtuoso | 会话侧栏和长对话消息列表 |
| 数字动画 | NumberFlow | token 用量和耗时 |
| Artifact 图表 | recharts | React Artifact 的预置库 |
| 样式工具 | clsx、cva | cva 用于有变体的组件 |
| 主题 | 跟随系统 `prefers-color-scheme` 和 MyGo 提供的系统强调色 | 不需要主题库 |
| 状态 | zustand，只放 UI 状态 | 持久化数据全部在 Go |
| 测试 | Go 用 `go test` 加录制的 Provider 响应；界面用 Vitest；端到端用 Playwright 在 Chrome 里跑界面，`window.mygo` 换成调用真实 Go 服务的测试桥 | 另在真实 MyGo 窗口里做冒烟测试 |

## 10. 非目标

- 网页版。
- Windows 和 Linux。架构不阻止以后支持，到时主要工作是重新验证 WebView2 和 WebKitGTK 上的行为。
- 多用户和账号体系。
- 从旧版迁移数据。旧版只存了纯文本，而且在浏览器 localStorage 里，桌面应用读不到。
- 自建 RAG 知识库。需要时通过 MCP 服务接入。
- 插件市场和技能市场。扩展靠 MCP 和技能。
- 应用内的技能编辑器。技能就是文件，用户用自己的编辑器修改。
- Mac App Store。命令沙箱要嵌套 `sandbox-exec`，应用本身不能启用 App Sandbox。

## 11. 里程碑

每个里程碑都以一个可以实际运行的检查结束，前一个通过后再开始下一个。

**M0 技术验证（约 1 周）**。五个验证各自独立，结果决定后续选型。

1. **Anthropic 适配器**。用 `anthropic-sdk-go` 实现第一个适配器：Claude 开启推理和原生搜索，调用一个 MCP 工具，输出 UI 消息流部件。检查：`useChat` 正确显示推理块、来源和工具卡片；多轮对话时推理签名正确回传。它是最复杂的一个适配器，做通后其余 3 个照此实现。
2. **MyGo 的 macOS 能力**。`Channel` 流式和取消、`mygo.Secrets` 已通过，见 5.2 和 5.3。检查：托盘、全局快捷键、文件对话框和深链接都能用，深链接用于 MCP OAuth 回调；签名、公证后的 DMG 能在另一台 Mac 上打开，不被 Gatekeeper 拦截。
3. **MCP**。官方 go-sdk 连一个本地 stdio 服务和一个需要 OAuth 的远程服务，再读一个 `ui://` 资源。检查：三项都成功。
4. **Artifact 沙箱**。一组恶意 HTML 用例：读父页面 DOM、调用 `window.mygo`、请求 `mygo://` 和其他自定义协议、访问 `file://`、让主窗口跳转。检查：在 WKWebView 中全部被拦截。
5. **命令沙箱**。在终端里跑的原型已经通过，结果见 design.md 5.9。检查：签名、公证并开启 hardened runtime 的应用，能启动 `sandbox-exec` 子进程，限制照样生效。

**M1 核心对话**。仓库骨架、数据模型和迁移、4 个 Provider 适配器、`ChannelChatTransport`、会话列表、分支、推理展示、公式和 Mermaid 渲染。检查：Playwright 用例通过，真实窗口冒烟测试通过；Claude、GPT、Gemini、DeepSeek 和 Ollama 各完成一次多轮对话；重启后消息部件完整。

**M2 搜索、MCP 和技能**。原生搜索和兜底搜索、引用展示、MCP 连接池、配置导入、工具审批、技能目录和加载、`/` 指定技能、技能设置页。检查：粘贴一份 `mcpServers` 配置，完成一次"搜索加调用 MCP 工具"的对话；装一个只有说明的技能，模型在相关问题上自己加载它。

**M3 Artifact、MCP Apps 和命令执行**。沙箱渲染器、HTML 和 React Artifact、版本历史、MCP Apps 桥接、`run_command` 沙箱。检查：第 1 节的五分钟端到端流程跑通；用一个带脚本的技能生成 docx 并打开。

**M4 发布**。附件、全文搜索、签名打包、自动更新。检查：在一台干净的 Mac 上安装签名包完成 M3 的流程。

## 12. 风险和待定事项

- **MyGo 还在 beta**。项目创建于 2026-09-26，有 98 个未关闭的 issue。锁定版本，升级前跑冒烟测试。MyGo 只出现在 `app/` 和 `cmd/`，必要时可以换成 Wails v3，届时要把 `Channel` 换成 Wails 事件。
- **部件格式要跟进 AI SDK 的版本**。前端升级 `@ai-sdk/react` 时，部件格式可能变化。锁定前端版本，升级时先跑适配器的对照测试。
- **各家 API 的变化**。4 个适配器要跟进各家 API 的新能力。每个适配器保留一组录制的真实流作为回归测试，升级 SDK 时先跑这组测试。
- **WKWebView 的兼容性**。模型生成的 Artifact 代码可能用到 Safari 不支持的 API。沙箱渲染器以当前 macOS 自带的 Safari 版本为准，出错时把控制台错误回传给模型修正。
- **Apple 开发者账号**。签名和公证需要付费的 Apple Developer Program 会员，M0 第 2 项之前要准备好。
- **`mygo.Secrets` 单条上限 2560 字节**。API Key 够用。MCP 的 OAuth 令牌如果超过上限，就用钥匙串里的一把密钥加密后存进 SQLite。
- **React Artifact 的打包方式**。可以在界面里用 esbuild-wasm 编译，也可以预置运行时加 import map。离线可用是硬性要求，具体方案在 M3 开始前做一次小原型比较。
- **原生搜索的差异**。各家原生搜索的计费和引用格式不同。适配器统一转成 `source-url` 部件，界面不针对单个 Provider 写特殊逻辑。
- **`sandbox-exec` 已被苹果标为弃用**。在 macOS 26.6 上实测仍然可用，Claude Code 和 Codex 也依赖它（据公开资料）。如果将来被移除，命令执行就要换成虚拟机方案，例如 Apple 的 Virtualization 框架。只有 `internal/sandbox` 需要改。
- **技能脚本依赖用户的环境**。脚本要用的 `python3` 和第三方包由用户自己安装，沙箱默认断网，`pip install` 每次都要审批。技能详情里显示它的 `compatibility` 字段，命令失败时把错误回传给模型，让它提示用户缺什么。
- **AGPL 参考**。Cherry Studio 是 AGPL-3.0 许可证，可以参考产品设计，不要复制代码。

## 13. 参考

- [AI SDK UI 消息流协议](https://ai-sdk.dev/docs/ai-sdk-ui/stream-protocol)、[AI SDK 7 发布说明](https://vercel.com/blog/ai-sdk-7)
- [MCP 2026-07-28 规范变更](https://modelcontextprotocol.io/specification/2026-07-28/changelog)、[MCP Go SDK 发布记录](https://github.com/modelcontextprotocol/go-sdk/releases)
- [MCP Apps 发布公告](https://blog.modelcontextprotocol.io/posts/2026-01-26-mcp-apps/)、[SEP-1865](https://modelcontextprotocol.io/seps/1865-mcp-apps-interactive-user-interfaces-for-mcp)
- [MyGo](https://github.com/egoist/mygo)、[Wails](https://github.com/wailsapp/wails)
- [anthropic-sdk-go](https://github.com/anthropics/anthropic-sdk-go)、[openai-go](https://github.com/openai/openai-go)、[go-genai](https://github.com/googleapis/go-genai)、[Eino](https://github.com/cloudwego/eino)
- [mcp-go](https://github.com/mark3labs/mcp-go)、[Bifrost](https://github.com/maximhq/bifrost)、[ADK Go](https://github.com/google/adk-go)、[LangChainGo](https://github.com/tmc/langchaingo)
- [AI Elements](https://elements.ai-sdk.dev/)
- [Open WebUI 与 LobeHub 对比](https://docs.openwebui.com/alternatives/lobehub)、[Cherry Studio](https://ai-tldr.dev/tools/cherry-studio/)
