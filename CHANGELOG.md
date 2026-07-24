# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- Multi-provider LLM support (OpenAI-compatible, Anthropic, Ollama)
- Tool-based agent loop with shell, file read/write, and apply-patch operations
- Session management with automatic context compaction
- MCP server integration and tool registry
- Plugin catalog with marketplace installation
- SSH connection manager
- Scheduled task system with cron support
- Browser automation via CDP
- Local secret vault for API key storage (Windows DPAPI / platform-native)
- Session snapshot and restore
- Language Server Protocol (LSP) client integration
- Event-driven hook system with scope matching
- Desktop pets feature with sprite sheet animations
- Bilingual i18n support (English, Simplified Chinese, Traditional Chinese, Japanese, Korean)
- Frameless window with custom title bar
- Light/dark theme support via CSS custom properties
- Atomic JSON state persistence with `sync.RWMutex`

### Changed

- Provider URL normalization across all LLM clients
- Legacy provider migration disabled at startup to prevent placeholder model reimport

### Removed

- Legacy `codex-desktop` provider cache import

## Status

**Development is currently paused.** This changelog will be updated when active development resumes.

[unreleased]: https://github.com/codex-desktop/codex/compare/main...HEAD
