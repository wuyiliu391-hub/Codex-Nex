package hooks

import "fmt"

// HookEventName represents the type of hook event that triggers hook execution.
type HookEventName string

const (
	PreToolUse          HookEventName = "PreToolUse"
	PermissionRequest   HookEventName = "PermissionRequest"
	PostToolUse         HookEventName = "PostToolUse"
	SessionStart        HookEventName = "SessionStart"
	SessionEnd          HookEventName = "SessionEnd"
	UserPromptSubmit    HookEventName = "UserPromptSubmit"
	Stop                HookEventName = "Stop"
	SubagentStart       HookEventName = "SubagentStart"
	SubagentStop        HookEventName = "SubagentStop"
	PreCompact          HookEventName = "PreCompact"
	PostCompact         HookEventName = "PostCompact"
)

// AllHookEventNames returns all supported hook event names.
func AllHookEventNames() []HookEventName {
	return []HookEventName{
		PreToolUse,
		PermissionRequest,
		PostToolUse,
		SessionStart,
		SessionEnd,
		UserPromptSubmit,
		Stop,
		SubagentStart,
		SubagentStop,
		PreCompact,
		PostCompact,
	}
}

// Label returns a human-readable label for the event name.
func (e HookEventName) Label() string {
	return string(e)
}

// String returns the string representation of the event name.
func (e HookEventName) String() string {
	return string(e)
}

// IsValid checks whether this event name is recognized.
func (e HookEventName) IsValid() bool {
	for _, v := range AllHookEventNames() {
		if v == e {
			return true
		}
	}
	return false
}

// FormatError formats an error message for invalid hook event names.
func FormatInvalidEventName(name string) error {
	return fmt.Errorf("invalid hook event name %q: must be one of %v", name, AllHookEventNames())
}
