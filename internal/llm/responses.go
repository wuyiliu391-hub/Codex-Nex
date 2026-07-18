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

// OpenAIResponsesProtocol implements the OpenAI Responses API
// (POST {base}/responses). Used by official Codex-style endpoints and some
// domestic gateways that only expose /v1/responses instead of chat/completions.
type OpenAIResponsesProtocol struct {
	baseURL string
	apiKey  string
	http    *http.Client
}

type responsesReq struct {
	Model           string          `json:"model"`
	Input           any             `json:"input"`
	Instructions    string          `json:"instructions,omitempty"`
	Tools           []responsesTool `json:"tools,omitempty"`
	Stream          bool            `json:"stream"`
	Temperature     *float64        `json:"temperature,omitempty"`
	TopP            *float64        `json:"top_p,omitempty"`
	MaxOutputTokens *int            `json:"max_output_tokens,omitempty"`
}

type responsesTool struct {
	Type        string         `json:"type"` // function
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	Parameters  map[string]any `json:"parameters,omitempty"`
}

func (p *OpenAIResponsesProtocol) endpoint() string {
	base := strings.TrimRight(p.baseURL, "/")
	if strings.HasSuffix(base, "/responses") {
		return base
	}
	return base + "/responses"
}

func (p *OpenAIResponsesProtocol) ChatStream(ctx context.Context, model string, messages []Message, tools []ToolDef, params ChatParams, onEvent func(StreamEvent)) error {
	reqBody := responsesReq{
		Model:           model,
		Input:           toResponsesInput(messages),
		Instructions:    extractSystem(messages),
		Tools:           toResponsesTools(tools),
		Stream:          true,
		Temperature:     floatPtr(params.Temperature),
		TopP:            floatPtr(params.TopP),
		MaxOutputTokens: intPtr(params.MaxTokens),
	}
	body, _ := json.Marshal(reqBody)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.endpoint(), bytes.NewReader(body))
	if err != nil {
		return err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if p.apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+p.apiKey)
	}
	resp, err := p.http.Do(httpReq)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
		return fmt.Errorf("llm http %d: %s", resp.StatusCode, string(b))
	}
	return p.readStream(resp.Body, onEvent)
}

func (p *OpenAIResponsesProtocol) ChatOnce(ctx context.Context, model string, messages []Message, params ChatParams) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	reqBody := responsesReq{
		Model: model, Input: toResponsesInput(messages), Instructions: extractSystem(messages),
		Stream: false, Temperature: floatPtr(params.Temperature), TopP: floatPtr(params.TopP),
		MaxOutputTokens: intPtr(params.MaxTokens),
	}
	body, _ := json.Marshal(reqBody)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.endpoint(), bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if p.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+p.apiKey)
	}
	resp, err := p.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("llm http %d: %s", resp.StatusCode, string(b))
	}
	var out struct {
		OutputText string `json:"output_text"`
		Output     []struct {
			Type    string `json:"type"`
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		} `json:"output"`
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return "", err
	}
	if out.OutputText != "" {
		return out.OutputText, nil
	}
	var sb strings.Builder
	for _, item := range out.Output {
		for _, c := range item.Content {
			if c.Type == "output_text" || c.Type == "text" {
				sb.WriteString(c.Text)
			}
		}
	}
	if sb.Len() == 0 {
		return "", fmt.Errorf("empty responses output")
	}
	return sb.String(), nil
}

func (p *OpenAIResponsesProtocol) readStream(r io.Reader, onEvent func(StreamEvent)) error {
	reader := bufio.NewReader(r)
	var content strings.Builder
	// accumulate function calls by item id / call id
	type accFC struct {
		id, name, args string
	}
	acc := map[string]*accFC{}
	order := []string{}

	flush := func(finish string) {
		msg := &Message{Role: "assistant", Content: content.String()}
		for _, id := range order {
			a := acc[id]
			if a == nil {
				continue
			}
			msg.ToolCalls = append(msg.ToolCalls, ToolCall{
				ID: a.id, Type: "function",
				Function: FunctionCall{Name: a.name, Arguments: a.args},
			})
			onEvent(StreamEvent{Type: "tool_call", ToolCallID: a.id, ToolName: a.name, Arguments: a.args})
		}
		onEvent(StreamEvent{Type: "done", Finish: finish, Message: msg})
	}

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
		if data == "[DONE]" {
			break
		}
		var ev struct {
			Type  string `json:"type"`
			Delta string `json:"delta"`
			Item  *struct {
				ID        string `json:"id"`
				Type      string `json:"type"`
				CallID    string `json:"call_id"`
				Name      string `json:"name"`
				Arguments string `json:"arguments"`
			} `json:"item"`
			// response.function_call_arguments.delta
			// response.output_text.delta uses "delta" string
			// some gateways nest under response
			Response *struct {
				Status string `json:"status"`
			} `json:"response"`
			Error *struct {
				Message string `json:"message"`
			} `json:"error"`
			// alternate fields used by some providers
			Name        string `json:"name"`
			CallID      string `json:"call_id"`
			Arguments   string `json:"arguments"`
			OutputIndex int    `json:"output_index"`
			ItemID      string `json:"item_id"`
		}
		if err := json.Unmarshal([]byte(data), &ev); err != nil {
			continue
		}
		if ev.Error != nil && ev.Error.Message != "" {
			onEvent(StreamEvent{Type: "error", Error: ev.Error.Message})
			return fmt.Errorf("%s", ev.Error.Message)
		}
		switch {
		case strings.Contains(ev.Type, "output_text.delta") || ev.Type == "response.output_text.delta":
			if ev.Delta != "" {
				content.WriteString(ev.Delta)
				onEvent(StreamEvent{Type: "delta", Text: ev.Delta})
			}
		case strings.Contains(ev.Type, "function_call_arguments.delta"):
			key := ev.ItemID
			if key == "" {
				key = fmt.Sprintf("idx-%d", ev.OutputIndex)
			}
			a := acc[key]
			if a == nil {
				a = &accFC{id: key}
				acc[key] = a
				order = append(order, key)
			}
			if ev.Delta != "" {
				a.args += ev.Delta
			}
			if ev.Arguments != "" {
				a.args += ev.Arguments
			}
		case strings.Contains(ev.Type, "output_item.added") || strings.Contains(ev.Type, "output_item.done"):
			if ev.Item != nil && (ev.Item.Type == "function_call" || ev.Item.Name != "") {
				id := ev.Item.CallID
				if id == "" {
					id = ev.Item.ID
				}
				if id == "" {
					id = fmt.Sprintf("call-%d", len(order))
				}
				a := acc[id]
				if a == nil {
					a = &accFC{id: id}
					acc[id] = a
					order = append(order, id)
				}
				if ev.Item.Name != "" {
					a.name = ev.Item.Name
				}
				if ev.Item.Arguments != "" {
					a.args = ev.Item.Arguments
				}
			}
		case ev.Type == "response.completed" || strings.HasSuffix(ev.Type, ".completed"):
			flush("stop")
			return nil
		case ev.Type == "error":
			msg := "responses stream error"
			if ev.Error != nil && ev.Error.Message != "" {
				msg = ev.Error.Message
			}
			onEvent(StreamEvent{Type: "error", Error: msg})
			return fmt.Errorf("%s", msg)
		}
	}
	flush("stop")
	return nil
}

func extractSystem(messages []Message) string {
	var parts []string
	for _, m := range messages {
		if m.Role == "system" && m.Content != "" {
			parts = append(parts, m.Content)
		}
	}
	return strings.Join(parts, "\n\n")
}

func toResponsesInput(messages []Message) any {
	// Prefer structured input items; gateways that only accept string still work
	// if there is a single user message and no tools history.
	items := make([]map[string]any, 0, len(messages))
	for _, m := range messages {
		if m.Role == "system" {
			continue
		}
		switch m.Role {
		case "tool":
			items = append(items, map[string]any{
				"type":    "function_call_output",
				"call_id": m.ToolCallID,
				"output":  m.Content,
			})
		case "assistant":
			if m.Content != "" {
				items = append(items, map[string]any{
					"type": "message", "role": "assistant",
					"content": []map[string]any{{"type": "output_text", "text": m.Content}},
				})
			}
			for _, tc := range m.ToolCalls {
				var args any = tc.Function.Arguments
				var parsed any
				if json.Unmarshal([]byte(tc.Function.Arguments), &parsed) == nil {
					args = parsed
				}
				items = append(items, map[string]any{
					"type": "function_call", "call_id": tc.ID,
					"name": tc.Function.Name, "arguments": args,
				})
			}
		default:
			items = append(items, map[string]any{
				"type": "message", "role": "user",
				"content": []map[string]any{{"type": "input_text", "text": m.Content}},
			})
		}
	}
	if len(items) == 0 {
		return ""
	}
	return items
}

func toResponsesTools(tools []ToolDef) []responsesTool {
	if len(tools) == 0 {
		return nil
	}
	out := make([]responsesTool, 0, len(tools))
	for _, t := range tools {
		out = append(out, responsesTool{
			Type: "function", Name: t.Function.Name,
			Description: t.Function.Description, Parameters: t.Function.Parameters,
		})
	}
	return out
}
