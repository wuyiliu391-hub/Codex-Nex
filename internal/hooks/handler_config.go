package hooks

// HookHandlerConfig represents the configuration for a single hook handler.
type HookHandlerConfig struct {
	// Event is the event name this handler responds to.
	Event HookEventName `json:"event"`
	// Matcher is an optional pattern to match tool names or other inputs.
	Matcher *string `json:"matcher,omitempty"`
	// Command is the shell command to execute.
	Command string `json:"command"`
	// CommandWindows is an optional Windows-specific override for the command.
	CommandWindows *string `json:"command_windows,omitempty"`
	// TimeoutSec is the maximum execution time in seconds (default: 600).
	TimeoutSec int `json:"timeout_sec,omitempty"`
	// Async indicates whether the hook should run asynchronously.
	Async bool `json:"async,omitempty"`
	// StatusMessage is an optional status message shown during execution.
	StatusMessage *string `json:"status_message,omitempty"`
	// AdditionalContextLimit is the token limit for additional context output (default: 20_000).
	AdditionalContextLimit *int `json:"additional_context_limit,omitempty"`
}
