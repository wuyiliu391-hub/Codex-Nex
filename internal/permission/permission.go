package permission

import (
	"path/filepath"
	"strings"
)

type Risk string

const (
	RiskLow      Risk = "low"
	RiskMedium   Risk = "medium"
	RiskHigh     Risk = "high"
	RiskCritical Risk = "critical"
)

type Action string

const (
	ActionAllow Action = "allow"
	ActionAsk   Action = "ask"
	ActionDeny  Action = "deny"
)

type Decision struct {
	Action Action
	Risk   Risk
	Reason string
}

type Input struct {
	Tool           string
	Path           string
	Command        string
	Sandbox        string // strict|relaxed|none
	ApprovalPolicy string // ask|auto|full
	FullAccess     bool
	WorkDir        string
}

var sensitive = []string{".env", ".pem", ".key", ".git/", "node_modules/"}

func Evaluate(in Input) Decision {
	tool := strings.ToLower(strings.TrimSpace(in.Tool))
	risk := classify(tool, in.Path, in.Command)

	if in.FullAccess || in.ApprovalPolicy == "full" {
		return Decision{Action: ActionAllow, Risk: risk, Reason: "full access / full approval policy"}
	}
	if in.Sandbox == "strict" && (tool == "shell" || tool == "ssh_shell" || tool == "terminal_run") {
		return Decision{Action: ActionDeny, Risk: risk, Reason: "strict sandbox blocks unrestricted shell tools"}
	}
	if outsideWorkspace(in.WorkDir, in.Path) && toolHasSideEffects(tool) && in.Sandbox != "none" {
		return Decision{Action: ActionDeny, Risk: RiskCritical, Reason: "path outside workspace for side-effect tool"}
	}
	if risk == RiskCritical {
		return Decision{Action: ActionDeny, Risk: risk, Reason: "critical risk blocked by safe-run policy"}
	}
	if in.ApprovalPolicy == "auto" {
		if tool == "write_file" || tool == "apply_patch" || tool == "replace_text" ||
			tool == "browser_click" || tool == "browser_type" || tool == "browser_evaluate" ||
			tool == "rollback_to_checkpoint" {
			return Decision{Action: ActionAsk, Risk: risk, Reason: "auto policy still gates write/browser side-effect tools"}
		}
		return Decision{Action: ActionAllow, Risk: risk, Reason: "auto policy allows non-write tools"}
	}
	if tool == "read_file" || tool == "list_dir" || tool == "glob" || tool == "grep" ||
		tool == "load_skill" || tool == "task_list" || tool == "browser_status" ||
		tool == "browser_tabs" || tool == "browser_snapshot" || tool == "browser_screenshot" ||
		tool == "computer_use_status" || tool == "computer_use_check" ||
		tool == "list_rollback_checkpoints" || tool == "lsp_diagnostics" ||
		tool == "lsp_definition" || tool == "mcp_list_resources" ||
		tool == "enter_plan_mode" || tool == "exit_plan_mode" || tool == "view_image" {
		return Decision{Action: ActionAllow, Risk: risk, Reason: "read-only tool auto allowed"}
	}
	return Decision{Action: ActionAsk, Risk: risk, Reason: "default ask policy"}
}

func classify(tool, path, command string) Risk {
	p := strings.ToLower(filepath.ToSlash(path))
	for _, s := range sensitive {
		if strings.Contains(p, s) {
			if toolHasSideEffects(tool) {
				return RiskCritical
			}
			return RiskHigh
		}
	}
	switch tool {
	case "shell", "ssh_shell", "terminal_run":
		cmd := strings.ToLower(command)
		if strings.Contains(cmd, "rm ") || strings.Contains(cmd, "del ") || strings.Contains(cmd, "format ") {
			return RiskHigh
		}
		return RiskHigh
	case "write_file", "apply_patch", "replace_text", "rollback_to_checkpoint":
		return RiskMedium
	case "web_fetch", "browser_navigate", "browser_open_tab", "browser_click",
		"browser_type", "browser_evaluate", "browser_close_tab":
		return RiskMedium
	default:
		return RiskLow
	}
}

func toolHasSideEffects(tool string) bool {
	switch tool {
	case "shell", "ssh_shell", "terminal_run", "terminal_write",
		"write_file", "apply_patch", "replace_text",
		"browser_navigate", "browser_open_tab", "browser_click",
		"browser_type", "browser_evaluate", "browser_close_tab",
		"rollback_to_checkpoint":
		return true
	default:
		return false
	}
}

func outsideWorkspace(workDir, path string) bool {
	path = strings.TrimSpace(path)
	if path == "" || workDir == "" {
		return false
	}
	absWork, err1 := filepath.Abs(workDir)
	absPath, err2 := filepath.Abs(path)
	if err1 != nil || err2 != nil {
		return false
	}
	rel, err := filepath.Rel(absWork, absPath)
	if err != nil {
		return true
	}
	return strings.HasPrefix(rel, "..")
}
