package store

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
)

func migrateState(state *State) {
	if state.SchemaVersion < 1 {
		for i := range state.Providers {
			state.Providers[i].BaseURL = strings.TrimRight(strings.TrimSpace(state.Providers[i].BaseURL), "/")
			if state.Providers[i].Protocol == "" {
				state.Providers[i].Protocol = "openai_chat"
			}
		}
		state.SchemaVersion = 1
	}
	if state.SchemaVersion < 2 {
		// Drop shipped placeholder OpenAI-compatible stubs (no key, stock gpt-4o list).
		kept := make([]Provider, 0, len(state.Providers))
		removed := map[string]bool{}
		for _, p := range state.Providers {
			if isStockPlaceholderProvider(p) {
				removed[p.ID] = true
				continue
			}
			kept = append(kept, p)
		}
		state.Providers = kept
		if removed[state.Settings.ActiveProviderID] {
			state.Settings.ActiveProviderID = ""
			state.Settings.ActiveModel = ""
			// prefer first remaining real provider if any
			if len(kept) > 0 {
				state.Settings.ActiveProviderID = kept[0].ID
				if kept[0].DefaultModel != "" {
					state.Settings.ActiveModel = kept[0].DefaultModel
				} else if len(kept[0].Models) > 0 {
					state.Settings.ActiveModel = kept[0].Models[0]
				}
			}
		}
		state.SchemaVersion = 2
	}
	// Remove stale mimo providers from older local states or packaged samples.
	if len(state.Providers) > 0 {
		kept := state.Providers[:0]
		removed := false
		for _, p := range state.Providers {
			name := strings.ToLower(strings.TrimSpace(p.Name))
			base := strings.ToLower(strings.TrimSpace(p.BaseURL))
			if name == "mimo" || strings.Contains(base, "xiaomimimo.com") {
				removed = true
				continue
			}
			kept = append(kept, p)
		}
		state.Providers = kept
		if removed {
			if !providerExists(state.Providers, state.Settings.ActiveProviderID) {
				state.Settings.ActiveProviderID = ""
				state.Settings.ActiveModel = ""
				if len(state.Providers) > 0 {
					state.Settings.ActiveProviderID = state.Providers[0].ID
					state.Settings.ActiveModel = chooseProviderModel(state.Providers[0], "")
				}
			}
			for i := range state.Sessions {
				if !providerExists(state.Providers, state.Sessions[i].ProviderID) {
					state.Sessions[i].ProviderID = state.Settings.ActiveProviderID
					if state.Sessions[i].Model == "auto" || state.Sessions[i].Model == "" {
						state.Sessions[i].Model = state.Settings.ActiveModel
					}
				}
			}
		}
	}
	for i := range state.Sessions {
		if state.Sessions[i].Model == "auto" {
			state.Sessions[i].Model = ""
		}
	}
}

func providerExists(providers []Provider, id string) bool {
	for _, p := range providers {
		if p.ID == id {
			return true
		}
	}
	return false
}

func chooseProviderModel(provider Provider, preferred string) string {
	seen := map[string]struct{}{}
	for _, m := range provider.Models {
		m = strings.TrimSpace(m)
		if m != "" {
			seen[m] = struct{}{}
		}
	}
	preferred = strings.TrimSpace(preferred)
	if preferred != "" {
		if _, ok := seen[preferred]; ok {
			return preferred
		}
	}
	def := strings.TrimSpace(provider.DefaultModel)
	if def != "" {
		if _, ok := seen[def]; ok {
			return def
		}
	}
	for m := range seen {
		return m
	}
	return ""
}

// isStockPlaceholderProvider matches the old defaultProviders() stub only.
func isStockPlaceholderProvider(p Provider) bool {
	name := strings.EqualFold(strings.TrimSpace(p.Name), "OpenAI Compatible")
	base := strings.Contains(strings.ToLower(p.BaseURL), "api.openai.com")
	noKey := strings.TrimSpace(p.APIKey) == "" && !p.HasAPIKey
	if !(name && base && noKey) {
		return false
	}
	// stock model set only
	if len(p.Models) == 0 {
		return true
	}
	stock := map[string]bool{"gpt-4o-mini": true, "gpt-4o": true, "o4-mini": true}
	for _, m := range p.Models {
		if !stock[strings.TrimSpace(m)] {
			return false
		}
	}
	return true
}

func ValidateState(state State) error {
	if state.SchemaVersion > CurrentSchemaVersion {
		return fmt.Errorf("state schema version %d is newer than supported version %d", state.SchemaVersion, CurrentSchemaVersion)
	}
	if err := ValidateSettings(state.Settings); err != nil {
		return err
	}
	if err := ValidatePreferences(state.Preferences); err != nil {
		return err
	}
	seenProviders := map[string]bool{}
	for _, provider := range state.Providers {
		if err := ValidateProvider(provider); err != nil {
			return err
		}
		if seenProviders[provider.ID] {
			return fmt.Errorf("duplicate provider id %q", provider.ID)
		}
		seenProviders[provider.ID] = true
	}
	return nil
}

func ValidateSettings(settings Settings) error {
	if !slices.Contains([]string{"system", "light", "dark"}, settings.Theme) {
		return fmt.Errorf("invalid theme %q", settings.Theme)
	}
	if !slices.Contains([]string{"workspace", "full"}, settings.DefaultPermissions) {
		return fmt.Errorf("invalid default permissions %q", settings.DefaultPermissions)
	}
	if !validShell(settings.Shell) {
		return fmt.Errorf("invalid shell %q", settings.Shell)
	}
	if !validShell(settings.TerminalShell) {
		return fmt.Errorf("invalid terminal shell %q", settings.TerminalShell)
	}
	if !slices.Contains([]string{"en", "zh-CN", "zh-TW", "ja", "ko"}, settings.Language) {
		return fmt.Errorf("invalid language %q", settings.Language)
	}
	if settings.MCPServerPort < 1 || settings.MCPServerPort > 65535 {
		return fmt.Errorf("invalid MCP server port %d", settings.MCPServerPort)
	}
	if !slices.Contains([]string{"editor", "current-window", "new-window", "system"}, settings.FileOpenDestination) {
		return fmt.Errorf("invalid file open destination %q", settings.FileOpenDestination)
	}
	if !slices.Contains([]string{"ask", "auto", "off"}, settings.FollowUpMode) {
		return fmt.Errorf("invalid follow-up mode %q", settings.FollowUpMode)
	}
	if !slices.Contains([]string{"ask", "auto", "full"}, settings.ApprovalPolicy) {
		return fmt.Errorf("invalid approval policy %q", settings.ApprovalPolicy)
	}
	if !slices.Contains([]string{"strict", "relaxed", "none"}, settings.Sandbox) {
		return fmt.Errorf("invalid sandbox %q", settings.Sandbox)
	}
	params := settings.RuntimeParams
	if params.MaxSteps < 0 || params.MaxSteps > 100 {
		return errors.New("max steps must be between 0 and 100")
	}
	if params.CompactThreshold < 0 || params.CompactThreshold > 1 {
		return errors.New("compact threshold must be between 0 and 1")
	}
	if params.Temperature < 0 || params.Temperature > 2 {
		return errors.New("temperature must be between 0 and 2")
	}
	if params.TopP < 0 || params.TopP > 1 {
		return errors.New("top-p must be between 0 and 1")
	}
	if params.MaxTokens < 0 {
		return errors.New("max tokens cannot be negative")
	}
	return nil
}

func ValidatePreferences(preferences Preferences) error {
	appearance := preferences.Appearance
	if !slices.Contains([]string{"system", "light", "dark"}, appearance.Theme) {
		return fmt.Errorf("invalid appearance theme %q", appearance.Theme)
	}
	if appearance.UIFontSize < 10 || appearance.UIFontSize > 32 {
		return errors.New("UI font size must be between 10 and 32")
	}
	if appearance.CodeFontSize < 8 || appearance.CodeFontSize > 32 {
		return errors.New("code font size must be between 8 and 32")
	}
	if preferences.Pets.Size < 25 || preferences.Pets.Size > 400 {
		return errors.New("pet size must be between 25 and 400")
	}
	if preferences.Worktrees.Retention < 1 || preferences.Worktrees.Retention > 1000 {
		return errors.New("worktree retention must be between 1 and 1000")
	}
	if !slices.Contains([]string{"embedded", "managed", "system"}, preferences.Browser.OpenTarget) {
		return fmt.Errorf("invalid browser target %q", preferences.Browser.OpenTarget)
	}
	if !slices.Contains([]string{"always", "ask", "never"}, preferences.Browser.Screenshots) {
		return fmt.Errorf("invalid screenshot policy %q", preferences.Browser.Screenshots)
	}
	return nil
}

func ValidateProvider(provider Provider) error {
	if strings.TrimSpace(provider.ID) == "" {
		return errors.New("provider id is required")
	}
	if strings.TrimSpace(provider.Name) == "" {
		return errors.New("provider name is required")
	}
	if !slices.Contains([]string{"openai_chat", "openai_responses", "anthropic", "ollama"}, provider.Protocol) {
		return fmt.Errorf("invalid provider protocol %q", provider.Protocol)
	}
	baseURL, err := url.Parse(provider.BaseURL)
	if err != nil || baseURL.Scheme == "" || baseURL.Host == "" || (baseURL.Scheme != "http" && baseURL.Scheme != "https") {
		return fmt.Errorf("invalid provider base URL %q", provider.BaseURL)
	}
	if len(provider.Models) == 0 && strings.TrimSpace(provider.DefaultModel) == "" {
		return errors.New("provider requires at least one model")
	}
	if provider.ContextWindow < 0 || provider.MaxOutput < 0 {
		return errors.New("provider token limits cannot be negative")
	}
	return nil
}

func ValidateMCPServer(entry MCPServerEntry) error {
	if strings.TrimSpace(entry.ID) == "" {
		return errors.New("MCP server id is required")
	}
	if strings.TrimSpace(entry.Name) == "" {
		return errors.New("MCP server name is required")
	}
	if !slices.Contains([]string{"local", "stdio", "sse", "http"}, entry.Transport) {
		return fmt.Errorf("invalid MCP transport %q", entry.Transport)
	}
	if entry.Transport == "stdio" && strings.TrimSpace(entry.Command) == "" {
		return errors.New("stdio MCP server requires a command")
	}
	if (entry.Transport == "sse" || entry.Transport == "http") && strings.TrimSpace(entry.ServerURL) == "" {
		return errors.New("remote MCP server requires a server URL")
	}
	if entry.TimeoutMs < 0 || entry.TimeoutMs > 300000 {
		return errors.New("MCP timeout must be between 0 and 300000 milliseconds")
	}
	for tool, policy := range entry.ToolPolicies {
		if strings.TrimSpace(tool) == "" || !slices.Contains([]string{"disabled", "ask", "auto"}, policy.Policy) {
			return fmt.Errorf("invalid MCP tool policy for %q", tool)
		}
	}
	return nil
}

func validShell(shell string) bool {
	return slices.Contains([]string{"powershell", "pwsh", "cmd", "bash", "sh", "zsh"}, shell)
}
