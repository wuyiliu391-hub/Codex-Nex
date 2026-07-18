package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"Codex/internal/llm"
	"Codex/internal/permission"
)

type ApprovalRequest struct {
	ID      string `json:"id"`
	Tool    string `json:"tool"`
	Path    string `json:"path"`
	Diff    string `json:"diff"`
	Content string `json:"content"`
	Summary string `json:"summary"`
}

type HookRunner func(ctx context.Context, event, tool, cwd, payload string) error

type Executor struct {
	WorkDir        string
	FullAccess     bool
	Shell          string // powershell | cmd
	Sandbox        string // strict | relaxed | none
	ApprovalPolicy string // ask | auto | full
	RunHooks       HookRunner
	// Approve blocks until user decides. Return true to apply.
	Approve func(ctx context.Context, req ApprovalRequest) (bool, error)
	// Registry, if set, supplies dynamically-registered tools (MCP/plugins).
	// When non-nil, Run() falls back to it for tool names not in the built-in
	// set, and AllToolDefs(Registry) merges its defs into the model payload.
	Registry *Registry
	// Extended optional service-backed tools (skills/ssh/terminal/tasks).
	Extended *ExtendedHandlers
	// Browser CDP tools (managed Chrome/Edge).
	Browser *BrowserHandlers
	// Studio tools (snapshot/LSP/computer-use/plan/MCP resources).
	Studio *StudioHandlers
}

func ToolDefs() []llm.ToolDef {
	return []llm.ToolDef{
		{
			Type: "function",
			Function: llm.ToolFunction{
				Name:        "shell",
				Description: "Run a shell command in the project workspace. Prefer PowerShell on Windows.",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"command":    map[string]any{"type": "string", "description": "Command to run"},
						"timeout_ms": map[string]any{"type": "integer", "description": "Timeout milliseconds"},
					},
					"required": []string{"command"},
				},
			},
		},
		{
			Type: "function",
			Function: llm.ToolFunction{
				Name:        "read_file",
				Description: "Read a text file from the workspace.",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"path":   map[string]any{"type": "string"},
						"offset": map[string]any{"type": "integer"},
						"limit":  map[string]any{"type": "integer"},
					},
					"required": []string{"path"},
				},
			},
		},
		{
			Type: "function",
			Function: llm.ToolFunction{
				Name:        "list_dir",
				Description: "List files in a directory relative to workspace.",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"path": map[string]any{"type": "string"},
					},
				},
			},
		},
		{
			Type: "function",
			Function: llm.ToolFunction{
				Name:        "write_file",
				Description: "Create or overwrite a text file. Requires user approval unless full access is enabled.",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"path":    map[string]any{"type": "string"},
						"content": map[string]any{"type": "string"},
					},
					"required": []string{"path", "content"},
				},
			},
		},
		{
			Type: "function",
			Function: llm.ToolFunction{
				Name:        "apply_patch",
				Description: "Apply a unified-style patch to one file. Requires approval unless full access.",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"path":        map[string]any{"type": "string"},
						"old_content": map[string]any{"type": "string", "description": "Exact current file content if known"},
						"new_content": map[string]any{"type": "string", "description": "Full new file content"},
					},
					"required": []string{"path", "new_content"},
				},
			},
		},
		{
			Type: "function",
			Function: llm.ToolFunction{
				Name:        "update_plan",
				Description: "Create or update the user-visible execution plan. Keep at most one step in_progress.",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"explanation": map[string]any{"type": "string"},
						"plan": map[string]any{
							"type": "array",
							"items": map[string]any{
								"type": "object",
								"properties": map[string]any{
									"step":   map[string]any{"type": "string"},
									"status": map[string]any{"type": "string", "enum": []string{"pending", "in_progress", "completed"}},
								},
								"required": []string{"step", "status"},
							},
						},
					},
					"required": []string{"plan"},
				},
			},
		},
	}
}

type Result struct {
	OK     bool   `json:"ok"`
	Output string `json:"output"`
	Diff   string `json:"diff,omitempty"`
	Path   string `json:"path,omitempty"`
	Denied bool   `json:"denied,omitempty"`
}

func (e *Executor) Run(ctx context.Context, name, argsJSON string) Result {
	if e.RunHooks != nil {
		if err := e.RunHooks(ctx, "before_tool", name, e.WorkDir, argsJSON); err != nil {
			return Result{OK: false, Output: err.Error()}
		}
	}
	result := e.run(ctx, name, argsJSON)
	if e.RunHooks != nil {
		payload, _ := json.Marshal(map[string]any{"input": json.RawMessage(argsJSON), "result": result})
		if err := e.RunHooks(ctx, "after_tool", name, e.WorkDir, string(payload)); err != nil {
			if result.Output != "" {
				result.Output += "\n"
			}
			result.Output += err.Error()
		}
	}
	return result
}

func (e *Executor) run(ctx context.Context, name, argsJSON string) Result {
	var args map[string]any
	_ = json.Unmarshal([]byte(argsJSON), &args)
	switch name {
	case "shell":
		if e.Sandbox == "strict" {
			return Result{OK: false, Denied: true, Output: "shell is disabled by the strict sandbox policy"}
		}
		command := str(args["command"])
		if result, ok := e.requestApproval(ctx, name, "", "Run shell command", command, ""); ok {
			return result
		}
		return e.shell(ctx, command, int(num(args["timeout_ms"])))
	case "read_file":
		return e.readFile(str(args["path"]), int(num(args["offset"])), int(num(args["limit"])))
	case "list_dir":
		return e.listDir(str(args["path"]))
	case "write_file":
		return e.writeFile(ctx, str(args["path"]), str(args["content"]))
	case "apply_patch":
		return e.applyPatch(ctx, str(args["path"]), str(args["old_content"]), str(args["new_content"]))
	default:
		if result, ok := e.runExtended(ctx, name, args); ok {
			return result
		}
		if result, ok := e.runBrowser(ctx, name, args); ok {
			return result
		}
		if result, ok := e.runStudio(ctx, name, args); ok {
			return result
		}
		if e.Registry != nil {
			if handler, ok := e.Registry.Lookup(name); ok {
				if result, requested := e.requestApproval(ctx, name, "", "Run external tool "+name, argsJSON, ""); requested {
					return result
				}
				return handler(ctx, argsJSON)
			}
		}
		return Result{OK: false, Output: "unknown tool: " + name}
	}
}

func (e *Executor) requestApproval(ctx context.Context, tool, path, summary, content, diff string) (Result, bool) {
	decision := permission.Evaluate(permission.Input{
		Tool: tool, Path: path, Command: content, Sandbox: e.Sandbox,
		ApprovalPolicy: e.ApprovalPolicy, FullAccess: e.FullAccess, WorkDir: e.WorkDir,
	})
	switch decision.Action {
	case permission.ActionAllow:
		return Result{}, false
	case permission.ActionDeny:
		return Result{OK: false, Denied: true, Output: decision.Reason, Path: path, Diff: diff}, true
	}
	if e.Approve == nil {
		return Result{OK: false, Denied: true, Output: "approval handler is unavailable"}, true
	}
	approved, err := e.Approve(ctx, ApprovalRequest{
		ID: fmt.Sprintf("%d", time.Now().UnixNano()), Tool: tool,
		Path: path, Diff: diff, Content: content, Summary: summary,
	})
	if err != nil {
		return Result{OK: false, Output: err.Error(), Path: path, Diff: diff}, true
	}
	if !approved {
		return Result{OK: false, Denied: true, Output: "user denied " + tool, Path: path, Diff: diff}, true
	}
	return Result{}, false
}

func (e *Executor) resolve(p string) (string, error) {
	p = strings.TrimSpace(p)
	if p == "" {
		p = "."
	}
	if !filepath.IsAbs(p) {
		p = filepath.Join(e.WorkDir, p)
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	if e.FullAccess || e.Sandbox == "none" {
		return abs, nil
	}
	root, err := filepath.Abs(e.WorkDir)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(root, abs)
	if err != nil || strings.HasPrefix(rel, "..") {
		return "", fmt.Errorf("path outside workspace: %s", p)
	}
	return abs, nil
}

func (e *Executor) shell(ctx context.Context, command string, timeoutMs int) Result {
	if strings.TrimSpace(command) == "" {
		return Result{OK: false, Output: "empty command"}
	}
	if timeoutMs <= 0 {
		timeoutMs = 120000
	}
	cctx, cancel := context.WithTimeout(ctx, time.Duration(timeoutMs)*time.Millisecond)
	defer cancel()
	var cmd *exec.Cmd
	if e.Shell == "cmd" {
		cmd = exec.CommandContext(cctx, "cmd.exe", "/C", command)
	} else {
		cmd = exec.CommandContext(cctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", command)
	}
	cmd.Dir = e.WorkDir
	cmd.Env = os.Environ()
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	out := stdout.String()
	if stderr.Len() > 0 {
		if out != "" {
			out += "\n"
		}
		out += stderr.String()
	}
	if len(out) > 100_000 {
		out = out[:100_000] + "\n...[truncated]"
	}
	if err != nil {
		return Result{OK: false, Output: strings.TrimSpace(out + "\n" + err.Error())}
	}
	return Result{OK: true, Output: strings.TrimSpace(out)}
}

func (e *Executor) readFile(path string, offset, limit int) Result {
	abs, err := e.resolve(path)
	if err != nil {
		return Result{OK: false, Output: err.Error()}
	}
	b, err := os.ReadFile(abs)
	if err != nil {
		return Result{OK: false, Output: err.Error()}
	}
	text := string(b)
	lines := strings.Split(text, "\n")
	if offset < 0 {
		offset = 0
	}
	if limit <= 0 {
		limit = 400
	}
	end := offset + limit
	if offset > len(lines) {
		offset = len(lines)
	}
	if end > len(lines) {
		end = len(lines)
	}
	slice := lines[offset:end]
	var sb strings.Builder
	for i, line := range slice {
		fmt.Fprintf(&sb, "%6d|%s\n", offset+i+1, line)
	}
	return Result{OK: true, Output: sb.String(), Path: abs}
}

func (e *Executor) listDir(path string) Result {
	abs, err := e.resolve(path)
	if err != nil {
		return Result{OK: false, Output: err.Error()}
	}
	entries, err := os.ReadDir(abs)
	if err != nil {
		return Result{OK: false, Output: err.Error()}
	}
	var sb strings.Builder
	for _, ent := range entries {
		name := ent.Name()
		if ent.IsDir() {
			name += "/"
		}
		sb.WriteString(name)
		sb.WriteByte('\n')
	}
	return Result{OK: true, Output: sb.String(), Path: abs}
}

func (e *Executor) writeFile(ctx context.Context, path, content string) Result {
	abs, err := e.resolve(path)
	if err != nil {
		return Result{OK: false, Output: err.Error()}
	}
	old := ""
	if b, err := os.ReadFile(abs); err == nil {
		old = string(b)
	}
	diff := unifiedDiff(path, old, content)
	if result, requested := e.requestApproval(ctx, "write_file", abs, "Write "+path, content, diff); requested {
		return result
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return Result{OK: false, Output: err.Error()}
	}
	if err := os.WriteFile(abs, []byte(content), 0o644); err != nil {
		return Result{OK: false, Output: err.Error()}
	}
	return Result{OK: true, Output: "wrote " + abs, Diff: diff, Path: abs}
}

func (e *Executor) applyPatch(ctx context.Context, path, oldContent, newContent string) Result {
	abs, err := e.resolve(path)
	if err != nil {
		return Result{OK: false, Output: err.Error()}
	}
	current := oldContent
	if current == "" {
		if b, err := os.ReadFile(abs); err == nil {
			current = string(b)
		}
	}
	diff := unifiedDiff(path, current, newContent)
	if result, requested := e.requestApproval(ctx, "apply_patch", abs, "Edit "+path, newContent, diff); requested {
		return result
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return Result{OK: false, Output: err.Error()}
	}
	if err := os.WriteFile(abs, []byte(newContent), 0o644); err != nil {
		return Result{OK: false, Output: err.Error()}
	}
	return Result{OK: true, Output: "patched " + abs, Diff: diff, Path: abs}
}

func unifiedDiff(path, oldC, newC string) string {
	if oldC == newC {
		return ""
	}
	oldLines := strings.Split(strings.ReplaceAll(oldC, "\r\n", "\n"), "\n")
	newLines := strings.Split(strings.ReplaceAll(newC, "\r\n", "\n"), "\n")
	var sb strings.Builder
	fmt.Fprintf(&sb, "--- a/%s\n+++ b/%s\n", path, path)
	// Simple full-file diff hunk (usable, not perfect myers)
	fmt.Fprintf(&sb, "@@ -1,%d +1,%d @@\n", len(oldLines), len(newLines))
	max := len(oldLines)
	if len(newLines) > max {
		max = len(newLines)
	}
	// Prefer line-by-line LCS-ish naive: show removals then additions when diverge
	oi, ni := 0, 0
	for oi < len(oldLines) || ni < len(newLines) {
		if oi < len(oldLines) && ni < len(newLines) && oldLines[oi] == newLines[ni] {
			sb.WriteString(" ")
			sb.WriteString(oldLines[oi])
			sb.WriteByte('\n')
			oi++
			ni++
			continue
		}
		// look ahead for resync
		synced := false
		for look := 1; look < 40 && !synced; look++ {
			if oi+look < len(oldLines) && ni < len(newLines) && oldLines[oi+look] == newLines[ni] {
				for k := 0; k < look; k++ {
					sb.WriteString("-")
					sb.WriteString(oldLines[oi+k])
					sb.WriteByte('\n')
				}
				oi += look
				synced = true
				break
			}
			if ni+look < len(newLines) && oi < len(oldLines) && newLines[ni+look] == oldLines[oi] {
				for k := 0; k < look; k++ {
					sb.WriteString("+")
					sb.WriteString(newLines[ni+k])
					sb.WriteByte('\n')
				}
				ni += look
				synced = true
				break
			}
		}
		if synced {
			continue
		}
		if oi < len(oldLines) {
			sb.WriteString("-")
			sb.WriteString(oldLines[oi])
			sb.WriteByte('\n')
			oi++
		}
		if ni < len(newLines) {
			sb.WriteString("+")
			sb.WriteString(newLines[ni])
			sb.WriteByte('\n')
			ni++
		}
	}
	_ = max
	return sb.String()
}

func str(v any) string {
	if v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return t
	case float64:
		return fmt.Sprintf("%v", t)
	default:
		b, _ := json.Marshal(t)
		return string(b)
	}
}

func num(v any) float64 {
	switch t := v.(type) {
	case float64:
		return t
	case int:
		return float64(t)
	case json.Number:
		f, _ := t.Float64()
		return f
	default:
		return 0
	}
}
