package hooks

import (
	"fmt"
	"time"
)

// TimeNowMillis returns the current time in milliseconds since Unix epoch.
func TimeNowMillis() int64 {
	return time.Now().UnixMilli()
}

// FormatError formats an error with context about hook execution.
func FormatError(event HookEventName, msg string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%s hook: %s: %w", event, msg, err)
}
