# Codex 项目三方对照分析报告

> 分析日期：2026-07-16
> 工作目录：`C:\Users\Administrator\Desktop\codex`
> 目标官方包：`C:\Program Files\WindowsApps\OpenAI.Codex_26.707.12708.0_x64__2p2nqsd0c76g0`

---

## 一、三方总览

本工作目录下并存着 **三套代码**，它们围绕同一个目标（Codex / OpenAI 桌面 coding agent）但定位完全不同：

| 维度 | ① `fanfande_studio/` | ② 根目录 Go 项目 | ③ `_official_codex_extract/v12708/` |
|---|---|---|---|
| 性质 | 开源产品 Anybox | 官方 Codex 的 1:1 仿写 | OpenAI Codex 桌面端反编译产物 |
| 技术栈 | Electron42 + React19 + Bun/Hono Agent | Wails v2 + Go + Vanilla JS | Electron42 + Chromium（原厂打包） |
| 完成度 | 功能最全，已是独立产品 | 后端自研，前端视觉还原 | 官方完整发布版 v26.707.12708 |
| 与官方关系 | "开源版 Codex"，内置 codex 系统提示 | 仿写：UI 1:1 还原 + 自研 agent | **本体** |

- ① 是一个 pnpm monorepo（名为 Anybox），自封「开源版 Claude Code / Codex / Workbuddy」，功能最完整。
- ② 是用 Wails v2 + Go 1.22 写的 Windows 桌面应用（模块名 `Codex`，title `ChatGPT Work`），对官方 Codex/ChatGPT 桌面端做前端 1:1 视觉还原 + 后端完全自研。
- ③ 是对 `C:\Program Files\WindowsApps\OpenAI.Codex_26.707.12708.0_x64__2p2nqsd0c76g0` 的 app.asar 完整解包反编译产物，落在 `_official_codex_extract/v12708`（212MB），原 asar 与 WindowsApps 目录全程只读未改动。

---

## 二、studio 文件夹（`fanfande_studio/`）= Anybox

### 2.1 项目定位

名为 **Anybox**，开源的 **AI Agent 桌面工作台**，面向本地项目协作场景。核心口号是「开源版 Claude Code / 开源版 Codex / 开源版 Workbuddy」。核心理念：无黑盒、用户可自定义——除 LLM 层之外的「壳层」（工具轨迹、MCP、Provider、Skill、CLI 插件）都可被检查、替换、控制。

主桌面目标：Windows x64 与 macOS Apple Silicon（Early access）；Android 伴侣 App 开发中；Linux 待规划。

### 2.2 整体技术栈

- **Monorepo**：pnpm 10.28 workspace，`packages/*`。
- **桌面端**：Electron 42 + electron-vite 5 + React 19 + TypeScript 5.9 + Vite 7。
- **Agent 服务**：Bun 1.3 + Hono（HTTP 服务，默认 `http://127.0.0.1:4096`），依赖 Vercel AI SDK (`ai` v6)、`@modelcontextprotocol/sdk`、`node-pty`、`ssh2`。
- **移动端**：Expo / React Native（EAS 构建）。
- **构建/发布**：electron-builder（dist），GitHub Releases，EdgeOne Pages 部署官网。
- 根 `electron.vite.config.ts` 仅做最基础配置：main/preload 用 `externalizeDepsPlugin`，renderer 用 React 插件。
- 关键环境变量：`ANYBOX_AGENT_BASE_URL`、`ANYBOX_AGENT_WORKDIR`、`ANYBOX_DISABLE_MANAGED_AGENT`、`ANYBOX_BUN_BINARY`、`ANYBOX_SERVER_HOST/PORT`、`ANYBOX_AGENT_DATA_DIR`。

### 2.3 pnpm workspace 各 package 职责

根 package 名 `anybox` v0.1.33（私有不发布），作为工作区入口脚本聚合器（`dev`/`build`/`dist`/`cinema:*`/`site:*`/`monitor:*`/`mobile:*` 等都委托给对应 filter）。

| package (name) | 职责 |
|---|---|
| `packages/desktop` (`anybox-desktop-agent` v0.1.33) | **主桌面应用**。Electron 主进程/预加载/渲染层。`main` 入口 `out/main/index.js`。包含大量主进程逻辑（IPC、窗口管理、托盘、更新、移动桥、computer-use overlay 等）。 |
| `packages/shared` (`@anybox/shared` v0.1.5) | 共享 API 与 IPC 契约。通过 `exports` 暴露 `api/browser-extension/cinema/cinema-render/cinema-subtitles/cinema-timeline/desktop-ipc/reasoning/session/workspace-location`，依赖 zod。 |
| `packages/platform` (`@anybox/platform` v0.1.5) | 平台适配工具（src 仅 `index.ts` + 测试）。被 anyboxagent 依赖。 |
| `packages/dockview*`（`dockview`、`dockview-core`、`dockview-modules`、`dockview-react`，均 v7.0.2） | 内嵌的 **dockview 布局管理器**（fork 自 mathuo/dockview，IDE 式 docking/tabs/grid/splitview/drag-drop/floating panels）。`dockview-core` 零依赖 vanilla 核心；`dockview-react` 提供 React 组件；`dockview-modules` 是可分离特性模块（accessibility、advancedDnD、contextMenu、keyboardDocking、tabGroupChips）。 |
| `packages/cinema-web` (`anybox-cinema-web` v0.1.0) | **Cinema（视频/动画回放）Web UI**。Vite + React + zustand + react-query + @xyflow/react。features 目录：`canvas/deliver/generation/image/media/timeline/workbench`。可独立 dev/build/preview，并带 Playwright e2e。 |
| `packages/mobile-app` (`anybox-mobile-app` v0.2.4) | **移动伴侣 App**。Expo（expo-router entry），src 含 `api/components/home/hooks/i18n/services/state/utils`。home 含 approval-card、connection、thread 等；支持 Android/iOS 构建与 smoke/配对/交付校验脚本。 |
| `packages/monitor` (`anybox-monitor` v0.1.0) | **Monitor Web UI**。极简 Vite + React（src 仅 `App.tsx/main.tsx/styles.css`）。由桌面端 `monitor-window.ts` 拉起。 |
| `packages/browser-extension` (`anybox-browser-extension` v0.1.0) | Chrome 扩展桥（浏览器自动化）。src 分 `background/content/popup/shared/types`：background 含 anybox-client、commands；content 含 overlay；popup 含 main+style。 |
| `packages/browser-native-host` (`anybox-browser-native-host` v0.1.0) | Chrome **Native Messaging 宿主**。用 `bun build --compile` 编译成单文件可执行。src 含 `main.ts/agent-config.ts/framing.ts`。 |
| `packages/anyboxagent` (`anyboxagent`) | **Agent 服务与核心运行时**（Bun/Hono）。src 子目录极多：`agent/auth/automation/browser-extension/bun/bus/calendar/cinema/cli/config/connector/database/dev/env/eval/flag/git/global/id/installation/lsp/mcp/model/permission/plugin/project/prompts/provider/pty/remote/scheduler/server/session/shell/skill/snapshot/tool/util`。依赖 AI SDK、MCP SDK、node-pty、ssh2、pyright、typescript-language-server。 |
| `packages/anyboxdesktoptest` (`anybox-desktop-test` v0.1.0) | 描述为「Anybox Electron frontend」，结构与 desktop 类似（main/preload/renderer）。偏测试/集成（含 `src/renderer/src/gateway/__tests__/http.integration.test.ts`），像是 desktop 的精简验证副本。 |
| `packages/site` (`anybox-site` v0.1.0) | **官网与文档站**。Vite + React + marked。src 含 `App.tsx/AtmosphereBackground/GitActivity/InstallerDownloadButton/releaseDownloads/siteLinks`，以及 `docs/content`（概述/核心概念/faq/getting-started/providers/skills/下载安装/探索用例）、`pricing/terms/privacy/policies` 等。 |

### 2.4 packages/desktop 内部结构

`packages/desktop/src/` 分 5 个目录：

**`src/main`**（Electron 主进程，核心逻辑所在，单层平铺大量文件 + 配套 `.test.ts`）：
- 入口/IPC：`index.ts`、`ipc.ts`(超大文件)、`types.ts`、`menu.ts`、`tray.ts`、`safe-console.ts`、`safe-web-contents-send.ts`、`shutdown-diagnostics.ts`、`env-compat.ts`
- Agent 集成：`agent-client.ts`、`agent-workdir.ts`、`agent-completion-notification.ts`、`managed-agent.ts`（25KB，启动/管理内置 agent 服务）
- 窗口管理：`window.ts`、`window-state.ts`、`workbench-window-manager.ts`、`appearance-window.ts`、`monitor-window.ts`、`computer-use-overlay.ts`(18KB)
- 云/远程/移动：`desktop-cloud-relay-client.ts`(27KB)、`mobile-bridge-server.ts`(85KB)、`browser-native-messaging.ts`
- 工作区/文件/Git：`folder-workspaces.ts`、`workspace-files.ts`、`workspace-watch.ts`、`workspace-diff.ts`(28KB)、`git.ts`、`source-runtime-watch.ts`
- 预览/图像：`local-image-protocol.ts`、`local-preview-services.ts`、`preview-targets.ts`、`renderer-http-server.ts`、`pty-proxy.ts`
- 外观/更新/编辑器：`appearance-config.ts`、`appearance-themes-config.ts`、`app-icon.ts`、`updater.ts`、`external-editors.ts`(23KB)、`locale-config.ts`

**`src/preload`**：`index.ts`、`preview-webview.ts`（预加载桥，暴露受控 API 给渲染层与预览 webview）。

**`src/renderer`**：`index.html`、`public/`、`src/`。`src/` 顶层有 `App.tsx/main.tsx/styles.css/test-setup.ts/vite-env.d.ts` 及庞大的 `app/` 目录。`app/` 是渲染层主体，按功能分模块：
- 会话/工作台：`agent-session/`、`agent-workspace/`（含 composer-controller、conversation-store、session-lifecycle-controller、session-stream-controller、review-panel-controller、workbench-tab-controller、permission-requests-service 等）、`workbench/`（`WorkbenchShell.tsx`、`dockview-state.ts`、`WorkbenchPaneSurface.tsx`）
- 对话/流式渲染：`composer/`、`thread/`（`ThreadView.tsx`、`thread-markdown*`、`thread-rich-text`、流式 patch 预览、虚拟列表 hook 等）、`stream.ts`、`stream-insertion.ts`、`streaming-patch-preview.ts`
- 功能页：`mcp/`(McpServersPage)、`plugins/`、`connectors/`、`connections/`(含 SshConnectionsPage、MobileConnectionPage)、`calendar/`、`automations/`、`skills/`、`prompts/`、`tools/`、`settings/`(含 SubscriptionSettingsPanel)、`update/`
- 面板/侧栏：`sidebar/`(ActivityRail、RightSidebar、SessionMessageTreePanel、SidebarResizer)、`changes/`、`diff/`、`files/`、`preview/`、`terminal/`、`canvas/`、`html-background/`、`chrome/`(WindowChrome)
- 其它：`git/`、`external-editor/`、`i18n/`(translations/locales)、`icons.tsx`、`components.tsx`、`shared-ui.tsx`、各种 hook（`use-agent-workspace/use-appearance-state/use-desktop-shell/use-project-composer/use-settings-page`）

**`src/shared`**：主进程与渲染层共享的契约/外观逻辑：`appearance.ts`、`appearance-themes.ts`、`appearance-token-copy.ts`(+locales)、`desktop-ipc-contract.ts`、`local-image-protocol.ts`、`local-preview-protocol.ts`、`locale.ts`、`permission.ts`。

**`src/types`**：`qrcode.d.ts`（第三方无类型包的本地声明）。

### 2.5 plugins/Anybox-Plugins 与 package/

**`plugins/Anybox-Plugins`**：内置 + 第三方插件目录。每个子目录是一个插件包（含 `.anybox-plugin/plugin.json` 或 `plugin.json`）。`index.json` 是插件清单（指向 GitHub raw URL 的各 plugin.json）。主题覆盖极广，例如：`filesystem / github / gmail / google-calendar / google-drive / notion / slack / linear / postgres / supabase / cloudflare / vercel / netlify / render / temporal / circleci / coderabbit / playwright / playwright-cli / expo / canva / kling / heygen / remotion / hubspot / stripe / twilio / sentry / documents / spreadsheets / presentations / latex / feishu / feishu-cli / outlook-calendar / outlook-email / sharepoint / teams / obsidian-cli / zotero / context7 / hugging-face / neon-postgres / build-ios-apps / build-macos-apps / build-web-apps / test-android-apps / game-studio / cinema / computer-use-windows / calendar / box / browser / atlassian-rovo / superpowers / plugin-eval / test-plugin`。另含 `anybox-plugin-development/`（插件开发脚手架）与 `anybox-third-party-plugin-development.md`（开发文档副本）、`scripts/`、`outputs/`。

**`package/`**（发布包）：注意——它**不是** Anybox 自身的发布产物，而是一份 **Vercel AI SDK (`ai` v5.0.0, Apache-2.0) 的发布包副本**（`dist/` + `internal.d.ts/mcp-stdio.d.ts/test.d.ts` + CHANGELOG/README/LICENSE）。推测是作为本地依赖/对照存放的 AI SDK 产物（`anyboxagent` 依赖 `ai` v6，这里存的是 v5 发布结构供参考或打包）。

### 2.6 docs/ 设计文档功能模块清单

- `agent-eval-module-design.md` — Agent 评测模块
- `ai-credits-subscription-usage-pack-design.md` — AI 积分/订阅/用量包
- `anybox-for-cinema-design.md` — Cinema 视频回放
- `anybox-mobile-desktop-control-implementation.md` — 移动端桌面控制
- `anybox-third-party-plugin-development.md` — 第三方插件开发
- `automation-feature-design.md` — 自动化功能
- `button-guidelines-preview.html` / `button-guidelines-preview-frame.html` — 按钮规范预览
- `computer-use-windows-implementation.md` — Windows computer-use（屏幕操控）
- `connector-development-guide.md` — Connector 开发指南
- `download-cdn.md` / `edgeone-pages-migration.md` — 下载 CDN / EdgeOne 迁移
- `html-background-feature-design.md` — HTML 背景层
- `mor-application-plan.md` — 应用规划
- `multi-session-concurrency-comparison.md` — 多会话并发对比
- `planner-module-design.md` — Planner 模块
- `plugin-local-connectors-design.md` — 本地 Connector 插件
- `plugin-module-implementation.md` / `plugin-module-v1.md` — 插件模块实现/v1
- `right-sidebar-resizer-workbench-refflow-lag.md` — 右侧栏 resizer 与 workbench reflow 卡顿
- `thread-view-frontend-design.md` / `thread-view-render-flow.html` — 会话视图前端/渲染流程
- `todo-calendar-design.md` — 待办/日历

根目录还有 `design-qa.md`（订阅设置页对照参考实现的视觉 QA 记录）。

### 2.7 与 Codex / OpenAI 桌面端的引用与对照

Anybox 显式将自己定位为「开源版 Codex」，并且**直接复用了 Codex CLI 的系统提示词**作为内置预设：

- **提示词文件**（`packages/anyboxagent/src/session/prompt/`）：
  - `codex.md` — 开篇即："You are a coding agent running in the Codex CLI, a terminal-based coding assistant. Codex CLI is an open source project led by OpenAI..." 并包含完整的 AGENTS.md 规范说明、Sandbox and approvals、personality 等段落。
  - `codexsystem.md` 与 `codexsystem.zh-hans.md` — Codex 系统提示（英文 + 简体中文版）。
- **预设注册**（`packages/anyboxagent/src/session/support/prompt-presets.ts`）：导入上述三个提示，注册了 `system-codex`（codexsystem prompt）、`system-codex-zh-hans`（简中）等预设，供会话选择使用。
- **代码引用**（`anyboxagent/src`）：`auth/provider-auth.ts`、`plugin/plugin.ts`、`provider/provider.ts`、`provider/transform.ts`、`session/core/{context-window,llm,system}.ts` 均含 codex 相关逻辑。

**对照/抓取产物**（根目录隐藏文件，非源码）：
- `.codex-codex-app-snapshot.txt`（264KB）— 抓取 **Codex 桌面 App** UI 的可访问性快照（`RootWebArea "Codex" url="app://-/index.html"`，Electron 的 `app://` 协议，证实对照对象是 OpenAI Codex 桌面端）。
- `.codex-drag-snapshot.txt`（276KB）— Codex App 拖拽交互的 UI 快照。
- `.codex-resize-trace.json`（35MB）— Codex App resize 事件的完整 trace（用于研究 `right-sidebar-resizer-workbench-reflow-lag.md` 这类布局卡顿问题）。

### 2.8 studio 关键路径速查

- 根配置：`fanfande_studio/{package.json, pnpm-workspace.yaml, electron.vite.config.ts, README.md, README.zh-CN.md}`
- 桌面主进程：`fanfande_studio\packages\desktop\src\main\`（入口 `index.ts`，超大 `ipc.ts`/`types.ts`）
- 桌面渲染层：`fanfande_studio\packages\desktop\src\renderer\src\app\`
- 共享契约：`fanfande_studio\packages\shared\src\{index.ts, api.ts, desktop-ipc.ts, session.ts, cinema*.ts}`
- Agent 核心：`fanfande_studio\packages\anyboxagent\src\`（`server/`、`session/`、`cli/cmd/`、`provider/`、`mcp/`、`tool/` 等）
- Codex 提示：`fanfande_studio\packages\anyboxagent\src\session\prompt\{codex.md, codexsystem.md, codexsystem.zh-hans.md}`
- 插件清单：`fanfande_studio\plugins\Anybox-Plugins\index.json`
- 文档：`fanfande_studio\docs\*.md`
- AI SDK 发布包副本：`fanfande_studio\package\`

---

## 三、Go 版本项目（根目录）= Wails Codex 仿写

### 3.1 整体架构

这是一个用 **Wails v2 + Go 后端 + 原生前端(无框架,Vanilla JS/HTML/CSS)** 构建的 Windows 桌面应用，模块名 `Codex`，Go 1.22，产品名/title 为 `ChatGPT Work`。

**main.go**（`C:\Users\Administrator\Desktop\codex\main.go`，53 行）
- 唯一职责：启动 Wails 应用。流程为：`envload.LoadUserShellEnv()` 先加载用户环境 → `NewApp()` → `wails.Run(...)`。
- `//go:embed all:frontend/src` 把前端资源嵌进二进制。
- Wails 选项：`Frameless: true`（自绘标题栏）、1280x730、浅灰背景、Windows webview2 非透明。`Bind: []interface{}{app}` 把 App 的所有方法暴露给前端。
- 注释点明 "Pitfall 1: GUI process inherits incomplete env"，所以环境加载必须在任何东西之前跑。

**app.go**（`C:\Users\Administrator\Desktop\codex\app.go`，422 行）
- 定义 Wails 绑定的核心结构 `App{ctx, store *store.Store, runner *agent.Runner}`。
- `startup(ctx)`：把 bin 目录加入 PATH（`ensureBundledBinsOnPath`）→ 打开 store（`store.DefaultDataDir()`，即 `%APPDATA%\Codex\state.json`）→ `resetStaleRuntimes()` 把上次崩溃残留的 "running" 会话标记为 "interrupted" → 创建 `agent.Runner` 并注入 ctx → `importLegacyProviders()` 从旧 `codex-desktop/providers.json` 迁移 Provider 配置。
- 其余是给前端的 API 方法（见 3.3 节）和两个事件桥 `OnAgentEvent`/`OnAgentRuntime`（订阅 Wails 的 `agent:event`/`agent:runtime` 频道，转给 JS 回调）。

### 3.2 internal/ 各包职责

#### 3.2.1 internal/agent/agent.go（803 行）—— `agent.Runner`

核心调度引擎。`Runner{store, ctx, approvals map, executions map}`，带 `sync.Mutex`。

- **会话/执行 (execution)**：`Run(ctx, sessionID, userText)` 是主循环。`beginExecution` 用 `context.WithCancel` 建一个 turn，生成 turnID，写入 `executions[sessionID]`（同一 session 同时只允许一个 execution，重复会报 "session is already running"）。循环上限 `maxSteps = 12` 步：每步调 `client.ChatStream` 流式取模型输出 → 若无 ToolCalls 则 `completedByModel` 退出 → 否则逐个执行工具，把 tool_result 拼回 history 继续。终态有 completed / cancelled / failed / blocked(步数耗尽)。
- **审批 (approval)**：工具执行器 `tools.Executor.Approve` 是个回调，Runner 在里面建 `chan bool`，登记到 `approvals[req.ID]`，切到 phase `waiting_approval`，并发 `approval` 事件给前端。前端调 `ResolveApproval(id, bool)` → `wait.ch <- approved` 解除阻塞。`Interrupt()`/`InterruptSession()` 会给等待中的 approval 发 `false` 并删登记。
- **中断**：靠 `context.CancelFunc`（存在 `executions[sessionID].cancel`）。`Interrupt()` 取消所有 execution 的 cancel 并唤醒所有 approval。
- **运行时事件**：有两套事件流。`emit(Event)` 走 Wails `agent:event` 频道（高层语义事件：delta/tool_call/diff/approval/idle 等）；`emitRuntime(...)` 走 `agent:runtime` 频道并可选 `persist` 到 `store.RuntimeEvent`（细粒度带 Seq 序号的事件：turn.started/text.delta/tool.started/patch.generated 等，上限 2000 条）。
- **上下文压缩 (Compact)**：`shouldCompact` 估算 token 超过 contextWindow 70% 时自动调 `compactWithClient` 让模型总结 transcript，存到 `sess.Context.Summary`。`CompactSession` 暴露为前端方法做手动压缩。`buildHistory` 在有 summary 时只保留最近 8 条消息，把 summary 作为 system 注入。
- **计划工具**：`update_plan` 工具不走 `exec.Run`，而是 `executePlan` 特殊处理，更新 `sess.Tasks`（最多一个 in_progress），发 `task_state` 事件。
- System prompt 自报 "You are Codex, a coding agent embedded in a desktop app"，强调 workspace-only / full access 两种模式、write_file/apply_patch 需审批、优先小而可审查的改动。

#### 3.2.2 internal/llm/openai.go（247 行）—— LLM 客户端

OpenAI 兼容的 Chat Completions 客户端，无第三方 SDK，纯 `net/http` 手写。

- 结构：`Message{Role, Content, ToolCalls, ToolCallID, Name}`、`ToolCall{ID, Type, Function}`、`FunctionCall{Name, Arguments}`、`ToolDef{Type, Function}`、`ToolFunction{Name, Description, Parameters map}`。
- `Client{BaseURL, APIKey, HTTPClient}`，请求 `POST {BaseURL}/chat/completions`，带 `Authorization: Bearer`。
- `ChatStream(ctx, model, messages, tools, onEvent)`：SSE 逐行读 `data:` 行，解析 delta.content 和 delta.tool_calls（按 index 累积 id/name/arguments），发出 `StreamEvent{Type: "delta"|"tool_call"|"done"|"error", Text, ToolCallID, ToolName, Arguments, Finish, Error, Message *Message}`。遇到 `[DONE]` 或 finish_reason 收尾，组装完整 `Message`（含 ToolCalls）经 `done` 事件返回。有错误块时立即返回。
- `ChatOnce`：非流式一次性请求，60s 超时，用于压缩/标题生成。

#### 3.2.3 internal/store/store.go（884 行）—— 会话/Provider/偏好存储

单一 JSON 文件持久化（`%APPDATA%\Codex\state.json`），`sync.RWMutex` 保护，原子写（tmp + Rename）。

- 数据目录：`DefaultDataDir()` = `os.UserConfigDir()/Codex`，`Open(dir)` 加载 `state.json`，不存在则写默认。
- 核心结构：`State{Settings, Preferences, Providers, Projects, Sessions, Shortcuts, Plugins, Pets, Connections(SSH), Scheduled, PullRequests}`。
  - `Session`：`ID/Title/ProjectID/ProviderID/Model/Pinned/Archived/Messages[]/Runtime/Tasks[]/TaskExplanation/Context{Summary,CompactedAt,CompactionCount}/RuntimeEvents[]`。
  - `Message{ID, Role, Parts[]}`；`MessagePart.Type` 可为 text|tool_call|tool_result|approval|diff|error。
  - `SessionRuntime{Status, Phase, TurnID, StartedAt, FinishedAt, LastEventSeq, Error}`；`RuntimeEvent{EventID, SessionID, TurnID, Seq, Timestamp, Type, Payload}`。
  - `Provider{ID, Name, BaseURL, APIKey, Protocol, Models, DefaultModel, ContextWindow, MaxOutput}`。
- `Preferences` 是个 UI 偏好大袋子：`Appearance/Voice/Personalization/Pets/Browser/ComputerUse/Git/Environments/Worktrees`。默认值里能看到仿照 ChatGPT 桌面端的痕迹：字体 "OpenAI Sans"/"Carlito"、默认 pet 名 "codex"、ComputerUse allowlist `chrome/code/notepad`、Git squash 合并。
- 默认数据：`defaultProviders()` 一个 OpenAI 兼容 Provider(gpt-4o-mini)；`defaultPets()` 9 个桌面宠物 spritesheet；`defaultPlugins()` 8 个插件条目(Calendar/Figma/GitHub/Linear/Notion/Slack/Superpowers/Weather)；`defaultShortcuts()` 18 个快捷键绑定。
- 方法：Snapshot/Settings/Provider 增删查/Project 增删查/Session 增删查及 `UpdateSession(id, mutate)` 原子变更/Runtime 追加与读取/Tasks/Context/Preferences/Shortcuts/Plugins/Pets/Connections/Scheduled/PullRequests 的 get+save/Archive 系列。

#### 3.2.4 internal/tools/tools.go + diff_test.go（444 + 18 行）—— 工具定义与执行

`tools.Executor{WorkDir, FullAccess, Shell, Approve func}`。

- `ToolDefs()` 定义 6 个工具：`shell`、`read_file`、`list_dir`、`write_file`、`apply_patch`、`update_plan`。
- `Run(ctx, name, argsJSON)` 分发；`resolve(p)` 做路径沙箱：非 `FullAccess` 时拒绝 workspace 之外的路径（用 `filepath.Rel` 检查 `..`）。
- `shell`：按 `Shell` 选 `powershell.exe -NoProfile -NonInteractive -Command` 或 `cmd.exe /C`，`SysProcAttr{HideWindow: true}` 隐藏控制台窗口，默认 120s 超时，输出截断 100KB。
- `read_file`：带行号 `"%6d|..."` 格式，默认 limit 400 行。
- `write_file`/`apply_patch`：非 FullAccess 时先算 unified diff 再调 `Approve` 回调等用户审批；`Result{OK, Output, Diff, Path, Denied}`。
- `unifiedDiff`：自写的简易 LCS-ish diff（非完美 Myers），生成 `--- a/` `+++ b/` `@@` 块。
- `diff_test.go`：`TestUnifiedDiffShowsChange` 验证 diff 能正确显示新增行 `+world`。

#### 3.2.5 internal/envload/env_windows.go + env_other.go（81 + 5 行）

解决 Windows GUI 进程继承不到用户登录环境（PATH 被裁剪）的问题。

- `LoadUserShellEnv()`：跑一段 PowerShell，用 `[Environment]::GetEnvironmentVariables('User'/'Machine')` 以 `\x1f`（单元分隔符）分隔 key/value 输出（避免值里含 `=` 污染解析）。User 优先于 Machine。PATH 单独按 `mergePath` 去重合并（User+Machine+现有）。其余变量仅在当前进程缺失时 `os.Setenv`。
- `env_other.go`：`//go:build !windows` 空实现，直接 `return nil`。

### 3.3 app.go 暴露给前端的方法清单（Wails Bind）

按类别（共约 40 个，与 `frontend/wailsjs/go/main/App.d.ts` 自动生成一致）：

- 状态/设置：`GetState` `GetSettings` `SaveSettings` `GetPreferences` `SavePreferences`
- Provider：`ListProviders` `SaveProvider` `DeleteProvider`
- Project：`ListProjects` `AddProject` `PickProjectFolder` `PickAttachmentFiles` `DeleteProject`
- Session：`ListSessions` `GetSession` `NewSession` `DeleteSession` `SendMessage` `GetRuntimeEvents` `CompactSession`
- Agent 运行/审批：`Interrupt` `InterruptSession` `IsRunning` `IsSessionRunning` `ResolveApproval`
- 目录/分类目录：`ListShortcuts` `SaveShortcuts` `ListPluginEntries` `SavePluginEntries` `ListPets` `SavePets` `ListConnections` `SaveConnections` `ListScheduledTasks` `SaveScheduledTasks` `ListPullRequests` `SavePullRequests`
- 归档：`ArchiveSession` `UnarchiveSession` `ListArchivedSessions` `DeleteArchivedSessions`
- 杂项：`OpenPath` `OnAgentEvent` `OnAgentRuntime`

### 3.4 json_helpers.go

`C:\Users\Administrator\Desktop\codex\json_helpers.go`（11 行）极薄：定义 `jsonUnmarshalImpl`/`jsonMarshalImpl`，只是 `encoding/json` 的 `Unmarshal`/`Marshal` 直通。作用是给 `app.go` 里的 `jsonUnmarshal`/`jsonMarshal` 包装提供一个可替换的注入点（目前没替换实现，像是为将来换 JSON 库或加自定义逻辑预留的间接层）。

### 3.5 frontend/src 和 frontend/wailsjs 结构

- `frontend/src`：原生前端，无构建框架。
  - `index.html` 入口。
  - `js/`：`bootstrap`（入口，见 workbuddy 笔记）、`state`、`router`、`shell`、`home`、`discovery`、`settings`、`render`、`agent-events`（消费 agent 事件）。
  - `styles/`：`tokens`、`shell`、`home`、`discovery`、`settings`、`settings-pages`、`dark`（浅色+深色主题，据 workbuddy 记录是按官方截图 1:1 还原）。
  - `assets/`：`fonts`、`images`（含 codex-home-hero light/dark 的 mp4+still）、`pets`（9 个宠物 spritesheet webp）、`plugins`、`LICENSES.md`。
- `frontend/wailsjs`：Wails **自动生成**的绑定（文件头注明 "DO NOT EDIT"）。
  - `go/main/App.d.ts` + `App.js`：`App` 全部方法的 TS 声明与 JS 桥。
  - `go/models.ts`：store 包所有结构体的 TS 类型。
  - `runtime/`：Wails 运行时（`runtime.js`/`runtime.d.ts`/`package.json`），提供 `EventsOn` 等。

### 3.6 build/、bin/、scripts/、screenshots/、.workbuddy/

- `build/`：Wails 标准构建目录。`appicon.png`、`bin/`（wails build 输出 `Codex.exe`，约 25MB）、`darwin/`（Info.plist，本项目不用）、`windows/`（icon.ico、manifest、installer、info.json）。
- `bin/`：随产品分发的可选辅助二进制。当前只有 `rg.exe`（ripgrep，4.2MB）和一个 `README.txt`。启动时 `ensureBundledBinsOnPath` 会把它加进 PATH，让 agent 的 shell 工具能找到 rg。`scripts/build.ps1` 构建后会把 `bin/rg.exe` 复制到 `build/bin/`。
- `scripts/`：`build.ps1`（wails build + 拷贝 rg）、`smoke_store.go` 和 `e2e_tools.go`（两个可 `go run` 的冒烟/端到端测试脚本）。
- `screenshots/`：开发期对照用截图。根目录 6 张桌面端迭代截图（01-desktop ~ 06-final-home），`local/` 与 `official/` 子目录分别放本项目与官方 Codex 的对照图。
- `.workbuddy/`：本项目的开发笔记/记忆库。`memory/` 里记录了架构梳理、约束、验证基线、以及"官方截图 1:1 还原第二轮"的详细改动日志（改了哪些 CSS/JS 文件）。

### 3.7 eng.traineddata 暗示什么功能

`eng.traineddata`（5.2MB）是 **Tesseract OCR 的英文训练数据**。但它在整个 Go/JS/JSON 源码里**无任何引用**（grep traineddata/tesseract/ocr 均无命中），也没在 go.mod 依赖里出现 gocv/leptonica/tesseract 绑定。

结论：这是**预留/未接通**的素材，暗示项目计划做"图片/截图 OCR 识别"功能（可能与 `ComputerUse` 偏好、`PickAttachmentFiles` 的图片附件、或 screenshots 比对相关），但当前后端尚未接入 OCR 引擎。配合 store 里的 `ComputerUseSettings{Allowlist}`、`BrowserSettings.Screenshots: "ask"` 看，方向应是"计算机操作/屏幕读取"类能力，目前只停留在数据结构和前端占位。

> 对照官方反编译（见第四节）：官方 Codex 桌面端的 CUA 能力用 `cua_node` 里的 **tesseract.js + sharp + playwright** 实现，与这里的预留方向一致——可据此把 Go 版的 OCR/CUA 接通。

### 3.8 这个 Go 项目和 Codex 桌面端的关系

它是**对 OpenAI 官方 Codex/ChatGPT 桌面端的仿写（1:1 视觉还原 + 自研后端）**，而非官方代码或其一部分。证据链：

- `_official_extract/`、`_official_codex_extract/` 是只读的官方应用解包参考树（含 native-menu-locales、webview 等），workbuddy 笔记明确把它们标为"只读参考树"。
- `screenshots/official/` 放官方截图，`local/` 放本项目截图做逐像素对照；workbuddy 详细记录了"浏览 55 张官方截图提取设计规范"并据此重写 8 个 CSS + 9 个 JS 文件，精确到 `ChatGPT Work` 品牌、`Codex++ 1.2.34` 版本徽章、中英双语菜单。
- store 默认值大量复刻官方细节：桌面宠物（codex/dewey/bsod 等 9 个）、插件目录（Calendar/Figma/GitHub/Linear/Notion/Slack/Superpowers/Weather）、字体 "OpenAI Sans"、ComputerUse allowlist。
- 但**后端是完全自研的**：Wails v2 + Go，OpenAI 兼容流式客户端自己手写，agent 循环、审批、工具、JSON 文件存储都是自己实现，系统提示自报 "You are Codex, a coding agent embedded in a desktop app"。它是"前端长得像官方、后端是功能子集的桌面 coding agent"。

**功能完成度**：核心 agent 链路（会话/流式/工具/审批/压缩/计划/中断/事件双频道）已接通并能 `wails build` 出 25MB 的 `Codex.exe`；但据 workbuddy 笔记，部分菜单、文件添加、Agent/Plan 切换和自定义窗控仍是占位或未接通，`eng.traineddata` 的 OCR 能力也尚未接入。

### 3.9 Go 项目关键路径速查

- `C:\Users\Administrator\Desktop\codex\main.go`、`app.go`、`json_helpers.go`、`go.mod`、`wails.json`
- `C:\Users\Administrator\Desktop\codex\internal\agent\agent.go`
- `C:\Users\Administrator\Desktop\codex\internal\llm\openai.go`
- `C:\Users\Administrator\Desktop\codex\internal\store\store.go`
- `C:\Users\Administrator\Desktop\codex\internal\tools\tools.go`、`diff_test.go`
- `C:\Users\Administrator\Desktop\codex\internal\envload\env_windows.go`、`env_other.go`
- `C:\Users\Administrator\Desktop\codex\frontend\wailsjs\go\main\App.d.ts`（绑定清单）、`models.ts`（TS 类型）
- `C:\Users\Administrator\Desktop\codex\.workbuddy\memory\`（开发笔记）
- `C:\Users\Administrator\Desktop\codex\bin\rg.exe`、`scripts\build.ps1`

---

## 四、Codex 桌面端深度反编译（官方本体）

### 4.1 任务执行结果

- 原始 asar 路径：`C:\Program Files\WindowsApps\OpenAI.Codex_26.707.12708.0_x64__2p2nqsd0c76g0\app\resources\app.asar`（199 MB，只读未改）
- 解包输出：`C:\Users\Administrator\Desktop\codex\_official_codex_extract\v12708`（212 MB，使用新建子目录避免覆盖既有内容）
- sourcemap 状态：包内所有 `.js` 末尾都有 `//# sourceMappingURL=xxx.js.map` 引用注释，但实际提取目录内 `.map` 文件数为 **0** —— 发布构建已剥离 sourcemap，无法直接还原源码，后续反编译需依赖变量名混淆后的 bundle。

### 4.2 包结构概览

asar 顶层仅 4 项：

```
package.json                      (5412 B,主入口声明)
.vite/build/                      (22 个打包后的 JS,主进程与 worker)
webview/                          (前端渲染产物,index.html + 5167 个 js chunk + apps 图标)
node_modules/                     (@worklouder/device-kit-oai 等)
native-menu-locales/               (~60 个语言 json,原生菜单本地化)
```

`app.asar.unpacked/node_modules/` 在 install 目录（`app\resources\` 下），保留原生编译模块：`better-sqlite3`、`node-pty`、`@worklouder/device-kit-oai`。

### 4.3 package.json 关键字段

- `name: openai-codex-electron`、`productName: Codex`、`version: 26.707.91948`
- `main: .vite/build/early-bootstrap.js`（注意不是直接的 main.js）
- 构建元数据：`codexBuildFlavor: prod`、`codexBuildNumber: 5440`、`codexAppBrand: chatgpt`、`codexWindowsPackageIdentity: OpenAI.Codex`
- 关键依赖：Electron 42.1.0、`@sentry/electron`、`better-sqlite3`、`node-pty`、`ws`、`zod`、`capnweb`(cap'n proto RPC)、`ssh-config`、`objc-js`、`browser-api`/`browser-backend-common`（浏览器使用）、`@worklouder/device-kit-oai`（设备灯光 kit）、`@oai/integrity-state`（完整性校验）
- 构建工具链：electron-forge 7.11 + vite 8.0.3 + tsgo + oxlint/oxfmt + playwright 1.58（用于 e2e）

### 4.4 Electron 主进程关键逻辑

#### 4.4.1 启动链（入口 → bootstrap）

1. `early-bootstrap.js`（216 B，极简）：`require('./src-BZqs_tzA.js')` → 处理 darwin 的 desktop-open-path-queue → `require('./bootstrap-Cd2r8sPv.js')`
2. `bootstrap-Cd2r8sPv.js`（18 KB）：处理 Intel-on-Apple-Silicon 启动警告、`CODEX_ELECTRON_CHROMIUM_SWITCHES` 环境变量解析、调用主 `main-Bqhy5SCL.js`
3. `main-Bqhy5SCL.js`（1.66 MB，核心主进程）：electron 模块被别名化为变量 `c`（经 `e.o(c)` 包装，推测是 integrity-state 的代理校验包装）

#### 4.4.2 BrowserWindow 创建模式（共 4+ 处）

- 主窗口：`new c.BrowserWindow({acceptFirstMouse:true, backgroundColor:'#00000000', ...darwin:{enableLargerThanScreen:true}...})`
- 次窗口：`width:n8, height:r8, useContentSize:true, title:m, show:false, resizable:false, ...p.win...`（推测为头像/quick-chat 弹窗）
- 小型窗口：`width:420, height:176, resizable:false, maximizable:false, show:false, webPreferences:{contextIsolation:true, nodeIntegration:false, sandbox:true, spellcheck:false, devTools:false}`（通知/对话框类）
- 通用窗口：`width:b, height:x, ...`

#### 4.4.3 IPC 通道清单（共 18 个，全部 `codex_desktop:` 前缀）

| 通道 | 用途 |
|---|---|
| `message-from-view` / `message-for-view` | 主↔渲染双向消息（通过 invoke） |
| `worker:${id}:from-view` / `worker:${id}:for-view` | worker 线程与渲染层消息桥（动态 id） |
| `connect-app-host` | 渲染层通过 MessagePort 连接 app host |
| `mcp-app-sandbox-host-message` / `mcp-app-sandbox-guest-message` | MCP 应用沙箱宿主/客户消息 |
| `show-context-menu` / `show-application-menu` | 原生上下文/应用菜单 |
| `get-sentry-init-options` | 同步获取 Sentry 初始化项 |
| `get-build-flavor` / `get-uses-owl-app-shell` | 构建标识查询 |
| `get-system-theme-variant` / `system-theme-variant-updated` | 系统主题（亮/暗）同步 |
| `get-shared-object-snapshot` | 渲染层获取共享对象快照 |
| `get-fast-mode-rollout-metrics` | 快速模式灰度指标 |
| `start-file-drag` | 启动原生文件拖拽 |
| `trigger-sentry-test` | Sentry 测试错误触发 |
| `browser-sidebar-runtime-message` | 浏览器侧边栏运行时消息 |

#### 4.4.4 主进程其他要点

- `DeviceCheck` attestation 机制（macOS arm64 专用）：通过 `native/devicecheck.node` 生成 token，用 CBOR 编码 bundleId/signals/locale/timezone/screenSize/sessionId 等拼成 `v1.<base64>` 令牌（`attestation/generate` 方法）
- WSL 路径转换逻辑（`convertWindowsPathToWslPath`、`preferWslPaths`）内嵌于主进程
- `child-process-snapshot-worker.js`（569 KB）：子进程快照 worker
- `codex-micro-service-CR6sUcZG.js`（13 KB）：CodexMicroService，基于 `@worklouder/device-kit-oai`（WLDeviceCommImpl/WLDeviceDiscovery/RPCApiOAI），管理设备连接、灯光效果（OAILightingEffect）、电池刷新、inactivity 超时——这是 Codex 桌面端与 OpenAI 硬件设备（如 Worklouder 灯）的集成层
- `worker.js`（1.4 MB）、`sqlite-B1YNeAip.js`（4.2 MB，better-sqlite3 打包）用于后台数据持久化
- `comment-preload.js`（332 KB，大文件）：评论/批注功能的 preload，涉及 DOM 属性值快照与 diff（`getPropertyValue`、`previousValue`）

### 4.5 preload 暴露的 API

#### 4.5.1 主 preload（`.vite/build/preload.js`，3.2 KB）

通过 `contextBridge.exposeInMainWorld('electronBridge', j)` + `exposeInMainWorld('codexWindowType', 'electron')`。`electronBridge` 对象方法：

- `windowType`（返回 `electron`）
- `getPreloadStartedAtMs()`
- `sendMessageFromView(t)`（invoke `message-from-view`，特殊处理 `shared-object-set`）
- `getPathForFile(t)`、`startFileDrag(t)`
- `sendWorkerMessageFromView(t, n)` / `subscribeToWorkerMessages(t, n)`（动态 worker id）
- `showContextMenu(t)`、`showApplicationMenu(t, n, i)`
- `getFastModeRolloutMetrics(t)`、`getSharedObjectSnapshotValue(e)`
- `getSystemThemeVariant()` / `subscribeToSystemThemeVariant(e)`
- `triggerSentryTestError()`、`getSentryInitOptions()` → `getAppSessionId()`
- `getBuildFlavor()`
- `isDeviceCheckSupported()`（darwin arm64）、`isIntelMacBuild()`（darwin x64）
- `usesOwlAppShell()`

启动时同步 sendSync 获取 sentryInitOptions/buildFlavor/usesOwlAppShell/sharedObjectSnapshot/systemThemeVariant，并立即设置 `<html>` 的 `electron-dark`/`electron-light` class。

#### 4.5.2 sandbox-preload（`.vite/build/sandbox-preload.js`，2.2 KB）

MCP 应用沙箱 preload，限制 origin 必须为 `web-sandbox.oaiusercontent.com` 或其子域，且必须含 `app=skybridge&locale=&deviceType=desktop&unsafeSkipTargetOriginCheck=true` 参数。校验一组必备 MessagePort 名（`navigate`、`notifyMcpAppsHostContext`、`runWidgetCode`、`setTheme`、`setWidgetData` 等），通过 `ipcRenderer.postMessage('codex_desktop:mcp-app-sandbox-guest-message', ...)` 转发。沙箱 initId 从 URL hash 的 `initId` 参数取，正则 `/^[A-Za-z0-9_-]{1,128}$/` 校验。

#### 4.5.3 avatar-overlay-composition-surface-preload.js

头像叠加层 preload，监听 `connect-avatar-overlay-composition-surface-host` 消息并转发 MessagePort 到主进程，转发 `focus-composer` / `surface-preparation-updated` 事件。

### 4.6 前端渲染产物

- 入口 HTML：`webview/index.html`（13.9 KB），含启动 splash（OpenAI blossom logo SVG + shimmer 动画）与严格 CSP
- CSP 要点：`default-src 'none'`；`frame-src`/`child-src` 允许 `self`、blob、`*.web-sandbox.oaiusercontent.com`；`connect-src` 允许 `ab.chatgpt.com`、`api.mapbox.com`、`cdn.openai.com`、`wss://chatgpt.com`、`wss://ws.chatgpt.com` 等；`script-src 'self' + 一个固定 sha256 + wasm-unsafe-eval`
- 入口 JS：`webview/assets/index-BcqYJ_BA.js`（27 KB）——仅是 Vite 懒加载清单，动态 import `rpc-CmPXXDn3.js` 与 `app-main-DJ6rrd0b.js`
- chunk 数量：**5167 个 JS chunk**（含大量按功能拆分：composer、thread、diff、pull-request、browser-sidebar、skill、plugin、settings 等），整体规模庞大，反映 Codex 桌面 UI 功能复杂度
- 另有 `webview/apps/` 下约 27 个 IDE/终端图标的 PNG/SVG（vscode、cursor、intellij、warp、ghostty 等，用于检测/展示用户编辑器）
- 第二个 HTML：`avatar-overlay-composition-surface.html`（7.6 KB，头像叠加层）

### 4.7 原生依赖清单

#### 4.7.1 install 目录 `resources/native/` 下的 `.node` 模块（仅 Windows x64）

| 模块 | 大小 | 用途（从 main.js 代码引用推断） |
|---|---|---|
| `computer-use-app-icons.node` | 162 KB | computer-use（CUA）场景下获取应用图标 |
| `windows-account.node` | 768 KB | Windows 账户信息查询 |
| `windows-updater.node` | 1.2 MB | Windows 自动更新 |

main.js 中还引用了（多平台，本机未全列出 .node 文件，因 platform 判断仅加载对应平台）：`avatar-overlay.node`、`browser-use-peer-authorization.node`、`devicecheck.node`(mac arm64 attestation)、`input-monitoring-permission.node`(macOS 输入监控权限)、`remote-control-device-key.node`(远程控制设备密钥)、`root.node`、`sky.node`。

#### 4.7.2 app.asar.unpacked/node_modules（原生编译模块）

- `better-sqlite3` —— SQLite 数据库
- `node-pty` —— 伪终端（终端集成）
- `@worklouder/device-kit-oai` —— 设备通信 kit

#### 4.7.3 install 目录 `resources/` 下的可执行/数据文件

| 文件 | 大小 | 用途 |
|---|---|---|
| `codex.exe` | 341 MB | 核心运行时（大体积，可能含 Rust/二进制） |
| `codex` (无扩展) | 298 MB | codex 运行时另一形态 |
| `codex-code-mode-host.exe` | 53 MB | code-mode 宿主（类似 VS Code 集成） |
| `codex-code-mode-host` | 46 MB | 同上另一形态 |
| `codex-command-runner.exe` | 1.2 MB | 命令运行器 |
| `codex-windows-sandbox-setup.exe` | 8.8 MB | Windows 沙箱设置 |
| `rg` / `rg.exe` | 5.4 MB | ripgrep（搜索） |
| `chatgpt-tray-dark/light.ico` | 各 313 KB | 托盘图标 |
| `codex-notification.wav` | 164 KB | 通知音 |
| `icon-chatgpt.ico` | 108 KB | 应用图标 |
| `THIRD_PARTY_NOTICES.txt` | 2.2 MB | 第三方许可 |

### 4.8 CUA / Skills / Plugins 体系

#### 4.8.1 cua_node（Computer-Use Agent Node 运行时）

- manifest：`cua_node/manifest.json` —— `platform: windows, arch: x64, target: windows-x64`，`node_version: 24.14.0`，`node_archive_path: v24.14.0/node-v24.14.0-win-x64.zip`，`node_repl_archive_path: 20260713.2/node_repl-20260713.2-x86_64-pc-windows-msvc.zip`，`runtime_archive_name: cua-node-0.0.4-20260713191736-ad8b1874340f-pr-1124580-windows-x64.zip`，`runtime_archive_version: 0.0.4/20260713191736-ad8b1874340f-pr-1124580`，`node_path: bin/node.exe`，`node_modules: bin/node_modules`，`node_repl_path: bin/node_repl.exe`
- `cua_node/bin/`：含完整 Node.js 24.14.0 发行版（node.exe 91 MB、npm、corepack）+ `node_repl.exe`（14 MB，自定义 REPL）+ node_modules
- cua_node/bin/node_modules 关键包：`playwright`、`playwright-core`、`sharp`（图像）、`tesseract.js`/`tesseract.js-core`（OCR）、`pdfjs-dist`（PDF 解析）、`pngjs`/`jpeg-js`/`bmp-js`/`pixelmatch`（图像处理）、`@napi-rs`（原生绑定）、`@oai`、`@statsig`（灰度）、`node-fetch`、`idb-keyval`、`whatwg-url` —— 表明 CUA 用 Playwright 驱动浏览器 + Tesseract OCR + sharp 图像处理来做 computer-use 自动化
- README.md/CHANGELOG/LICENSE 是标准 Node.js 项目的

#### 4.8.2 owl 配置（OpenAI 内部 Electron 打包工具 "owl"）

- `owl-app.ini`：`[Owl] UserDataDirectoryName=Codex`（用户数据目录名）
- `owl-electron-app.json`：`packagedFrom: D:\codex-apps-workspace\codex\codex-apps\electron\out\Codex-win32-x64`（泄露构建机器路径）、`runtimeArchiveSha: 465e7cb1...`（运行时归档 SHA）、`runtimeName: owl`
- package.json scripts 中大量 `owl-shell.mjs`、`prepare:owl`、`build:owl`、`owl:ensure`、`owl:package` —— owl 是 OpenAI 内部的 Electron 应用打包/分发框架

#### 4.8.3 plugins/openai-bundled（捆绑插件市场）

`marketplace.json` 定义 7 个本地插件，均 `installation: AVAILABLE, authentication: ON_INSTALL`：

| 插件 | 类别 |
|---|---|
| `sites` | Productivity（站点设计选择器，有 `.mcp.json`：`sites-design-picker` MCP server `node ./mcp/server.mjs`） |
| `browser` | Engineering（浏览器使用，对应 `browser-api` 依赖） |
| `chrome` | Productivity（Chrome 集成） |
| `computer-use` | Productivity（CUA，对应 cua_node） |
| `latex` | Education & Research（有 DEPENDENCIES/README/THIRD_PARTY_NOTICES） |
| `deep-research` | Research |
| `visualize` | Productivity |

`sites` 插件还有 `.app.json`（connector_20205bf7d4e99a89d7154bb849718324）与 `TEMPEST.md`、`OWNERS`。

#### 4.8.4 skills/skills/.curated（精选技能）

两个精选技能（均含 SKILL.md）：

1. `hatch-pet` —— 创建/修复/打包 Codex-compatible v2 动画宠物（8x11 spritesheet，9 标准动画行 + 16 朝向，spriteVersionNumber 2），通过 `$imagegen` 生成，带 scripts/references/tests/agents
2. `onboard-new-user`（name: `setup-codex`） —— 首次运行 Codex 设置引导流程，5 步：Start Codex setup → Personalize Codex → Choose a first task → Give Codex context → Get something done，使用 `update_plan` 工具

### 4.9 反编译后续建议

- sourcemap 已剥离，还原源码需用 webcrack / wakaru / humanify 等反混淆工具处理 `main-Bqhy5SCL.js`（1.66 MB）、`worker.js`（1.4 MB）、`src-HagpvBpE.js`（1.2 MB）、`sqlite-B1YNeAip.js`（4.2 MB）等大 bundle
- 前端 5167 个 chunk 多为按功能小拆分，命名有意义（如 `composer-*`、`thread-*`、`pull-request-*`），反编译后可按 chunk 名直接定位功能模块
- 主进程 electron 模块经 `e.o()` 包装（`c=e.o(c)`），推测 `e.o` 是 `@oai/integrity-state` 的运行时校验代理 —— 后续若要 hook 主进程 API，需先理解 `src-BZqs_tzA.js` 中 `e.o` 的实现
- `codex.exe`（341 MB）与 `codex-code-mode-host.exe`（53 MB）是独立二进制，不在 asar 内，如需反编译需另用 Ghidra/IDA 处理 PE

提取目录：`C:\Users\Administrator\Desktop\codex\_official_codex_extract\v12708`（完整可读，原 asar 与 WindowsApps 未改动）。

---

## 五、对开发的关键启示

1. **三方可形成完整参照链**：官方反编译产物（③）提供"真品"如何实现——18 个 IPC 通道、electronBridge API、MCP 沙箱、CUA(Playwright+Tesseract+sharp)、owl 打包框架；Anybox（①）提供"开源等价物"如何用 Bun/Hono+MCP SDK 实现同等能力；Go 项目（②）是自己 Wails 路线的仿写基线。三者对照可补齐 Go 版缺失的功能（如 CUA、MCP 沙箱、worker 线程模型、多窗口）。

2. **sourcemap 已剥离**：官方 bundle 末尾有 `sourceMappingURL` 注释但 `.map` 文件为 0，无法直接还原源码。后续若要深度还原，需对 `main-Bqhy5SCL.js`（1.66MB）、`worker.js`（1.4MB）、`sqlite-B1YNeAip.js`（4.2MB）、5167 个前端 chunk 用 webcrack/wakaru/humanify 反混淆。前端 chunk 命名有意义，可按 `composer-*`/`thread-*`/`pull-request-*` 直接定位模块。

3. **`e.o(c)` 包装层**是反编译的拦路虎——`@oai/integrity-state` 运行时校验代理包裹了 electron 模块，hook 主进程 API 前必须先解 `src-BZqs_tzA.js`。

4. **原文件未被动**：`WindowsApps` 下官方包和原 `app.asar` 全程只读，所有产物落在 `_official_codex_extract/v12708`。

### 后续可继续深入的方向

- 用 webcrack 反混淆 main bundle（`main-Bqhy5SCL.js` 1.66MB）
- 逐个解析 5167 个前端 chunk 的功能映射
- 把 Anybox 的 MCP/CUA 实现对照官方移植到 Go 版
- 逆向 `codex.exe`（341MB）二进制（Ghidra/IDA）
- 解 `src-BZqs_tzA.js` 中 `e.o` 的 integrity-state 校验逻辑
