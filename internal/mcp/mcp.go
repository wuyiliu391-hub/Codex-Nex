// Package mcp manages Model Context Protocol server connections. It wraps the
// github.com/modelcontextprotocol/go-sdk client so the rest of the app can
// treat MCP servers uniformly: connect by config, enumerate their tools, call
// a tool by name+arguments, and disconnect.
//
// A Manager owns a set of named server connections. Each connected server's
// tools can be registered into a *tools.Registry so the agent loop sees them
// as ordinary callable tools — this is the seam that makes MCP servers
// first-class citizens of the agent's tool set, mirroring anyboxagent's
// mcp module.
package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"Codex/internal/llm"
	"Codex/internal/tools"
)

// ServerConfig describes one MCP server connection. Transport selects how to
// reach it; the other fields populate the chosen transport.
type ServerConfig struct {
	ID            string
	Name          string
	Transport     string
	Command       string
	Args          []string
	CWD           string
	ServerURL     string
	Env           map[string]string
	Headers       map[string]string
	Authorization string
	Timeout       time.Duration
}

// Server is one connected MCP server plus its discovered tools.
type Server struct {
	mu      sync.Mutex
	cfg     ServerConfig
	client  *mcp.Client
	session *mcp.ClientSession
	tools   []*mcp.Tool
	status  string
	lastErr string
}

// Manager owns the set of MCP server connections.
type Manager struct {
	mu      sync.Mutex
	servers map[string]*Server
}

func NewManager() *Manager {
	return &Manager{servers: make(map[string]*Server)}
}

// Connect brings up a server, performs initialize, and lists its tools.
func (mgr *Manager) Connect(ctx context.Context, cfg ServerConfig) (*Server, error) {
	if cfg.ID == "" {
		return nil, fmt.Errorf("mcp: empty server id")
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 30 * time.Second
	}
	mgr.mu.Lock()
	if existing, ok := mgr.servers[cfg.ID]; ok {
		if sameConfig(existing.cfg, cfg) {
			mgr.mu.Unlock()
			return existing, nil
		}
		delete(mgr.servers, cfg.ID)
		mgr.mu.Unlock()
		_ = existing.Close()
	} else {
		mgr.mu.Unlock()
	}

	transport, err := buildTransport(cfg)
	if err != nil {
		return nil, err
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "codex", Version: "1.0.0"}, nil)
	connCtx, cancel := context.WithTimeout(ctx, cfg.Timeout)
	defer cancel()
	session, err := client.Connect(connCtx, transport, nil)
	if err != nil {
		return nil, fmt.Errorf("mcp: connect %s: %w", cfg.ID, err)
	}

	s := &Server{
		cfg:     cfg,
		client:  client,
		session: session,
		status:  "connected",
	}
	if err := s.refreshTools(ctx); err != nil {
		s.lastErr = err.Error()
	}
	mgr.mu.Lock()
	mgr.servers[cfg.ID] = s
	mgr.mu.Unlock()
	return s, nil
}

func sameConfig(left, right ServerConfig) bool {
	leftJSON, _ := json.Marshal(left)
	rightJSON, _ := json.Marshal(right)
	return string(leftJSON) == string(rightJSON)
}

// Get returns a connected server by id, or nil.
func (mgr *Manager) Get(id string) *Server {
	mgr.mu.Lock()
	defer mgr.mu.Unlock()
	return mgr.servers[id]
}

// Servers returns the configs of all known servers (connected or not).
func (mgr *Manager) Servers() []*Server {
	mgr.mu.Lock()
	defer mgr.mu.Unlock()
	out := make([]*Server, 0, len(mgr.servers))
	for _, s := range mgr.servers {
		out = append(out, s)
	}
	return out
}

// Disconnect closes a single server connection.
func (mgr *Manager) Disconnect(id string) error {
	mgr.mu.Lock()
	s, ok := mgr.servers[id]
	if ok {
		delete(mgr.servers, id)
	}
	mgr.mu.Unlock()
	if !ok {
		return nil
	}
	return s.Close()
}

// DisconnectAll closes every server (used on app shutdown).
func (mgr *Manager) DisconnectAll() {
	mgr.mu.Lock()
	ids := make([]string, 0, len(mgr.servers))
	for id := range mgr.servers {
		ids = append(ids, id)
	}
	mgr.mu.Unlock()
	for _, id := range ids {
		_ = mgr.Disconnect(id)
	}
}

// --- Server methods -------------------------------------------------------

// ID returns the server config id.
func (s *Server) ID() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cfg.ID
}

// Name returns the server display name.
func (s *Server) Name() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cfg.Name != "" {
		return s.cfg.Name
	}
	return s.cfg.ID
}

// Status reports connection state: connected | disconnected | error.
func (s *Server) Status() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.status
}

// LastError returns the most recent error string, if any.
func (s *Server) LastError() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lastErr
}

// Tools returns the discovered tool definitions (LLM-facing).
func (s *Server) Tools() []*mcp.Tool {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*mcp.Tool, len(s.tools))
	copy(out, s.tools)
	return out
}

// ToolNames returns the names of discovered tools.
func (s *Server) ToolNames() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, 0, len(s.tools))
	for _, t := range s.tools {
		out = append(out, t.Name)
	}
	return out
}

// refreshTools re-queries the server for its tool list.
func (s *Server) refreshTools(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	res, err := s.session.ListTools(ctx, nil)
	if err != nil {
		s.status = "error"
		s.lastErr = err.Error()
		return err
	}
	s.tools = res.Tools
	s.status = "connected"
	s.lastErr = ""
	return nil
}

// Refresh re-lists tools after a config change.
func (s *Server) Refresh(ctx context.Context) error {
	return s.refreshTools(ctx)
}

// CallTool invokes a named tool on this server.
func (s *Server) CallTool(ctx context.Context, name string, arguments map[string]any) (string, error) {
	res, err := s.session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: arguments})
	if err != nil {
		return "", fmt.Errorf("mcp: call %s.%s: %w", s.cfg.ID, name, err)
	}
	var out string
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			out += tc.Text
		}
	}
	return out, nil
}

// Close terminates the session.
func (s *Server) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.session == nil {
		return nil
	}
	err := s.session.Close()
	s.session = nil
	s.status = "disconnected"
	return err
}

// --- transport construction ----------------------------------------------

func buildTransport(cfg ServerConfig) (mcp.Transport, error) {
	switch cfg.Transport {
	case "stdio", "":
		if cfg.Command == "" {
			return nil, fmt.Errorf("mcp: stdio transport requires Command")
		}
		cmd := exec.Command(cfg.Command, cfg.Args...)
		if cfg.CWD != "" {
			cwd, err := filepath.Abs(cfg.CWD)
			if err != nil {
				return nil, fmt.Errorf("mcp: invalid cwd: %w", err)
			}
			cmd.Dir = cwd
		}
		if len(cfg.Env) > 0 {
			cmd.Env = mergeEnv(cfg.Env)
		}
		return &mcp.CommandTransport{Command: cmd}, nil
	case "sse":
		if cfg.ServerURL == "" {
			return nil, fmt.Errorf("mcp: sse transport requires ServerURL")
		}
		return &mcp.SSEClientTransport{Endpoint: cfg.ServerURL, HTTPClient: remoteHTTPClient(cfg)}, nil
	case "http":
		if cfg.ServerURL == "" {
			return nil, fmt.Errorf("mcp: http transport requires ServerURL")
		}
		return &mcp.StreamableClientTransport{Endpoint: cfg.ServerURL, HTTPClient: remoteHTTPClient(cfg)}, nil
	default:
		return nil, fmt.Errorf("mcp: unknown transport %q", cfg.Transport)
	}
}

type headerTransport struct {
	base    http.RoundTripper
	headers map[string]string
}

func (t headerTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	clone := request.Clone(request.Context())
	clone.Header = request.Header.Clone()
	for key, value := range t.headers {
		clone.Header.Set(key, value)
	}
	return t.base.RoundTrip(clone)
}

func remoteHTTPClient(cfg ServerConfig) *http.Client {
	headers := map[string]string{}
	for key, value := range cfg.Headers {
		headers[key] = value
	}
	if cfg.Authorization != "" {
		value := cfg.Authorization
		if !strings.Contains(value, " ") {
			value = "Bearer " + value
		}
		headers["Authorization"] = value
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return &http.Client{Transport: headerTransport{base: http.DefaultTransport, headers: headers}, Timeout: timeout}
}

func mergeEnv(overrides map[string]string) []string {
	values := map[string]string{}
	for _, item := range os.Environ() {
		if index := strings.IndexByte(item, '='); index >= 0 {
			values[item[:index]] = item[index+1:]
		}
	}
	for key, value := range overrides {
		values[key] = value
	}
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	out := make([]string, 0, len(keys))
	for _, key := range keys {
		out = append(out, key+"="+values[key])
	}
	return out
}

// --- tools.Registry bridge ------------------------------------------------

// RegisterInto injects this server's tools into a *tools.Registry so the
// agent's tool loop can dispatch them. Each tool is exposed with its server-
// qualified name (prefix "mcp_<serverID>__") to avoid collisions with built-in
// tools, and the handler forwards the call back to the MCP server.
func (s *Server) RegisterInto(reg *tools.Registry) {
	for _, t := range s.Tools() {
		qualified := "mcp__" + normalizeToolName(s.cfg.ID) + "__" + normalizeToolName(t.Name)
		desc := t.Description
		if desc == "" {
			desc = "MCP tool " + t.Name + " from " + s.cfg.Name
		}
		params := schemaToMap(t.InputSchema)
		def := llm.ToolDef{Function: llm.ToolFunction{
			Name: qualified, Description: desc, Parameters: params,
		}}
		serverTool := t
		reg.Register(def, func(ctx context.Context, argsJSON string) tools.Result {
			args := jsonToMap(argsJSON)
			out, err := s.CallTool(ctx, serverTool.Name, args)
			if err != nil {
				return tools.Result{OK: false, Output: err.Error()}
			}
			return tools.Result{OK: true, Output: out}
		})
	}
}

func normalizeToolName(value string) string {
	var out []rune
	for _, r := range value {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_':
			out = append(out, r)
		default:
			out = append(out, '_')
		}
	}
	return string(out)
}

// schemaToMap coerces an mcp.Tool InputSchema (any) into the
// map[string]any the llm.ToolFunction expects. If the schema is not a map it
// returns a minimal object schema so the tool is still callable.
func schemaToMap(schema any) map[string]any {
	if m, ok := schema.(map[string]any); ok {
		return m
	}
	return map[string]any{"type": "object", "properties": map[string]any{}}
}

// jsonToMap parses a JSON arguments string into a map[string]any; an empty or
// invalid string yields an empty map so the call still goes through.
func jsonToMap(s string) map[string]any {
	out := map[string]any{}
	if s == "" {
		return out
	}
	var v map[string]any
	if err := json.Unmarshal([]byte(s), &v); err == nil {
		return v
	}
	return out
}
