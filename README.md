# Codex Desktop Agent

[**中文文档**](README.zh-CN.md) | [**English**](README.md)

A Windows desktop coding agent built with **Wails v2 + Go + Vanilla JS**.

[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

## Overview

Codex is a desktop application that provides an AI-powered coding assistant experience. It features:

- Multi-provider LLM support (OpenAI-compatible, Anthropic, Ollama)
- Tool-based agent loop with shell, file, and patch operations
- Session management with auto-compaction
- MCP server integration
- Plugin system for extensibility
- SSH connections, scheduled tasks, and browser automation
- Local secret vault for API key storage

## Status

**Development is currently paused.** This project is open source but not actively maintained at this time. The codebase is functional — it builds and runs via `wails dev` — but new features, bug fixes, and PRs are on hold.

Use this as-is for reference, learning, or fork and continue the work yourself.

## Architecture

```
┌─────────────────────────────────────────────────────┐
│                    Frontend (Vanilla JS)              │
│  ┌───────────┐  ┌──────────┐  ┌──────────────────┐  │
│  │  Router   │  │  State   │  │  Agent Events    │  │
│  │  Shell    │  │  Render  │  │  Pet / UI        │  │
│  └───────────┘  └──────────┘  └──────────────────┘  │
├─────────────────────────────────────────────────────┤
│               Wails Bridge (Go ↔ JS)                 │
├─────────────────────────────────────────────────────┤
│                    Backend (Go)                       │
│  ┌──────────┐ ┌──────────┐ ┌──────────┐ ┌────────┐ │
│  │  Agent   │ │   LLM    │ │  Tools   │ │ Store │ │
│  │  Runner  │ │ Clients  │ │ Registry │ │ JSON  │ │
│  └──────────┘ └──────────┘ └──────────┘ └────────┘ │
│  ┌──────────┐ ┌──────────┐ ┌──────────┐ ┌────────┐ │
│  │   MCP    │ │  Hooks   │ │  Secrets │ │ LSP   │ │
│  │ Manager  │ │ Service  │ │  Vault   │ │ Client│ │
│  └──────────┘ └──────────┘ └──────────┘ └────────┘ │
└─────────────────────────────────────────────────────┘
```

## Quick Start

Requirements: [Go 1.22+](https://go.dev/dl/), [Wails v2](https://wails.io), [WebView2](https://developer.microsoft.com/en-us/microsoft-edge/webview2/) (Windows).

```powershell
# Development (hot reload)
wails dev

# Production build → build\bin\Codex.exe
.\scripts\build.ps1
```

Optional: place `rg.exe` in `bin\` so the GUI process can find ripgrep even with a stripped PATH.

## Project Layout

| Path | Role |
|------|------|
| `main.go`, `app.go`, `app_services.go` | Wails entry point and frontend API surface |
| `frontend/src/` | UI — vanilla JS, CSS, static assets |
| `internal/agent/` | Agent runner — session lifecycle, tool loop, approval flow |
| `internal/llm/` | LLM clients — OpenAI-compatible, Anthropic, Ollama |
| `internal/tools/` | Tool registry — shell, read/write, apply-patch |
| `internal/store/` | Persistence — JSON state, sessions, providers, preferences |
| `internal/mcp/` | Model Context Protocol server manager |
| `internal/hooks/` | Event-driven hook system with scope matching |
| `internal/secrets/` | OS-native secret vault for API keys |
| `internal/snapshot/` | Session snapshot / restore |
| `build/` | Wails packaging scaffold |
| `scripts/` | Build and smoke-test helpers |

## Tech Stack

- **Language**: Go 1.26
- **Framework**: Wails v2 (WebView2-based desktop shell)
- **Frontend**: Vanilla JavaScript, CSS custom properties, no framework
- **Storage**: Atomic JSON file with `sync.RWMutex`
- **Secrets**: Windows DPAPI / platform-native vault
- **Build**: PowerShell script → NSIS installer (optional)

## License

This project is licensed under the [MIT License](LICENSE).
