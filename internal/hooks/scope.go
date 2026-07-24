package hooks

// HookScope indicates which scope a hook event operates within.
type HookScope string

const (
	ThreadScope HookScope = "thread"
	TurnScope   HookScope = "turn"
)

// ScopeForEvent returns the scope for a given hook event.
func ScopeForEvent(event HookEventName) HookScope {
	switch event {
	case SessionStart, SessionEnd, SubagentStart:
		return ThreadScope
	default:
		return TurnScope
	}
}
