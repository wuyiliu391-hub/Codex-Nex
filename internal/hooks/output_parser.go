package hooks

import (
	"encoding/json"
	"fmt"
	"strings"
)

// ParseOutput parses the output of a hook command based on the event type.
func ParseOutput(event HookEventName, stdout string) (*HookOutput, error) {
	if strings.TrimSpace(stdout) == "" {
		return &HookOutput{
			Universal: UniversalOutput{},
		}, nil
	}

	var wire map[string]interface{}
	if err := json.Unmarshal([]byte(stdout), &wire); err != nil {
		return nil, fmt.Errorf("failed to parse hook output as JSON: %w", err)
	}

	output := &HookOutput{}

	// Parse universal fields
	if universalWire, ok := wire["universal"].(map[string]interface{}); ok {
		output.Universal = parseUniversalOutput(universalWire)
	}

	// Parse event-specific output
	switch event {
	case PreToolUse:
		output.PreToolUse = parsePreToolUseSpecific(wire)
	case PostToolUse:
		output.PostToolUse = parsePostToolUseSpecific(wire)
	case SessionStart:
		output.SessionStart = parseSessionStartSpecific(wire)
	case Stop:
		output.Stop = parseStopSpecific(wire)
	}

	return output, nil
}

// HookOutput contains parsed output from a hook command.
type HookOutput struct {
	Universal   UniversalOutput              `json:"universal"`
	PreToolUse  *PreToolUseSpecificOutput    `json:"preToolUse,omitempty"`
	PostToolUse *PostToolUseSpecificOutput   `json:"postToolUse,omitempty"`
	SessionStart *SessionStartSpecificOutput `json:"sessionStart,omitempty"`
	Stop        *StopSpecificOutput          `json:"stop,omitempty"`
}

func parseUniversalOutput(wire map[string]interface{}) UniversalOutput {
	output := UniversalOutput{}

	if continueVal, ok := wire["continue"].(bool); ok {
		output.ContinueProcessing = continueVal
	}
	if stopReason, ok := wire["stopReason"].(string); ok {
		output.StopReason = stopReason
	}
	if suppressOutput, ok := wire["suppressOutput"].(bool); ok {
		output.SuppressOutput = suppressOutput
	}
	if systemMessage, ok := wire["systemMessage"].(string); ok {
		output.SystemMessage = systemMessage
	}

	return output
}

func parsePreToolUseSpecific(wire map[string]interface{}) *PreToolUseSpecificOutput {
	hookSpecific, ok := wire["hookSpecificOutput"].(map[string]interface{})
	if !ok {
		return nil
	}

	output := &PreToolUseSpecificOutput{}

	if eventName, ok := hookSpecific["hookEventName"].(string); ok {
		output.HookEventName = eventName
	}
	if permDecision, ok := hookSpecific["permissionDecision"].(string); ok {
		output.PermissionDecision = &permDecision
	}
	if reason, ok := hookSpecific["permissionDecisionReason"].(string); ok {
		output.PermissionDecisionReason = &reason
	}
	if ctx, ok := hookSpecific["additionalContext"].(string); ok {
		output.AdditionalContext = ctx
	}
	if updatedInput, ok := hookSpecific["updatedInput"].(string); ok {
		output.UpdatedInput = &updatedInput
	}

	return output
}

func parsePostToolUseSpecific(wire map[string]interface{}) *PostToolUseSpecificOutput {
	hookSpecific, ok := wire["hookSpecificOutput"].(map[string]interface{})
	if !ok {
		return nil
	}

	output := &PostToolUseSpecificOutput{}

	if eventName, ok := hookSpecific["hookEventName"].(string); ok {
		output.HookEventName = eventName
	}
	if ctx, ok := hookSpecific["additionalContext"].(string); ok {
		output.AdditionalContext = ctx
	}

	return output
}

func parseSessionStartSpecific(wire map[string]interface{}) *SessionStartSpecificOutput {
	hookSpecific, ok := wire["hookSpecificOutput"].(map[string]interface{})
	if !ok {
		return nil
	}

	output := &SessionStartSpecificOutput{}

	if eventName, ok := hookSpecific["hookEventName"].(string); ok {
		output.HookEventName = eventName
	}
	if ctx, ok := hookSpecific["additionalContext"].(string); ok {
		output.AdditionalContext = ctx
	}

	return output
}

func parseStopSpecific(wire map[string]interface{}) *StopSpecificOutput {
	hookSpecific, ok := wire["hookSpecificOutput"].(map[string]interface{})
	if !ok {
		return nil
	}

	output := &StopSpecificOutput{}

	if eventName, ok := hookSpecific["hookEventName"].(string); ok {
		output.HookEventName = eventName
	}

	return output
}
