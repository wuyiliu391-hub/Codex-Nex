package tools

import "testing"

func TestAllToolDefsIncludesStudioSurface(t *testing.T) {
	defs := AllToolDefs(nil)
	need := map[string]bool{
		"shell": true, "glob": true, "grep": true, "replace_text": true,
		"web_fetch": true, "browser_navigate": true, "browser_snapshot": true,
		"create_checkpoint": true, "lsp_diagnostics": true, "computer_use_status": true,
		"enter_plan_mode": true, "mcp_list_resources": true,
	}
	for _, d := range defs {
		delete(need, d.Function.Name)
	}
	if len(need) > 0 {
		t.Fatalf("missing tool defs: %v", need)
	}
}
