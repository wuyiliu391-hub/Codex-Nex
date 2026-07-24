# Codex 桌面编程助手

[**English**](README.md) | [**中文文档**](README.zh-CN.md)

基于 **Wails v2 + Go + Vanilla JS** 构建的 Windows 桌面编程助手。

[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

## 概述

Codex 是一款 AI 驱动的桌面编程助手应用，具备以下功能：

- 多 LLM 提供商支持（OpenAI 兼容、Anthropic、Ollama）
- 基于工具的 Agent 循环（Shell、文件读写、补丁操作）
- 会话管理与自动上下文压缩
- MCP 服务器集成
- 插件系统支持扩展
- SSH 连接、定时任务、浏览器自动化
- 本地密钥保险库（API 密钥安全存储）

## 状态

**开发已暂停。** 本项目目前开源但未活跃维护。代码库功能完整——可通过 `wails dev` 构建运行——但新功能、缺陷修复和 PR 审查暂缓。

欢迎 fork 项目自行继续开发。

## 架构

```
┌─────────────────────────────────────────────────────┐
│                    前端 (Vanilla JS)                  │
│  ┌───────────┐  ┌──────────┐  ┌──────────────────┐  │
│  │  路由     │  │  状态    │  │  Agent 事件      │  │
│  │  布局     │  │  渲染    │  │  宠物 / UI       │  │
│  └───────────┘  └──────────┘  └──────────────────┘  │
├─────────────────────────────────────────────────────┤
│               Wails 桥接层 (Go ↔ JS)                 │
├─────────────────────────────────────────────────────┤
│                     后端 (Go)                        │
│  ┌──────────┐ ┌──────────┐ ┌──────────┐ ┌────────┐ │
│  │  Agent   │ │   LLM    │ │  工具    │ │ 存储   │ │
│  │  引擎    │ │  客户端  │ │  注册表  │ │ JSON   │ │
│  └──────────┘ └──────────┘ └──────────┘ └────────┘ │
│  ┌──────────┐ ┌──────────┐ ┌──────────┐ ┌────────┐ │
│  │   MCP    │ │  Hooks   │ │  密钥    │ │  LSP   │ │
│  │  管理器  │ │  服务    │ │  保险库  │ │ 客户端 │ │
│  └──────────┘ └──────────┘ └──────────┘ └────────┘ │
└─────────────────────────────────────────────────────┘
```

## 快速开始

环境要求：[Go 1.22+](https://go.dev/dl/)、[Wails v2](https://wails.io)、[WebView2](https://developer.microsoft.com/en-us/microsoft-edge/webview2/)（Windows）。

```powershell
# 开发模式（热重载）
wails dev

# 生产构建 → build\bin\Codex.exe
.\scripts\build.ps1
```

可选：将 `rg.exe` 放入 `bin\` 目录，使 GUI 进程在 PATH 被裁剪时仍能找到 ripgrep。

## 项目结构

| 路径 | 说明 |
|------|------|
| `main.go`、`app.go`、`app_services.go` | Wails 入口与前端 API 接口 |
| `frontend/src/` | 前端界面——原生 JS、CSS、静态资源 |
| `internal/agent/` | Agent 引擎——会话生命周期、工具循环、审批流程 |
| `internal/llm/` | LLM 客户端——OpenAI 兼容、Anthropic、Ollama |
| `internal/tools/` | 工具注册表——Shell、读写文件、补丁操作 |
| `internal/store/` | 持久化——JSON 状态、会话、提供商、偏好 |
| `internal/mcp/` | Model Context Protocol 服务器管理器 |
| `internal/hooks/` | 事件驱动的 Hook 系统，支持作用域匹配 |
| `internal/secrets/` | 操作系统原生密钥保险库 |
| `internal/snapshot/` | 会话快照与恢复 |
| `build/` | Wails 打包脚手架 |
| `scripts/` | 构建与冒烟测试辅助脚本 |

## 技术栈

- **语言**: Go 1.26
- **框架**: Wails v2（基于 WebView2 的桌面壳）
- **前端**: 原生 JavaScript、CSS 自定义属性、无框架
- **存储**: 原子 JSON 文件 + `sync.RWMutex`
- **密钥**: Windows DPAPI / 平台原生保险库
- **构建**: PowerShell 脚本 → NSIS 安装器（可选）

## 许可

本项目采用 [MIT 许可证](LICENSE)。