package provider

import "Codex/internal/store"

type CatalogItem struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Protocol     string   `json:"protocol"`
	BaseURL      string   `json:"baseUrl"`
	Models       []string `json:"models"`
	DefaultModel string   `json:"defaultModel"`
	Source       string   `json:"source"`
}

// BuiltinCatalog is endpoint templates only — Models left empty so install
// never injects fake model lists. User must Discover / add models on real routes.
func BuiltinCatalog() []CatalogItem {
	return []CatalogItem{
		{
			ID: "openai", Name: "OpenAI (Chat)", Protocol: "openai_chat",
			BaseURL: "https://api.openai.com", Source: "catalog",
		},
		{
			ID: "openai-responses", Name: "OpenAI (Responses)", Protocol: "openai_responses",
			BaseURL: "https://api.openai.com", Source: "catalog",
		},
		{
			ID: "anthropic", Name: "Anthropic", Protocol: "anthropic",
			BaseURL: "https://api.anthropic.com", Source: "catalog",
		},
		{
			ID: "deepseek", Name: "DeepSeek", Protocol: "openai_chat",
			BaseURL: "https://api.deepseek.com", Source: "catalog",
		},
		{
			ID: "dashscope", Name: "DashScope (通义兼容)", Protocol: "openai_chat",
			BaseURL: "https://dashscope.aliyuncs.com/compatible-mode", Source: "catalog",
		},
		{
			ID: "moonshot", Name: "Moonshot (Kimi)", Protocol: "openai_chat",
			BaseURL: "https://api.moonshot.cn", Source: "catalog",
		},
		{
			ID: "zhipu", Name: "Zhipu (智谱)", Protocol: "openai_chat",
			BaseURL: "https://open.bigmodel.cn/api/paas/v4", Source: "catalog",
		},
		{
			ID: "ollama", Name: "Ollama", Protocol: "ollama",
			BaseURL: "http://127.0.0.1:11434", Source: "catalog",
		},
		{
			ID: "openai-compatible", Name: "OpenAI Compatible (custom)", Protocol: "openai_chat",
			BaseURL: "http://127.0.0.1:8000", Source: "catalog",
		},
	}
}

func ToStoreProvider(item CatalogItem) store.Provider {
	models := item.Models
	if models == nil {
		models = []string{}
	}
	return store.Provider{
		ID: item.ID, Name: item.Name, Protocol: item.Protocol, BaseURL: item.BaseURL,
		Models: models, DefaultModel: item.DefaultModel,
		ContextWindow: 128000, MaxOutput: 8192,
	}
}
