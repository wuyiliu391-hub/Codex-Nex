// Package codex implements an autonomous agent turn engine modeled on the
// official codex-rust architecture. It sits above the raw LLM wire protocols
// and provides: a unified ModelClient for Chat and Responses APIs, a turn
// loop that can handle multi-step reasoning with parallel tool calls, and
// event emission that matches the frontend`s expectations.
package codex

import (
	"context"
	"errors"
	"time"
)

// Role mirrors the model-visible message roles used by both Chat and Responses APIs.
type Role string

const (
	RoleSystem    Role = "system"
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
	RoleTool      Role = "tool"
	RoleDeveloper Role = "developer"
)

// Message is the canonical message shape consumed by the model. Tool calls and
// tool results are represented the same way regardless of whether the backend
// is Chat Completions or the Responses API.
type Message struct {
	Role       Role       `json:"role"`
	Content    string     `json:"content,omitempty"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
	Name       string     `json:"name,omitempty"`
}

// FunctionCall is the payload of a tool call.
type FunctionCall struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

// ToolCall is a single function call requested by the model.
type ToolCall struct {
	ID       string         `json:"id"`
	Type     string         `json:"type"`
	Function FunctionCall   `json:"function"`
}

// ToolResult carries the outcome of an executed tool back to the model.
type ToolResult struct {
	ToolCallID string `json:"tool_call_id"`
	Output     string `json:"output"`
	IsError    bool   `json:"is_error"`
}

// ToolDef describes a tool available to the model.
type ToolDef struct {
	Type     string `json:"type"`
	Function struct {
		Name        string         `json:"name"`
		Description string         `json:"description"`
		Parameters  map[string]any `json:"parameters"`
	} `json:"function"`
}

// GenerationParams are provider-agnostic tunables. Zero values mean "use the
// provider default".
type GenerationParams struct {
	Temperature    float64
	TopP           float64
	MaxTokens      int
	Seed           int
	ResponseFormat *ResponseFormat
}

// ResponseFormat mirrors OpenAI`s response_format object.
type ResponseFormat struct {
	Type string `json:"type"` // text | json_object
}

// StreamEvent represents one slice of a model`s streaming response. The turn
// engine reassembles these into messages and tool calls.
type StreamEvent struct {
	Type       string      // delta | tool_call_delta | tool_call | done | error
	Text       string      // for delta events
	ToolCallID string      // for tool_call* events
	ToolName   string      // for tool_call* events
	Arguments  string      // accumulated arguments delta
	Finish     string      // finish reason on done
	Message    *Message    // assembled assistant message on done
	Error      string      // human-readable error on error
}

// IsTerminal reports whether the event ends the stream.
func (e StreamEvent) IsTerminal() bool {
	return e.Type == "done" || e.Type == "error"
}

// ModelClient is the abstract LLM backend. Implementations must be safe for
// concurrent use and must call onEvent from the same goroutine that runs the
// stream.
type ModelClient interface {
	ChatStream(ctx context.Context, model string, messages []Message, tools []ToolDef, params GenerationParams, onEvent func(StreamEvent)) error
}

// ToolExecutor runs one tool call and returns its result. It is provided by the
// host application (App) and may invoke the tools.Registry, shell, browser, etc.
type ToolExecutor interface {
	Execute(ctx context.Context, call ToolCall, sessionID string) (ToolResult, error)
}

// ApprovalPolicy controls whether tool calls require user approval.
type ApprovalPolicy string

const (
	ApprovalAsk  ApprovalPolicy = "ask"
	ApprovalAuto ApprovalPolicy = "auto"
	ApprovalFull ApprovalPolicy = "full" // ask for everything, including reads
)

// SandboxPolicy controls command execution sandboxing.
type SandboxPolicy string

const (
	SandboxStrict  SandboxPolicy = "strict"
	SandboxRelaxed SandboxPolicy = "relaxed"
	SandboxNone    SandboxPolicy = "none"
)

// TurnConfig configures one autonomous turn.
type TurnConfig struct {
	Model          string
	ProviderID     string
	Protocol       string
	BaseURL        string
	APIKey         string
	SystemPrompt   string
	Messages       []Message
	Tools          []ToolDef
	Params         GenerationParams
	ApprovalPolicy ApprovalPolicy
	SandboxPolicy  SandboxPolicy
	MaxToolSteps   int // hard cap on model->tool->model iterations per turn
	ToolExecutor   ToolExecutor
	ApprovalWaiter ApprovalWaiter
	OnEvent        func(TurnEvent)
}

func (c TurnConfig) maxToolSteps() int {
	if c.MaxToolSteps <= 0 {
		return 25
	}
	return c.MaxToolSteps
}

// TurnEvent is emitted to the host so the UI can show streaming text, tool
// calls, approvals, and errors.
type TurnEvent struct {
	Type       string      `json:"type"` // text | tool_call | tool_result | approval | phase | error | done
	SessionID  string      `json:"sessionId,omitempty"`
	TurnID     string      `json:"turnId,omitempty"`
	Text       string      `json:"text,omitempty"`
	ToolCall   *ToolCall   `json:"toolCall,omitempty"`
	ToolResult *ToolResult `json:"toolResult,omitempty"`
	Phase      string      `json:"phase,omitempty"`
	Error      string      `json:"error,omitempty"`
	Finished   bool        `json:"finished,omitempty"`
	Timestamp  int64       `json:"timestamp"`
}

func newEvent(kind string) TurnEvent {
	return TurnEvent{Type: kind, Timestamp: time.Now().UnixMilli()}
}

var ErrMaxToolSteps = errors.New("maximum number of tool steps reached")
var ErrTurnCancelled = errors.New("turn cancelled")


func withDefaultProtocol(p string) string {
	if p == "" {
		return "openai_chat"
	}
	return p
}