package mcp

import (
	"context"
	"testing"
	"time"

	"Codex/internal/store"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestLocalServerListProjects(t *testing.T) {
	server := NewLocalServer()
	status, err := server.Start(0, LocalCallbacks{})
	// port 0 is invalid by our validation; pick an ephemeral free-ish high port
	_ = status
	if err == nil {
		t.Fatal("expected invalid port error for 0")
	}

	port := 18765
	opened := []string{}
	status, err = server.Start(port, LocalCallbacks{
		ListProjects: func() []store.Project {
			return []store.Project{{ID: "p1", Name: "demo", Path: "C:/demo"}}
		},
		ListSessions: func() []store.Session {
			return []store.Session{{ID: "s1", Title: "task"}}
		},
		OpenPath: func(path string) error {
			opened = append(opened, path)
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer server.Stop(context.Background())
	if !status.Running || status.URL == "" {
		t.Fatalf("unexpected status: %+v", status)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	client := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "test", Version: "1.0.0"}, nil)
	session, err := client.Connect(ctx, &mcpsdk.StreamableClientTransport{Endpoint: status.URL}, nil)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer session.Close()

	tools, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(tools.Tools) < 3 {
		t.Fatalf("expected local tools, got %#v", tools.Tools)
	}

	result, err := session.CallTool(ctx, &mcpsdk.CallToolParams{Name: "list_projects", Arguments: map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Content) == 0 {
		t.Fatal("empty tool result")
	}
	_, err = session.CallTool(ctx, &mcpsdk.CallToolParams{Name: "open_path", Arguments: map[string]any{"path": "https://example.com"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(opened) != 1 || opened[0] != "https://example.com" {
		t.Fatalf("open path not invoked: %#v", opened)
	}
}
