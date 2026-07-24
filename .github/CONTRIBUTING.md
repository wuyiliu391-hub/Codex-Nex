# Contributing to Codex Desktop Agent

Thank you for your interest in this project. Please read this document before proceeding.

## Current Status

**This project is currently paused.** Active development, issue triage, and pull request review are on hold.

### What this means

- **Pull requests will not be reviewed** until development resumes.
- **Issues may not receive responses** in a timely manner.
- **Forks are encouraged.** If you want to build on this work, feel free to fork and continue development independently.

### When the project resumes

We will update this section and remove the pause notice when active development restarts.

## Reporting Issues

Before opening an issue:

1. **Search existing issues** — the problem may already be tracked.
2. **Provide reproduction steps** — clear, minimal steps to reproduce the bug.
3. **Include environment details** — OS version, Go version, Wails version.

## Development Setup

```powershell
# Install dependencies
go mod download

# Run in development mode (hot reload)
wails dev

# Build production binary
.\scripts\build.ps1
```

## Code Style

- Go code follows standard `gofmt` conventions.
- JavaScript uses ES modules with no framework dependencies.
- CSS uses custom properties for theming.

## Commit Messages

We follow [Conventional Commits](https://www.conventionalcommits.org/):

```
feat: add provider model discovery
fix: resolve session state race condition
chore: update dependencies
docs: clarify architecture diagram
```

## License

By contributing, you agree that your contributions will be licensed under the same [MIT License](../LICENSE).
