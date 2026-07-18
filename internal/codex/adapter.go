package codex

import (
	"context"

	"Codex/internal/tools"
)

// ExecutorAdapter turns a tools.Executor into a codex.ToolExecutor. It is
// the bridge that lets the new turn engine reuse the existing shell, file,
// browser, and MCP tool implementations.
type ExecutorAdapter struct {
	Exec *tools.Executor
}

// Execute runs a single tool call and returns a standardized ToolResult.
func (a *ExecutorAdapter) Execute(ctx context.Context, call ToolCall, sessionID string) (ToolResult, error) {
	res := a.Exec.Run(ctx, call.Function.Name, call.Function.Arguments)
	return ToolResult{
		ToolCallID: call.ID,
		Output:     res.Output,
		IsError:    !res.OK || res.Denied,
	}, nil
}

// ToolDefs returns the combined tool definitions from the existing tools package.
func (a *ExecutorAdapter) ToolDefs() []ToolDef {
	defs := tools.AllToolDefs(a.Exec.Registry)
	out := make([]ToolDef, 0, len(defs))
	for _, d := range defs {
		out = append(out, ToolDef{
			Type: d.Type,
			Function: struct {
				Name        string         `json:"name"`
				Description string         `json:"description"`
				Parameters  map[string]any `json:"parameters"`
			}{
				Name:        d.Function.Name,
				Description: d.Function.Description,
				Parameters:  d.Function.Parameters,
			},
		})
	}
	return out
}
