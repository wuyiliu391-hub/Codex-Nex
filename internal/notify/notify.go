package notify

import (
	"fmt"
	"runtime"
	"sync"

	"Codex/internal/store"

	toast "git.sr.ht/~jackmordaunt/go-toast/v2"
)

type Service struct {
	mu    sync.Mutex
	Store *store.Store
	AppID string
	ready bool
}

func New(st *store.Store) *Service {
	return &Service{Store: st, AppID: "Codex"}
}

func (s *Service) ensureReady() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ready || runtime.GOOS != "windows" {
		return
	}
	// Best-effort app metadata registration for Action Center grouping.
	_ = toast.SetAppData(toast.AppData{AppID: s.AppID, GUID: "{A4F0E4F4-0E3A-4D5A-9C6B-7E2C1D0B9A8F}"})
	s.ready = true
}

func (s *Service) Push(title, body string) error {
	if title == "" {
		title = "Codex"
	}
	if s.Store != nil {
		_ = s.Store.AddNotification(title, body)
	}
	if runtime.GOOS != "windows" {
		return nil
	}
	s.ensureReady()
	n := toast.Notification{
		AppID: s.AppID,
		Title: title,
		Body:  body,
		Audio: toast.Default,
	}
	if err := n.Push(); err != nil {
		return fmt.Errorf("toast push: %w", err)
	}
	return nil
}

func (s *Service) Test() error {
	return s.Push("Codex", "Notifications are working.")
}
