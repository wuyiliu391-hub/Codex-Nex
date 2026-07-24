# 变更日志

本项目所有重要变更均记录在此文件中。

格式基于 [Keep a Changelog](https://keepachangelog.com/zh-CN/1.1.0/)，
本项目遵循[语义化版本](https://semver.org/lang/zh-CN/spec/v2.0.0.html)。

## [未发布]

### 新增

- 多 LLM 提供商支持（OpenAI 兼容、Anthropic、Ollama）
- 基于工具的 Agent 循环（Shell、文件读写、补丁操作）
- 会话管理与自动上下文压缩
- MCP 服务器集成与工具注册表
- 插件目录与市场安装
- SSH 连接管理器
- 基于 Cron 的定时任务系统
- 浏览器 CDP 自动化
- 本地密钥保险库（Windows DPAPI / 平台原生）
- 会话快照与恢复
- LSP（Language Server Protocol）客户端集成
- 事件驱动 Hook 系统，支持作用域匹配
- 桌面宠物功能，支持精灵动画
- 多语言国际化（英文、简体中文、繁体中文、日文、韩文）
- 无边框窗口与自定义标题栏
- 亮色/暗色主题，基于 CSS 自定义属性
- 原子 JSON 状态持久化，使用 `sync.RWMutex`

### 变更

- 所有 LLM 客户端的提供商 URL 规范化
- 启动时禁用旧版提供商迁移，防止占位模型重新导入

### 移除

- 旧版 `codex-desktop` 提供商缓存导入

## 状态

**开发已暂停。** 开发恢复后将更新此变更日志。

[unreleased]: https://github.com/codex-desktop/codex/compare/main...HEAD