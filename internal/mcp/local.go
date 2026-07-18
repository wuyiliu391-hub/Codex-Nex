package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"

	"Codex/internal/store"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

type LocalCallbacks struct {
	ListProjects func() []store.Project
	ListSessions func() []store.Session
	OpenPath     func(string) error
}

type LocalStatus struct {
	Running bool   `json:"running"`
	Host    string `json:"host"`
	Port    int    `json:"port"`
	URL     string `json:"url,omitempty"`
	Error   string `json:"error,omitempty"`
}

type LocalServer struct {
	mu       sync.Mutex
	server   *http.Server
	listener net.Listener
	status   LocalStatus
}

func NewLocalServer() *LocalServer {
	return &LocalServer{status: LocalStatus{Host: "127.0.0.1"}}
}

func (s *LocalServer) Start(port int, callbacks LocalCallbacks) (LocalStatus, error) {
	if port < 1 || port > 65535 {
		return LocalStatus{}, fmt.Errorf("invalid MCP server port %d", port)
	}
	if callbacks.ListProjects == nil || callbacks.ListSessions == nil || callbacks.OpenPath == nil {
		return LocalStatus{}, errors.New("local MCP callbacks are incomplete")
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listener != nil && s.status.Port == port {
		return s.status, nil
	}
	if err := s.stopLocked(context.Background()); err != nil {
		return s.status, err
	}

	listener, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		s.status = LocalStatus{Host: "127.0.0.1", Port: port, Error: err.Error()}
		return s.status, err
	}
	mcpServer := mcpsdk.NewServer(&mcpsdk.Implementation{Name: "codex-desktop", Version: "1.0.0"}, nil)
	registerLocalTools(mcpServer, callbacks)
	handler := mcpsdk.NewStreamableHTTPHandler(func(*http.Request) *mcpsdk.Server { return mcpServer }, &mcpsdk.StreamableHTTPOptions{
		JSONResponse: true,
	})
	mux := http.NewServeMux()
	mux.Handle("/mcp", handler)
	httpServer := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	s.server = httpServer
	s.listener = listener
	s.status = LocalStatus{
		Running: true,
		Host:    "127.0.0.1",
		Port:    port,
		URL:     fmt.Sprintf("http://127.0.0.1:%d/mcp", port),
	}
	go func() {
		if serveErr := httpServer.Serve(listener); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			s.mu.Lock()
			s.status.Running = false
			s.status.Error = serveErr.Error()
			s.mu.Unlock()
		}
	}()
	return s.status, nil
}

func (s *LocalServer) Stop(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.stopLocked(ctx)
}

func (s *LocalServer) stopLocked(ctx context.Context) error {
	if s.server == nil {
		s.status.Running = false
		return nil
	}
	shutdownCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	err := s.server.Shutdown(shutdownCtx)
	s.server = nil
	s.listener = nil
	s.status.Running = false
	if err != nil {
		s.status.Error = err.Error()
	}
	return err
}

func (s *LocalServer) Status() LocalStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.status
}

type OpenPathInput struct {
	Path string `json:"path" jsonschema:"Absolute file path or http/https URL to open"`
}

func registerLocalTools(server *mcpsdk.Server, callbacks LocalCallbacks) {
	mcpsdk.AddTool(server, &mcpsdk.Tool{
		Name:        "list_projects",
		Description: "List projects configured in Codex Desktop.",
	}, func(context.Context, *mcpsdk.CallToolRequest, struct{}) (*mcpsdk.CallToolResult, any, error) {
		return jsonToolResult(callbacks.ListProjects())
	})
	mcpsdk.AddTool(server, &mcpsdk.Tool{
		Name:        "list_sessions",
		Description: "List task sessions configured in Codex Desktop without message bodies.",
	}, func(context.Context, *mcpsdk.CallToolRequest, struct{}) (*mcpsdk.CallToolResult, any, error) {
		return jsonToolResult(callbacks.ListSessions())
	})
	mcpsdk.AddTool(server, &mcpsdk.Tool{
		Name:        "open_path",
		Description: "Open a local path or http/https URL with the configured desktop destination.",
	}, func(_ context.Context, _ *mcpsdk.CallToolRequest, input OpenPathInput) (*mcpsdk.CallToolResult, any, error) {
		if input.Path == "" {
			return nil, nil, errors.New("path is required")
		}
		if err := callbacks.OpenPath(input.Path); err != nil {
			return nil, nil, err
		}
		return &mcpsdk.CallToolResult{Content: []mcpsdk.Content{&mcpsdk.TextContent{Text: "opened " + input.Path}}}, nil, nil
	})
}

func jsonToolResult(value any) (*mcpsdk.CallToolResult, any, error) {
	data, err := json.Marshal(value)
	if err != nil {
		return nil, nil, err
	}
	return &mcpsdk.CallToolResult{Content: []mcpsdk.Content{&mcpsdk.TextContent{Text: string(data)}}}, nil, nil
}
