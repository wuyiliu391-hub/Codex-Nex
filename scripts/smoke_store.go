//go:build ignore

package main

import (
	"fmt"
	"os"
	"path/filepath"

	"Codex/internal/store"
	"Codex/internal/tools"
)

func main() {
	dir := filepath.Join(os.TempDir(), "codex-smoke")
	_ = os.RemoveAll(dir)
	st, err := store.Open(dir)
	if err != nil {
		panic(err)
	}
	p, err := st.UpsertProject(store.Project{Name: "tmp", Path: dir})
	if err != nil {
		panic(err)
	}
	sess, err := st.CreateSession(p.ID, "", "gpt-test", "New task")
	if err != nil {
		panic(err)
	}
	sess.Messages = append(sess.Messages, store.NewMessage("user", store.MessagePart{Type: "text", Text: "hi"}))
	if err := st.SaveSession(sess); err != nil {
		panic(err)
	}
	got, ok := st.GetSession(sess.ID)
	if !ok || len(got.Messages) != 1 {
		panic("session restore failed")
	}
	ex := &tools.Executor{WorkDir: dir, FullAccess: true, Shell: "powershell", Approve: nil}
	res := ex.Run(nil, "write_file", `{"path":"hello.txt","content":"hello\n"}`)
	if !res.OK {
		panic(res.Output)
	}
	res = ex.Run(nil, "read_file", `{"path":"hello.txt"}`)
	if !res.OK {
		panic(res.Output)
	}
	fmt.Println("smoke ok", got.ID, res.Output)
}
