// Package deps anchors the Phase-1 external dependencies as direct requires in
// go.mod so that `go mod tidy` does not prune them before the consuming packages
// (internal/pty, internal/mcp, internal/git, internal/lsp, internal/skill,
// internal/snapshot, internal/tools, internal/agent, ...) are written.
//
// Each symbol below is a compile-time reference to the corresponding module.
// The package exposes nothing at runtime; it exists solely to keep the
// dependency graph stable across incremental module delivery.
package deps

import (
	// Diff (Myers) — replaces the hand-written LCS in internal/tools.
	_ "github.com/sergi/go-diff/diffmatchpatch"

	// PTY persistent shell — internal/pty (creack/pty on unix, conpty on windows).
	_ "github.com/creack/pty"
	_ "github.com/UserExistsError/conpty"

	// SSH remote sessions — internal/ssh.
	_ "golang.org/x/crypto/ssh"

	// Git operations — internal/git.
	_ "github.com/go-git/go-git/v5"

	// MCP client — internal/mcp.
	_ "github.com/modelcontextprotocol/go-sdk/mcp"

	// LSP client — internal/lsp.
	_ "go.lsp.dev/protocol"
	_ "go.lsp.dev/jsonrpc2"

	// Skill frontmatter parsing — internal/skill.
	_ "github.com/adrg/frontmatter"

	// Fuzzy skill triggering — internal/skill.
	_ "github.com/lithammer/fuzzysearch/fuzzy"

	// XDG / APPDATA path resolution — internal/store, internal/snapshot.
	_ "github.com/adrg/xdg"

	// Cron scheduling — Phase-2 internal/scheduler.
	_ "github.com/robfig/cron/v3"

	// JSONC (JSON with comments) parsing — internal/skill / config.
	_ "github.com/tailscale/hujson"

	// Struct validation (zod replacement) — internal/agent / config.
	_ "github.com/go-playground/validator/v10"

	// HTTP routing (echo) — already indirect via wails, promoted to direct.
	_ "github.com/labstack/echo/v4"

	// Test assertions — internal/* _test.go and scripts/smoke_*.go.
	_ "github.com/stretchr/testify/assert"
)

// Anchor is a no-op exported symbol so the package is not eliminated by the
// linker before go.mod analysis runs.
var Anchor = "deps-anchored"
