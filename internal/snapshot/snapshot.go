// Package snapshot provides a thin orchestration layer over the store's
// snapshot primitives: create a checkpoint of a session, list checkpoints for
// a session, restore a session from a checkpoint, and delete one. The heavy
// lifting (atomic payload persistence, index bookkeeping) lives in
// internal/store; this package gives the agent / App a single object to call.
package snapshot

import (
	"Codex/internal/store"
)

// Manager wraps a *store.Store to offer session-snapshot operations.
type Manager struct {
	st *store.Store
}

func NewManager(st *store.Store) *Manager {
	return &Manager{st: st}
}

// Create checkpoints the given session under a label and returns the index
// entry. The session's full payload is serialized to disk.
func (m *Manager) Create(sess store.Session, label string) (store.SnapshotEntry, error) {
	return m.st.AddSnapshot(sess, label)
}

// List returns all snapshots for a session, newest first.
func (m *Manager) List(sessionID string) []store.SnapshotEntry {
	snaps := m.st.Snapshots(sessionID)
	// AddSnapshot appends, so reverse for newest-first.
	for i, j := 0, len(snaps)-1; i < j; i, j = i+1, j-1 {
		snaps[i], snaps[j] = snaps[j], snaps[i]
	}
	return snaps
}

// Restore reads a snapshot's payload and returns the session as it was at
// capture time. The caller (agent/App) decides whether to overwrite the live
// session via store.SaveSession.
func (m *Manager) Restore(snapshotID string) (store.Session, error) {
	return m.st.LoadSnapshot(snapshotID)
}

// Delete removes a snapshot and its payload.
func (m *Manager) Delete(snapshotID string) error {
	return m.st.DeleteSnapshot(snapshotID)
}
