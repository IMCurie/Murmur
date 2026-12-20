# ai-chatbot 产品架构设计

日期 2026-12-12。需求和选型依据见 [rewrite-prd.md](rewrite-prd.md)，本文只讲怎么搭：界面怎么组织，进程和模块怎么分，数据长什么样，关键流程怎么走。

目标不变：做一个 macOS 桌面 AI 对话客户端，体验对标 Claude Desktop。Go 后端和 React 界面跑在同一个 MyGo 进程里。

## 1. 设计原则

后面每个决定都能追溯到这几条：

1. **Go 是唯一的数据源。** 会话、消息树、设置、Key 都由 Go 持有。界面只显示 Go 给它的东西，从不自己保存对话历史。
2. **一种消息格式。** 全应用只用 AI SDK 的 `UIMessage` 部件格式：数据库存它，适配器产出它，界面渲染它。
3. **每份状态只有一个写入者。** 一条正在生成的助手消息只由它的 Run 写入。MCP 工具列表只由 MCP 管理器写入，其他人读快照。
4. **操作可以重复执行。** ID 由界面生成并在入口校验，插入时"已存在则跳过"。重试一次 `Send` 不会产生两条消息。崩溃后启动时会把中断的状态收敛到确定的结果。
5. **生成不依附于窗口。** 回复在 Go 里生成。切换会话、刷新页面、关闭窗口都不会中断它。

## 2. 产品结构

### 2.1 窗口和布局

应用有两个窗口：主窗口和设置窗口。设置窗口用 ⌘, 打开，这是 macOS 的惯例。

```
┌─ 主窗口 ───────────────────────────────────────────────────────────────────┐
│ ● ● ●  ☰   [模型选择器 ▾]                          [▤ 3] ⌘K    [⇥ 面板] │ ← 隐藏标题栏，红绿灯内嵌
├──────────────┬──────────────────────────────────────┬──────────────────────┤
│ 侧栏（毛玻璃） │ 对话                                  │ Artifact 面板         │
│              │                                      │ （有 Artifact 时滑出） │
│ ＋ 新对话  ⌘N │  用户消息                              │                      │
│ 🔍 搜索      │  助手消息                              │ [预览 | 代码]  ‹ v2 › │
│              │   Worked for 2m 25s  🔍 4  📖 10  ›     │                      │
│ 今天          │                                      │   沙箱 iframe         │
│  · 会话 A  ◌  │   正文 Markdown，带引用角标 [1]         │                      │
│  · 会话 B     │   ┌ Artifact 卡片：贪吃蛇 ┐             │                      │
│ 昨天          │                                      │                      │
│  · 会话 C     │ ┌──────────────────────────────────┐ │                      │
│              │ │ 输入框                             │ │                      │
│              │ │ ＋  🌐  💡▂▄▆  🔌 3          ■ / ↑   │ │                      │
│              │ └──────────────────────────────────┘ │                      │
└──────────────┴──────────────────────────────────────┴──────────────────────┘
```

- 侧栏里正在后台生成的会话显示一个小圆圈（◌）。需要审批的会话显示一个圆点。
- 输入框的工具栏是一排同样大小的图标：添加文件、搜索、推理强度、工具。搜索和推理强度只在当前模型支持时出现，依据是模型能力元数据。搜索打开时图标变成强调色并带一个小圆点；推理强度在灯泡旁用三格表示低、中、高，设为高时三格变成强调色。工具图标旁是可用工具的数量。
- 回复的过程（推理、模型途中说的话、搜索、读网页、调用工具）折成一行，展开是一张回合清单。各家模型交回来的过程不一样（Claude 边想边说，GPT、Gemini 给带标题的摘要、几个调用一起发，DeepSeek、Qwen、Kimi 给几千字的原始思考，有的模型不思考，有的把思考藏起来），先统一成回合再画：
  - 回合：模型想一轮、可能说一句、发出调用，算一个回合；在 step-start 处或调用之后又开始想、开始说的地方分开。只有调用、没有自己的思考和话的一步并进前一个回合；前一个回合也只有调用时，只在调用种类相同时合并，逐个搜的十几次搜索是一个回合。
  - 标题按顺序取：模型途中说的话（最后一句，太短就连上前一句）、“Summarize thinking”给思考写的最新一条说明、思考里最新的加粗标题、从调用推出来（"Searched 通勤双肩包"、"Read 知乎"）；只想没调用写"Thought for 9s"。不拿思考原文的第一句当标题。
  - 标题下一行是这一回合用到的东西：搜索词、读过的网站（每个站一项，同站写页数，打不开的划掉）、做出的 Artifact（点开）、命令和其他工具；想了 10 秒以上再写思考的时长。点标题展开：思考放在灰底小块里（有说明时每条说明在它总结的那段上面），没写进标题的话，搜索结果，其他工具的参数和返回。
  - 回合挂在左边一条细线上，没有序号和圆点；答案在线外。
  - 生成中清单默认展开，这一行写"Working"加计数和计时；当前回合的标题闪烁，右边计时，下面露出正在写的思考的最后三行，最上一行淡出。答案开始出字（超过一句或换行）时自动收起，收起后这一行用模型自己的话说它在哪个阶段；用户手动展开或收起后不再自动变。
  - 完成后是"Worked for 2m 25s"加搜索、网页、Artifact、命令的计数；只想没调用时是"Thought for 9s"，展开直接是思考。思考被模型藏起来（只有时长没有文字，且持续 1 秒以上）时写"Thought for 18s"，下面一行说明这个模型不公开思考，没有可展开的。
  - Artifact 的卡片、等待审批的工具调用、命令改过的文件留在回答里，不折进去。Artifact 卡片统一排在回答正文之后，放在这条回复的最后。
- 标题栏的"This chat"按钮在 Artifact 面板的位置列出这个对话的产出：做出的 Artifact、读过的网页（按网站分组）、用户附加的文件。数字是做出的 Artifact 数。从这里打开的 Artifact 左上角有返回。
- 在输入框里输入 `/` 会弹出技能列表。选中的技能以标签形式显示在输入框里，见 5.8。
- Artifact 面板可以拖动调整宽度，关闭后再点 Artifact 卡片可以重新打开。

设置窗口分六页：Provider、模型、MCP、技能、搜索、通用。

### 2.2 菜单和快捷键

| 菜单 | 项目 |
| --- | --- |
| 应用 | 关于、设置 ⌘,、检查更新、退出 ⌘Q |
| 文件 | 新对话 ⌘N、关闭窗口 ⌘W |
| 编辑 | 系统标准项 |
| 视图 | 切换侧栏 ⌘\\、切换 Artifact 面板 ⌘⇧\\、命令面板 ⌘K |
| 窗口 | 系统标准项 |

关闭主窗口不退出应用，这是 macOS 的惯例。MyGo 默认在最后一个窗口关闭时退出，所以要注册一个空的 `mygo.App.OnWindowAllClosed`；点击 Dock 图标时由 `OnActivate` 重新打开主窗口。后台的生成继续进行，完成或需要审批时发系统通知，点通知（`OnNotificationClick`）会重新打开窗口并跳到对应会话。

### 2.3 首次启动

1. 空对话页显示"添加 Provider"卡片：选择 Provider，粘贴 Key，应用立即做一次真实调用来校验，成功后选默认模型。
2. 如果检测到 `~/Library/Application Support/Claude/claude_desktop_config.json` 或 `~/.cursor/mcp.json`，就提示"从 Claude Desktop 或 Cursor 导入 MCP 服务"。
3. 导入前列出每个服务要执行的命令和参数，用户确认后才启用。导入配置意味着在本机执行命令，必须让用户看到。
4. 如果检测到 `~/.agents/skills` 或 `~/.claude/skills`，就提示关联这个技能文件夹。关联后里面的技能默认都是停用的，用户逐个启用。

### 2.4 核心交互

| 交互 | 行为 |
| --- | --- |
| 发送 | 回车发送，⇧回车换行。生成中按钮变成停止 |
| 停止 | 已生成的内容保留，标记为"已停止" |
| 编辑用户消息 | 在原位编辑，提交后生成新分支。消息下方显示 `‹ 2/3 ›` 切换分支 |
| 重新生成 | 在同一父消息下新建一个助手分支，可以换模型 |
| 工具审批 | 工具卡片展开显示参数，按钮为"允许"、"本次对话都允许"、"拒绝" |
| 引用 | 行内角标悬停显示来源卡片，点击用系统浏览器打开 |
| Artifact 出错 | 面板显示控制台错误和"让模型修复"按钮，点击后把错误作为新消息发出 |
| 使用技能 | 用 `/` 指定技能，或者由模型自己判断后加载。两种情况在回复里都显示为一行"已使用技能：xxx" |
| 执行命令 | 命令卡片显示命令、输出和产出的文件。文件可以直接打开，也可以在 Finder 中显示 |

## 3. 进程和分层

### 3.1 一个进程

```
┌──────────────────────────── MyGo 进程 ────────────────────────────┐
│ 主窗口 WKWebView           设置窗口 WKWebView                      │
│   web/ React 应用（mygo://localhost/ 和 /settings）                 │
│        │  mygo generate 生成的 TS 客户端（类型化绑定）               │
│        │  mygo.Channel（对话流）     mygo 事件（Go 主动推送）          │
│ ───────┼────────────────────────────────────────────────────────  │
│ app/   服务层：把 internal/ 的能力绑定给界面，注入平台实现             │
│ ───────┼────────────────────────────────────────────────────────  │
│ internal/  纯 Go：chat、provider、tools、mcp、store、attach、secrets │
│        │                                                         │
│        ├── HTTPS → Anthropic / OpenAI / Google / OpenRouter / ...  │
│        ├── stdio 子进程 → 本地 MCP 服务                              │
│        ├── sandbox-exec 子进程 → 技能脚本和 run_command              │
│        ├── 技能目录（已安装的和关联的文件夹）                          │
│        ├── Streamable HTTP → 远程 MCP 服务                          │
│        ├── SQLite 文件（~/Library/Application Support/<app>/）       │
│        └── macOS 钥匙串（mygo.Secrets）                              │
└────────────────────────────────────────────────────────────────────┘
```

### 3.2 三层的职责

| 层 | 可以引用 | 不可以引用 | 职责 |
| --- | --- | --- | --- |
| `web/` | 生成的 TS 客户端、`ai`、`@ai-sdk/react` | Go 的任何内部细节 | 显示和输入 |
| `app/` | `internal/`、`mygo` | | 参数校验、把 Go 错误转成界面能显示的错误、注入 `mygo.Secrets` 等平台实现、发事件 |
| `internal/` | 标准库、官方 SDK、sqlc 生成代码 | `mygo` | 全部业务逻辑，可以脱离窗口用 `go test` 测试 |

`app/` 里的每个方法都很短：校验参数，调用 `internal/`，返回结果。

### 3.3 目录

```
cmd/chatbot/main.go          入口：窗口、菜单、绑定服务、启动流程
cmd/record/                  录制真实 Provider 流，生成测试夹具
app/                         MyGo 服务和事件
internal/
  domain/                    ID、消息、部件、模型引用等核心类型
  stream/                    UI 消息流部件（Chunk）类型和 Assembler
  chat/                      RunManager、Run、工具循环、审批续接、持久化
  provider/                  Adapter 接口和注册表
    anthropic/  openairesponses/  openaichat/  gemini/
  tools/                     Tool 接口、注册表、审批策略
    websearch/  webfetch/  artifact/  skill/  command/
  skills/                    技能扫描、解析、目录快照
  sandbox/                   Seatbelt 策略生成、执行、工作区文件比较
  mcp/                       管理器、每个服务的守护循环、OAuth
  store/                     SQLite、迁移、sqlc 查询
  attach/                    附件，按内容哈希存储
  secrets/                   SecretStore 接口和内存实现（测试用）
  shellenv/                  读取用户登录 shell 的环境变量
web/src/
  bridge/                    生成的客户端、ChannelChatTransport
  parts/                     部件渲染注册表
  features/                  thread、sidebar、composer、artifact、settings、command
  stores/                    zustand
  ui/                        基于 base-ui 的基础组件
testdata/fixtures/           录制的 Provider 流和期望的部件序列
```

## 4. 核心数据

### 4.1 ID

```go
type ConversationID string // UUIDv7，由界面生成，app/ 入口校验格式
type MessageID string      // UUIDv7，用户消息由界面生成，助手消息由 Go 生成
type ArtifactID string
type ProviderID string
type ServerID string
```

用 UUIDv7 是因为它按时间排序，可以直接当主键排序。由界面生成 ID 是为了让 `Send` 可以重试：同一个 ID 插入两次，第二次跳过。

### 4.2 消息和部件

```go
type Message struct {
	ID             MessageID
	ConversationID ConversationID
	ParentID       *MessageID // nil 表示根消息
	Role           Role       // user | assistant
	Parts          []Part
	Model          *ModelRef  // 助手消息才有
	Usage          *Usage
	Status         MessageStatus
	ErrorText      string     // Status 为 error 时
	CreatedAt      time.Time
}

type MessageStatus string // streaming | complete | awaiting-approval | aborted | error
```

`Part` 是封闭的联合类型，和 AI SDK `UIMessage` 的部件一一对应：

```go
type Part interface{ isPart() }

type TextPart      struct{ Text string; ProviderMetadata Metadata }
type ReasoningPart struct{ Text string; ProviderMetadata Metadata } // Claude 的推理签名存在 ProviderMetadata
type FilePart      struct{ MediaType, Filename, URL string }        // URL 形如 attachment://<sha256>
type SourceURLPart struct{ SourceID, URL, Title string }
type StepStartPart struct{}
type ToolPart struct {
	ToolName         string
	ToolCallID       string
	State            ToolState // input-streaming | input-available | approval-requested |
	                           // approval-responded | output-available | output-error | output-denied
	Input            json.RawMessage
	Output           json.RawMessage
	ErrorText        string
	Approval         *Approval
	ProviderExecuted bool      // 原生搜索这类由 Provider 执行的工具
}
type ArtifactPart struct{ ArtifactID ArtifactID; Version int; Title string; Kind ArtifactKind } // data-artifact
type UnknownPart  struct{ Raw json.RawMessage } // 新版本 AI SDK 的未知部件原样保留
```

JSON 编解码只发生在两个地方：`store` 读写数据库时，`app/` 和界面交换数据时。其余代码只接触 Go 类型。

### 4.3 对话流部件和 Assembler

适配器只产出一种东西：`stream.Chunk`，即 UI 消息流部件，例如 `text-delta`、`reasoning-delta`、`tool-input-available`、`source-url`、`finish-step`。

思考有三种来法，适配器都转成 `reasoning-*`：专门的推理字段（`reasoning_content`、`reasoning`、Claude 的 thinking 块、Responses 的推理摘要）；正文开头的 `<think>…</think>`，OpenAI 兼容接口会把它从回答里拆出来，只认回答最开头的标签，标签被拆在两个分片里也能认；以及只有开始和结束、没有文字的推理块（没有摘要的 Responses 推理；Claude 的 redacted thinking 也是，但它整块一次到达，计不出时长）。Run 给每段思考计时，没有文字的那种持续 1 秒以上也会发出时长，界面据此写"Thought for 18s"并说明模型不公开思考。

`stream.Assembler` 把一串 Chunk 归并成 `[]Part`，规则和 AI SDK 前端的 `readUIMessageStream` 相同。它是 Go 里唯一构造部件的地方。适配器不返回部件，Run 也不手工拼部件。这样"界面看到的"和"数据库存的"必然一致，因为它们来自同一串 Chunk。

```go
type Assembler struct{ /* 当前消息的部件和进行中的块 */ }
func (a *Assembler) Apply(c Chunk) error
func (a *Assembler) Parts() []domain.Part
```

### 4.4 会话、Provider、MCP、Artifact

```go
type Conversation struct {
	ID           ConversationID
	Title        string
	ActiveLeafID *MessageID // 当前显示的分支末端
	SystemPrompt string
	CreatedAt, UpdatedAt time.Time
}

type ProviderKind string // anthropic | openai | google | deepseek | openrouter | ollama | openai-compatible
type ProviderConfig struct {
	ID      ProviderID
	Kind    ProviderKind
	Name    string
	BaseURL string
	Headers map[string]string
	// Key 存在钥匙串，键名 provider:<ID>。界面只拿到 HasKey bool。
}

type ModelRef  struct{ Provider ProviderID; Model string }
type ModelInfo struct {
	Ref           ModelRef
	DisplayName   string
	ContextWindow int
	Caps          ModelCaps // Vision, PDF, Reasoning, Tools, NativeWebSearch
	Enabled       bool
}

type MCPServer struct {
	ID        ServerID
	Name      string
	Enabled   bool
	Transport MCPTransport // 二选一：*StdioTransport 或 *HTTPTransport
}
type StdioTransport struct{ Command string; Args []string; Env map[string]string }
type HTTPTransport  struct{ URL string; Auth HTTPAuth } // none | oauth | headers

type ToolPolicy struct{ Tool string; Mode ApprovalMode } // ask | auto

type SkillName string // 规范要求：小写字母、数字和连字符，1 到 64 个字符
type Skill struct {
	Name          SkillName
	Description   string
	Dir           string      // 技能目录的绝对路径，也是开关记录的键
	Source        SkillSource // installed | linked
	Enabled       bool
	Compatibility string      // 规范的可选字段，只用于显示
	HasScripts    bool
	Warnings      []string    // 宽松解析时发现的问题，例如名称和目录名不一致
}

type Artifact struct {
	ID             ArtifactID
	ConversationID ConversationID
	Kind           ArtifactKind // html | react | svg | mermaid | markdown
	Title          string
}
type ArtifactVersion struct{ ArtifactID ArtifactID; Version int; MessageID MessageID; Content string }
```

### 4.5 数据库表

```sql
conversations     (id PK, title, active_leaf_id, system_prompt, created_at, updated_at)
messages          (id PK, conversation_id, parent_id, role, parts JSON, model JSON,
                   usage JSON, status, error_text, created_at)
messages_fts      FTS5(message_id, text)    -- 从文本部件抽取，触发器维护
artifacts         (id PK, conversation_id, kind, title)
artifact_versions (artifact_id, version, message_id, content, PK(artifact_id, version))
providers         (id PK, kind, name, base_url, headers JSON)
models            (provider_id, model, display_name, context_window, caps JSON, enabled,
                   PK(provider_id, model))
mcp_servers       (id PK, name, enabled, transport JSON)
tool_policies     (tool PK, mode)
skill_states      (dir PK, enabled)         -- 只记录用户改过的开关，其余按来源取默认值
settings          (key PK, value JSON)      -- 包括关联的技能文件夹列表
```

- 用 WAL 模式。读并发，写由 SQLite 串行化。
- 附件文件放在 `attachments/<sha256>`，按内容寻址。同一个文件拖进来两次只存一份。
- 迁移用 goose，SQL 文件嵌进二进制，启动时自动执行。
- 技能和会话工作区不进数据库：技能放在 `skills/<name>/`，工作区放在 `workspaces/<会话 ID>/`，见 5.8 和 5.9。

## 5. 后端模块

### 5.1 RunManager 和 Run

一次"生成"叫一个 Run。它从用户发送开始，到回复完成、停止、出错或等待审批时结束。

```go
type RunManager struct{ /* map[ConversationID]*Run，加锁保护 */ }

func (m *RunManager) Start(ctx context.Context, req StartRequest) (*Run, error) // 同一会话已有 Run 时返回 ErrBusy
func (m *RunManager) Attach(id ConversationID, from int) (<-chan stream.Chunk, func(), error)
func (m *RunManager) Stop(id ConversationID) error
func (m *RunManager) StopAndWait(id ConversationID) // 删除会话前调用
```

**Run 的生命周期和界面调用分开。** Run 有自己的 context，只在三种情况下取消：用户点停止、应用退出、会话被删除。界面的 `Send` 调用只是一个订阅者。页面刷新会让 MyGo 取消这次调用，但这只会取消订阅，Run 继续运行。界面重新加载后通过 `Attach` 重新订阅，从第 `from` 个 Chunk 开始补发。

Run 的状态：

```
            ┌─────────────── 用户停止 ───────────────┐
            ▼                                        │
 starting → streaming(第 n 步) → running-tools ──────┤
                 │   ▲               │               │
                 │   └── 还有工具结果 ─┘               │
                 ├─ 没有工具调用 ─────────→ complete    │
                 ├─ 需要审批 ────────────→ awaiting-approval
                 ├─ 达到步数上限 ─────────→ complete（附提示）
                 └─ Provider 出错 ───────→ error        └→ aborted
```

终态写入 `messages.status`。

**持久化。** Run 是它那条助手消息的唯一写入者，写入时机如下：

- 每一步结束时。
- 每个工具状态变化时。
- 文本流式输出期间，最多每 500ms 写一次。这个间隔是估计值，M1 时实测调整。
- 进入终态时。

如果应用在生成中崩溃，数据库里会留下 `status = streaming` 的消息。下次启动时把它们改成 `aborted`，内容保留到最后一次写入为止。这一步重复执行也安全。

**一个会话同时只有一个 Run。** 不同会话的 Run 可以并行，各自写各自的消息行，互不共享。

### 5.2 工具循环

```go
for step := 0; step < maxSteps; step++ {
	adapter.Step(ctx, buildRequest(path, assembler.Parts()), emit) // emit 同时写 Assembler 和订阅者
	calls := pendingToolCalls(assembler.Parts())                     // 从部件推导，不另存
	if len(calls) == 0 { return complete }
	if needApproval(calls, policies) { emit(approval-request...); return awaitingApproval }
	runTools(ctx, calls, emit)                                       // 并行执行，结果按调用顺序写回
}
```

- 待执行的工具调用从部件推导：状态为 `input-available` 且不是 Provider 执行的 `ToolPart`。不维护第二份列表。
- 默认最多 20 步，可以在设置里改。
- 每一步请求的系统提示由两部分拼成：会话的 system prompt，加上技能目录，见 5.8。

**审批采用续接方式，和 AI SDK 7 一致。** 需要审批时，Run 发出 `tool-approval-request`，把消息状态写成 `awaiting-approval`，然后结束。没有 goroutine 卡在那里等待，所以应用重启后也能继续审批。用户点"允许"或"拒绝"后，界面发起一次 `trigger = continue` 的 `Send`，携带审批结果。Go 把结果写进同一条助手消息，执行获批的工具，再接着跑循环，内容继续追加在同一条消息里。

### 5.3 Provider 适配器

```go
type Adapter interface {
	// Step 执行一次模型调用，把 Provider 的流式事件转成 Chunk 交给 emit。
	Step(ctx context.Context, req StepRequest, emit func(stream.Chunk) error) (StepResult, error)
}

type StepRequest struct {
	Model       string
	System      string
	History     []domain.Message // 当前分支，从根到当前，包含本条助手消息已有的部件
	Tools       []tools.Spec     // 名称、描述、JSON Schema
	NativeTools []NativeTool     // 例如原生搜索
	Options     ModelOptions     // 推理强度、温度、最大 token
}

type StepResult struct {
	Finish FinishReason
	Usage  Usage
}
```

注册表是一张表，不是 switch：

```go
var adapters = map[domain.ProviderKind]func(cfg domain.ProviderConfig, key string) Adapter{
	"anthropic":         anthropic.New,
	"openai":            openairesponses.New,
	"google":            gemini.New,
	"deepseek":          openaichat.New,
	"openrouter":        openaichat.New,
	"ollama":            openaichat.New,
	"openai-compatible": openaichat.New,
}
```

每个适配器负责两个方向的转换：

- **部件到请求。** 把 `History` 转成该 Provider 的消息格式。推理签名、缓存标记这类 Provider 专有数据从 `ProviderMetadata` 里取回，原样发回。来自其他 Provider 的 ProviderMetadata 一律忽略。这样同一会话中途换模型也不会出错。
- **流到 Chunk。** 把 SSE 事件转成 Chunk。原生搜索的结果转成 `source-url` 部件和 `ProviderExecuted` 的 `ToolPart`。

`ArtifactPart` 转给模型时，变成一段文字："Artifact <标题>（<id>，第 n 版）"。模型只需要知道它存在，需要修改时调用 `update_artifact`。

### 5.4 工具

```go
type Tool interface {
	Spec() Spec
	Call(ctx context.Context, input json.RawMessage, emit func(stream.Chunk) error) (json.RawMessage, error)
}
```

每个 Run 开始时组装一份工具快照：

| 来源 | 名称 | 默认审批 |
| --- | --- | --- |
| 内置 `web_search` | `web_search` | 自动。模型有原生搜索时不注册，改用原生工具 |
| 内置 `web_fetch` | `web_fetch` | 自动 |
| 内置 Artifact | `create_artifact`、`update_artifact` | 自动 |
| 技能 | `load_skill`、`read_skill_file`。有启用的技能时才注册 | 自动 |
| 命令执行 | `run_command`。设置里关闭后不注册 | 每次询问。`network: true` 的调用即使选了"本次对话都允许"也要询问 |
| MCP | `mcp__<服务>__<工具>`，按各家工具名限制截断和转义 | 每次询问 |

- 用户关掉"搜索"开关时，快照里不放搜索相关工具。
- 工具输出超过 100 KB 时截断，并告诉模型输出被截断了。这个阈值是估计值。
- `update_artifact` 支持两种输入：整段替换，或一组 `{old, new}` 局部替换。局部替换能省 token。

### 5.5 MCP 管理器

每个启用的服务对应一个守护 goroutine：

```
disabled ──启用──→ connecting ──成功──→ ready（发布工具快照）
                     │  ▲                 │
                     │  └── 退避重连 ←─────┤ 断开或出错
                     ├──── 需要授权 ──→ needs-auth ──用户完成 OAuth──→ connecting
                     └──── 失败 ─────→ failed（1s、2s、4s…最长 60s 后重试）
```

- **工具列表用不可变快照。** 管理器通过 `atomic.Pointer` 发布每个服务的工具列表。Run 开始时读取一次，之后不受连接变化影响。
- **启动 stdio 服务要用用户 shell 的环境变量。** 从 Finder 或 Dock 启动的 macOS 应用拿不到用户 shell 里配的 `PATH`，`npx`、`uvx` 这类命令会找不到。`shellenv` 在启动时执行一次 `$SHELL -ilc env` 读取环境变量，stdio 服务都用这份环境启动。这一条是推断，依据是 macOS 对 GUI 应用环境变量的已知行为，M0 中验证。
- 每个服务保留最近 1000 行 stderr，供状态页查看。
- **OAuth。** 用系统浏览器打开授权页，回调走深链接 `<app>://oauth/callback`，由 `mygo.App.OnOpenURL` 接收，令牌存进钥匙串。超过 2560 字节时，用钥匙串里的一把密钥加密后存进 SQLite。
- 状态变化时发 `mcp.status` 事件给界面。

### 5.6 Artifact

1. 模型调用 `create_artifact`，Go 写入 `artifacts` 和第 1 版，发出 `data-artifact` 部件。
2. 界面收到后打开面板，渲染这一版。
3. 模型调用 `update_artifact` 时生成新版本，面板切到最新版，可以前后翻看。

渲染方式：

- iframe 用 `srcdoc` 加 `sandbox="allow-scripts"`，不加 `allow-same-origin`，因此是不透明来源。MyGo 保证 iframe 不能调用 Go。
- 不用自定义协议承载 Artifact 页面，因为 MyGo 把自定义协议的顶层页面视为可信页面。主窗口还用 `OnWillNavigate` 拒绝跳转到前端以外的任何地址。
- 每个 Artifact 页面注入一小段脚本，把 `console.error` 和未捕获的异常通过 `postMessage` 报告给面板。
- React 类型的 Artifact 由面板在本地编译 JSX，依赖库从 `artifact-lib://` 自定义协议加载。这个协议只提供 JS 文件，带 `Access-Control-Allow-Origin: *`。具体用 esbuild-wasm 还是更轻的 sucrase，在 M3 前做原型比较。
- MCP Apps 复用同一个渲染器。面板里运行 `@modelcontextprotocol/ext-apps` 的宿主桥。App 请求调用工具时，经 `MCPService.CallTool` 回到 Go，照常走审批策略。

### 5.7 标题生成

会话的第一条回复完成后，Go 用一个便宜的模型生成标题，写库后发 `conversation.changed` 事件。用哪个模型可以在设置里改，默认用当前 Provider 最便宜的模型。

### 5.8 技能

技能遵循 Agent Skills 开放规范（agentskills.io）。一个技能就是一个目录：`SKILL.md` 的 YAML 头部写 `name` 和 `description`，正文写操作说明；目录里还可以有 `scripts/`、`references/`、`assets/`。同一个技能目录，本应用、Claude Code 和其他支持这个规范的客户端都能用。

**来源。** 技能以文件系统为准，数据库只记录开关。

| 来源 | 位置 | 默认 | 说明 |
| --- | --- | --- | --- |
| 已安装 | `<数据目录>/skills/<name>/` | 启用 | 在设置页安装 zip 或文件夹时复制到这里 |
| 关联文件夹 | 用户添加的目录，例如 `~/.agents/skills`、`~/.claude/skills` | 停用 | 原地读取，不复制，外部的修改会实时生效。这些目录里往往有大量写代码用的技能，要逐个启用，目录才不会被挤满 |

- **扫描。** 规则照规范的集成指南：查找包含 `SKILL.md` 的子目录，跳过 `.git` 和 `node_modules`，最多往下 4 层。
- **解析。** 解析采用宽松模式。名称和目录名不一致或名称超长时，只记一条警告。只有缺少 `description` 或 YAML 无法解析时才跳过这个技能。YAML 用 `go.yaml.in/yaml/v3` 解析。
- **重名。** 已安装的技能优先，关联文件夹之间按添加顺序，设置页会显示冲突。

**目录快照。** `skills.Catalog` 通过 `atomic.Pointer` 发布不可变快照，做法和 MCP 工具列表一样。`app/` 用 `mygo.WatchFiles` 监听所有来源目录，一有变化就调用 `Rescan`，然后发出 `skills.changed`。每个 Run 只在开始时读一次快照。

**交给模型：渐进加载。** 规范建议分三层加载，这里一一对应：

1. **目录。** 系统提示里只放每个启用技能的名称和描述，格式用规范的 `<available_skills>`。条目按名称排序，保证每次请求的内容一样，Provider 的提示缓存才能命中。每条约 50 到 100 token。没有启用的技能，或者模型不支持工具调用时，系统提示里不加这一段。
2. **说明。** 模型调用 `load_skill(name)`，`name` 参数限定为启用技能名的枚举。返回值包在 `<skill_content name="…">` 里，包括去掉头部的 `SKILL.md` 正文、技能目录的绝对路径和文件清单（只列文件名，不读内容）。如果当前分支已经加载过这个技能，就只返回一句"已加载"。判断依据是当前分支的部件，不另存状态。
3. **资源。** 模型调用 `read_skill_file(name, path)` 读取 `references/` 和 `assets/` 里的文本文件。路径解析完符号链接后，必须仍在技能目录内。`scripts/` 里的脚本通过 `run_command` 执行，见 5.9。

`load_skill` 和 `read_skill_file` 默认自动执行。规范的集成指南也建议，访问技能目录不必弹审批。

**用户指定技能。** 在输入框里输入 `/` 会弹出技能列表。选中的技能显示为输入框里的标签，随 `SendRequest.Skills` 发给 Go。Run 在第一步之前，为每个指定的技能合成一次 `load_skill` 调用及其结果，作为普通 Chunk 发出。这样，用户指定的技能和模型自己加载的技能走的是同一条路径：部件、渲染、去重都相同。适配器也不需要知道用户指定了哪些技能。

**规范里的另外两个字段。** `allowed-tools` 在规范里还是实验字段，本应用忽略它。技能文件不能给自己授予免审批的权限，权限只由用户在设置里决定。`compatibility` 只用于显示，原样出现在技能详情里，例如"需要 python3 和网络"。

**设置页的"技能"页。**

- "安装技能"接受 zip（包括 `.skill`）或文件夹。先显示解析结果、文件树以及是否带脚本，用户确认后再复制到已安装目录。
- "添加文件夹"用来关联外部目录。
- 卸载已安装的技能时，用 `mygo.Shell.TrashItem` 移到废纸篓，需要时可以找回来。
- "在 Finder 中显示"打开技能目录。应用里没有技能编辑器，用户用自己的编辑器修改即可。

### 5.9 命令执行沙箱

很多技能的核心功能靠脚本完成，例如生成 docx、处理 PDF。所以应用提供一个通用工具 `run_command`。数据分析这类不依赖技能的任务也能用它。

**沙箱用 macOS 自带的 Seatbelt（`sandbox-exec`）。** 每次调用时，用当前会话的参数生成一份策略：

| 资源 | 规则 |
| --- | --- |
| 写文件 | 只能写会话工作区 `<数据目录>/workspaces/<会话 ID>/` 和系统临时目录 |
| 读文件 | 系统目录可读。家目录默认不可读，只放行工作区、技能目录和常见的工具链目录（`~/.local`、`~/.cargo`、`~/.pyenv`、`~/.nvm`、`~/.bun`、`~/Library/Python`），用户可以在设置里追加。应用数据目录里，除了当前会话的工作区和已安装的技能，其余都不可读 |
| 网络 | 默认禁止。命令需要联网时，模型要在参数里声明 `network: true`，这类调用每次都要审批 |
| 子进程 | 继承同样的限制 |

家目录默认不可读，是为了堵住一条外传路径：网页里的提示注入诱导模型读取 `~/Documents`，再通过自动执行的 `web_fetch` 把内容拼进 URL 发出去。

已在本机（macOS 26.6）用原型实测过两版策略。结果：工作区可写；技能目录和家目录不可写；`curl` 无法解析域名；`~/.ssh`、`~/Documents`、`~/.zshrc` 都读不到；技能目录里的 Python 脚本运行正常，`uv`、`node`、`python3` 也都能用；子进程同样写不了家目录。

- 命令在 `shellenv` 读到的环境变量下执行，所以能找到用户装的 `python3`、`uv`、`node`。`TMPDIR` 和常见的缓存目录都指向工作区，免得工具因为写不了 `~/.cache` 而报错。
- 默认超时 120 秒。用户点停止时，Run 的 context 被取消，整个进程组随之结束。
- 会话里的附件在第一次执行命令时克隆到工作区的 `inputs/` 下。APFS 克隆不占额外的磁盘空间。
- 每次执行后，Go 对比执行前后工作区的文件清单（路径、大小、修改时间），把新增和修改过的文件写进工具结果。命令卡片列出这些文件，可以用 `mygo.Shell.OpenPath` 打开，也可以用 `ShowItemInFolder` 在 Finder 中显示。
- `run_command` 默认每次询问，审批卡片显示完整命令，可以选"本次对话都允许"。设置里可以整体关闭命令执行，关闭后不注册这个工具。
- 删除会话时，先调用 `StopAndWait`，再删除工作区目录。目录不存在也算成功，所以重复执行没有问题。

应用本身不启用 App Sandbox，因为启用后就不能再嵌套 `sandbox-exec`。所以应用不能上架 Mac App Store，这和 PRD 只发布 DMG 的决定一致。`sandbox-exec` 已被苹果标为弃用，但实测仍然可用。据公开资料，Claude Code 和 Codex 在 macOS 上的沙箱也基于 Seatbelt，这一点没有逐一核实。原型是在终端里跑的，签名、公证并开启 hardened runtime 的应用能否正常启动 `sandbox-exec` 子进程，放进 M0 验证。

## 6. 界面和 Go 之间的接口

### 6.1 绑定的服务

```go
type ChatService struct{ /* ... */ }
func (ChatService) Send(ctx context.Context, req SendRequest, out *mygo.Channel[json.RawMessage]) error
func (ChatService) Attach(ctx context.Context, id ConversationID, from int, out *mygo.Channel[json.RawMessage]) error
func (ChatService) Stop(id ConversationID) error

type SendRequest struct {
	ConversationID ConversationID // 新会话也由界面生成 ID
	Trigger        Trigger         // submit | regenerate | continue
	ParentID       *MessageID      // submit：新用户消息挂在哪条消息下
	UserMessage    *UserInput      // submit：ID、文本、附件引用
	RegenerateID   *MessageID      // regenerate：重新生成哪条助手消息
	Approvals      []ApprovalReply // continue：审批结果
	Model          ModelRef
	Skills         []SkillName     // submit：用户用 / 指定的技能
	Options        RunOptions      // 是否允许搜索、推理强度
}
```

| 服务 | 方法 |
| --- | --- |
| `ConversationService` | `List(cursor)`、`Get(id)` 返回会话和当前分支、`SwitchBranch(id, leaf)`、`Rename`、`Delete`、`Search(query)` |
| `ProviderService` | `List`、`Save(config, key)`、`Delete`、`Validate(id)`、`ListModels(id, refresh)`、`SetModelEnabled` |
| `MCPService` | `List`（含状态）、`Save`、`Delete`、`PreviewImport(json)`、`DetectImports()`、`Reconnect(id)`、`Logs(id)`、`StartOAuth(id)`、`SetToolPolicy`、`CallTool`（供 MCP Apps 使用） |
| `ArtifactService` | `Get(id, version)`、`ListVersions(id)` |
| `AttachmentService` | `AddFiles(paths)` 返回附件引用。路径来自拖放，MyGo 会把拖进可信页面的文件路径交给页面 |
| `SkillService` | `List`（含警告和冲突）、`SetEnabled(dir, bool)`、`PreviewInstall(path)`、`Install(path)`、`Uninstall(name)`（移到废纸篓）、`AddFolder`、`RemoveFolder`、`DetectFolders()`、`Reveal(dir)` |
| `WorkspaceService` | `OpenFile(id, path)`、`RevealFile(id, path)`。路径必须在会话工作区内 |
| `SettingsService` | `Get`、`Update` |

`Send` 和 `Attach` 用 `Channel[json.RawMessage]`。Go 侧编码 `stream.Chunk`，TS 侧把收到的值当作 `UIMessageChunk` 使用。两边格式一致由第 8 节的夹具测试保证。

### 6.2 事件

| 事件 | 内容 | 用途 |
| --- | --- | --- |
| `conversation.changed` | 会话 ID | 标题生成、重命名、删除后刷新侧栏 |
| `run.state` | 会话 ID、Run 状态 | 侧栏显示后台生成中或需要审批 |
| `mcp.status` | 服务 ID、状态、错误 | 设置页和输入框的工具状态 |
| `models.changed` | Provider ID | 模型列表刷新后 |
| `skills.changed` | 无 | 技能文件夹有变化，或开关、安装、卸载之后，刷新技能列表 |
| `update.available` | 版本号 | 提示更新 |

### 6.3 ChannelChatTransport

界面的 `useChat` 用一个自定义 Transport，大约 80 行：

- `sendMessages`：从 `messages` 里取出最后一条，按 `trigger` 组装 `SendRequest`，调用 `ChatService.Send`，把 Channel 收到的值转成 `ReadableStream<UIMessageChunk>`。只发最后一条消息，完整历史由 Go 从消息树重建。
- `abortSignal` 触发时，除了取消这次调用，还要调用 `ChatService.Stop`。只取消调用不会停止 Run，见 5.1。
- `reconnectToStream`：调用 `ChatService.Attach`。页面加载时，如果这个会话有正在运行的 Run，`useChat` 会自动重新挂上。
- 审批：`addToolApprovalResponse` 之后，`sendAutomaticallyWhen` 触发续接，Transport 把审批结果放进 `Approvals`，以 `trigger = continue` 发送。

### 6.4 界面状态

| 状态 | 持有者 |
| --- | --- |
| 当前会话的消息 | `useChat`，初始值来自 `ConversationService.Get` |
| 会话列表、Run 状态 | zustand `sidebarStore`，由 `List` 和事件更新 |
| Provider、模型、设置 | zustand `settingsStore` |
| MCP 状态 | zustand `mcpStore`，由事件更新 |
| 技能列表 | zustand `skillsStore`，由 `List` 和 `skills.changed` 更新 |
| 输入框里选中的技能 | composer 组件的本地状态，发送后清空 |
| 面板开关、当前 Artifact、宽度 | zustand `uiStore` |

部件渲染用一张注册表，按部件类型找到组件：

```ts
const partRenderers = {
	text: TextPart,             // Streamdown，含 shiki、KaTeX、Mermaid
	reasoning: ReasoningPart,   // 可折叠，显示耗时
	"source-url": null,         // 不单独渲染，由 TextPart 的引用角标使用
	file: FilePart,
	"data-artifact": ArtifactCard,
	"step-start": null,
} satisfies PartRendererMap;
// 所有 tool-* 部件交给 ToolCard，它按 state 显示参数、审批、结果或错误。
// 少数工具有专门的外观，按工具名查第二张表，查不到就用通用 ToolCard：
const toolRenderers = {
	load_skill: SkillChip,      // 一行"已使用技能：xxx"
	read_skill_file: SkillChip,
	run_command: CommandCard,   // 命令、输出、产出的文件
} satisfies ToolRendererMap;
```

数学公式只认美元符号：`$…$` 行内，`$$…$$` 单独成行时是块级公式。每次对话的系统提示末尾都附一句，要求模型这样写。模型仍写成 `\( \)` 或 `\[ \]` 时，TextPart 渲染前先换成美元符号；代码里的不动，`\[1\]` 这种转义方括号也不动。完全没有分隔符的 LaTeX（例如正文里直接写 `ord_{s=1}`）无法和普通文字区分，不做猜测。模型常用但 KaTeX 没有的命令在 `MATH_MACROS` 里补定义（目前是 `\Sha` → Ш），否则含它的整条公式都会渲染失败。

## 7. 启动和退出

启动顺序：

1. 打开 SQLite，执行迁移。
2. 把 `status = streaming` 的消息改成 `aborted`。
3. 用 `shellenv` 读取用户环境变量。
4. 为每个启用的 MCP 服务启动守护 goroutine。这一步不阻塞窗口打开。
5. 扫描技能文件夹，发布目录快照，开始监听变化。
6. 打开主窗口。
7. 在后台检查更新。

每一步都可以重复执行。第 2 步的条件只匹配上次异常退出留下的消息。

退出时：停止所有 Run，消息写成 `aborted`；关闭 MCP 连接，结束 stdio 子进程；关闭数据库。

## 8. 测试

| 层 | 方法 |
| --- | --- |
| 适配器 | 夹具测试。`cmd/record` 用真实 Key 录下 Provider 的原始 SSE 流，存进 `testdata/fixtures/<provider>/<场景>/`。测试把原始流喂给适配器，比较输出的 Chunk 序列和期望文件 |
| 期望文件的来源 | 同一份原始流交给 AI SDK 官方的 TS Provider（例如 `@ai-sdk/anthropic`）处理，生成期望的 Chunk 序列。消息 ID 这类随机值先归一化，再比较。这样 Go 适配器的正确性以官方实现为准，不靠人工判断 |
| Assembler | 同一批夹具。Go `Assembler` 的结果和 AI SDK `readUIMessageStream` 的结果必须一致 |
| 工具循环 | 用按脚本回复的假适配器，覆盖多步工具调用、审批续接、停止、步数上限、崩溃后收敛 |
| 存储 | 临时 SQLite 文件，覆盖分支切换、FTS 搜索、迁移 |
| 界面 | Vitest 测 Transport 和部件注册表。Playwright 用 WebKit 引擎跑界面，最接近 WKWebView。`window.mygo` 换成一个假桥，回放同一批夹具的 Chunk 序列 |
| 技能 | 解析用规范里的示例和宽松解析的边界用例。路径越界必须被拒，包括 `..` 和指向目录外的符号链接。用户指定技能后，假适配器收到的历史里要有合成的 `load_skill` 调用 |
| 沙箱 | 把原型的用例写成 Go 测试，在 macOS 上跑：工作区可写；其他位置不可写；网络不通；家目录和应用数据目录不可读；技能脚本能运行；子进程继承限制 |
| 整体 | 真实 MyGo 应用的冒烟测试。用测试开关把适配器换成回放夹具，覆盖发送、停止、审批、Artifact |

需要用真实 Key 的只有 `cmd/record`。其他测试都离线运行。

夹具场景至少包括：纯文本、推理、原生搜索带引用、单次工具调用、多步工具调用、中途停止、Provider 报错、图片输入。

## 9. 安全

| 风险 | 措施 |
| --- | --- |
| Key 泄露 | Key 只存在钥匙串和 Go 内存里。界面只知道 `HasKey`。日志里屏蔽 Key |
| Artifact 里的恶意代码 | 不透明来源的沙箱 iframe，无法调用 Go，主窗口禁止跳转 |
| 导入的 MCP 配置执行命令 | 导入前列出完整命令，用户确认后才启用 |
| MCP 工具执行危险操作 | MCP 工具默认每次询问。审批卡片显示完整参数 |
| 模型诱导读取本地文件并外传 | `run_command` 读不到家目录（工具链目录除外）和应用数据目录，默认断网。其他文件访问只能通过用户自己配置的 MCP 服务，并受审批策略约束 |
| 第三方技能里的提示注入 | 安装前显示技能内容和文件树。关联文件夹里的技能默认停用。技能不能给自己授予免审批的权限，`allowed-tools` 字段被忽略 |
| 技能脚本或模型的命令破坏本机 | `run_command` 在 Seatbelt 沙箱里执行，只能写会话工作区。默认每次询问 |

## 10. 设计时比较过的方案

| 问题 | 方案 A | 方案 B | 选择和理由 |
| --- | --- | --- | --- |
| Run 的生命周期 | 跟随界面调用，页面刷新或切换会话就中断 | 独立于调用，界面只订阅 | **B**。用户经常在生成过程中切换会话。B 还让关窗后台生成和系统通知成为可能 |
| 工具审批 | Run 阻塞等待，另有一个方法传入审批结果 | Run 在审批处结束，用户批准后续接 | **B**。没有 goroutine 挂着等待，重启后仍能审批，和 AI SDK 7 的审批流程一致 |
| 历史由谁提供 | 界面每次发送完整消息列表 | 界面只发最后一条，Go 从消息树重建 | **B**。Go 是唯一数据源，界面拿不到也改不了历史，请求体也小 |
| 持久化时机 | 生成结束时写一次 | 增量写入，启动时收敛 | **B**。崩溃时最多丢最后 500ms 的内容 |
| 部件由谁构造 | 适配器同时返回 Chunk 和部件 | 适配器只发 Chunk，由 Assembler 统一构造部件 | **B**。部件只有一个来源，存储内容和界面显示必然一致 |
| Artifact 的来源 | 自定义协议页面 | `srcdoc` 不透明来源 | **B**。MyGo 把自定义协议的顶层页面视为可信，一旦被导航到顶层就能调用 Go |
| 设置界面 | 主窗口里的对话框 | 独立的设置窗口 | **B**。符合 macOS 惯例，设置时不遮挡对话 |
| 技能怎么交给模型 | 启用技能的 `SKILL.md` 全文都放进系统提示 | 系统提示只放目录，模型用 `load_skill` 按需加载 | **B**。这是规范推荐的渐进加载。10 个技能的目录约 1000 token，全文可能上万 |
| 用户指定技能 | 把 `SKILL.md` 正文拼进用户消息 | 合成一次 `load_skill` 调用 | **B**。加载只有一条路径，渲染、去重和历史重建都复用同一套代码 |
| 技能脚本在哪里执行 | Anthropic API 的托管容器 | 本机 Seatbelt 沙箱 | **B**。A 只能用于 Anthropic，技能还要先上传到 API，其他 Provider 都用不了 |
| 技能存在哪里 | 导入数据库 | 留在文件系统，数据库只记开关 | **B**。同一个技能目录可以和 Claude Code 等客户端共用，用户可以用自己的编辑器修改 |
| ID 由谁生成 | Go 生成 | 界面生成 UUIDv7，Go 校验 | **B**。重试 `Send` 不会重复插入 |

## 11. 界面基调

具体的视觉设计在 M1 用 `/emil:emil-design-eng` 打磨，这里只定方向：

- **像原生应用。** 隐藏标题栏，红绿灯内嵌（`TitleBarStyle`、`TrafficLightPosition`）。侧栏用毛玻璃：窗口设 `Transparent` 和 `Vibrancy`，侧栏背景半透明，主区域用不透明背景。主区域、Artifact 面板和侧栏之间只用一条细线分开，不做浮起的卡片。字体用 `system-ui`（SF Pro）和 SF Mono。深色模式跟随系统。
- **白色底，一个强调色。** 底色是不带色相的灰，浅色模式内容区纯白，色值都在 `web/src/index.css`。颜色只用在少数地方，换强调色时也只有这些地方变：用户气泡和编辑框、输入框里打开的开关（搜索，推理强度设为高）、发送和主按钮、开关、正在查看的 Artifact（描边加 "Viewing"）、链接下划线和光标。悬停、选中的会话、菜单和 Artifact 卡片的图标保持中性。侧栏里的模型图标画成单色，免得品牌色和强调色抢。
- **换任何强调色都协调。** 强调色在设置 › 通用里选，默认琥珀色，也可以选几种预设、跟随系统或自定义。`web/src/ui/accent.ts` 从一个颜色推出整套用法。`--accent` 是填充，`--accent-fg` 是填充上的文字，`--accent-text` 是表面上的文字，都按对比度推到能读清。浅色的 `--accent-soft`、`--accent-softer`、`--accent-bubble` 和描边 `--accent-ring` 按亮度定透明度，所以不管选哪个颜色，气泡和打开的开关都一样浅，换色只换色相。浅色底上的正文仍用中性色。`--accent-knob` 是开关的圆钮，强调色接近白色时改用深色。
- **内容优先。** 对话区最大宽度约 720px，居中。助手消息不加气泡，用户消息用浅色气泡。回复的过程默认折叠成一行，见 2.1。
- **动效克制。** 只给状态变化加动效：消息出现、面板滑出、推理块展开。时长 150 到 250ms，用 ease-out。打字、滚动这类高频操作不加动效。流式文本的出现方式交给 Streamdown 处理。
- **细节状态都要设计。** 空状态、加载中、出错、离线、Key 失效、MCP 断开，每一种都有明确的文案和下一步操作。

## 12. 和 PRD 里程碑的对应

| 里程碑 | 本文涉及的部分 |
| --- | --- |
| M0 | 5.3 Anthropic 适配器；5.5 的 `shellenv` 和 OAuth 深链接；5.6 的沙箱规则；5.9 的 `sandbox-exec` 在签名应用里可用 |
| M1 | 4 全部数据结构；5.1 RunManager；5.2 不含审批的工具循环；5.3 其余适配器；6 全部接口；8 夹具测试框架 |
| M2 | 5.2 审批续接；5.4 工具；5.5 MCP 管理器；5.8 技能；2.3 配置导入 |
| M3 | 5.6 Artifact 和 MCP Apps；5.9 命令执行沙箱 |
| M4 | 2.2 菜单；后台通知；7 的更新检查；签名打包 |

## 13. 待定事项

- 增量写入的间隔（暂定 500ms）和工具输出的截断阈值（暂定 100 KB），在 M1 实测后确定。
- React Artifact 的 JSX 编译方案：esbuild-wasm 或 sucrase，M3 前做原型比较。
- 标题生成默认用哪个模型，要看各家最便宜模型的质量。
- 沙箱放行哪些工具链目录。暂定的清单见 5.9，M3 时用几个常见技能实测后补全。
- 技能需要 `pip install` 这类联网安装时怎么办。目前只能走 `network: true`，每次都要审批。实际体验在 M3 用真实技能评估。
- MyGo 是否提供可以驱动真实窗口的自动化测试工具。仓库里有 `apptest` 目录，M1 时评估。
