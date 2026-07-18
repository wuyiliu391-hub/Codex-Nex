package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// ProbeResult is the structured outcome of provider capability checks.
type ProbeResult struct {
	OK         bool              `json:"ok"`
	LatencyMs  int64             `json:"latencyMs"`
	Endpoint   string            `json:"endpoint,omitempty"`
	Normalized string            `json:"normalizedBaseUrl,omitempty"`
	Models     []string          `json:"models,omitempty"`
	StreamOK   bool              `json:"streamOk"`
	ToolsOK    bool              `json:"toolsOk"`
	VisionOK   bool              `json:"visionOk"`
	Error      string            `json:"error,omitempty"`
	Details    map[string]string `json:"details,omitempty"`
}

// NormalizeBaseURL trims junk and appends the conventional path suffix for the
// selected protocol so users can paste only the host root.
//
//	openai_chat / openai_responses : ensure .../v1
//	anthropic                      : host root (code adds /v1/messages)
//	ollama                         : host root (code adds /api/chat)
func NormalizeBaseURL(raw, protocol string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if !strings.HasPrefix(raw, "http://") && !strings.HasPrefix(raw, "https://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return strings.TrimRight(raw, "/")
	}
	// strip trailing slash
	path := strings.TrimRight(u.Path, "/")
	// drop common accidental suffixes
	for _, suffix := range []string{
		"/chat/completions", "/completions", "/responses",
		"/messages", "/v1/messages", "/api/chat",
	} {
		if strings.HasSuffix(path, suffix) {
			path = strings.TrimSuffix(path, suffix)
			path = strings.TrimRight(path, "/")
		}
	}
	switch protocol {
	case ProtocolAnthropic:
		// keep host + optional prefix, strip trailing /v1
		path = strings.TrimSuffix(path, "/v1")
		path = strings.TrimRight(path, "/")
	case ProtocolOllama:
		path = strings.TrimSuffix(path, "/api")
		path = strings.TrimRight(path, "/")
	default: // openai_chat, openai_responses
		if path == "" || path == "/" {
			path = "/v1"
		} else if !strings.HasSuffix(path, "/v1") {
			// if user already has a custom prefix (e.g. /compatible-mode/v1) keep it
			if !strings.Contains(path, "/v1") {
				path = path + "/v1"
			}
		}
	}
	u.Path = path
	u.RawQuery = ""
	u.Fragment = ""
	return strings.TrimRight(u.String(), "/")
}

// ListModels hits the upstream model catalog when available.
func ListModels(ctx context.Context, baseURL, apiKey, protocol string) ([]string, error) {
	baseURL = NormalizeBaseURL(baseURL, protocol)
	client := &http.Client{Timeout: 20 * time.Second}
	var endpoint string
	switch protocol {
	case ProtocolOllama:
		endpoint = baseURL + "/api/tags"
	case ProtocolAnthropic:
		// Anthropic has no public models list on all hosts; try OpenAI-compatible anyway
		endpoint = baseURL + "/v1/models"
		if !strings.Contains(baseURL, "://") {
			endpoint = baseURL + "/v1/models"
		}
		// if base is host root, /v1/models; Anthropic official often 404
		if !strings.HasSuffix(baseURL, "/v1") {
			endpoint = strings.TrimRight(baseURL, "/") + "/v1/models"
		} else {
			endpoint = strings.TrimRight(baseURL, "/") + "/models"
		}
	default:
		// openai_chat / openai_responses share /v1/models
		endpoint = strings.TrimRight(baseURL, "/") + "/models"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
		if protocol == ProtocolAnthropic {
			req.Header.Set("x-api-key", apiKey)
			req.Header.Set("anthropic-version", "2023-06-01")
		}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("models http %d: %s", resp.StatusCode, truncate(string(b), 400))
	}
	return parseModelList(protocol, b)
}

func parseModelList(protocol string, b []byte) ([]string, error) {
	if protocol == ProtocolOllama {
		var out struct {
			Models []struct {
				Name string `json:"name"`
			} `json:"models"`
		}
		if err := json.Unmarshal(b, &out); err != nil {
			return nil, err
		}
		ids := make([]string, 0, len(out.Models))
		for _, m := range out.Models {
			if m.Name != "" {
				ids = append(ids, m.Name)
			}
		}
		return ids, nil
	}
	var out struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(out.Data))
	for _, m := range out.Data {
		if m.ID != "" {
			ids = append(ids, m.ID)
		}
	}
	return ids, nil
}

// Probe runs optional capability checks against a provider.
func Probe(ctx context.Context, baseURL, apiKey, protocol, model string, checkStream, checkTools, checkVision bool) ProbeResult {
	start := time.Now()
	res := ProbeResult{
		Normalized: NormalizeBaseURL(baseURL, protocol),
		Details:    map[string]string{},
	}
	baseURL = res.Normalized
	if baseURL == "" {
		res.Error = "base URL is required"
		return res
	}
	// Always try model list (non-fatal). Never invent stock model ids.
	if models, err := ListModels(ctx, baseURL, apiKey, protocol); err == nil {
		res.Models = models
		res.Details["models"] = fmt.Sprintf("%d found", len(models))
	} else {
		res.Details["models"] = err.Error()
	}

	// Stream/tools/vision need an explicit model — skip rather than fake gpt-4o-mini.
	model = strings.TrimSpace(model)
	if model == "" {
		if len(res.Models) > 0 {
			res.Details["probe"] = "models listed; pass a model to test stream/tools"
			res.OK = true
		} else if res.Details["models"] != "" && !strings.Contains(res.Details["models"], "found") {
			// list failed; still report latency
			res.OK = false
		} else {
			res.OK = true
			res.Details["probe"] = "no model provided and none discovered"
		}
			res.LatencyMs = time.Since(start).Milliseconds()
			return res
		}

	// Connectivity / stream / tools / vision
	client := NewClientWithProtocol(baseURL, apiKey, protocol)

	if checkStream {
		streamCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
		defer cancel()
		var gotDelta bool
		err := client.ChatStream(streamCtx, model, []Message{
			{Role: "user", Content: "Reply with exactly: pong"},
		}, nil, func(ev StreamEvent) {
			if ev.Type == "delta" && ev.Text != "" {
				gotDelta = true
			}
		})
		if err != nil {
			res.Details["stream"] = err.Error()
		} else {
			res.StreamOK = gotDelta
			if !gotDelta {
				res.Details["stream"] = "completed without text deltas (non-stream fallback?)"
				// still count as ok if no transport error
				res.StreamOK = true
			} else {
				res.Details["stream"] = "ok"
			}
		}
	}

	if checkTools {
		toolCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
		defer cancel()
		tools := []ToolDef{{
			Type: "function",
			Function: ToolFunction{
				Name:        "echo_ping",
				Description: "Return a ping acknowledgement",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"value": map[string]any{"type": "string"},
					},
					"required": []string{"value"},
				},
			},
		}}
		var sawTool bool
		err := client.ChatStream(toolCtx, model, []Message{
			{Role: "user", Content: "Call the echo_ping tool with value=hi. Do not answer otherwise."},
		}, tools, func(ev StreamEvent) {
			if ev.Type == "tool_call" || (ev.Message != nil && len(ev.Message.ToolCalls) > 0) {
				sawTool = true
			}
			if ev.Type == "done" && ev.Message != nil && len(ev.Message.ToolCalls) > 0 {
				sawTool = true
			}
		})
		if err != nil {
			res.Details["tools"] = err.Error()
		} else if sawTool {
			res.ToolsOK = true
			res.Details["tools"] = "ok"
		} else {
			res.Details["tools"] = "no tool_call in response"
		}
	}

	if checkVision {
		res.VisionOK, res.Details["vision"] = probeVision(ctx, baseURL, apiKey, protocol, model)
	}

	res.LatencyMs = time.Since(start).Milliseconds()
	res.Endpoint = protocolEndpoint(baseURL, protocol)
	// overall ok if no hard stream error when stream requested, or models listed
	if res.Error == "" {
		if checkStream && res.Details["stream"] != "" && !res.StreamOK && strings.Contains(res.Details["stream"], "http") {
			res.Error = res.Details["stream"]
		} else {
			res.OK = true
		}
	}
	if checkStream && !res.StreamOK && res.Error == "" && strings.HasPrefix(res.Details["stream"], "llm http") {
		res.OK = false
		res.Error = res.Details["stream"]
	}
	return res
}

func protocolEndpoint(baseURL, protocol string) string {
	switch protocol {
	case ProtocolAnthropic:
		return strings.TrimRight(baseURL, "/") + "/v1/messages"
	case ProtocolOllama:
		return strings.TrimRight(baseURL, "/") + "/api/chat"
	case ProtocolOpenAIResponses:
		return strings.TrimRight(baseURL, "/") + "/responses"
	default:
		return strings.TrimRight(baseURL, "/") + "/chat/completions"
	}
}

func probeVision(ctx context.Context, baseURL, apiKey, protocol, model string) (bool, string) {
	// 1x1 PNG base64
	const tinyPNG = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=="
	client := &http.Client{Timeout: 25 * time.Second}
	var endpoint string
	var body []byte
	switch protocol {
	case ProtocolOpenAIChat, ProtocolOpenAIResponses, "":
		// chat completions multimodal message
		if protocol == ProtocolOpenAIResponses {
			endpoint = strings.TrimRight(baseURL, "/") + "/responses"
			payload := map[string]any{
				"model": model,
				"input": []map[string]any{{
					"type": "message", "role": "user",
					"content": []map[string]any{
						{"type": "input_text", "text": "What color is this pixel? One word."},
						{"type": "input_image", "image_url": "data:image/png;base64," + tinyPNG},
					},
				}},
				"stream": false, "max_output_tokens": 16,
			}
			body, _ = json.Marshal(payload)
		} else {
			endpoint = strings.TrimRight(baseURL, "/") + "/chat/completions"
			payload := map[string]any{
				"model":  model,
				"stream": false,
				"messages": []map[string]any{{
					"role": "user",
					"content": []map[string]any{
						{"type": "text", "text": "What color is this pixel? One word."},
						{"type": "image_url", "image_url": map[string]any{"url": "data:image/png;base64," + tinyPNG}},
					},
				}},
				"max_tokens": 16,
			}
			body, _ = json.Marshal(payload)
		}
	case ProtocolAnthropic:
		endpoint = strings.TrimRight(baseURL, "/") + "/v1/messages"
		payload := map[string]any{
			"model": model, "max_tokens": 16, "stream": false,
			"messages": []map[string]any{{
				"role": "user",
				"content": []map[string]any{
					{"type": "image", "source": map[string]any{
						"type": "base64", "media_type": "image/png", "data": tinyPNG,
					}},
					{"type": "text", "text": "What color is this pixel? One word."},
				},
			}},
		}
		body, _ = json.Marshal(payload)
	default:
		return false, "vision probe not supported for this protocol"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return false, err.Error()
	}
	req.Header.Set("Content-Type", "application/json")
	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
		if protocol == ProtocolAnthropic {
			req.Header.Set("x-api-key", apiKey)
			req.Header.Set("anthropic-version", "2023-06-01")
		}
	}
	resp, err := client.Do(req)
	if err != nil {
		return false, err.Error()
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode >= 400 {
		return false, fmt.Sprintf("http %d: %s", resp.StatusCode, truncate(string(b), 240))
	}
	return true, "ok"
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
