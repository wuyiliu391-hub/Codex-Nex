package calendar

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"
)

type Event struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	StartAt     int64  `json:"startAt"`
	EndAt       int64  `json:"endAt,omitempty"`
	AllDay      bool   `json:"allDay,omitempty"`
	ProjectID   string `json:"projectId,omitempty"`
	CreatedAt   int64  `json:"createdAt"`
	UpdatedAt   int64  `json:"updatedAt"`
}

type Service struct {
	mu    sync.Mutex
	path  string
	items []Event
}

func Open(dir string) (*Service, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	s := &Service{path: filepath.Join(dir, "calendar.json")}
	_ = s.load()
	return s, nil
}

func (s *Service) List(from, to int64) []Event {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Event, 0, len(s.items))
	for _, e := range s.items {
		if from > 0 && e.EndAt > 0 && e.EndAt < from {
			continue
		}
		if to > 0 && e.StartAt > to {
			continue
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].StartAt < out[j].StartAt })
	return out
}

func (s *Service) Save(ev Event) (Event, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UnixMilli()
	if ev.ID == "" {
		ev.ID = uuid.NewString()
		ev.CreatedAt = now
	}
	if ev.Title == "" {
		return Event{}, fmt.Errorf("title is required")
	}
	if ev.StartAt == 0 {
		ev.StartAt = now
	}
	ev.UpdatedAt = now
	found := false
	for i := range s.items {
		if s.items[i].ID == ev.ID {
			if ev.CreatedAt == 0 {
				ev.CreatedAt = s.items[i].CreatedAt
			}
			s.items[i] = ev
			found = true
			break
		}
	}
	if !found {
		s.items = append(s.items, ev)
	}
	return ev, s.saveLocked()
}

func (s *Service) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.items[:0]
	for _, e := range s.items {
		if e.ID == id {
			continue
		}
		out = append(out, e)
	}
	s.items = out
	return s.saveLocked()
}

func (s *Service) load() error {
	b, err := os.ReadFile(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	return json.Unmarshal(b, &s.items)
}

func (s *Service) saveLocked() error {
	b, err := json.MarshalIndent(s.items, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}
