package automation

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/robfig/cron/v3"
)

type Kind string

const (
	KindProject Kind = "project"
	KindThread  Kind = "thread"
)

type Status string

const (
	StatusActive  Status = "active"
	StatusPaused  Status = "paused"
	StatusDeleted Status = "deleted"
)

type RunStatus string

const (
	RunQueued    RunStatus = "queued"
	RunRunning   RunStatus = "running"
	RunCompleted RunStatus = "completed"
	RunFailed    RunStatus = "failed"
	RunCancelled RunStatus = "cancelled"
)

type Definition struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Kind      Kind   `json:"kind"`
	Status    Status `json:"status"`
	Cron      string `json:"cron"`
	Prompt    string `json:"prompt"`
	ProjectID string `json:"projectId,omitempty"`
	SessionID string `json:"sessionId,omitempty"`
	CreatedAt int64  `json:"createdAt"`
	UpdatedAt int64  `json:"updatedAt"`
	LastRunAt int64  `json:"lastRunAt,omitempty"`
	NextRunAt int64  `json:"nextRunAt,omitempty"`
}

type Run struct {
	ID           string    `json:"id"`
	AutomationID string    `json:"automationId"`
	Status       RunStatus `json:"status"`
	Trigger      string    `json:"trigger"`
	Summary      string    `json:"summary,omitempty"`
	Error        string    `json:"error,omitempty"`
	SessionID    string    `json:"sessionId,omitempty"`
	CreatedAt    int64     `json:"createdAt"`
	StartedAt    int64     `json:"startedAt,omitempty"`
	CompletedAt  int64     `json:"completedAt,omitempty"`
}

type Executor interface {
	RunAutomation(ctx context.Context, def Definition, run *Run) error
}

type Service struct {
	mu       sync.Mutex
	path     string
	defs     []Definition
	runs     []Run
	cron     *cron.Cron
	entryIDs map[string]cron.EntryID
	exec     Executor
}

type stateFile struct {
	Definitions []Definition `json:"definitions"`
	Runs        []Run        `json:"runs"`
}

func Open(dir string, exec Executor) (*Service, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	s := &Service{
		path:     filepath.Join(dir, "automations.json"),
		cron:     cron.New(),
		entryIDs: map[string]cron.EntryID{},
		exec:     exec,
	}
	_ = s.load()
	return s, nil
}

func (s *Service) Start() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reconcileLocked()
	s.cron.Start()
}

func (s *Service) Stop() context.Context {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cron.Stop()
}

func (s *Service) List() []Definition {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Definition, 0, len(s.defs))
	for _, d := range s.defs {
		if d.Status != StatusDeleted {
			out = append(out, d)
		}
	}
	return out
}

func (s *Service) ListRuns(automationID string) []Run {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []Run{}
	for _, r := range s.runs {
		if automationID == "" || r.AutomationID == automationID {
			out = append(out, r)
		}
	}
	return out
}

func (s *Service) Save(def Definition) (Definition, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UnixMilli()
	if def.ID == "" {
		def.ID = uuid.NewString()
		def.CreatedAt = now
	}
	if def.Status == "" {
		def.Status = StatusActive
	}
	if def.Kind == "" {
		def.Kind = KindProject
	}
	def.UpdatedAt = now
	found := false
	for i := range s.defs {
		if s.defs[i].ID == def.ID {
			if def.CreatedAt == 0 {
				def.CreatedAt = s.defs[i].CreatedAt
			}
			s.defs[i] = def
			found = true
			break
		}
	}
	if !found {
		s.defs = append(s.defs, def)
	}
	if err := s.saveLocked(); err != nil {
		return def, err
	}
	s.reconcileLocked()
	return def, nil
}

func (s *Service) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.defs {
		if s.defs[i].ID == id {
			s.defs[i].Status = StatusDeleted
			s.defs[i].UpdatedAt = time.Now().UnixMilli()
			if err := s.saveLocked(); err != nil {
				return err
			}
			s.reconcileLocked()
			return nil
		}
	}
	return fmt.Errorf("automation not found")
}

func (s *Service) RunNow(id string) (Run, error) {
	s.mu.Lock()
	var def Definition
	found := false
	for _, d := range s.defs {
		if d.ID == id && d.Status != StatusDeleted {
			def = d
			found = true
			break
		}
	}
	s.mu.Unlock()
	if !found {
		return Run{}, fmt.Errorf("automation not found")
	}
	return s.execute(def, "manual")
}

func (s *Service) execute(def Definition, trigger string) (Run, error) {
	run := Run{
		ID: uuid.NewString(), AutomationID: def.ID, Status: RunRunning,
		Trigger: trigger, CreatedAt: time.Now().UnixMilli(), StartedAt: time.Now().UnixMilli(),
	}
	s.mu.Lock()
	s.runs = append([]Run{run}, s.runs...)
	if len(s.runs) > 500 {
		s.runs = s.runs[:500]
	}
	_ = s.saveLocked()
	s.mu.Unlock()

	var err error
	if s.exec != nil {
		err = s.exec.RunAutomation(context.Background(), def, &run)
	} else {
		err = fmt.Errorf("automation executor unavailable")
	}
	run.CompletedAt = time.Now().UnixMilli()
	if err != nil {
		run.Status = RunFailed
		run.Error = err.Error()
	} else {
		run.Status = RunCompleted
		if run.Summary == "" {
			run.Summary = "completed"
		}
	}
	s.mu.Lock()
	for i := range s.runs {
		if s.runs[i].ID == run.ID {
			s.runs[i] = run
			break
		}
	}
	for i := range s.defs {
		if s.defs[i].ID == def.ID {
			s.defs[i].LastRunAt = run.CompletedAt
			s.defs[i].UpdatedAt = run.CompletedAt
			break
		}
	}
	_ = s.saveLocked()
	s.mu.Unlock()
	return run, err
}

func (s *Service) reconcileLocked() {
	for id, entryID := range s.entryIDs {
		s.cron.Remove(entryID)
		delete(s.entryIDs, id)
	}
	for _, def := range s.defs {
		if def.Status != StatusActive || def.Cron == "" {
			continue
		}
		d := def
		entryID, err := s.cron.AddFunc(d.Cron, func() {
			_, _ = s.execute(d, "schedule")
		})
		if err == nil {
			s.entryIDs[d.ID] = entryID
		}
	}
}

func (s *Service) load() error {
	b, err := os.ReadFile(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var st stateFile
	if err := json.Unmarshal(b, &st); err != nil {
		return err
	}
	s.defs = st.Definitions
	s.runs = st.Runs
	return nil
}

func (s *Service) saveLocked() error {
	b, err := json.MarshalIndent(stateFile{Definitions: s.defs, Runs: s.runs}, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}
