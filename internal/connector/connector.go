package connector

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

type Kind string

const (
	KindHTTP Kind = "http"
	KindDB   Kind = "database"
	KindCLI  Kind = "cli"
)

type Status string

const (
	StatusDisconnected Status = "disconnected"
	StatusConnected    Status = "connected"
	StatusError        Status = "error"
)

type Definition struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Kind        Kind              `json:"kind"`
	Description string            `json:"description,omitempty"`
	Endpoint    string            `json:"endpoint,omitempty"`
	Command     string            `json:"command,omitempty"`
	Headers     map[string]string `json:"headers,omitempty"`
	Config      map[string]string `json:"config,omitempty"`
	Status      Status            `json:"status"`
	LastError   string            `json:"lastError,omitempty"`
	CreatedAt   int64             `json:"createdAt"`
	UpdatedAt   int64             `json:"updatedAt"`
}

type Service struct {
	mu    sync.Mutex
	path  string
	items []Definition
}

func Open(dir string) (*Service, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	s := &Service{path: filepath.Join(dir, "connectors.json")}
	_ = s.load()
	return s, nil
}

func (s *Service) List() []Definition {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Definition, len(s.items))
	copy(out, s.items)
	return out
}

func (s *Service) Save(item Definition) (Definition, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UnixMilli()
	if item.ID == "" {
		item.ID = uuid.NewString()
		item.CreatedAt = now
	}
	if item.Status == "" {
		item.Status = StatusDisconnected
	}
	item.UpdatedAt = now
	found := false
	for i := range s.items {
		if s.items[i].ID == item.ID {
			if item.CreatedAt == 0 {
				item.CreatedAt = s.items[i].CreatedAt
			}
			s.items[i] = item
			found = true
			break
		}
	}
	if !found {
		s.items = append(s.items, item)
	}
	return item, s.saveLocked()
}

func (s *Service) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.items[:0]
	for _, item := range s.items {
		if item.ID == id {
			continue
		}
		out = append(out, item)
	}
	s.items = out
	return s.saveLocked()
}

func (s *Service) Test(id string) (Definition, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, item := range s.items {
		if item.ID != id {
			continue
		}
		item.UpdatedAt = time.Now().UnixMilli()
		switch item.Kind {
		case KindHTTP:
			if !strings.HasPrefix(item.Endpoint, "http://") && !strings.HasPrefix(item.Endpoint, "https://") {
				item.Status = StatusError
				item.LastError = "endpoint must be http(s)"
			} else {
				item.Status = StatusConnected
				item.LastError = ""
			}
		case KindCLI:
			if strings.TrimSpace(item.Command) == "" {
				item.Status = StatusError
				item.LastError = "command is required"
			} else {
				item.Status = StatusConnected
				item.LastError = ""
			}
		case KindDB:
			if strings.TrimSpace(item.Endpoint) == "" {
				item.Status = StatusError
				item.LastError = "database DSN/endpoint required"
			} else {
				item.Status = StatusConnected
				item.LastError = ""
			}
		default:
			item.Status = StatusError
			item.LastError = fmt.Sprintf("unknown connector kind %q", item.Kind)
		}
		s.items[i] = item
		_ = s.saveLocked()
		if item.Status == StatusError {
			return item, fmt.Errorf("%s", item.LastError)
		}
		return item, nil
	}
	return Definition{}, fmt.Errorf("connector not found")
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
