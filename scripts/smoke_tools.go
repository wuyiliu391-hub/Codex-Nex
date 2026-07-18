//go:build ignore

package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"Codex/internal/llm"
	"Codex/internal/tools"
)

func main() {
	dir := filepath.Join(os.TempDir(), "codex-smoke-tools")
	_ = os.RemoveAll(dir)
	_ = os.MkdirAll(dir, 0o755)

	// 1. Registry dynamic dispatch
	reg := tools.NewRegistry()
	echoParams := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"msg": map[string]any{"type": "string"},
		},
		"required": []string{"msg"},
	}
	reg.Register(llm.ToolDef{Function: llm.ToolFunction{
		Name: "echo_tool", Description: "echo args", Parameters: echoParams,
	}}, func(ctx context.Context, argsJSON string) tools.Result {
		return tools.Result{OK: true, Output: `{"received":` + argsJSON + `}`}
	})

	ex := &tools.Executor{WorkDir: dir, FullAccess: true, Shell: "powershell", Registry: reg}
	res := ex.Run(context.Background(), "echo_tool", `{"msg":"hi"}`)
	if !res.OK || res.Output != `{"received":{"msg":"hi"}}` {
		panic("registry dispatch failed: " + res.Output)
	}

	// AllToolDefs merges built-in + registry
	defs := tools.AllToolDefs(reg)
	found := false
	for _, d := range defs {
		if d.Function.Name == "echo_tool" {
			found = true
		}
	}
	if !found {
		panic("AllToolDefs did not include echo_tool")
	}

	// 2. Unified patch application (go-diff / Myers)
	original := "line1\nline2\nline3\n"
	patch := `--- a/f.txt
+++ b/f.txt
@@ -1,3 +1,4 @@
 line1
+inserted
 line2
 line3
`
	got, err := tools.ApplyUnifiedPatch(original, patch)
	if err != nil {
		panic("patch apply: " + err.Error())
	}
	want := "line1\ninserted\nline2\nline3\n"
	if got != want {
		panic(fmt.Sprintf("patch result mismatch:\n got: %q\nwant: %q", got, want))
	}

	// 3. MyersDiffText display (non-empty on change)
	diff := tools.MyersDiffText("f.txt", original, "line1\ninserted\nline2\nline3\n")
	if diff == "" {
		panic("MyersDiffText returned empty for changed content")
	}

	fmt.Println("smoke ok: registry dispatch + Myers patch apply + diff display")
}
