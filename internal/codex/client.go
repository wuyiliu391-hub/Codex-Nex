package codex

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// NewClient creates a ModelClient for the given protocol.
func NewClient(baseURL, apiKey, protocol string) ModelClient {
	baseURL = normalizeBaseURL(baseURL, protocol)
	httpc := &http.Client{Timeout: 0}
	switch protocol {
	case "openai_responses":
		return &responsesClient{baseURL: baseURL, apiKey: apiKey, http: httpc}
	default:
		return &chatClient{baseURL: baseURL, apiKey: apiKey, http: httpc}
	}
}

func normalizeBaseURL(raw, protocol string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if !strings.HasPrefix(raw, "http://") && !strings.HasPrefix(raw, "https://") {
		raw = "https://" + raw
	}
	u, err := urlMaybeParse(raw)
	if err != nil || u.Host == "" {
		return strings.TrimRight(raw, "/")
	}
	path := strings.TrimRight(u.Path, "/")
	for _, suffix := range []string{
		"/chat/completions", "/completions", "/responses",
		"/messages", "/v1/messages", "/api/chat",
	} {
		if strings.HasSuffix(path, suffix) {
			path = strings.TrimSuffix(path, suffix)
			path = strings.TrimRight(path, "/")
		}
	}
	if protocol == "anthropic" {
		path = strings.TrimSuffix(path, "/v1")
		path = strings.TrimRight(path, "/")
	}
	if path == "" {
		return u.Scheme + "://" + u.Host
	}
	return u.Scheme + "://" + u.Host + path
}

func urlMaybeParse(raw string) (*urlParts, error) {
	idx := strings.Index(raw, "://")
	if idx < 0 {
		return nil, fmt.Errorf("no scheme")
	}
	scheme := raw[:idx]
	rest := raw[idx+3:]
	host := rest
	path := ""
	if i := strings.Index(rest, "/"); i >= 0 {
		host = rest[:i]
		path = rest[i:]
	}
	return &urlParts{Scheme: scheme, Host: host, Path: path}, nil
}

type urlParts struct {
	Scheme string
	Host   string
	Path   string
}

func floatPtr(v float64) *float64 {
	if v == 0 {
		return nil
	}
	return &v
}

func intPtr(v int) *int {
	if v == 0 {
		return nil
	}
	return &v
}

// --- OpenAI Chat Completions client ----------------------------------------

type chatClient struct {
	baseURL string
	apiKey  string
	http    *http.Client
}

type chatReq struct {
	Model          string          `json:"model"`
	Messages       []Message       `json:"messages"`
	Tools          []ToolDef       `json:"tools,omitempty"`
	Stream         bool            `json:"stream"`
	Temperature    *float64        `json:"temperature,omitempty"`
	TopP           *float64        `json:"top_p,omitempty"`
	MaxTokens      *int            `json:"max_tokens,omitempty"`
	Seed           *int            `json:"seed,omitempty"`
	ResponseFormat *ResponseFormat `json:"response_format,omitempty"`
}

type chatDelta struct {
	Index    int    `json:"index"`
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

func (c *chatClient) ChatStream(ctx context.Context, model string, messages []Message, tools []ToolDef, params GenerationParams, onEvent func(StreamEvent)) error {
	body, _ := json.Marshal(chatReq{
		Model:            model,
		Messages:         messages,
		Tools:            tools,
		Stream:           true,
		Temperature:      floatPtr(params.Temperature),
		TopP:             floatPtr(params.TopP),
		MaxTokens:        intPtr(params.MaxTokens),
		Seed:             intPtr(params.Seed),
		ResponseFormat:   params.ResponseFormat,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 16384))
		return fmt.Errorf("llm http %d: %s", resp.StatusCode, string(b))
	}
	return c.readStream(ctx, resp.Body, onEvent)
}

func (c *chatClient) readStream(ctx context.Context, r io.Reader, onEvent func(StreamEvent)) error {
	reader := bufio.NewReader(r)
	type acc struct {
		id, name, args string
	}
	accu := map[int]*acc{}
	var content strings.Builder

	emitDone := func(finish string) {
		msg := &Message{Role: RoleAssistant, Content: content.String()}
		for i := 0; i < len(accu); i++ {
			a := accu[i]
			if a == nil {
				continue
			}
			msg.ToolCalls = append(msg.ToolCalls, ToolCall{
				ID:   a.id,
				Type: "function",
				Function: FunctionCall{Name: a.name, Arguments: a.args},
			})
			onEvent(StreamEvent{
				Type:       "tool_call",
				ToolCallID: a.id,
				ToolName:   a.name,
				Arguments:  a.args,
			})
		}
		onEvent(StreamEvent{Type: "done", Finish: finish, Message: msg})
	}

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		line, err := reader.ReadString('\n')
		if err != nil {
			if err == io.EOF {
				emitDone("")
				return nil
			}
			return err
		}
		line = strings.TrimSpace(line)
		if line == "" || !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "[DONE]" {
			emitDone("")
			return nil
		}
		var chunk struct {
			Choices []struct {
				Delta struct {
					Content   string      `json:"content"`
					ToolCalls []chatDelta `json:"tool_calls"`
				} `json:"delta"`
				FinishReason string `json:"finish_reason"`
			} `json:"choices"`
			Error *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			continue
		}
		if chunk.Error != nil && chunk.Error.Message != "" {
			onEvent(StreamEvent{Type: "error", Error: chunk.Error.Message})
			return fmt.Errorf("%s", chunk.Error.Message)
		}
		if len(chunk.Choices) == 0 {
			continue
		}
		d := chunk.Choices[0].Delta
		if d.Content != "" {
			content.WriteString(d.Content)
			onEvent(StreamEvent{Type: "delta", Text: d.Content})
		}
		for _, tc := range d.ToolCalls {
			a, ok := accu[tc.Index]
			if !ok {
				a = &acc{}
				accu[tc.Index] = a
			}
			if tc.ID != "" {
				a.id = tc.ID
			}
			if tc.Function.Name != "" {
				a.name = tc.Function.Name
			}
			if tc.Function.Arguments != "" {
				a.args += tc.Function.Arguments
				onEvent(StreamEvent{Type: "tool_call_delta", ToolCallID: a.id, ToolName: a.name, Arguments: tc.Function.Arguments})
			}
		}
		if chunk.Choices[0].FinishReason != "" {
			emitDone(chunk.Choices[0].FinishReason)
			return nil
		}
	}
}

// --- OpenAI Responses API client -------------------------------------------

type responsesClient struct {
	baseURL string
	apiKey  string
	http    *http.Client
}

type responsesReq struct {
	Model           string           `json:"model"`
	Input           any              `json:"input"`
	Instructions    string           `json:"instructions,omitempty"`
	Tools           []responsesTool  `json:"tools,omitempty"`
	Stream          bool             `json:"stream"`
	Temperature     *float64         `json:"temperature,omitempty"`
	TopP            *float64         `json:"top_p,omitempty"`
	MaxOutputTokens *int             `json:"max_output_tokens,omitempty"`
	PreviousResponseID string        `json:"previous_response_id,omitempty"`
}

type responsesTool struct {
	Type        string         `json:"type"`
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	Parameters  map[string]any `json:"parameters,omitempty"`
}

func (c *responsesClient) ChatStream(ctx context.Context, model string, messages []Message, tools []ToolDef, params GenerationParams, onEvent func(StreamEvent)) error {
	instructions, input := splitSystemAndInput(messages)
	reqBody := responsesReq{
		Model:           model,
		Input:           input,
		Instructions:    instructions,
		Tools:           toResponsesTools(tools),
		Stream:          true,
		Temperature:     floatPtr(params.Temperature),
		TopP:            floatPtr(params.TopP),
		MaxOutputTokens: intPtr(params.MaxTokens),
	}
	body, _ := json.Marshal(reqBody)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint(), bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 16384))
		return fmt.Errorf("llm http %d: %s", resp.StatusCode, string(b))
	}
	return c.readStream(ctx, resp.Body, onEvent)
}

func (c *responsesClient) endpoint() string {
	base := strings.TrimRight(c.baseURL, "/")
	if strings.HasSuffix(base, "/responses") {
		return base
	}
	return base + "/responses"
}

func (c *responsesClient) readStream(ctx context.Context, r io.Reader, onEvent func(StreamEvent)) error {
	reader := bufio.NewReader(r)
	type partial struct {
		id, name, args string
	}
	active := map[string]*partial{}
	var content strings.Builder

	emitDone := func(finish string) {
		msg := &Message{Role: RoleAssistant, Content: content.String()}
		for _, p := range active {
			msg.ToolCalls = append(msg.ToolCalls, ToolCall{
				ID:   p.id,
				Type: "function",
				Function: FunctionCall{Name: p.name, Arguments: p.args},
			})
			onEvent(StreamEvent{
				Type:       "tool_call",
				ToolCallID: p.id,
				ToolName:   p.name,
				Arguments:  p.args,
			})
		}
		onEvent(StreamEvent{Type: "done", Finish: finish, Message: msg})
	}

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		line, err := reader.ReadString('\n')
		if err != nil {
			if err == io.EOF {
				emitDone("")
				return nil
			}
			return err
		}
		line = strings.TrimSpace(line)
		if line == "" || !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "[DONE]" {
			emitDone("")
			return nil
		}
		var ev struct {
			Type           string `json:"type"`
			Delta          string `json:"delta"`
			ID             string `json:"id"`
			Name           string `json:"name"`
			Arguments      string `json:"arguments"`
			OutputText     string `json:"output_text"`
			FinishReason   string `json:"finish_reason"`
			Status         string `json:"status"`
			Error *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal([]byte(data), &ev); err != nil {
			continue
		}
		if ev.Error != nil && ev.Error.Message != "" {
			onEvent(StreamEvent{Type: "error", Error: ev.Error.Message})
			return fmt.Errorf("%s", ev.Error.Message)
		}
		switch ev.Type {
		case "response.output_text.delta":
			content.WriteString(ev.Delta)
			onEvent(StreamEvent{Type: "delta", Text: ev.Delta})
		case "response.output_text.done":
			content.WriteString(ev.OutputText)
			onEvent(StreamEvent{Type: "delta", Text: ev.OutputText})
		case "response.function_call_arguments.delta":
			p := active[ev.ID]
			if p != nil {
				p.args += ev.Arguments
				onEvent(StreamEvent{Type: "tool_call_delta", ToolCallID: p.id, ToolName: p.name, Arguments: ev.Arguments})
			}
		case "response.function_call_arguments.done":
			p := active[ev.ID]
			if p != nil {
				p.args = ev.Arguments
			}
		case "response.tool_call":
			active[ev.ID] = &partial{id: ev.ID, name: ev.Name}
		case "response.completed":
			emitDone(ev.Status)
			return nil
		}
	}
}

func toResponsesTools(tools []ToolDef) []responsesTool {
	out := make([]responsesTool, 0, len(tools))
	for _, t := range tools {
		out = append(out, responsesTool{
			Type:        t.Type,
			Name:        t.Function.Name,
			Description: t.Function.Description,
			Parameters:  t.Function.Parameters,
		})
	}
	return out
}

func splitSystemAndInput(messages []Message) (string, []any) {
	var instructions string
	var input []any
	for _, m := range messages {
		if m.Role == RoleSystem || m.Role == RoleDeveloper {
			instructions = m.Content
			continue
		}
		input = append(input, messageToResponseInput(m))
	}
	return instructions, input
}

func messageToResponseInput(m Message) any {
	if m.Role == RoleTool {
		return map[string]any{
			"role": "tool",
			"type": "function_call_output",
			"call_id": m.ToolCallID,
			"output": m.Content,
		}
	}
	role := string(m.Role)
	if role == "" {
		role = "user"
	}
	return map[string]any{
		"role": role,
		"content": m.Content,
	}
}
