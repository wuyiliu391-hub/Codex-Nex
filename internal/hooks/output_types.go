package hooks

// UniversalOutput represents the universal output fields returned by hook commands.
type UniversalOutput struct {
	ContinueProcessing bool   `json:"continue"`
	StopReason         string `json:"stopReason,omitempty"`
	SuppressOutput     bool   `json:"suppressOutput,omitempty"`
	SystemMessage      string `json:"systemMessage,omitempty"`
}

// PreToolUseSpecificOutput contains PreToolUse-specific fields.
type PreToolUseSpecificOutput struct {
	HookEventName     string                    `json:"hookEventName"`
	PermissionDecision *string                   `json:"permissionDecision,omitempty"` // allow, deny, ask
	PermissionDecisionReason *string           `json:"permissionDecisionReason,omitempty"`
	AdditionalContext  string                    `json:"additionalContext,omitempty"`
	UpdatedInput       *string                   `json:"updatedInput,omitempty"`
}

// PostToolUseSpecificOutput contains PostToolUse-specific fields.
type PostToolUseSpecificOutput struct {
	HookEventName     string `json:"hookEventName"`
	AdditionalContext string `json:"additionalContext,omitempty"`
}

// SessionStartSpecificOutput contains SessionStart-specific fields.
type SessionStartSpecificOutput struct {
	HookEventName     string `json:"hookEventName"`
	AdditionalContext string `json:"additionalContext,omitempty"`
}

// StopSpecificOutput contains Stop-specific fields.
type StopSpecificOutput struct {
	HookEventName string `json:"hookEventName"`
}
