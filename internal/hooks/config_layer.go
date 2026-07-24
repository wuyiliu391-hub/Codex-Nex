package hooks

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/BurntSushi/toml"
)

// ConfigLayerSource represents the source of a configuration layer.
type ConfigLayerSource string

const (
	ConfigLayerSystem              ConfigLayerSource = "system"
	ConfigLayerUser                ConfigLayerSource = "user"
	ConfigLayerProject             ConfigLayerSource = "project"
	ConfigLayerMdm                 ConfigLayerSource = "mdm"
	ConfigLayerEnterpriseManaged   ConfigLayerSource = "enterprise_managed"
	ConfigLayerSessionFlags        ConfigLayerSource = "session_flags"
)

// ConfigLayerEntry represents a single configuration layer.
type ConfigLayerEntry struct {
	Name       ConfigLayerSource `json:"name"`
	Config     map[string]interface{} `json:"config"`
	HooksConfigFolder *string   `json:"hooksConfigFolder,omitempty"`
}

// LoadHooksFromConfig loads hooks from a config TOML file.
func LoadHooksFromConfig(path string) (*HookEventConfig, error) {
	var config struct {
		Hooks *HookEventConfig `toml:"hooks"`
	}

	if _, err := toml.DecodeFile(path, &config); err != nil {
		return nil, fmt.Errorf("failed to decode hooks config %s: %w", path, err)
	}

	if config.Hooks == nil {
		return &HookEventConfig{}, nil
	}

	return config.Hooks, nil
}

// SaveHooksToConfig writes hooks to a config TOML file.
func SaveHooksToConfig(path string, hooks *HookEventConfig) error {
	type config struct {
		Hooks *HookEventConfig `toml:"hooks"`
	}

	cfg := config{Hooks: hooks}

	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("failed to create config file %s: %w", path, err)
	}
	defer f.Close()

	encoder := toml.NewEncoder(f)
	if err := encoder.Encode(cfg); err != nil {
		return fmt.Errorf("failed to encode hooks config: %w", err)
	}

	return nil
}

// DefaultHooksConfigPath returns the default path for hooks configuration.
func DefaultHooksConfigPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	return filepath.Join(home, ".codex", "hooks.toml")
}
