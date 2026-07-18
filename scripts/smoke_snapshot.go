//go:build ignore

package main

import (
	"fmt"
	"os"
	"path/filepath"

	"Codex/internal/snapshot"
	"Codex/internal/store"
)

func main() {
	dir := filepath.Join(os.TempDir(), "codex-smoke-snapshot")
	_ = os.RemoveAll(dir)
	st, err := store.Open(dir)
	if err != nil {
		panic(err)
	}

	// Create a session with one message.
	sess, err := st.CreateSession("", "", "gpt-test", "Snap test")
	if err != nil {
		panic(err)
	}
	sess.Messages = append(sess.Messages, store.NewMessage("user", store.MessagePart{Type: "text", Text: "original"}))
	if err := st.SaveSession(sess); err != nil {
		panic(err)
	}

	mgr := snapshot.NewManager(st)

	// Checkpoint A.
	snA, err := mgr.Create(sess, "before-edit")
	if err != nil {
		panic("create A: " + err.Error())
	}
	if snA.MessageCount != 1 {
		panic(fmt.Sprintf("snapshot A messageCount = %d, want 1", snA.MessageCount))
	}

	// Mutate the live session: add a second message.
	sess.Messages = append(sess.Messages, store.NewMessage("assistant", store.MessagePart{Type: "text", Text: "edited"}))
	if err := st.SaveSession(sess); err != nil {
		panic(err)
	}

	// Checkpoint B.
	snB, err := mgr.Create(sess, "after-edit")
	if err != nil {
		panic("create B: " + err.Error())
	}

	// List should have 2 entries, newest first.
	list := mgr.List(sess.ID)
	if len(list) != 2 {
		panic(fmt.Sprintf("expected 2 snapshots, got %d", len(list)))
	}
	if list[0].ID != snB.ID {
		panic("list not newest-first")
	}

	// Restore A: should have exactly 1 message again.
	restored, err := mgr.Restore(snA.ID)
	if err != nil {
		panic("restore A: " + err.Error())
	}
	if len(restored.Messages) != 1 || restored.Messages[0].Parts[0].Text != "original" {
		panic("restore A did not yield the original 1-message state")
	}

	// Delete B; list should now have 1.
	if err := mgr.Delete(snB.ID); err != nil {
		panic("delete B: " + err.Error())
	}
	list = mgr.List(sess.ID)
	if len(list) != 1 {
		panic(fmt.Sprintf("after delete expected 1 snapshot, got %d", len(list)))
	}

	fmt.Println("smoke ok: snapshot create x2 + list + restore + delete")
}
