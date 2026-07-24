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

type Message struct {
	Role       string     `json:"role"`
	Content    string     `json:"content,omitempty"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
	Name       string     `json:"name,omitempty"`
	Usage      *Usage     `json:"usage,omitempty"`
}

// Usage reports token accounting from the backend. Values are 0 when the
// backend did not report usage for a given step.
type Usage struct {
	PromptTokens     int `json:"prompt_tokens,omitempty"`
	CompletionTokens int `json:"completion_tokens,omitempty"`
	TotalTokens      int `json:"total_tokens,omitempty"`
}

type ToolCall struct {
	ID       string       `json:"id"`
	Type     string       `json:"type"`
	Function FunctionCall `json:"function"`
}

type FunctionCall struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type ToolDef struct {
	Type     string       `json:"type"`
	Function ToolFunction `json:"function"`
}

type ToolFunction struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

type Client struct {
	BaseURL    string
	APIKey     string
	HTTPClient *http.Client

	proto  Protocol
	params ChatParams
}

type StreamEvent struct {
	Type       string // delta | tool_call | done | error
	Text       string
	ToolCallID string
	ToolName   string
	Arguments  string
	Finish     string
	Error      string
	Message    *Message
	Usage      *Usage
}

func NewClient(baseURL, apiKey string) *Client {
	baseURL = strings.TrimRight(baseURL, "/")
	httpc := &http.Client{Timeout: 0}
	return &Client{
		BaseURL:    baseURL,
		APIKey:     apiKey,
		HTTPClient: httpc,
		proto:      &OpenAIChatProtocol{baseURL: baseURL, apiKey: apiKey, http: httpc},
	}
}

// ChatStream delegates to the configured Protocol, passing the attached
// ChatParams. Existing call sites that don't attach params get zero values
// (all optional) so behaviour is unchanged.
func (c *Client) ChatStream(ctx context.Context, model string, messages []Message, tools []ToolDef, onEvent func(StreamEvent)) error {
	return c.proto.ChatStream(ctx, model, messages, tools, c.params, onEvent)
}

// ChatOnce delegates to the configured Protocol with the attached ChatParams.
func (c *Client) ChatOnce(ctx context.Context, model string, messages []Message) (string, error) {
	return c.proto.ChatOnce(ctx, model, messages, c.params)
}

// --- OpenAI chat-completions protocol -------------------------------------

// OpenAIChatProtocol implements the OpenAI-compatible /chat/completions wire
// format, including the full ChatParams (temperature/top_p/max_tokens/seed/
// response_format/stream_options). It is the default for any unknown protocol.
type OpenAIChatProtocol struct {
	baseURL string
	apiKey  string
	http    *http.Client
}

type chatRequest struct {
	Model          string          `json:"model"`
	Messages       []Message       `json:"messages"`
	Tools          []ToolDef       `json:"tools,omitempty"`
	Stream         bool            `json:"stream"`
	Temperature    *float64        `json:"temperature,omitempty"`
	TopP           *float64        `json:"top_p,omitempty"`
	MaxTokens      *int            `json:"max_tokens,omitempty"`
	Seed           *int            `json:"seed,omitempty"`
	ResponseFormat *ResponseFormat `json:"response_format,omitempty"`
	StreamOptions  *StreamOptions  `json:"stream_options,omitempty"`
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

func (p *OpenAIChatProtocol) ChatStream(ctx context.Context, model string, messages []Message, tools []ToolDef, params ChatParams, onEvent func(StreamEvent)) error {
	streamOpts := params.StreamOptions
	if streamOpts == nil {
		streamOpts = &StreamOptions{IncludeUsage: true}
	} else if !streamOpts.IncludeUsage {
		cp := *streamOpts
		cp.IncludeUsage = true
		streamOpts = &cp
	}
	req := chatRequest{
		Model: model, Messages: messages, Tools: tools, Stream: true,
		Temperature: floatPtr(params.Temperature), TopP: floatPtr(params.TopP),
		MaxTokens: intPtr(params.MaxTokens), Seed: intPtr(params.Seed),
		ResponseFormat: params.ResponseFormat, StreamOptions: streamOpts,
	}
	body, _ := json.Marshal(req)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+"/chat/completions", bytes.NewReader(body))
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

	// Accumulate tool calls by index
	type accTC struct {
		id, name, args string
	}
	acc := map[int]*accTC{}
	var content strings.Builder
	reader := bufio.NewReader(resp.Body)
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
		if data == "[DONE]" {
			break
		}
		var chunk struct {
			Choices []struct {
				Delta struct {
					Content   string `json:"content"`
					ToolCalls []struct {
						Index    int    `json:"index"`
						ID       string `json:"id"`
						Type     string `json:"type"`
						Function struct {
							Name      string `json:"name"`
							Arguments string `json:"arguments"`
						} `json:"function"`
					} `json:"tool_calls"`
				} `json:"delta"`
				FinishReason string `json:"finish_reason"`
			} `json:"choices"`
			Usage *struct {
				PromptTokens     int `json:"prompt_tokens"`
				CompletionTokens int `json:"completion_tokens"`
				TotalTokens      int `json:"total_tokens"`
			} `json:"usage"`
			Error *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			continue
		}
		if chunk.Error != nil {
			onEvent(StreamEvent{Type: "error", Error: chunk.Error.Message})
			return fmt.Errorf("%s", chunk.Error.Message)
		}
		if chunk.Usage != nil {
			streamUsage = &Usage{
				PromptTokens:     chunk.Usage.PromptTokens,
				CompletionTokens: chunk.Usage.CompletionTokens,
				TotalTokens:      chunk.Usage.TotalTokens,
			}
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
			a, ok := acc[tc.Index]
			if !ok {
				a = &accTC{}
				acc[tc.Index] = a
			}
			if tc.ID != "" {
				a.id = tc.ID
			}
			if tc.Function.Name != "" {
				a.name = tc.Function.Name
			}
			if tc.Function.Arguments != "" {
				a.args += tc.Function.Arguments
			}
		}
		if chunk.Choices[0].FinishReason != "" {
			msg := &Message{Role: "assistant", Content: content.String()}
			if streamUsage != nil {
				msg.Usage = streamUsage
			}
			for i := 0; i < len(acc); i++ {
				a := acc[i]
				if a == nil {
					continue
				}
				msg.ToolCalls = append(msg.ToolCalls, ToolCall{
					ID: a.id, Type: "function",
					Function: FunctionCall{Name: a.name, Arguments: a.args},
				})
				onEvent(StreamEvent{
					Type: "tool_call", ToolCallID: a.id, ToolName: a.name, Arguments: a.args,
				})
			}
			onEvent(StreamEvent{Type: "done", Finish: chunk.Choices[0].FinishReason, Message: msg, Usage: streamUsage})
			return nil
		}
	}
	// non-stream fallback completion if nothing finished
	msg := &Message{Role: "assistant", Content: content.String()}
	if streamUsage != nil {
		msg.Usage = streamUsage
	}
	for i := 0; i < len(acc); i++ {
		a := acc[i]
		if a == nil {
			continue
		}
		msg.ToolCalls = append(msg.ToolCalls, ToolCall{
			ID: a.id, Type: "function", Function: FunctionCall{Name: a.name, Arguments: a.args},
		})
	}
	onEvent(StreamEvent{Type: "done", Message: msg, Usage: streamUsage})
	return nil
}

// ChatOnce (OpenAI) — non-stream completion for simple title generation etc.
func (p *OpenAIChatProtocol) ChatOnce(ctx context.Context, model string, messages []Message, params ChatParams) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	body, _ := json.Marshal(chatRequest{
		Model: model, Messages: messages, Stream: false,
		Temperature: floatPtr(params.Temperature), TopP: floatPtr(params.TopP),
		MaxTokens: intPtr(params.MaxTokens), Seed: intPtr(params.Seed),
		ResponseFormat: params.ResponseFormat,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+"/chat/completions", bytes.NewReader(body))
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
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return "", err
	}
	if len(out.Choices) == 0 {
		return "", fmt.Errorf("empty response")
	}
	return out.Choices[0].Message.Content, nil
}
