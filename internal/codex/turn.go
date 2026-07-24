package codex

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

// Turn runs a single autonomous agent turn. It handles streaming model responses,
// parallel tool execution, approval gating, and result round-tripping. It mirrors
// the codex-rust thread/turn model: one user submission may result in multiple
// model->tool->model iterations before completion.
type Turn struct {
	ID        string
	SessionID string
	config    TurnConfig
	client    ModelClient
	messages  []Message
}

// NewTurn creates a turn engine for the given config. The messages slice should
// already contain the conversation history plus the latest user message.
func NewTurn(sessionID string, cfg TurnConfig, history []Message) *Turn {
	return &Turn{
		ID:        uuid.NewString(),
		SessionID: sessionID,
		config:    cfg,
		client:    NewClient(normalizeBaseURL(cfg.BaseURL, cfg.Protocol), cfg.APIKey, withDefaultProtocol(cfg.Protocol)),
		messages:  append([]Message(nil), history...),
	}
}

// Run executes the turn. It blocks until the turn completes, is cancelled, or
// hits the tool-step limit. Events are delivered via cfg.OnEvent.
func (t *Turn) Run(ctx context.Context) error {
	t.emit(newEvent("phase").withPhase("preparing"))

	for step := 0; step < t.config.maxToolSteps(); step++ {
		select {
		case <-ctx.Done():
			return ErrTurnCancelled
		default:
		}

		// Build the prompt with the current message list.
		msgs := t.buildMessages()
		stepCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)

		t.emit(newEvent("phase").withPhase("thinking"))
		streamResult := make(chan streamResult, 1)
		go t.streamModel(stepCtx, msgs, streamResult)
		res := <-streamResult
		cancel()
		if res.err != nil {
			t.emit(newEvent("error").withError(res.err.Error()))
			return res.err
		}

		// Append the assistant message to history.
		t.messages = append(t.messages, *res.message)

		if len(res.message.ToolCalls) == 0 {
			t.emit(newEvent("done").withText(res.message.Content))
			return nil
		}

		// Parallel tool execution with approval gate.
		t.emit(newEvent("phase").withPhase("executing_tool"))
		results, err := t.executeToolCalls(ctx, res.message.ToolCalls)
		if err != nil {
			t.emit(newEvent("error").withError(err.Error()))
			return err
		}
		for _, r := range results {
			// Tool output is appended once to t.messages. Older tool
			// messages are trimmed in buildMessages so the LLM context
			// stays compact; t.messages itself keeps the latest result
			// verbatim for MarshalMessages / inspection.
			t.messages = append(t.messages, Message{
				Role:       RoleTool,
				Content:    truncateForHistory(r.Output, maxHistoryToolResultBytes),
				ToolCallID: r.ToolCallID,
			})
		}
	}

	t.emit(newEvent("error").withError(ErrMaxToolSteps.Error()))
	return ErrMaxToolSteps
}

func (t *Turn) streamModel(ctx context.Context, msgs []Message, out chan<- streamResult) {
	var result streamResult
	var content strings.Builder
	acc := map[string]*ToolCall{}

	err := t.client.ChatStream(ctx, t.config.Model, msgs, t.config.Tools, t.config.Params, func(ev StreamEvent) {
		if ev.Type == "delta" && ev.Text != "" {
			content.WriteString(ev.Text)
			t.emit(newEvent("text").withText(ev.Text))
		}
		if ev.Type == "tool_call" && ev.ToolCallID != "" {
			acc[ev.ToolCallID] = &ToolCall{
				ID:       ev.ToolCallID,
				Type:     "function",
				Function: FunctionCall{Name: ev.ToolName, Arguments: ev.Arguments},
			}
		}
	})

	if err != nil {
		result.err = err
	} else {
		result.message = &Message{Role: RoleAssistant, Content: content.String()}
		for _, tc := range acc {
			result.message.ToolCalls = append(result.message.ToolCalls, *tc)
		}
	}
	out <- result
}

type streamResult struct {
	message *Message
	err     error
}

func (t *Turn) executeToolCalls(ctx context.Context, calls []ToolCall) ([]ToolResult, error) {
	if t.config.ToolExecutor == nil {
		return nil, fmt.Errorf("no tool executor configured")
	}

	// Approval gate.
	if t.config.ApprovalPolicy == ApprovalFull ||
		(t.config.ApprovalPolicy == ApprovalAsk && t.hasConsequentialTool(calls)) {
		// Host must approve the whole batch. We emit one approval event and wait for
		// the host to call Continue(toolResults) or Abort().
		if t.config.ApprovalWaiter == nil {
			return nil, fmt.Errorf("approval required but no approval waiter configured")
		}
		approved, results := t.config.ApprovalWaiter.WaitForApproval(ctx, t, calls)
		if !approved {
			return nil, fmt.Errorf("tool approval denied")
		}
		return results, nil
	}

	results := make([]ToolResult, len(calls))
	var wg sync.WaitGroup
	var mu sync.Mutex
	var firstErr error

	for i, call := range calls {
		wg.Add(1)
		go func(idx int, c ToolCall) {
			defer wg.Done()
			t.emit(newEvent("tool_call").withToolCall(&c))
			res, err := t.config.ToolExecutor.Execute(ctx, c, t.SessionID)
			if err != nil {
				mu.Lock()
				if firstErr == nil {
					firstErr = err
				}
				mu.Unlock()
				res = ToolResult{ToolCallID: c.ID, Output: err.Error(), IsError: true}
			}
			results[idx] = res
			t.emit(newEvent("tool_result").withToolResult(&res))
		}(i, call)
	}
	wg.Wait()

	if firstErr != nil {
		return results, firstErr
	}
	return results, nil
}

func (t *Turn) hasConsequentialTool(calls []ToolCall) bool {
	for _, c := range calls {
		switch c.Function.Name {
		case "write_file", "apply_patch", "shell", "terminal_*", "computer_use", "ssh":
			return true
		}
		if strings.Contains(c.Function.Name, "write") || strings.Contains(c.Function.Name, "delete") ||
			strings.Contains(c.Function.Name, "exec") || strings.Contains(c.Function.Name, "shell") {
			return true
		}
	}
	return false
}

// History compaction limits. Tool results can be large (file reads, shell
// output); keeping every byte in the LLM history bloats memory and context.
// We keep the most recent results verbatim and trim older ones to a small
// placeholder so the model still sees the call sequence.
const (
	maxHistoryToolResultBytes   = 8 << 10 // 8 KiB cap per tool result in LLM history
	maxFullToolResultsInHistory = 8       // keep this many recent results full
)

// truncateForHistory returns s if it fits within max bytes, otherwise a
// truncated form with a head + tail preview and an omitted marker.
func truncateForHistory(s string, max int) string {
	if max <= 0 || len(s) <= max {
		return s
	}
	const omitted = "\n...[omitted %d bytes]...\n"
	head := max / 2
	tail := max - head - len(omitted) + 4
	if tail < 0 {
		tail = 0
	}
	return s[:head] + fmt.Sprintf(omitted, len(s)-head-tail) + s[len(s)-tail:]
}

func (t *Turn) buildMessages() []Message {
	msgs := make([]Message, 0, len(t.messages)+1)
	if t.config.SystemPrompt != "" {
		msgs = append(msgs, Message{Role: RoleSystem, Content: t.config.SystemPrompt})
	}
	msgs = append(msgs, t.messages...)
	// Keep the last N tool messages full; replace older tool content with a
	// placeholder so the LLM context stays compact while preserving the
	// call sequence. Tool calls themselves (assistant messages with
	// ToolCalls) are left intact.
	toolIdxs := make([]int, 0, len(msgs))
	for i, m := range msgs {
		if m.Role == RoleTool {
			toolIdxs = append(toolIdxs, i)
		}
	}
	if len(toolIdxs) > maxFullToolResultsInHistory {
		cutoff := len(toolIdxs) - maxFullToolResultsInHistory
		for _, idx := range toolIdxs[:cutoff] {
			msgs[idx].Content = "[omitted: see prior tool result]"
		}
	}
	return msgs
}

func (t *Turn) emit(ev TurnEvent) {
	if ev.SessionID == "" {
		ev.SessionID = t.SessionID
	}
	if ev.TurnID == "" {
		ev.TurnID = t.ID
	}
	if t.config.OnEvent != nil {
		t.config.OnEvent(ev)
	}
}

// ApprovalWaiter allows the host to suspend a turn until the user approves or
// denies a batch of tool calls.
type ApprovalWaiter interface {
	WaitForApproval(ctx context.Context, turn *Turn, calls []ToolCall) (bool, []ToolResult)
}


// Summary returns a short text summary of the turn outcome.
func (t *Turn) Summary() string {
	for i := len(t.messages) - 1; i >= 0; i-- {
		m := t.messages[i]
		if m.Role == RoleAssistant {
			return m.Content
		}
	}
	return ""
}

// MarshalMessages serializes the current message history to JSON (useful for tests).
func (t *Turn) MarshalMessages() ([]byte, error) {
	return json.Marshal(t.messages)
}

// Event helpers.
func (e TurnEvent) withPhase(p string) TurnEvent {
	e.Phase = p
	return e
}

func (e TurnEvent) withText(text string) TurnEvent {
	e.Text = text
	return e
}

func (e TurnEvent) withError(err string) TurnEvent {
	e.Error = err
	return e
}

func (e TurnEvent) withToolCall(tc *ToolCall) TurnEvent {
	e.ToolCall = tc
	return e
}

func (e TurnEvent) withToolResult(tr *ToolResult) TurnEvent {
	e.ToolResult = tr
	return e
}
