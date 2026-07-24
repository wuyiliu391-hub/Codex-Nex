package store

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
)

// Per-session payload persistence.
//
// state.json only carries session metadata (title, runtime, tasks, ...).
// The two large per-session fields — Messages and RuntimeEvents — live in
// dedicated files under <dataDir>/sessions/:
//
//	<id>.json           — Messages slice (atomic tmp+rename rewrite)
//	<id>.events.jsonl   — RuntimeEvents, append-only JSON lines
//
// Splitting them out means a single tool-call event no longer triggers a
// full rewrite of state.json (which previously re-serialised every session's
// messages on every event). RuntimeEvents are O(1) appends; state.json stays
// small (a few KB) so its atomic rewrites remain cheap.

const (
	// maxEventsFileBytes is the soft cap above which an events JSONL file is
	// compacted in place to its trailing maxRuntimeEvents entries.
	maxEventsFileBytes = 1 << 20 // 1 MiB
)

// sessionFilePath returns <dataDir>/sessions/<id>.json — the Messages store.
func (s *Store) sessionFilePath(id string) string {
	return SessionFileFor(s.dir, id)
}

// eventsFilePath returns <dataDir>/sessions/<id>.events.jsonl — the runtime
// event log.
func (s *Store) eventsFilePath(id string) string {
	return SessionEventsFileFor(s.dir, id)
}

// writeSessionFileLocked persists sess.Messages atomically. Caller must hold
// s.mu. Only the Messages slice is written; everything else stays in
// state.json. Returns nil for a session with no messages (the file is
// removed so a stale payload cannot resurrect after a delete).
func (s *Store) writeSessionFileLocked(sess Session) error {
	path := s.sessionFilePath(sess.ID)
	if len(sess.Messages) == 0 {
		err := os.Remove(path)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	payload := struct {
		Messages []Message `json:"messages"`
	}{Messages: sess.Messages}
	b, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// loadSessionFileLocked populates sess.Messages from the per-session file.
// Caller must hold s.mu (or be in single-threaded load). Missing file is
// not an error: leaves Messages untouched.
func (s *Store) loadSessionFileLocked(sess *Session) error {
	b, err := os.ReadFile(s.sessionFilePath(sess.ID))
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var payload struct {
		Messages []Message `json:"messages"`
	}
	if err := json.Unmarshal(b, &payload); err != nil {
		return err
	}
	sess.Messages = payload.Messages
	return nil
}

// appendEventToFile appends one RuntimeEvent as a JSON line. Caller must
// hold s.mu. Compacts the file in place when it exceeds maxEventsFileBytes.
func (s *Store) appendEventToFile(id string, event RuntimeEvent) error {
	path := s.eventsFilePath(id)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.Marshal(event)
	if err != nil {
		return err
	}
	b = append(b, '\n')
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(b); err != nil {
		_ = f.Close()
		return err
	}
	stat, serr := f.Stat()
	if cerr := f.Close(); cerr != nil {
		return cerr
	}
	if serr == nil && stat.Size() > maxEventsFileBytes {
		return s.compactEventsFileLocked(id)
	}
	return nil
}

// readEventsFromFile decodes the JSONL event log. Missing file → nil, nil.
func (s *Store) readEventsFromFile(id string) ([]RuntimeEvent, error) {
	f, err := os.Open(s.eventsFilePath(id))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer f.Close()
	var out []RuntimeEvent
	dec := json.NewDecoder(bufio.NewReader(f))
	for dec.More() {
		var ev RuntimeEvent
		if err := dec.Decode(&ev); err != nil {
			break
		}
		out = append(out, ev)
	}
	return out, nil
}

// compactEventsFileLocked rewrites the event log keeping only the last
// maxRuntimeEvents entries. Caller must hold s.mu.
func (s *Store) compactEventsFileLocked(id string) error {
	events, err := s.readEventsFromFile(id)
	if err != nil || len(events) <= maxRuntimeEvents {
		return err
	}
	keep := events[len(events)-maxRuntimeEvents:]
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	for i := range keep {
		if err := enc.Encode(&keep[i]); err != nil {
			return err
		}
	}
	path := s.eventsFilePath(id)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, buf.Bytes(), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// deleteSessionFiles removes the per-session payload + event log. Best effort.
func (s *Store) deleteSessionFiles(id string) {
	_ = os.Remove(s.sessionFilePath(id))
	_ = os.Remove(s.eventsFilePath(id))
}

// stripSessionPayloads returns a Sessions slice with Messages and
// RuntimeEvents nulled out so state.json only carries metadata. The original
// in-memory sessions are untouched (the copy is a shallow per-element struct
// copy; only slice headers are cleared).
func stripSessionPayloads(sessions []Session) []Session {
	if len(sessions) == 0 {
		return sessions
	}
	out := make([]Session, len(sessions))
	for i, sess := range sessions {
		sess.Messages = nil
		sess.RuntimeEvents = nil
		out[i] = sess
	}
	return out
}

// migrateLegacySessionPayloads spills any Messages / RuntimeEvents still
// embedded in state.json (pre-split format) to per-session files. Idempotent:
// sessions whose payloads are already empty are skipped. Caller must hold
// s.mu.
func (s *Store) migrateLegacySessionPayloads() error {
	for i := range s.data.Sessions {
		sess := &s.data.Sessions[i]
		if len(sess.Messages) > 0 {
			if err := s.writeSessionFileLocked(*sess); err != nil {
				return err
			}
		}
		if len(sess.RuntimeEvents) > 0 {
			path := s.eventsFilePath(sess.ID)
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				return err
			}
			f, err := os.Create(path)
			if err != nil {
				return err
			}
			enc := json.NewEncoder(f)
			for j := range sess.RuntimeEvents {
				if err := enc.Encode(&sess.RuntimeEvents[j]); err != nil {
					_ = f.Close()
					return err
				}
			}
			if err := f.Close(); err != nil {
				return err
			}
		}
	}
	return nil
}

// loadSessionPayloadsLocked reloads Messages and RuntimeEvents from disk into
// every in-memory session. Used during Open(). Caller must hold s.mu.
func (s *Store) loadSessionPayloadsLocked() error {
	for i := range s.data.Sessions {
		sess := &s.data.Sessions[i]
		if err := s.loadSessionFileLocked(sess); err != nil {
			return err
		}
		events, err := s.readEventsFromFile(sess.ID)
		if err != nil {
			return err
		}
		sess.RuntimeEvents = events
		// Rebuild Runtime.LastEventSeq from the JSONL tail; AppendRuntimeEvent
		// does not rewrite state.json, so the persisted value can lag.
		if n := len(events); n > 0 {
			last := events[n-1].Seq
			if last > sess.Runtime.LastEventSeq {
				sess.Runtime.LastEventSeq = last
			}
		}
	}
	return nil
}
