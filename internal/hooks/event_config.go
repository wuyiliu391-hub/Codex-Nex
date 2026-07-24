package hooks

// HookEventConfig represents a set of hook events for a particular source.
type HookEventConfig struct {
	PreToolUse   []MatcherGroup `json:"preToolUse,omitempty"`
	PostToolUse  []MatcherGroup `json:"postToolUse,omitempty"`
	SessionStart []MatcherGroup `json:"sessionStart,omitempty"`
	SessionEnd   []MatcherGroup `json:"sessionEnd,omitempty"`
	UserPromptSubmit []MatcherGroup `json:"userPromptSubmit,omitempty"`
	Stop         []MatcherGroup `json:"stop,omitempty"`
	SubagentStart []MatcherGroup `json:"subagentStart,omitempty"`
	SubagentStop []MatcherGroup `json:"subagentStop,omitempty"`
	PreCompact   []MatcherGroup `json:"preCompact,omitempty"`
	PostCompact  []MatcherGroup `json:"postCompact,omitempty"`
}
