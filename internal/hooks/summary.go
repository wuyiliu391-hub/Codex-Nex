package hooks

import (
	"fmt"
)

// HookSummary provides information about a hook run for observability.
type HookSummary struct {
	HookID        string          `json:"hookId"`
	EventName     HookEventName   `json:"eventName"`
	HandlerType   HookHandlerType `json:"handlerType"`
	ExecutionMode string          `json:"executionMode"` // "sync", "async"
	Scope         HookScope       `json:"scope"`
	SourcePath    string          `json:"sourcePath"`
	Source        HookSource      `json:"source"`
	DisplayOrder  int             `json:"displayOrder"`
	Status        string          `json:"status"` // "running", "completed", "failed", "timeout"
	StatusMessage string          `json:"statusMessage,omitempty"`
	StartedAt     int64           `json:"startedAt"`
	CompletedAt   *int64          `json:"completedAt,omitempty"`
	DurationMs    *int64          `json:"durationMs,omitempty"`
}

// FormatHookSummary formats a hook summary for display.
func FormatHookSummary(s *HookSummary) string {
	status := s.Status
	if s.CompletedAt != nil && s.StartedAt > 0 {
		duration := *s.CompletedAt - s.StartedAt
		status = fmt.Sprintf("%s (%dms)", status, duration)
	}

	return fmt.Sprintf("[%s] %s: %s @ %s", status, s.EventName, s.HandlerType, s.SourcePath)
}
