package scheduler

import (
	"context"
	"fmt"
	"sync"
	"time"

	"Codex/internal/store"

	"github.com/robfig/cron/v3"
)

type Runner interface {
	RunScheduled(ctx context.Context, task store.ScheduledTask) error
}

type Service struct {
	mu     sync.Mutex
	store  *store.Store
	runner Runner
	cron   *cron.Cron
	ids    map[string]cron.EntryID
	notify func(title, body string)
}

func New(st *store.Store, runner Runner, notify func(title, body string)) *Service {
	return &Service{
		store:  st,
		runner: runner,
		cron:   cron.New(),
		ids:    map[string]cron.EntryID{},
		notify: notify,
	}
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

func (s *Service) Reconcile() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reconcileLocked()
}

func (s *Service) reconcileLocked() {
	for id, entryID := range s.ids {
		s.cron.Remove(entryID)
		delete(s.ids, id)
	}
	for _, task := range s.store.ScheduledTasks() {
		if task.Status == "disabled" || task.Cron == "" {
			continue
		}
		taskCopy := task
		entryID, err := s.cron.AddFunc(task.Cron, func() {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
			defer cancel()
			err := s.runner.RunScheduled(ctx, taskCopy)
			if s.notify != nil && s.store.Settings().NotifyScheduled {
				if err != nil {
					s.notify("Scheduled run failed", taskCopy.Title+": "+err.Error())
				} else {
					s.notify("Scheduled run completed", taskCopy.Title)
				}
			}
		})
		if err == nil {
			s.ids[task.ID] = entryID
		}
	}
}

func (s *Service) RunNow(id string) error {
	for _, task := range s.store.ScheduledTasks() {
		if task.ID != id {
			continue
		}
		if s.runner == nil {
			return fmt.Errorf("scheduler runner unavailable")
		}
		return s.runner.RunScheduled(context.Background(), task)
	}
	return fmt.Errorf("scheduled task not found")
}
