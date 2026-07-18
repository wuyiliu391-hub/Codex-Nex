package store

import (
	"sync"
	"testing"
)

func TestConcurrentSaveNoPanic(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertProvider(Provider{ID: "p", Name: "p", BaseURL: "http://x", Protocol: "openai_chat", Models: []string{"m"}, DefaultModel: "m"}); err != nil {
		t.Fatal(err)
	}
	proj, err := st.UpsertProject(Project{Name: "d", Path: dir})
	if err != nil {
		t.Fatal(err)
	}
	sess, err := st.CreateSession(proj.ID, "p", "m", "t")
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			_ = st.AppendRuntimeEvent(sess.ID, RuntimeEvent{
				EventID: "e", SessionID: sess.ID, TurnID: "t", Seq: int64(n), Type: "x",
				Payload: map[string]any{"n": n},
			})
			_ = st.SetSessionRuntime(sess.ID, SessionRuntime{Status: "running", Phase: "preparing", TurnID: "t"})
		}(i)
	}
	wg.Wait()
}
