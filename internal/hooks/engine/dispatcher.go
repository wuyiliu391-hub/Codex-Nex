package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// DiscoveryResult contains the results of hook discovery.
type DiscoveryResult struct {
	Handlers    []*ConfiguredHandler
	HookEntries []HookListEntry
	Warnings    []string
}

// HookListEntry represents a discovered hook configuration entry with metadata.
type HookListEntry struct {
	Key                  string `json:"key"`
	EventName            string `json:"eventName"`
	Command              string `json:"command,omitempty"`
	TimeoutSec           int    `json:"timeoutSec"`
	SourcePath           string `json:"sourcePath"`
	DisplayOrder         int    `json:"displayOrder"`
	Enabled              bool   `json:"enabled"`
	IsManaged            bool   `json:"isManaged"`
}

// Dispatcher dispatches hook events to configured handlers.
type Dispatcher struct {
	runner *CommandRunner
	mu     sync.RWMutex
}

// NewDispatcher creates a new hook dispatcher.
func NewDispatcher() *Dispatcher {
	return &Dispatcher{
		runner: &CommandRunner{},
	}
}

// Dispatch runs all matching handlers for the given event and returns their results.
func (d *Dispatcher) Dispatch(
	ctx context.Context,
	handlers []*ConfiguredHandler,
	eventName string,
	input string,
	cwd string,
	turnID string,
) ([]*HookResult, error) {
	if len(handlers) == 0 {
		return nil, nil
	}

	// Filter handlers by event name and matcher
	selected := selectHandlers(handlers, eventName, input)

	if len(selected) == 0 {
		return nil, nil
	}

	var wg sync.WaitGroup
	results := make([]*HookResult, len(selected))
	errors := make([]error, len(selected))

	for i, handler := range selected {
		wg.Add(1)
		go func(idx int, h *ConfiguredHandler) {
			defer wg.Done()

			result, err := d.runHandler(ctx, h, input, cwd, turnID)
			results[idx] = result
			errors[idx] = err
		}(i, handler)
	}

	wg.Wait()

	// Sort results by display order
	sort.Slice(results, func(i, j int) bool {
		return results[i].DisplayOrder < results[j].DisplayOrder
	})

	// Collect errors
	var firstErr error
	for _, err := range errors {
		if err != nil && firstErr == nil {
			firstErr = err
		}
	}

	return results, firstErr
}

// selectHandlers filters handlers by event name and matcher.
func selectHandlers(handlers []*ConfiguredHandler, eventName string, input string) []*ConfiguredHandler {
	var selected []*ConfiguredHandler

	for _, handler := range handlers {
		if handler.EventName != eventName {
			continue
		}

		// UserPromptSubmit and Stop ignore matchers
		if eventName == "UserPromptSubmit" || eventName == "Stop" {
			selected = append(selected, handler)
			continue
		}

		// Check matcher against input
		if !matcherMatches(handler.Matcher, input) {
			continue
		}

		selected = append(selected, handler)
	}

	return selected
}

// matcherMatches evaluates whether a matcher pattern matches the given input.
func matcherMatches(matcher *string, input string) bool {
	if matcher == nil || *matcher == "" || *matcher == "*" {
		return true
	}

	return simpleMatch(*matcher, input)
}

// simpleMatch is a simplified regex/pattern matcher.
func simpleMatch(pattern, input string) bool {
	if pattern == "*" || pattern == "" {
		return true
	}

	// Exact match
	if pattern == input {
		return true
	}

	// Pipe-separated alternatives
	parts := splitByPipe(pattern)
	for _, part := range parts {
		if part == input {
			return true
		}
	}

	return false
}

// splitByPipe splits a string by pipe character.
func splitByPipe(s string) []string {
	var parts []string
	current := ""
	for _, c := range s {
		if c == '|' {
			parts = append(parts, current)
			current = ""
		} else {
			current += string(c)
		}
	}
	if current != "" {
		parts = append(parts, current)
	}
	return parts
}

// HookResult represents the outcome of executing a single hook handler.
type HookResult struct {
	HookID      string
	EventName   string
	SourcePath  string
	DisplayOrder int
	Status      string
	StartedAt   int64
	CompletedAt int64
	DurationMs  int64
	Stdout      string
	Stderr      string
	ExitCode    int
	Error       error
	RunID       string
}

// runHandler executes a single hook handler and returns the result.
func (d *Dispatcher) runHandler(
	ctx context.Context,
	handler *ConfiguredHandler,
	input string,
	cwd string,
	turnID string,
) (*HookResult, error) {
	started := TimeNowMillis()

	runID := fmt.Sprintf("hook:%s:%d", handler.EventName, handler.DisplayOrder)
	if turnID != "" {
		runID = fmt.Sprintf("%s:%s", runID, turnID)
	}

	result := &HookResult{
		HookID:       runID,
		EventName:    handler.EventName,
		SourcePath:   handler.SourcePath,
		DisplayOrder: handler.DisplayOrder,
		Status:       "running",
		StartedAt:    started,
	}

	// Prepare input JSON
	inputJSON := serializeInput(handler.EventName, input, turnID)

	// Run the command with timeout
	cmdCtx, cancel := context.WithTimeout(ctx, time.Duration(handler.TimeoutSec)*time.Second)
	defer cancel()

	runResult, err := d.runner.RunCommand(cmdCtx, handler, inputJSON, cwd)

	completed := TimeNowMillis()
	result.CompletedAt = completed
	result.DurationMs = completed - started

	if err != nil {
		result.Status = "failed"
		result.Error = fmt.Errorf("hook %s failed: %w", handler.EventName, err)
		result.Stdout = runResult.Stdout
		result.Stderr = runResult.Stderr
		result.ExitCode = runResult.ExitCode
		return result, err
	}

	result.Status = "completed"
	result.Stdout = runResult.Stdout
	result.Stderr = runResult.Stderr
	result.ExitCode = runResult.ExitCode

	if runResult.ExitCode != 0 {
		result.Status = "failed"
		result.Error = fmt.Errorf("hook %s exited with code %d", handler.EventName, runResult.ExitCode)
		return result, result.Error
	}

	return result, nil
}

// serializeInput converts the event data into JSON input for the hook command.
func serializeInput(event string, data string, turnID string) string {
	type HookInput struct {
		HookEventName string `json:"hook_event_name"`
		Input         string `json:"input"`
		TurnID        string `json:"turn_id,omitempty"`
	}

	input := HookInput{
		HookEventName: event,
		Input:         data,
		TurnID:        turnID,
	}

	jsonData, err := json.Marshal(input)
	if err != nil {
		return "{}"
	}

	return string(jsonData)
}

// TimeNowMillis returns current time in milliseconds.
func TimeNowMillis() int64 {
	return time.Now().UnixMilli()
}

// DiscoverHandlers finds and validates all configured hooks from the given sources.
func DiscoverHandlers(configPaths []string, bypassHookTrust bool) *DiscoveryResult {
	result := &DiscoveryResult{
		Handlers: make([]*ConfiguredHandler, 0),
		Warnings: make([]string, 0),
	}

	visitedFolders := make(map[string]bool)

	for _, configPath := range configPaths {
		absPath, err := filepath.Abs(configPath)
		if err != nil {
			result.Warnings = append(result.Warnings, fmt.Sprintf("failed to resolve path %s: %v", configPath, err))
			continue
		}

		fileInfo, err := os.Stat(absPath)
		if err != nil {
			result.Warnings = append(result.Warnings, fmt.Sprintf("config path not found: %s", absPath))
			continue
		}

		if !fileInfo.IsDir() {
			discoverFromFile(absPath, result, 0, bypassHookTrust)
			continue
		}

		hooksJSON := filepath.Join(absPath, "hooks.json")
		if visitedFolders[absPath] || fileInfo.Name() == "" {
			continue
		}
		visitedFolders[absPath] = true

		if _, err := os.Stat(hooksJSON); err == nil {
			discoverFromFile(hooksJSON, result, 0, bypassHookTrust)
		} else {
			discoverFromDirectory(absPath, result, 0, bypassHookTrust)
		}
	}

	return result
}

// discoverFromFile loads hooks from a single configuration file.
func discoverFromFile(path string, result *DiscoveryResult, displayOrder int, bypassHookTrust bool) {
	file, err := LoadHooksFile(path)
	if err != nil {
		result.Warnings = append(result.Warnings, err.Error())
		return
	}

	source := "user"
	if isSystemPath(path) {
		source = "system"
	}

	appendHookEvents(file.Hooks, source, path, false, result, &displayOrder, bypassHookTrust)
}

// discoverFromDirectory loads hooks from individual event files in a directory.
func discoverFromDirectory(dir string, result *DiscoveryResult, displayOrder int, bypassHookTrust bool) {
	files, err := os.ReadDir(dir)
	if err != nil {
		result.Warnings = append(result.Warnings, fmt.Sprintf("failed to read directory %s: %v", dir, err))
		return
	}

	for _, f := range files {
		if f.IsDir() {
			continue
		}

		ext := strings.ToLower(filepath.Ext(f.Name()))
		if ext != ".json" {
			continue
		}

		path := filepath.Join(dir, f.Name())
		file, err := LoadHooksFile(path)
		if err != nil {
			result.Warnings = append(result.Warnings, fmt.Sprintf("failed to load %s: %v", path, err))
			continue
		}

		source := "project"
		appendHookEvents(file.Hooks, source, path, false, result, &displayOrder, bypassHookTrust)
	}
}

// isSystemPath checks if a path is in a system-level location.
func isSystemPath(path string) bool {
	return strings.Contains(path, "/etc/") || strings.Contains(path, "\\ProgramData\\")
}

// appendHookEvents processes all hook events and appends them to the result.
func appendHookEvents(
	events *HookEventConfig,
	source string,
	sourcePath string,
	isManaged bool,
	result *DiscoveryResult,
	displayOrder *int,
	bypassHookTrust bool,
) {
	processMatcherGroups(events.PreToolUse, "PreToolUse", source, sourcePath, isManaged, bypassHookTrust, result, displayOrder)
	processMatcherGroups(events.PostToolUse, "PostToolUse", source, sourcePath, isManaged, bypassHookTrust, result, displayOrder)
	processMatcherGroups(events.SessionStart, "SessionStart", source, sourcePath, isManaged, bypassHookTrust, result, displayOrder)
	processMatcherGroups(events.SessionEnd, "SessionEnd", source, sourcePath, isManaged, bypassHookTrust, result, displayOrder)
	processMatcherGroups(events.UserPromptSubmit, "UserPromptSubmit", source, sourcePath, isManaged, bypassHookTrust, result, displayOrder)
	processMatcherGroups(events.Stop, "Stop", source, sourcePath, isManaged, bypassHookTrust, result, displayOrder)
	processMatcherGroups(events.SubagentStart, "SubagentStart", source, sourcePath, isManaged, bypassHookTrust, result, displayOrder)
	processMatcherGroups(events.SubagentStop, "SubagentStop", source, sourcePath, isManaged, bypassHookTrust, result, displayOrder)
	processMatcherGroups(events.PreCompact, "PreCompact", source, sourcePath, isManaged, bypassHookTrust, result, displayOrder)
	processMatcherGroups(events.PostCompact, "PostCompact", source, sourcePath, isManaged, bypassHookTrust, result, displayOrder)
}

// processMatcherGroups processes a list of matcher groups for a specific event.
func processMatcherGroups(
	groups []MatcherGroup,
	eventName string,
	source string,
	sourcePath string,
	isManaged bool,
	bypassHookTrust bool,
	result *DiscoveryResult,
	displayOrder *int,
) {
	for groupIndex, group := range groups {
		matcher := normalizeMatcher(eventName, group.Matcher)

		if matcher != nil && !validateMatcherPattern(*matcher) {
			result.Warnings = append(result.Warnings, fmt.Sprintf(
				"invalid matcher %q in %s", *matcher, sourcePath,
			))
			continue
		}

		for handlerIndex, hook := range group.Hooks {
			command := resolveCommand(hook.Command, hook.CommandWindows)

			if strings.TrimSpace(command) == "" {
				result.Warnings = append(result.Warnings, fmt.Sprintf(
					"skipping empty hook command in %s", sourcePath,
				))
				continue
			}

			timeoutSec := NormalizeTimeout(eventName, hook.TimeoutSec, sourcePath)

			entry := HookListEntry{
				Key:          fmt.Sprintf("%s:%s:%d:%d", sourcePath, eventName, groupIndex, handlerIndex),
				EventName:    eventName,
				Command:      command,
				TimeoutSec:   timeoutSec,
				SourcePath:   sourcePath,
				DisplayOrder: *displayOrder,
				Enabled:      shouldEnableHook(isManaged, bypassHookTrust),
				IsManaged:    isManaged,
			}

			result.HookEntries = append(result.HookEntries, entry)

			if entry.Enabled {
				handler := &ConfiguredHandler{
					EventName:    eventName,
					Matcher:      matcher,
					Command:      command,
					TimeoutSec:   timeoutSec,
					SourcePath:   sourcePath,
					DisplayOrder: *displayOrder,
				}

				result.Handlers = append(result.Handlers, handler)
			}

			*displayOrder++
		}
	}
}

// MatcherGroup represents a group of hooks that share the same matcher pattern.
type MatcherGroup struct {
	Matcher *string        `json:"matcher,omitempty"`
	Hooks   []HookHandlerConfig `json:"hooks"`
}

// HookHandlerConfig represents the configuration for a single hook handler.
type HookHandlerConfig struct {
	Command              string  `json:"command"`
	CommandWindows       *string `json:"command_windows,omitempty"`
	TimeoutSec           int     `json:"timeout_sec,omitempty"`
	Async                bool    `json:"async,omitempty"`
}

// HookEventConfig represents a set of hook events for a particular source.
type HookEventConfig struct {
	PreToolUse       []MatcherGroup `json:"preToolUse,omitempty"`
	PostToolUse      []MatcherGroup `json:"postToolUse,omitempty"`
	SessionStart     []MatcherGroup `json:"sessionStart,omitempty"`
	SessionEnd       []MatcherGroup `json:"sessionEnd,omitempty"`
	UserPromptSubmit []MatcherGroup `json:"userPromptSubmit,omitempty"`
	Stop             []MatcherGroup `json:"stop,omitempty"`
	SubagentStart    []MatcherGroup `json:"subagentStart,omitempty"`
	SubagentStop     []MatcherGroup `json:"subagentStop,omitempty"`
	PreCompact       []MatcherGroup `json:"preCompact,omitempty"`
	PostCompact      []MatcherGroup `json:"postCompact,omitempty"`
}

// LoadHooksFile loads and parses a hooks.json configuration file.
func LoadHooksFile(path string) (*struct { Hooks *HookEventConfig }, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read hooks config %s: %w", path, err)
	}

	var file struct {
		Hooks *HookEventConfig `json:"hooks"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("failed to parse hooks config %s: %w", path, err)
	}

	return &file, nil
}

// normalizeMatcher applies event-specific normalization to a matcher pattern.
func normalizeMatcher(event string, matcher *string) *string {
	if matcher == nil {
		return nil
	}

	switch event {
	case "UserPromptSubmit", "Stop":
		return nil
	default:
		return matcher
	}
}

// validateMatcherPattern checks if a matcher pattern is valid.
func validateMatcherPattern(pattern string) bool {
	if pattern == "" || pattern == "*" {
		return true
	}
	return true
}

// resolveCommand selects the appropriate command for the current platform.
func resolveCommand(command, commandWindows *string) string {
	if commandWindows != nil {
		return *commandWindows
	}
	return command
}

// shouldEnableHook determines if a hook should be enabled.
func shouldEnableHook(isManaged bool, bypassTrust bool) bool {
	return isManaged || bypassTrust
}

// NormalizeTimeout normalizes the hook timeout.
func NormalizeTimeout(event string, timeout int, sourcePath string) int {
	if event == "SessionEnd" {
		if timeout > 3 {
			return 3
		}
		return timeout
	}
	if timeout <= 0 {
		return 600
	}
	return timeout
}
