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

// OllamaProtocol implements the Ollama /api/chat wire format. Ollama is a
// local OpenAI-style backend with its own JSON shapes: it streams NDJSON
// (one JSON object per line), exposes tools via a tools array of
// {name,description,parameters}, and tool calls come back as tool_calls on
// the message object. API key is ignored.
type OllamaProtocol struct {
	baseURL string
	apiKey  string
	http    *http.Client
}

type ollamaReq struct {
	Model    string         `json:"model"`
	Messages []ollamaMsg    `json:"messages"`
	Tools    []ollamaTool   `json:"tools,omitempty"`
	Stream   bool           `json:"stream"`
	Format   string         `json:"format,omitempty"`
	Options  map[string]any `json:"options,omitempty"`
}

type ollamaMsg struct {
	Role      string           `json:"role"`
	Content   string           `json:"content,omitempty"`
	ToolCalls []ollamaToolCall `json:"tool_calls,omitempty"`
}

type ollamaToolCall struct {
	ID       string `json:"id,omitempty"`
	Function struct {
		Name      string `json:"name"`
		Arguments any    `json:"arguments"`
	} `json:"function"`
}

type ollamaTool struct {
	Type     string       `json:"type"`
	Function ollamaToolFn `json:"function"`
}

type ollamaToolFn struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

func (p *OllamaProtocol) ChatStream(ctx context.Context, model string, messages []Message, tools []ToolDef, params ChatParams, onEvent func(StreamEvent)) error {
	reqBody := ollamaReq{
		Model: model, Stream: true, Tools: toOllamaTools(tools),
	}
	if params.ResponseFormat != nil && params.ResponseFormat.Type == "json_object" {
		reqBody.Format = "json"
	}
	if params.Temperature != 0 || params.TopP != 0 || params.Seed != 0 {
		opts := map[string]any{}
		if params.Temperature != 0 {
			opts["temperature"] = params.Temperature
		}
		if params.TopP != 0 {
			opts["top_p"] = params.TopP
		}
		if params.Seed != 0 {
			opts["seed"] = params.Seed
		}
		reqBody.Options = opts
	}
	for _, m := range messages {
		om := ollamaMsg{Role: m.Role, Content: m.Content}
		for _, tc := range m.ToolCalls {
			var oc ollamaToolCall
			oc.ID = tc.ID
			oc.Function.Name = tc.Function.Name
			oc.Function.Arguments = decodeJSONInput(tc.Function.Arguments)
			om.ToolCalls = append(om.ToolCalls, oc)
		}
		reqBody.Messages = append(reqBody.Messages, om)
	}
	return p.stream(ctx, reqBody, onEvent)
}

func (p *OllamaProtocol) ChatOnce(ctx context.Context, model string, messages []Message, params ChatParams) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	reqBody := ollamaReq{Model: model, Stream: false}
	if params.ResponseFormat != nil && params.ResponseFormat.Type == "json_object" {
		reqBody.Format = "json"
	}
	for _, m := range messages {
		om := ollamaMsg{Role: m.Role, Content: m.Content}
		reqBody.Messages = append(reqBody.Messages, om)
	}
	body, _ := json.Marshal(reqBody)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+"/api/chat", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := p.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("ollama http %d: %s", resp.StatusCode, string(b))
	}
	var out struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return "", err
	}
	return out.Message.Content, nil
}

func (p *OllamaProtocol) stream(ctx context.Context, reqBody ollamaReq, onEvent func(StreamEvent)) error {
	body, _ := json.Marshal(reqBody)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+"/api/chat", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := p.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
		return fmt.Errorf("ollama http %d: %s", resp.StatusCode, string(b))
	}
	reader := bufio.NewReader(resp.Body)
	var content strings.Builder
	msg := Message{Role: "assistant"}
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
		if line == "" {
			continue
		}
		var chunk struct {
			Message struct {
				Content   string           `json:"content"`
				ToolCalls []ollamaToolCall `json:"tool_calls"`
			} `json:"message"`
			Done                 bool   `json:"done"`
			DoneReason           string `json:"done_reason,omitempty"`
			Error                string `json:"error,omitempty"`
			PromptEvalCount      int    `json:"prompt_eval_count,omitempty"`
			PromptEvalCountTotal int    `json:"prompt_eval_count_total,omitempty"`
			EvalCount            int    `json:"eval_count,omitempty"`
			EvalCountTotal       int    `json:"eval_count_total,omitempty"`
		}
		if err := json.Unmarshal([]byte(line), &chunk); err != nil {
			continue
		}
		if chunk.Error != "" {
			onEvent(StreamEvent{Type: "error", Error: chunk.Error})
			return fmt.Errorf("%s", chunk.Error)
		}
		if chunk.Message.Content != "" {
			content.WriteString(chunk.Message.Content)
			onEvent(StreamEvent{Type: "delta", Text: chunk.Message.Content})
		}
		for _, tc := range chunk.Message.ToolCalls {
			args, _ := json.Marshal(tc.Function.Arguments)
			msg.ToolCalls = append(msg.ToolCalls, ToolCall{
				ID: tc.ID, Type: "function",
				Function: FunctionCall{Name: tc.Function.Name, Arguments: string(args)},
			})
			onEvent(StreamEvent{Type: "tool_call", ToolCallID: tc.ID, ToolName: tc.Function.Name, Arguments: string(args)})
		}
		if chunk.Done {
			msg.Content = content.String()
			reason := chunk.DoneReason
			if reason == "" {
				reason = "stop"
			}
			if chunk.PromptEvalCount > 0 || chunk.EvalCount > 0 {
				streamUsage = &Usage{
					PromptTokens:     chunk.PromptEvalCountTotal,
					CompletionTokens: chunk.EvalCountTotal,
					TotalTokens:      chunk.PromptEvalCountTotal + chunk.EvalCountTotal,
				}
				if streamUsage.PromptTokens == 0 {
					streamUsage.PromptTokens = chunk.PromptEvalCount
				}
				if streamUsage.CompletionTokens == 0 {
					streamUsage.CompletionTokens = chunk.EvalCount
				}
				msg.Usage = streamUsage
			}
			onEvent(StreamEvent{Type: "done", Finish: reason, Message: &msg, Usage: streamUsage})
			return nil
		}
	}
	msg.Content = content.String()
	onEvent(StreamEvent{Type: "done", Message: &msg, Usage: streamUsage})
	return nil
}

func toOllamaTools(tools []ToolDef) []ollamaTool {
	if len(tools) == 0 {
		return nil
	}
	out := make([]ollamaTool, len(tools))
	for i, t := range tools {
		out[i] = ollamaTool{Type: "function", Function: ollamaToolFn{
			Name: t.Function.Name, Description: t.Function.Description,
			Parameters: t.Function.Parameters,
		}}
	}
	return out
}
