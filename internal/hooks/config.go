package hooks

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// HooksFile represents the top-level configuration file for hooks.
type HooksFile struct {
	Hooks HookEventConfig `json:"hooks"`
}

// LoadHooksFile loads and parses a hooks.json configuration file.
func LoadHooksFile(path string) (*HooksFile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read hooks config %s: %w", path, err)
	}

	var file HooksFile
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("failed to parse hooks config %s: %w", path, err)
	}

	return &file, nil
}

// SaveHooksFile writes the hooks configuration to a JSON file.
func SaveHooksFile(path string, file *HooksFile) error {
	data, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal hooks config: %w", err)
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("failed to create directory %s: %w", dir, err)
	}

	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("failed to write hooks config %s: %w", path, err)
	}

	return nil
}

// DefaultTimeoutSec returns the default timeout in seconds for command hooks.
func DefaultTimeoutSec() int {
	return 600 // 10 minutes
}

// SessionEndMaxTimeoutSec is the maximum allowed timeout for session end hooks.
const SessionEndMaxTimeoutSec = 3

// NormalizeTimeout normalizes the hook timeout, applying limits for session end hooks.
func NormalizeTimeout(event HookEventName, timeout int, sourcePath string) int {
	if event == SessionEnd {
		if timeout > SessionEndMaxTimeoutSec {
			return SessionEndMaxTimeoutSec
		}
		return timeout
	}
	if timeout <= 0 {
		return DefaultTimeoutSec()
	}
	return timeout
}
