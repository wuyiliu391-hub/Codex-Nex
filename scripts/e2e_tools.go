//go:build ignore

package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"Codex/internal/store"
	"Codex/internal/tools"
)

func main() {
	dir := filepath.Join(os.TempDir(), "codex-e2e")
	_ = os.RemoveAll(dir)
	_ = os.MkdirAll(dir, 0o755)
	st, err := store.Open(filepath.Join(dir, "data"))
	must(err)
	proj, err := st.UpsertProject(store.Project{Name: "e2e", Path: dir})
	must(err)
	sess, err := st.CreateSession(proj.ID, "", "model", "e2e task")
	must(err)
	sess.Messages = append(sess.Messages, store.NewMessage("user", store.MessagePart{Type: "text", Text: "edit hello"}))
	must(st.SaveSession(sess))

	// approval path
	approved := false
	ex := &tools.Executor{
		WorkDir: dir, FullAccess: false, Shell: "powershell",
		Approve: func(ctx context.Context, req tools.ApprovalRequest) (bool, error) {
			if req.Diff == "" {
				return false, fmt.Errorf("empty diff")
			}
			approved = true
			return true, nil
		},
	}
	res := ex.Run(context.Background(), "write_file", `{"path":"hello.txt","content":"line1\n"}`)
	if !res.OK || !approved || res.Diff == "" {
		panic(fmt.Sprintf("write approve failed: %+v approved=%v", res, approved))
	}
	// deny path
	ex.Approve = func(ctx context.Context, req tools.ApprovalRequest) (bool, error) { return false, nil }
	res = ex.Run(context.Background(), "write_file", `{"path":"hello.txt","content":"denied\n"}`)
	if !res.Denied {
		panic("expected deny")
	}
	// shell
	ex.FullAccess = true
	res = ex.Run(context.Background(), "shell", `{"command":"Write-Output hi-e2e"}`)
	if !res.OK || !strings.Contains(res.Output, "hi-e2e") {
		panic(res.Output)
	}
	// session restore
	got, ok := st.GetSession(sess.ID)
	if !ok || len(got.Messages) != 1 {
		panic("restore failed")
	}
	fmt.Println("e2e tools+store ok")
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}
