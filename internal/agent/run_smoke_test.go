package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"Codex/internal/store"
)

func TestRunCompletesWithoutPanic(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"hi\"}}]}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	t.Cleanup(srv.Close)

	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertProvider(store.Provider{
		ID: "p1", Name: "test", BaseURL: srv.URL + "/v1",
		Protocol: "openai_chat", Models: []string{"m1"}, DefaultModel: "m1",
		ContextWindow: 128000, HasAPIKey: true,
	}); err != nil {
		t.Fatal(err)
	}
	proj, err := st.UpsertProject(store.Project{Name: "demo", Path: dir})
	if err != nil {
		t.Fatal(err)
	}
	sess, err := st.CreateSession(proj.ID, "p1", "m1", "t")
	if err != nil {
		t.Fatal(err)
	}

	r := New(st)
	r.SetAppContext(context.Background())
	r.SetAPIKeyResolver(func(string) string { return "sk-test" })

	done := make(chan error, 1)
	go func() {
		defer func() {
			if rec := recover(); rec != nil {
				done <- fmt.Errorf("panic: %v", rec)
			}
		}()
		done <- r.Run(context.Background(), sess.ID, "hello")
	}()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("run error: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("timeout")
	}

	s2, ok := st.GetSession(sess.ID)
	if !ok {
		t.Fatal("session missing")
	}
	b, _ := json.MarshalIndent(map[string]any{
		"runtime": s2.Runtime,
		"events":  s2.RuntimeEvents,
		"msgs":    len(s2.Messages),
	}, "", "  ")
	t.Logf("%s", b)
	if s2.Runtime.Status == "running" {
		t.Fatalf("still running: %+v", s2.Runtime)
	}
	_ = filepath.Join
}
