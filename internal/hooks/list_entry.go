package hooks

// HookListEntry represents a discovered hook configuration entry, with metadata and status.
type HookListEntry struct {
	Key                  string          `json:"key"`
	EventName            HookEventName   `json:"eventName"`
	HandlerType          HookHandlerType `json:"handlerType"`
	Matcher              *string         `json:"matcher,omitempty"`
	Command              string          `json:"command,omitempty"`
	TimeoutSec           int             `json:"timeoutSec"`
	StatusMessage        *string         `json:"statusMessage,omitempty"`
	AdditionalContextLimit *int          `json:"additionalContextLimit,omitempty"`
	SourcePath           string          `json:"sourcePath"`
	Source               HookSource      `json:"source"`
	PluginID             *string         `json:"pluginId,omitempty"`
	DisplayOrder         int             `json:"displayOrder"`
	Enabled              bool            `json:"enabled"`
	IsManaged            bool            `json:"isManaged"`
	CurrentHash          string          `json:"currentHash"`
	TrustStatus          HookTrustStatus `json:"trustStatus"`
}
