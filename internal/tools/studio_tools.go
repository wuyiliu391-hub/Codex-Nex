package tools

import (
	"context"
	"fmt"

	"Codex/internal/llm"
)

// StudioHandlers covers snapshot / LSP / computer-use / plan-mode tools.
type StudioHandlers struct {
	SnapshotCreate   func(sessionID, label string) (string, error)
	SnapshotList     func(sessionID string) (string, error)
	SnapshotRestore  func(snapshotID string) (string, error)
	LSPDiagnostics   func(path, text string) (string, error)
	LSPDefinition    func(path, text string, line, col int) (string, error)
	ComputerStatus   func() (string, error)
	ComputerAllowed  func(target string) (string, error)
	EnterPlanMode    func() (string, error)
	ExitPlanMode     func() (string, error)
	ViewImage        func(path string) (string, error)
	MCPListResources func() (string, error)
	MCPReadResource  func(uri string) (string, error)
}

func StudioToolDefs() []llm.ToolDef {
	return []llm.ToolDef{
		fn("list_rollback_checkpoints", "List session rollback checkpoints.", map[string]any{
			"session_id": map[string]any{"type": "string"},
		}, nil),
		fn("rollback_to_checkpoint", "Restore a session from a checkpoint id.", map[string]any{
			"snapshot_id": map[string]any{"type": "string"},
		}, []string{"snapshot_id"}),
		fn("create_checkpoint", "Create a rollback checkpoint for the current or given session.", map[string]any{
			"session_id": map[string]any{"type": "string"},
			"label":      map[string]any{"type": "string"},
		}, nil),
		fn("lsp_diagnostics", "Get language-server diagnostics for a file.", map[string]any{
			"path": map[string]any{"type": "string"}, "text": map[string]any{"type": "string"},
		}, []string{"path"}),
		fn("lsp_definition", "Go-to-definition via language server.", map[string]any{
			"path": map[string]any{"type": "string"}, "text": map[string]any{"type": "string"},
			"line": map[string]any{"type": "integer"}, "col": map[string]any{"type": "integer"},
		}, []string{"path", "line", "col"}),
		fn("computer_use_status", "Report computer-use platform status and allowlist.", map[string]any{}, nil),
		fn("computer_use_check", "Check whether a target app path is allowed.", map[string]any{
			"target": map[string]any{"type": "string"},
		}, []string{"target"}),
		fn("enter_plan_mode", "Signal that the agent should plan before executing side effects.", map[string]any{}, nil),
		fn("exit_plan_mode", "Leave plan mode and resume normal execution.", map[string]any{}, nil),
		fn("view_image", "Describe a local image path for the agent (returns path metadata).", map[string]any{
			"path": map[string]any{"type": "string"},
		}, []string{"path"}),
		fn("mcp_list_resources", "List resources exposed by connected MCP servers.", map[string]any{}, nil),
		fn("mcp_read_resource", "Read one MCP resource by URI.", map[string]any{
			"uri": map[string]any{"type": "string"},
		}, []string{"uri"}),
	}
}

func (e *Executor) runStudio(ctx context.Context, name string, args map[string]any) (Result, bool) {
	if e.Studio == nil {
		switch name {
		case "list_rollback_checkpoints", "rollback_to_checkpoint", "create_checkpoint",
			"lsp_diagnostics", "lsp_definition", "computer_use_status", "computer_use_check",
			"enter_plan_mode", "exit_plan_mode", "view_image", "mcp_list_resources", "mcp_read_resource":
			return Result{OK: false, Output: "studio handlers unavailable"}, true
		default:
			return Result{}, false
		}
	}
	wrap := func(fn func() (string, error), risk string) Result {
		if risk != "" {
			if result, requested := e.requestApproval(ctx, risk, str(args["path"]), risk, str(args), ""); requested {
				return result
			}
		}
		out, err := fn()
		if err != nil {
			return Result{OK: false, Output: err.Error()}
		}
		return Result{OK: true, Output: out}
	}
	switch name {
	case "list_rollback_checkpoints":
		if e.Studio.SnapshotList == nil {
			return Result{OK: false, Output: "snapshot list unavailable"}, true
		}
		return wrap(func() (string, error) { return e.Studio.SnapshotList(str(args["session_id"])) }, ""), true
	case "create_checkpoint":
		if e.Studio.SnapshotCreate == nil {
			return Result{OK: false, Output: "snapshot create unavailable"}, true
		}
		return wrap(func() (string, error) {
			return e.Studio.SnapshotCreate(str(args["session_id"]), str(args["label"]))
		}, ""), true
	case "rollback_to_checkpoint":
		if e.Studio.SnapshotRestore == nil {
			return Result{OK: false, Output: "snapshot restore unavailable"}, true
		}
		return wrap(func() (string, error) {
			return e.Studio.SnapshotRestore(str(args["snapshot_id"]))
		}, "rollback_to_checkpoint"), true
	case "lsp_diagnostics":
		if e.Studio.LSPDiagnostics == nil {
			return Result{OK: false, Output: "lsp diagnostics unavailable"}, true
		}
		return wrap(func() (string, error) {
			return e.Studio.LSPDiagnostics(str(args["path"]), str(args["text"]))
		}, ""), true
	case "lsp_definition":
		if e.Studio.LSPDefinition == nil {
			return Result{OK: false, Output: "lsp definition unavailable"}, true
		}
		return wrap(func() (string, error) {
			return e.Studio.LSPDefinition(str(args["path"]), str(args["text"]), int(num(args["line"])), int(num(args["col"])))
		}, ""), true
	case "computer_use_status":
		if e.Studio.ComputerStatus == nil {
			return Result{OK: false, Output: "computer use status unavailable"}, true
		}
		return wrap(func() (string, error) { return e.Studio.ComputerStatus() }, ""), true
	case "computer_use_check":
		if e.Studio.ComputerAllowed == nil {
			return Result{OK: false, Output: "computer use check unavailable"}, true
		}
		return wrap(func() (string, error) { return e.Studio.ComputerAllowed(str(args["target"])) }, ""), true
	case "enter_plan_mode":
		if e.Studio.EnterPlanMode == nil {
			return Result{OK: true, Output: "plan mode entered"}, true
		}
		return wrap(func() (string, error) { return e.Studio.EnterPlanMode() }, ""), true
	case "exit_plan_mode":
		if e.Studio.ExitPlanMode == nil {
			return Result{OK: true, Output: "plan mode exited"}, true
		}
		return wrap(func() (string, error) { return e.Studio.ExitPlanMode() }, ""), true
	case "view_image":
		if e.Studio.ViewImage == nil {
			path := str(args["path"])
			return Result{OK: true, Output: fmt.Sprintf("image path: %s", path)}, true
		}
		return wrap(func() (string, error) { return e.Studio.ViewImage(str(args["path"])) }, ""), true
	case "mcp_list_resources":
		if e.Studio.MCPListResources == nil {
			return Result{OK: false, Output: "mcp resources unavailable"}, true
		}
		return wrap(func() (string, error) { return e.Studio.MCPListResources() }, ""), true
	case "mcp_read_resource":
		if e.Studio.MCPReadResource == nil {
			return Result{OK: false, Output: "mcp read resource unavailable"}, true
		}
		return wrap(func() (string, error) { return e.Studio.MCPReadResource(str(args["uri"])) }, ""), true
	default:
		return Result{}, false
	}
}
