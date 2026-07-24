package hooks

// MatcherGroup represents a group of hooks that share the same matcher pattern.
type MatcherGroup struct {
	Matcher *string              `json:"matcher,omitempty"`
	Hooks   []HookHandlerConfig  `json:"hooks"`
}
