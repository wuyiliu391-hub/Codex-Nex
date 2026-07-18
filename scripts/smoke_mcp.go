//go:build ignore

package main

import (
	"context"
	"fmt"
	"os"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"Codex/internal/mcp"
)

// smoke_mcp verifies the MCP manager end-to-end against a stdio MCP server:
// connect, list tools, call a tool, confirm the result. The program
// self-spawns a child of itself (arg "serve") that runs an in-process go-sdk
// MCP server on stdio, so the manager's real CommandTransport path is
// exercised without an external binary.
func main() {
	ctx := context.Background()

	server := sdkmcp.NewServer(&sdkmcp.Implementation{Name: "echo-server", Version: "1.0.0"}, nil)
	sdkmcp.AddTool(server, &sdkmcp.Tool{
		Name:        "echo",
		Description: "echo back the message",
	}, func(ctx context.Context, req *sdkmcp.CallToolRequest, args struct {
		Msg string `json:"msg"`
	}) (*sdkmcp.CallToolResult, any, error) {
		return &sdkmcp.CallToolResult{
			Content: []sdkmcp.Content{&sdkmcp.TextContent{Text: "echo:" + args.Msg}},
		}, nil, nil
	})

	if len(os.Args) > 1 && os.Args[1] == "serve" {
		if err := server.Run(ctx, &sdkmcp.StdioTransport{}); err != nil {
			fmt.Fprintln(os.Stderr, "serve:", err)
			os.Exit(1)
		}
		return
	}

	mgr := mcp.NewManager()
	defer mgr.DisconnectAll()

	self, err := os.Executable()
	if err != nil {
		panic("os.Executable: " + err.Error())
	}
	srv, err := mgr.Connect(ctx, mcp.ServerConfig{
		ID: "echo", Name: "Echo MCP", Transport: "stdio",
		Command: self, Args: []string{"serve"},
	})
	if err != nil {
		panic("connect: " + err.Error())
	}

	names := srv.ToolNames()
	fmt.Println("discovered tools:", names)
	found := false
	for _, n := range names {
		if n == "echo" {
			found = true
		}
	}
	if !found {
		panic("echo tool not discovered")
	}

	out, err := srv.CallTool(ctx, "echo", map[string]any{"msg": "hello-mcp"})
	if err != nil {
		panic("calltool: " + err.Error())
	}
	if out != "echo:hello-mcp" {
		panic("unexpected result: " + out)
	}
	fmt.Println("smoke ok: mcp connect + list + call ->", out)
}
