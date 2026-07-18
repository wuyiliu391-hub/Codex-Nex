package llm

import "testing"

func TestNormalizeBaseURL(t *testing.T) {
	cases := []struct {
		raw, protocol, want string
	}{
		{"https://api.openai.com", "openai_chat", "https://api.openai.com/v1"},
		{"https://api.openai.com/v1/", "openai_chat", "https://api.openai.com/v1"},
		{"https://api.openai.com/v1/chat/completions", "openai_chat", "https://api.openai.com/v1"},
		{"https://api.openai.com/v1/responses", "openai_responses", "https://api.openai.com/v1"},
		{"https://dashscope.aliyuncs.com/compatible-mode", "openai_chat", "https://dashscope.aliyuncs.com/compatible-mode/v1"},
		{"https://api.anthropic.com", "anthropic", "https://api.anthropic.com"},
		{"https://api.anthropic.com/v1", "anthropic", "https://api.anthropic.com"},
		{"https://api.anthropic.com/v1/messages", "anthropic", "https://api.anthropic.com"},
		{"http://127.0.0.1:11434", "ollama", "http://127.0.0.1:11434"},
		{"api.deepseek.com", "openai_chat", "https://api.deepseek.com/v1"},
	}
	for _, tc := range cases {
		got := NormalizeBaseURL(tc.raw, tc.protocol)
		if got != tc.want {
			t.Fatalf("NormalizeBaseURL(%q,%q)=%q want %q", tc.raw, tc.protocol, got, tc.want)
		}
	}
}

func TestProtocolEndpoint(t *testing.T) {
	if got := protocolEndpoint("https://api.openai.com/v1", ProtocolOpenAIChat); got != "https://api.openai.com/v1/chat/completions" {
		t.Fatal(got)
	}
	if got := protocolEndpoint("https://api.openai.com/v1", ProtocolOpenAIResponses); got != "https://api.openai.com/v1/responses" {
		t.Fatal(got)
	}
	if got := protocolEndpoint("https://api.anthropic.com", ProtocolAnthropic); got != "https://api.anthropic.com/v1/messages" {
		t.Fatal(got)
	}
}
