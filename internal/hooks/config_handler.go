package hooks

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
)

// ConfiguredHandler is a fully resolved hook handler ready for execution.
type ConfiguredHandler struct {
	EventName                  HookEventName   `json:"eventName"`
	Matcher                    *string         `json:"matcher,omitempty"`
	Command                    string          `json:"command"`
	CommandWindows             *string         `json:"commandWindows,omitempty"`
	TimeoutSec                 int             `json:"timeoutSec"`
	StatusMessage              *string         `json:"statusMessage,omitempty"`
	AdditionalContextLimit     *int            `json:"additionalContextLimit,omitempty"`
	SourcePath                 string          `json:"sourcePath"`
	Source                     HookSource      `json:"source"`
	DisplayOrder               int             `json:"displayOrder"`
	Env                        map[string]string `json:"env,omitempty"`
	PluginID                   *string         `json:"pluginId,omitempty"`
}

// RunID returns a stable run ID for this handler based on its display order and event.
func (h *ConfiguredHandler) RunID() string {
	return fmt.Sprintf("hook:%s:%d", h.EventName, h.DisplayOrder)
}

// ComputeHash generates a hash for the normalized hook identity.
func ComputeHookHash(event HookEventName, matcher *string, command string) string {
	type NormalizedIdentity struct {
		EventName string  `json:"event_name"`
		Matcher   *string `json:"matcher,omitempty"`
		Command   string  `json:"command"`
	}

	identity := NormalizedIdentity{
		EventName: string(event),
		Matcher:   matcher,
		Command:   command,
	}

	data, err := json.Marshal(identity)
	if err != nil {
		return ""
	}

	hash := sha256.Sum256(data)
	return fmt.Sprintf("%x", hash[:16])
}
