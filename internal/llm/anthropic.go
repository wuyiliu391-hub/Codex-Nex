package llm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// AnthropicProtocol implements the Anthropic Messages API (POST /v1/messages).
// It maps our generic Message/ToolDef/StreamEvent onto Anthropic's wire format:
//   - system message is extracted and sent as top-level "system"
//   - tool_calls become "content" blocks of type "tool_use"
//   - tool results become role:"user" messages with type:"tool_result"
//   - streamed SSE events are translated to our unified StreamEvent
//
// Anthropic's tool_result is role-agnostic in our history (role:"tool"), so
// buildHistory in agent.go keeps producing role:"tool" messages; this protocol
// rewrites them into the Anthropic shape on the wire.
type AnthropicProtocol struct {
	baseURL string
	apiKey  string
	http    *http.Client
}

type anthropicReq struct {
	Model       string          `json:"model"`
	MaxTokens   int             `json:"max_tokens"`
	System      string          `json:"system,omitempty"`
	Messages    []anthropicMsg  `json:"messages"`
	Tools       []anthropicTool `json:"tools,omitempty"`
	Stream      bool            `json:"stream"`
	Temperature *float64        `json:"temperature,omitempty"`
	TopP        *float64        `json:"top_p,omitempty"`
}

type anthropicMsg struct {
	Role    string           `json:"role"` // user | assistant
	Content []anthropicBlock `json:"content"`
}

type anthropicBlock struct {
	Type      string `json:"type"` // text | tool_use | tool_result
	Text      string `json:"text,omitempty"`
	ID        string `json:"id,omitempty"`
	Name      string `json:"name,omitempty"`
	Input     any    `json:"input,omitempty"`
	ToolUseID string `json:"tool_use_id,omitempty"`
	Content   any    `json:"content,omitempty"` // for tool_result: string or []block
}

type anthropicTool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"input_schema"`
}

func (p *AnthropicProtocol) ChatStream(ctx context.Context, model string, messages []Message, tools []ToolDef, params ChatParams, onEvent func(StreamEvent)) error {
	maxTokens := params.MaxTokens
	if maxTokens == 0 {
		maxTokens = 4096
	}
	reqBody := anthropicReq{
		Model:       model,
		MaxTokens:   maxTokens,
		Stream:      true,
		Temperature: floatPtr(params.Temperature),
		TopP:        floatPtr(params.TopP),
		Tools:       toAnthropicTools(tools),
	}
	for _, m := range messages {
		switch m.Role {
		case "system":
			if reqBody.System == "" {
				reqBody.System = m.Content
			} else {
				reqBody.System += "\n\n" + m.Content
			}
		case "tool":
			// Anthropic wants tool results inside a user message.
			reqBody.Messages = appendRoleOrMerge(reqBody.Messages, "user", anthropicBlock{
				Type: "tool_result", ToolUseID: m.ToolCallID, Content: m.Content,
			})
		case "assistant":
			var blocks []anthropicBlock
			if m.Content != "" {
				blocks = append(blocks, anthropicBlock{Type: "text", Text: m.Content})
			}
			for _, tc := range m.ToolCalls {
				input := decodeJSONInput(tc.Function.Arguments)
				blocks = append(blocks, anthropicBlock{
					Type: "tool_use", ID: tc.ID, Name: tc.Function.Name, Input: input,
				})
			}
			reqBody.Messages = append(reqBody.Messages, anthropicMsg{Role: "assistant", Content: blocks})
		default: // user
			reqBody.Messages = appendRoleOrMerge(reqBody.Messages, "user", anthropicBlock{Type: "text", Text: m.Content})
		}
	}
	return p.stream(ctx, reqBody, onEvent)
}

func (p *AnthropicProtocol) ChatOnce(ctx context.Context, model string, messages []Message, params ChatParams) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	maxTokens := params.MaxTokens
	if maxTokens == 0 {
		maxTokens = 4096
	}
	reqBody := anthropicReq{
		Model: model, MaxTokens: maxTokens, Stream: false,
		Temperature: floatPtr(params.Temperature), TopP: floatPtr(params.TopP),
		Tools: toAnthropicTools(nil),
	}
	for _, m := range messages {
		switch m.Role {
		case "system":
			if reqBody.System == "" {
				reqBody.System = m.Content
			} else {
				reqBody.System += "\n\n" + m.Content
			}
		case "tool":
			reqBody.Messages = appendRoleOrMerge(reqBody.Messages, "user", anthropicBlock{
				Type: "tool_result", ToolUseID: m.ToolCallID, Content: m.Content,
			})
		case "assistant":
			var blocks []anthropicBlock
			if m.Content != "" {
				blocks = append(blocks, anthropicBlock{Type: "text", Text: m.Content})
			}
			reqBody.Messages = append(reqBody.Messages, anthropicMsg{Role: "assistant", Content: blocks})
		default:
			reqBody.Messages = appendRoleOrMerge(reqBody.Messages, "user", anthropicBlock{Type: "text", Text: m.Content})
		}
	}
	body, _ := json.Marshal(reqBody)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+"/v1/messages", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if p.apiKey != "" {
		req.Header.Set("x-api-key", p.apiKey)
	}
	req.Header.Set("anthropic-version", "2023-06-01")
	resp, err := p.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("anthropic http %d: %s", resp.StatusCode, string(b))
	}
	var out struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return "", err
	}
	var sb strings.Builder
	for _, blk := range out.Content {
		if blk.Type == "text" {
			sb.WriteString(blk.Text)
		}
	}
	return sb.String(), nil
}

func (p *AnthropicProtocol) stream(ctx context.Context, reqBody anthropicReq, onEvent func(StreamEvent)) error {
	body, _ := json.Marshal(reqBody)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+"/v1/messages", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if p.apiKey != "" {
		req.Header.Set("x-api-key", p.apiKey)
	}
	req.Header.Set("anthropic-version", "2023-06-01")
	resp, err := p.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
		return fmt.Errorf("anthropic http %d: %s", resp.StatusCode, string(b))
	}
	reader := bufio.NewReader(resp.Body)
	var content strings.Builder
	// Track in-progress tool_use blocks by index to accumulate input json.
	type tuAcc struct {
		id, name string
		input    strings.Builder
	}
	tools := map[int]*tuAcc{}
	var msg Message
	msg.Role = "assistant"
	var streamUsage *Usage
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			if err == io.EOF {
				break
			}
			return err
		}
		line = strings.TrimSpace(line)
		if line == "" || !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		var ev struct {
			Type  string `json:"type"`
			Index int    `json:"index"`
			Delta struct {
				Type        string `json:"type"`
				Text        string `json:"text"`
				PartialJSON string `json:"partial_json"`
			} `json:"delta"`
			ContentBlock struct {
				Type string `json:"type"`
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"content_block"`
			Message struct {
				StopReason string `json:"stop_reason"`
				Usage      *struct {
					InputTokens  int `json:"input_tokens"`
					OutputTokens int `json:"output_tokens"`
				} `json:"usage"`
			} `json:"message"`
			Usage *struct {
				InputTokens  int `json:"input_tokens"`
				OutputTokens int `json:"output_tokens"`
			} `json:"usage"`
			Error *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal([]byte(data), &ev); err != nil {
			continue
		}
		if ev.Error != nil {
			onEvent(StreamEvent{Type: "error", Error: ev.Error.Message})
			return fmt.Errorf("%s", ev.Error.Message)
		}
		switch ev.Type {
		case "message_start":
			if ev.Message.Usage != nil {
				streamUsage = &Usage{PromptTokens: ev.Message.Usage.InputTokens}
			}
		case "content_block_start":
			if ev.ContentBlock.Type == "tool_use" {
				tools[ev.Index] = &tuAcc{id: ev.ContentBlock.ID, name: ev.ContentBlock.Name}
			}
		case "content_block_delta":
			if ev.Delta.Type == "text_delta" {
				content.WriteString(ev.Delta.Text)
				onEvent(StreamEvent{Type: "delta", Text: ev.Delta.Text})
			}
			if ev.Delta.Type == "input_json_delta" {
				if acc, ok := tools[ev.Index]; ok {
					acc.input.WriteString(ev.Delta.PartialJSON)
				}
			}
		case "message_delta":
			if ev.Usage != nil {
				if streamUsage == nil {
					streamUsage = &Usage{}
				}
				streamUsage.CompletionTokens = ev.Usage.OutputTokens
			}
			if ev.Message.StopReason != "" {
				msg.Content = content.String()
				if streamUsage != nil {
					msg.Usage = streamUsage
				}
				for i := 0; i < len(tools); i++ {
					acc, ok := tools[i]
					if !ok || acc == nil {
						continue
					}
					args := acc.input.String()
					msg.ToolCalls = append(msg.ToolCalls, ToolCall{
						ID: acc.id, Type: "function",
						Function: FunctionCall{Name: acc.name, Arguments: args},
					})
					onEvent(StreamEvent{Type: "tool_call", ToolCallID: acc.id, ToolName: acc.name, Arguments: args})
				}
				onEvent(StreamEvent{Type: "done", Finish: ev.Message.StopReason, Message: &msg, Usage: streamUsage})
				return nil
			}
		}
	}
	msg.Content = content.String()
	if streamUsage != nil {
		msg.Usage = streamUsage
	}
	onEvent(StreamEvent{Type: "done", Message: &msg, Usage: streamUsage})
	return nil
}

func toAnthropicTools(tools []ToolDef) []anthropicTool {
	if len(tools) == 0 {
		return nil
	}
	out := make([]anthropicTool, len(tools))
	for i, t := range tools {
		out[i] = anthropicTool{
			Name: t.Function.Name, Description: t.Function.Description,
			InputSchema: t.Function.Parameters,
		}
	}
	return out
}

// appendRoleOrMerge appends a block to the last message if the role matches,
// otherwise starts a new message. Anthropic forbids consecutive same-role
// messages in some cases, and merging tool_results into a single user turn is
// the canonical shape.
func appendRoleOrMerge(msgs []anthropicMsg, role string, block anthropicBlock) []anthropicMsg {
	if n := len(msgs); n > 0 && msgs[n-1].Role == role {
		msgs[n-1].Content = append(msgs[n-1].Content, block)
		return msgs
	}
	return append(msgs, anthropicMsg{Role: role, Content: []anthropicBlock{block}})
}

// decodeJSONInput parses a JSON arguments string into a generic value for the
// Anthropic tool_use input field. On parse failure returns the raw string.
func decodeJSONInput(args string) any {
	if args == "" {
		return map[string]any{}
	}
	var v any
	if err := json.Unmarshal([]byte(args), &v); err != nil {
		return args
	}
	return v
}
