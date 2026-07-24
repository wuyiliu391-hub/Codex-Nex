package hooks

import (
	"context"

	"Codex/internal/hooks/engine"
)

// HookRegistry manages hook discovery, validation, and execution.
type HookRegistry struct {
	configPaths []string
}

// NewHookRegistry creates a new hook registry with the given configuration paths.
func NewHookRegistry(configPaths []string) *HookRegistry {
	return &HookRegistry{
		configPaths: configPaths,
	}
}

// Handlers returns all configured handlers for the given event name by discovering them on demand.
func (r *HookRegistry) Handlers(event HookEventName) []*ConfiguredHandler {
	discovery := engine.DiscoverHandlers(r.configPaths, false)
	var handlers []*ConfiguredHandler
	for _, h := range discovery.Handlers {
		if h.EventName == event {
			handlers = append(handlers, h)
		}
	}
	return handlers
}

// Dispatch executes all matching handlers for the given event and returns results.
func (r *HookRegistry) Dispatch(
	ctx context.Context,
	event HookEventName,
	input string,
	cwd string,
	turnID string,
) ([]*engine.HookResult, error) {
	handlers := r.Handlers(event)
	if len(handlers) == 0 {
		return nil, nil
	}

	dispatcher := engine.NewDispatcher()
	return dispatcher.Dispatch(ctx, handlers, event, input, cwd, turnID)
}

// Entries returns all discovered hook entries with their status.
func (r *HookRegistry) Entries() []HookListEntry {
	discovery := engine.DiscoverHandlers(r.configPaths, false)
	return discovery.HookEntries
}

// Warnings returns any warnings from hook discovery.
func (r *HookRegistry) Warnings() []string {
	discovery := engine.DiscoverHandlers(r.configPaths, false)
	return discovery.Warnings
}

// Reload reloads hooks from the configured paths.
func (r *HookRegistry) Reload() error {
	// For now, simply re-discover
	_ = engine.DiscoverHandlers(r.configPaths, false)
	return nil
}
