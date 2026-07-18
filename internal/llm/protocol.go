// Package llm — protocol dispatch layer.
//
// The original single OpenAI client (openai.go) is now one implementation of a
// Protocol interface. NewClientWithProtocol routes by Provider.Protocol so the
// agent can talk to OpenAI-compatible, Anthropic, and Ollama backends without
// the agent caring which wire format is in use. The legacy NewClient remains
// and defaults to openai_chat for full backward compatibility with existing
// agent call sites.
package llm

import (
	"context"
)

// Protocol is the abstract chat backend. *Client wraps one of these; existing
// client.ChatStream / client.ChatOnce delegate to it.
type Protocol interface {
	ChatStream(ctx context.Context, model string, messages []Message, tools []ToolDef, params ChatParams, onEvent func(StreamEvent)) error
	ChatOnce(ctx context.Context, model string, messages []Message, params ChatParams) (string, error)
}

// ChatParams carries the full tunable generation parameters that the old
// chatRequest struct was missing. Zero values mean "unset / use provider
// default". It is passed through the Protocol layer so each backend can map
// the fields it supports and ignore the rest.
type ChatParams struct {
	Temperature    float64         // 0 means unset
	TopP           float64         // 0 means unset
	MaxTokens      int             // 0 means unset
	Seed           int             // 0 means unset
	ResponseFormat *ResponseFormat // nil means unset (free text)
	StreamOptions  *StreamOptions  // nil means default
}

// ResponseFormat mirrors OpenAI's response_format object.
type ResponseFormat struct {
	Type string `json:"type"` // text | json_object
}

// StreamOptions mirrors OpenAI's stream_options (include_usage etc.).
type StreamOptions struct {
	IncludeUsage bool `json:"include_usage,omitempty"`
}

// supported protocols. Unknown protocols fall back to openai_chat so a
// misconfigured provider never hard-fails the agent.
const (
	ProtocolOpenAIChat      = "openai_chat"
	ProtocolOpenAIResponses = "openai_responses"
	ProtocolAnthropic       = "anthropic"
	ProtocolOllama          = "ollama"
)

// NewClientWithProtocol returns a *Client backed by the protocol named by
// protocolStr. Unknown / empty values default to openai_chat.
// baseURL is normalized (path auto-complete) before the protocol is bound.
func NewClientWithProtocol(baseURL, apiKey, protocolStr string) *Client {
	if protocolStr == "" {
		protocolStr = ProtocolOpenAIChat
	}
	baseURL = NormalizeBaseURL(baseURL, protocolStr)
	c := NewClient(baseURL, apiKey)
	switch protocolStr {
	case ProtocolAnthropic:
		c.proto = &AnthropicProtocol{baseURL: baseURL, apiKey: apiKey, http: c.HTTPClient}
	case ProtocolOllama:
		c.proto = &OllamaProtocol{baseURL: baseURL, apiKey: apiKey, http: c.HTTPClient}
	case ProtocolOpenAIResponses:
		c.proto = &OpenAIResponsesProtocol{baseURL: baseURL, apiKey: apiKey, http: c.HTTPClient}
	default:
		c.proto = &OpenAIChatProtocol{baseURL: baseURL, apiKey: apiKey, http: c.HTTPClient}
	}
	return c
}

// SetParams attaches ChatParams to a client so subsequent ChatStream / ChatOnce
// calls honour them. Returns the same client for chaining.
func (c *Client) SetParams(p ChatParams) *Client {
	c.params = p
	return c
}

// Params returns the currently attached ChatParams.
func (c *Client) Params() ChatParams {
	return c.params
}
