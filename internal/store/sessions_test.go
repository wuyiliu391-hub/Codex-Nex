package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// TestSessionPayloadSurvivesReload: SaveSession writes messages to a
// per-session file; AppendRuntimeEvent writes events to JSONL. After
// reopening the store, both must be reconstituted into the in-memory session.
func TestSessionPayloadSurvivesReload(t *testing.T) {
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
	// Add a message and several runtime events.
	sess.Messages = []Message{NewMessage("user", MessagePart{Type: "text", Text: "hi"})}
	if err := st.SaveSession(sess); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 5; i++ {
		if err := st.AppendRuntimeEvent(sess.ID, RuntimeEvent{
			EventID: "e", SessionID: sess.ID, TurnID: "t", Seq: int64(i), Type: "tool_result",
			Payload: map[string]any{"i": i},
		}); err != nil {
			t.Fatal(err)
		}
	}

	// Verify state.json does NOT carry messages or events.
	raw, err := os.ReadFile(filepath.Join(dir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	var probe struct {
		Sessions []Session `json:"sessions"`
	}
	if err := json.Unmarshal(raw, &probe); err != nil {
		t.Fatal(err)
	}
	if len(probe.Sessions) != 1 {
		t.Fatalf("sessions = %d", len(probe.Sessions))
	}
	if len(probe.Sessions[0].Messages) != 0 {
		t.Fatalf("state.json leaked %d messages", len(probe.Sessions[0].Messages))
	}
	if len(probe.Sessions[0].RuntimeEvents) != 0 {
		t.Fatalf("state.json leaked %d runtime events", len(probe.Sessions[0].RuntimeEvents))
	}
	// Verify per-session files exist.
	if _, err := os.Stat(st.sessionFilePath(sess.ID)); err != nil {
		t.Fatalf("session file missing: %v", err)
	}
	if _, err := os.Stat(st.eventsFilePath(sess.ID)); err != nil {
		t.Fatalf("events file missing: %v", err)
	}

	// Reopen and verify.
	st2, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	loaded, ok := st2.GetSession(sess.ID)
	if !ok {
		t.Fatal("session missing after reload")
	}
	if len(loaded.Messages) != 1 || loaded.Messages[0].Parts[0].Text != "hi" {
		t.Fatalf("messages lost: %+v", loaded.Messages)
	}
	events, err := st2.RuntimeEvents(sess.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 5 {
		t.Fatalf("events lost: %d", len(events))
	}
	if loaded.Runtime.LastEventSeq != 4 {
		t.Fatalf("LastEventSeq not rebuilt: %d", loaded.Runtime.LastEventSeq)
	}

	// Delete session and verify files are gone.
	if err := st2.DeleteSession(sess.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(st2.sessionFilePath(sess.ID)); !os.IsNotExist(err) {
		t.Fatalf("session file not removed: %v", err)
	}
	if _, err := os.Stat(st2.eventsFilePath(sess.ID)); !os.IsNotExist(err) {
		t.Fatalf("events file not removed: %v", err)
	}
}

// TestLegacyStateMigratesPayloads: a state.json with embedded messages +
// runtime events (pre-split format) must be migrated to per-session files
// on Open, and the in-memory session must still expose both.
func TestLegacyStateMigratesPayloads(t *testing.T) {
	dir := t.TempDir()
	state := defaultState()
	state.Providers = []Provider{{
		ID: "p", Name: "p", BaseURL: "http://x", Protocol: "openai_chat",
		Models: []string{"m"}, DefaultModel: "m",
	}}
	state.Projects = []Project{{ID: "proj", Name: "d", Path: dir}}
	state.Sessions = []Session{{
		ID: "legacy", Title: "old", ProjectID: "proj", ProviderID: "p", Model: "m",
		Messages: []Message{
			{ID: "m1", Role: "user", Parts: []MessagePart{{Type: "text", Text: "legacy"}}},
		},
		RuntimeEvents: []RuntimeEvent{
			{EventID: "e1", SessionID: "legacy", Seq: 1, Type: "phase"},
			{EventID: "e2", SessionID: "legacy", Seq: 2, Type: "phase"},
		},
		CreatedAt: 1, UpdatedAt: 2,
	}}
	b, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "state.json"), b, 0o600); err != nil {
		t.Fatal(err)
	}

	st, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	loaded, ok := st.GetSession("legacy")
	if !ok {
		t.Fatal("legacy session missing")
	}
	if len(loaded.Messages) != 1 || loaded.Messages[0].Parts[0].Text != "legacy" {
		t.Fatalf("messages not migrated: %+v", loaded.Messages)
	}
	events, err := st.RuntimeEvents("legacy")
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 {
		t.Fatalf("events not migrated: %d", len(events))
	}
	// state.json must be rewritten without the embedded payloads.
	raw, err := os.ReadFile(filepath.Join(dir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	var probe struct {
		Sessions []Session `json:"sessions"`
	}
	if err := json.Unmarshal(raw, &probe); err != nil {
		t.Fatal(err)
	}
	if len(probe.Sessions[0].Messages) != 0 || len(probe.Sessions[0].RuntimeEvents) != 0 {
		t.Fatalf("state.json still carries legacy payloads: %+v", probe.Sessions[0])
	}
}

// TestAppendRuntimeEventDoesNotRewriteStateJSON: appending an event must
// touch only the JSONL log, not state.json. This is the core P0 guarantee.
func TestAppendRuntimeEventDoesNotRewriteStateJSON(t *testing.T) {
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
	statePath := filepath.Join(dir, "state.json")
	beforeInfo, err := os.Stat(statePath)
	if err != nil {
		t.Fatal(err)
	}
	// Sleep briefly so mtime can advance if state.json is rewritten.
	// FAT/NTFS mtime granularity is coarse; we use ModTime() as the signal.
	beforeMtime := beforeInfo.ModTime()

	// Append many events — none should touch state.json.
	for i := 0; i < 20; i++ {
		if err := st.AppendRuntimeEvent(sess.ID, RuntimeEvent{
			EventID: "e", SessionID: sess.ID, Seq: int64(i), Type: "tool_result",
		}); err != nil {
			t.Fatal(err)
		}
	}
	afterInfo, err := os.Stat(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if !afterInfo.ModTime().Equal(beforeMtime) {
		// SetSessionRuntime in the race test triggers a saveLocked, but we
		// didn't call it here; if state.json mtime advanced it means
		// AppendRuntimeEvent still rewrites state.json — the optimisation is
		// broken.
		t.Fatalf("state.json was rewritten by AppendRuntimeEvent: before=%s after=%s", beforeMtime, afterInfo.ModTime())
	}
}
