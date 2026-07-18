package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/google/uuid"
)

// This file holds the Phase-1 extensions to the store: new state fields for
// snapshots / skills / git repos / lsp servers, agent runtime parameters on
// Settings, optional per-session file persistence, and the matching CRUD
// methods. It intentionally does NOT modify store.go so all existing public
// API (consumed by app.go and internal/agent) stays byte-for-byte identical.

// SnapshotEntry is the index record for a serialized session checkpoint.
// The full session payload lives in <dataDir>/snapshots/<sessionID>/<id>.json.
type SnapshotEntry struct {
	ID           string `json:"id"`
	SessionID    string `json:"sessionId"`
	Title        string `json:"title,omitempty"`
	Label        string `json:"label,omitempty"`
	MessageCount int    `json:"messageCount"`
	CreatedAt    int64  `json:"createdAt"`
}

// SkillEntry is the catalogue record of a discovered skill. The full SKILL.md
// body is loaded on demand by internal/skill from its Path.
type SkillEntry struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Description  string   `json:"description,omitempty"`
	Path         string   `json:"path"`
	Source       string   `json:"source"` // builtin | user | workspace
	Triggers     []string `json:"triggers,omitempty"`
	AllowedTools []string `json:"allowedTools,omitempty"`
	Enabled      bool     `json:"enabled"`
	Builtin      bool     `json:"builtin,omitempty"`
	UpdatedAt    int64    `json:"updatedAt,omitempty"`
}

// GitRepoEntry tracks a git working tree managed by internal/git.
type GitRepoEntry struct {
	ID        string `json:"id"`
	ProjectID string `json:"projectId,omitempty"`
	Path      string `json:"path"`
	Branch    string `json:"branch,omitempty"`
	Remote    string `json:"remote,omitempty"`
	AddedAt   int64  `json:"addedAt"`
}

// LSPServerEntry records a configured language server process.
type LSPServerEntry struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Languages []string `json:"languages"`
	Command   string   `json:"command"`
	Args      []string `json:"args,omitempty"`
	Enabled   bool     `json:"enabled"`
}

// AgentRuntimeParams are the tunable agent execution parameters surfaced
// through Settings so the UI can adjust them without code changes. Zero
// values fall back to the agent defaults (MaxSteps=12, CompactThreshold=0.7).
type AgentRuntimeParams struct {
	MaxSteps         int     `json:"maxSteps,omitempty"`
	CompactThreshold float64 `json:"compactThreshold,omitempty"`
	Temperature      float64 `json:"temperature,omitempty"`
	TopP             float64 `json:"topP,omitempty"`
	MaxTokens        int     `json:"maxTokens,omitempty"`
	Seed             int     `json:"seed,omitempty"`
}

// --- per-session file persistence (optional layer) -----------------------

// SessionFilePath returns the path used for an optional per-session file.
// The primary store (state.json) keeps full session data for backward
// compatibility; this layer allows large sessions to be spilled to disk
// individually without bloating the main state file.
func (s *Store) SessionFilePath(id string) string {
	return filepath.Join(filepath.Dir(s.path), "sessions", id+".json")
}

// SaveSessionFile writes the given session to its own file under
// <dataDir>/sessions/<id>.json using an atomic tmp+rename.
func (s *Store) SaveSessionFile(sess Session) error {
	dir := filepath.Dir(s.SessionFilePath(sess.ID))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(sess, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.SessionFilePath(sess.ID) + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.SessionFilePath(sess.ID))
}

// LoadSessionFile reads a session previously written by SaveSessionFile.
// Returns os.ErrNotExist when no file is present.
func (s *Store) LoadSessionFile(id string) (Session, error) {
	b, err := os.ReadFile(s.SessionFilePath(id))
	if err != nil {
		return Session{}, err
	}
	var sess Session
	return sess, json.Unmarshal(b, &sess)
}

// DeleteSessionFile removes a per-session file if it exists.
func (s *Store) DeleteSessionFile(id string) error {
	err := os.Remove(s.SessionFilePath(id))
	if err != nil && os.IsNotExist(err) {
		return nil
	}
	return err
}

// --- snapshots ------------------------------------------------------------

// Snapshots returns the snapshot index for a session.
func (s *Store) Snapshots(sessionID string) []SnapshotEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]SnapshotEntry, 0)
	for _, sn := range s.data.Snapshots {
		if sn.SessionID == sessionID {
			out = append(out, sn)
		}
	}
	return out
}

// AddSnapshot records a new snapshot index entry and persists the full session
// payload to <dataDir>/snapshots/<sessionID>/<snapshotID>.json.
func (s *Store) AddSnapshot(sess Session, label string) (SnapshotEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sn := SnapshotEntry{
		ID:           uuid.NewString(),
		SessionID:    sess.ID,
		Title:        sess.Title,
		Label:        label,
		MessageCount: len(sess.Messages),
		CreatedAt:    time.Now().UnixMilli(),
	}
	s.data.Snapshots = append(s.data.Snapshots, sn)
	if err := s.saveLocked(); err != nil {
		return SnapshotEntry{}, err
	}
	// Persist full payload outside the main state file.
	dir := filepath.Join(filepath.Dir(s.path), "snapshots", sess.ID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return sn, err
	}
	b, err := json.MarshalIndent(sess, "", "  ")
	if err != nil {
		return sn, err
	}
	payload := filepath.Join(dir, sn.ID+".json")
	tmp := payload + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return sn, err
	}
	return sn, os.Rename(tmp, payload)
}

// LoadSnapshot reads the full session payload for a snapshot id.
func (s *Store) LoadSnapshot(snapshotID string) (Session, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var sessionID string
	for _, sn := range s.data.Snapshots {
		if sn.ID == snapshotID {
			sessionID = sn.SessionID
			break
		}
	}
	if sessionID == "" {
		return Session{}, os.ErrNotExist
	}
	payload := filepath.Join(filepath.Dir(s.path), "snapshots", sessionID, snapshotID+".json")
	b, err := os.ReadFile(payload)
	if err != nil {
		return Session{}, err
	}
	var sess Session
	return sess, json.Unmarshal(b, &sess)
}

// DeleteSnapshot removes a snapshot index entry and its payload file.
func (s *Store) DeleteSnapshot(snapshotID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var sessionID string
	out := s.data.Snapshots[:0]
	for _, sn := range s.data.Snapshots {
		if sn.ID == snapshotID {
			sessionID = sn.SessionID
			continue
		}
		out = append(out, sn)
	}
	s.data.Snapshots = out
	if err := s.saveLocked(); err != nil {
		return err
	}
	if sessionID != "" {
		_ = os.Remove(filepath.Join(filepath.Dir(s.path), "snapshots", sessionID, snapshotID+".json"))
	}
	return nil
}

// --- skills ---------------------------------------------------------------

func (s *Store) Skills() []SkillEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]SkillEntry, len(s.data.Skills))
	copy(out, s.data.Skills)
	return out
}

// SaveSkills replaces the skill catalogue (used by internal/skill after a
// discovery sweep).
func (s *Store) SaveSkills(in []SkillEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.Skills = in
	return s.saveLocked()
}

func (s *Store) UpsertSkill(e SkillEntry) (SkillEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e.ID == "" {
		e.ID = uuid.NewString()
	}
	e.UpdatedAt = time.Now().UnixMilli()
	found := false
	for i := range s.data.Skills {
		if s.data.Skills[i].ID == e.ID {
			s.data.Skills[i] = e
			found = true
			break
		}
	}
	if !found {
		s.data.Skills = append(s.data.Skills, e)
	}
	return e, s.saveLocked()
}

func (s *Store) DeleteSkill(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.data.Skills[:0]
	for _, e := range s.data.Skills {
		if e.ID != id {
			out = append(out, e)
		}
	}
	s.data.Skills = out
	return s.saveLocked()
}

// --- git repos ------------------------------------------------------------

func (s *Store) GitRepos() []GitRepoEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]GitRepoEntry, len(s.data.GitRepos))
	copy(out, s.data.GitRepos)
	return out
}

func (s *Store) SaveGitRepos(in []GitRepoEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.GitRepos = in
	return s.saveLocked()
}

func (s *Store) UpsertGitRepo(e GitRepoEntry) (GitRepoEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e.ID == "" {
		e.ID = uuid.NewString()
	}
	if e.AddedAt == 0 {
		e.AddedAt = time.Now().UnixMilli()
	}
	found := false
	for i := range s.data.GitRepos {
		if s.data.GitRepos[i].ID == e.ID {
			s.data.GitRepos[i] = e
			found = true
			break
		}
	}
	if !found {
		s.data.GitRepos = append(s.data.GitRepos, e)
	}
	return e, s.saveLocked()
}

func (s *Store) DeleteGitRepo(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.data.GitRepos[:0]
	for _, e := range s.data.GitRepos {
		if e.ID != id {
			out = append(out, e)
		}
	}
	s.data.GitRepos = out
	return s.saveLocked()
}

// --- lsp servers ----------------------------------------------------------

func (s *Store) LSPServers() []LSPServerEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]LSPServerEntry, len(s.data.LSPServers))
	copy(out, s.data.LSPServers)
	return out
}

func (s *Store) SaveLSPServers(in []LSPServerEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.LSPServers = in
	return s.saveLocked()
}

func (s *Store) UpsertLSPServer(e LSPServerEntry) (LSPServerEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e.ID == "" {
		e.ID = uuid.NewString()
	}
	found := false
	for i := range s.data.LSPServers {
		if s.data.LSPServers[i].ID == e.ID {
			s.data.LSPServers[i] = e
			found = true
			break
		}
	}
	if !found {
		s.data.LSPServers = append(s.data.LSPServers, e)
	}
	return e, s.saveLocked()
}

func (s *Store) DeleteLSPServer(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.data.LSPServers[:0]
	for _, e := range s.data.LSPServers {
		if e.ID != id {
			out = append(out, e)
		}
	}
	s.data.LSPServers = out
	return s.saveLocked()
}

// --- agent runtime params -------------------------------------------------

// RuntimeParams returns the configured agent runtime parameters, or zero
// values if unset (agent will use its own defaults).
func (s *Store) RuntimeParams() AgentRuntimeParams {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.data.Settings.RuntimeParams
}
