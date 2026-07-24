// Package lsp provides a thin LSP client: it launches a language server
// subprocess (gopls, typescript-language-server, pyright, ...), speaks the
// Language Server Protocol over JSON-RPC, and exposes diagnostics, definition,
// Package lsp provides a thin LSP client: it launches a language server
// subprocess (gopls, typescript-language-server, pyright, ...) and exposes
// diagnostics, definition, and completion lookups to the agent / App.
//
// To stay robust against protocol-struct churn, the client speaks raw
// JSON-RPC with map[string]any payloads (go.lsp.dev/jsonrpc2 SyncClient) and
// only uses go.lsp.dev/uri for file URI conversion.
package lsp

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"sync"

	"go.lsp.dev/jsonrpc2"
	"go.lsp.dev/uri"

	"Codex/internal/store"
)

// LSP method names (subset we use).
const (
	methodInitialize         = "initialize"
	methodInitialized        = "initialized"
	methodShutdown           = "shutdown"
	methodExit               = "exit"
	methodDidOpen            = "textDocument/didOpen"
	methodDefinition         = "textDocument/definition"
	methodCompletion         = "textDocument/completion"
	methodDiagnostic         = "textDocument/diagnostic"
	methodHover              = "textDocument/hover"
)

// ServerConfig describes how to launch one language server.
type ServerConfig struct {
	ID        string
	Name      string
	Languages []string // e.g. ["go"], ["typescript","javascript"], ["python"]
	Command   string
	Args      []string
}

// Diagnostic is one problem reported by the server.
type Diagnostic struct {
	Range    string `json:"range"`
	Severity string `json:"severity"`
	Source   string `json:"source"`
	Message  string `json:"message"`
}

// Definition is a go-to-definition location.
type Definition struct {
	URI  string `json:"uri"`
	Line int    `json:"line"`
	Col  int    `json:"col"`
}

// Client owns one running language-server process plus its JSON-RPC channel.
type Client struct {
	mu     sync.Mutex
	cfg    ServerConfig
	cmd    *exec.Cmd
	client *jsonrpc2.SyncClient
	docVer map[string]int32
	ready  bool
}

// Manager owns a set of LSP clients keyed by server ID, dispatching by
// language.
type Manager struct {
	mu      sync.Mutex
	clients map[string]*Client
	byLang  map[string]*Client
}

func NewManager() *Manager {
	return &Manager{clients: map[string]*Client{}, byLang: map[string]*Client{}}
}

// Start launches a configured server and performs the LSP initialize handshake.
func (mgr *Manager) Start(ctx context.Context, cfg ServerConfig) (*Client, error) {
	if cfg.Command == "" {
		return nil, fmt.Errorf("lsp: empty command for server %q", cfg.ID)
	}
	if _, err := exec.LookPath(cfg.Command); err != nil {
		return nil, fmt.Errorf("lsp: server %s not found: %w", cfg.Command, err)
	}
	cmd := exec.Command(cfg.Command, cfg.Args...)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("lsp: stdin pipe: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("lsp: stdout pipe: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("lsp: start %s: %w", cfg.Command, err)
	}
	stream := jsonrpc2.NewHeaderStream(&pipeJoin{w: stdin, r: stdout})
	sc, err := jsonrpc2.NewSyncClient(stream)
	if err != nil {
		_ = cmd.Process.Kill()
		return nil, fmt.Errorf("lsp: sync client: %w", err)
	}
	cl := &Client{cfg: cfg, cmd: cmd, client: sc, docVer: map[string]int32{}}

	// initialize
	initParams := map[string]any{
		"processId": nil,
		"rootUri":   uri.File(""),
		"capabilities": map[string]any{
			"textDocument": map[string]any{
				"publishDiagnostics": map[string]any{},
			},
		},
	}
	var initResult any
	if _, err := sc.Call(ctx, methodInitialize, initParams, &initResult); err != nil {
		_ = cmd.Process.Kill()
		return nil, fmt.Errorf("lsp: initialize %s: %w", cfg.ID, err)
	}
	_ = sc.Notify(ctx, methodInitialized, map[string]any{})
	cl.ready = true

	mgr.mu.Lock()
	mgr.clients[cfg.ID] = cl
	for _, lang := range cfg.Languages {
		mgr.byLang[lang] = cl
	}
	mgr.mu.Unlock()
	return cl, nil
}

// Get returns the client for a server id.
func (mgr *Manager) Get(id string) *Client {
	mgr.mu.Lock()
	defer mgr.mu.Unlock()
	return mgr.clients[id]
}

// ForLanguage returns the client serving the given language, or nil.
func (mgr *Manager) ForLanguage(lang string) *Client {
	mgr.mu.Lock()
	defer mgr.mu.Unlock()
	return mgr.byLang[lang]
}

// Stop terminates a single server.
func (mgr *Manager) Stop(id string) error {
	mgr.mu.Lock()
	cl, ok := mgr.clients[id]
	if ok {
		delete(mgr.clients, id)
		for lang, c := range mgr.byLang {
			if c == cl {
				delete(mgr.byLang, lang)
			}
		}
	}
	mgr.mu.Unlock()
	if !ok {
		return nil
	}
	return cl.Close()
}

// StopAll terminates every server.
func (mgr *Manager) StopAll() {
	mgr.mu.Lock()
	ids := make([]string, 0, len(mgr.clients))
	for id := range mgr.clients {
		ids = append(ids, id)
	}
	mgr.mu.Unlock()
	for _, id := range ids {
		_ = mgr.Stop(id)
	}
}

// openDoc sends a didOpen notification and returns the doc URI.
func (cl *Client) openDoc(ctx context.Context, path, text, languageID string) string {
	cl.mu.Lock()
	cl.docVer[path]++
	ver := cl.docVer[path]
	cl.mu.Unlock()
	u := string(uri.File(path))
	_ = cl.client.Notify(ctx, methodDidOpen, map[string]any{
		"textDocument": map[string]any{
			"uri":        u,
			"languageId": languageID,
			"version":    ver,
			"text":       text,
		},
	})
	return u
}

// DiagnosticsFor opens a document and pulls diagnostics (LSP 3.17+ pull
// model). Servers without the pull method return an empty list; the caller
// should treat empty as "not available via pull", not "no problems".
func (cl *Client) DiagnosticsFor(ctx context.Context, path, text, languageID string) ([]Diagnostic, error) {
	if !cl.ready {
		return nil, fmt.Errorf("lsp: server not ready")
	}
	u := cl.openDoc(ctx, path, text, languageID)
	var raw any
	if _, err := cl.client.Call(ctx, methodDiagnostic, map[string]any{
		"textDocument": map[string]any{"uri": u},
	}, &raw); err != nil {
		return nil, nil // unsupported -> empty
	}
	return diagnosticsFromRaw(raw), nil
}

// Definition returns go-to-definition locations for a position (0-based line/col).
func (cl *Client) Definition(ctx context.Context, path, text string, line, col int) ([]Definition, error) {
	u := cl.openDoc(ctx, path, text, LanguageIDFor(path))
	var raw any
	if _, err := cl.client.Call(ctx, methodDefinition, map[string]any{
		"textDocument": map[string]any{"uri": u},
		"position":     map[string]any{"line": line, "character": col},
	}, &raw); err != nil {
		return nil, fmt.Errorf("lsp: definition: %w", err)
	}
	return definitionsFromRaw(raw), nil
}

// Completion returns completion item labels for a position (0-based line/col).
func (cl *Client) Completion(ctx context.Context, path, text string, line, col int) ([]string, error) {
	u := cl.openDoc(ctx, path, text, LanguageIDFor(path))
	var raw any
	if _, err := cl.client.Call(ctx, methodCompletion, map[string]any{
		"textDocument": map[string]any{"uri": u},
		"position":     map[string]any{"line": line, "character": col},
	}, &raw); err != nil {
		return nil, fmt.Errorf("lsp: completion: %w", err)
	}
	return completionLabels(raw), nil
}

// Hover returns the hover text for a position (0-based line/col).
func (cl *Client) Hover(ctx context.Context, path, text string, line, col int) (string, error) {
	u := cl.openDoc(ctx, path, text, LanguageIDFor(path))
	var raw any
	if _, err := cl.client.Call(ctx, methodHover, map[string]any{
		"textDocument": map[string]any{"uri": u},
		"position":     map[string]any{"line": line, "character": col},
	}, &raw); err != nil {
		return "", fmt.Errorf("lsp: hover: %w", err)
	}
	if m, ok := raw.(map[string]any); ok {
		if s, ok := m["value"].(string); ok {
			return s, nil
		}
	}
	return "", nil
}

// Close shuts down and exits the language server.
func (cl *Client) Close() error {
	if cl.client != nil {
		_ = cl.client.Notify(context.Background(), methodShutdown, nil)
		_ = cl.client.Notify(context.Background(), methodExit, nil)
		_ = cl.client.Close()
	}
	if cl.cmd != nil && cl.cmd.Process != nil {
		_ = cl.cmd.Process.Kill()
		_ = cl.cmd.Wait()
	}
	return nil
}

// --- raw payload parsing --------------------------------------------------

func diagnosticsFromRaw(raw any) []Diagnostic {
	items := extractItems(raw)
	out := make([]Diagnostic, 0, len(items))
	for _, it := range items {
		m, _ := it.(map[string]any)
		out = append(out, diagFromMap(m))
	}
	return out
}

func extractItems(raw any) []any {
	switch v := raw.(type) {
	case map[string]any:
		if items, ok := v["items"].([]any); ok {
			return items
		}
		// A FullDocumentDiagnosticReport has a "items" array; if absent, treat
		// the whole map as a single diagnostic (rare).
		return []any{v}
	case []any:
		return v
	}
	return nil
}

func diagFromMap(m map[string]any) Diagnostic {
	d := Diagnostic{Source: strVal(m["source"]), Message: strVal(m["message"])}
	if sev, ok := m["severity"].(float64); ok {
		switch int(sev) {
		case 1:
			d.Severity = "error"
		case 2:
			d.Severity = "warning"
		case 3:
			d.Severity = "information"
		case 4:
			d.Severity = "hint"
		}
	}
	if rng, ok := m["range"].(map[string]any); ok {
		d.Range = rangeString(rng)
	}
	return d
}

func rangeString(rng map[string]any) string {
	start, _ := rng["start"].(map[string]any)
	end, _ := rng["end"].(map[string]any)
	return fmt.Sprintf("L%d:C%d-L%d:C%d",
		int(getNum(start, "line"))+1, int(getNum(start, "character"))+1,
		int(getNum(end, "line"))+1, int(getNum(end, "character"))+1)
}

func getNum(m map[string]any, k string) float64 {
	v, _ := m[k].(float64)
	return v
}

func strVal(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func definitionsFromRaw(raw any) []Definition {
	switch v := raw.(type) {
	case map[string]any:
		return []Definition{locFromMap(v)}
	case []any:
		out := make([]Definition, 0, len(v))
		for _, it := range v {
			if m, ok := it.(map[string]any); ok {
				out = append(out, locFromMap(m))
			}
		}
		return out
	}
	return nil
}

func locFromMap(m map[string]any) Definition {
	d := Definition{URI: strVal(m["uri"])}
	if rng, ok := m["range"].(map[string]any); ok {
		start, _ := rng["start"].(map[string]any)
		d.Line = int(getNum(start, "line")) + 1
		d.Col = int(getNum(start, "character")) + 1
	}
	return d
}

func completionLabels(raw any) []string {
	var items []any
	switch v := raw.(type) {
	case map[string]any:
		items, _ = v["items"].([]any)
	case []any:
		items = v
	}
	out := make([]string, 0, len(items))
	for _, it := range items {
		if m, ok := it.(map[string]any); ok {
			out = append(out, strVal(m["label"]))
		}
	}
	return out
}

// LanguageIDFor maps a file extension to an LSP language id.
func LanguageIDFor(path string) string {
	ext := strings.ToLower(path)
	if i := strings.LastIndex(ext, "."); i >= 0 {
		ext = ext[i+1:]
	} else {
		ext = ""
	}
	switch ext {
	case "go":
		return "go"
	case "ts":
		return "typescript"
	case "tsx":
		return "typescriptreact"
	case "js":
		return "javascript"
	case "jsx":
		return "javascriptreact"
	case "py":
		return "python"
	case "rs":
		return "rust"
	case "java":
		return "java"
	case "json":
		return "json"
	case "md":
		return "markdown"
	default:
		return "plaintext"
	}
}

// --- store integration ----------------------------------------------------

// LoadFromStore starts all configured servers from the store's LSPServer list.
func (mgr *Manager) LoadFromStore(ctx context.Context, st *store.Store) error {
	for _, e := range st.LSPServers() {
		if !e.Enabled {
			continue
		}
		_, _ = mgr.Start(ctx, ServerConfig{
			ID: e.ID, Name: e.Name, Languages: e.Languages,
			Command: e.Command, Args: e.Args,
		})
	}
	return nil
}

// --- pipe join ------------------------------------------------------------

type pipeJoin struct {
	w interface {
		Write(p []byte) (int, error)
		Close() error
	}
	r interface{ Read(p []byte) (int, error) }
}

func (p *pipeJoin) Read(b []byte) (int, error)  { return p.r.Read(b) }
func (p *pipeJoin) Write(b []byte) (int, error) { return p.w.Write(b) }
func (p *pipeJoin) Close() error {
	_ = p.w.Close()
	return nil
}
