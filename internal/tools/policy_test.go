package tools

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestStrictSandboxBlocksShell(t *testing.T) {
	exec := &Executor{WorkDir: t.TempDir(), Sandbox: "strict", Shell: "cmd"}
	result := exec.Run(context.Background(), "shell", `{"command":"echo hi"}`)
	if result.OK || !result.Denied {
		t.Fatalf("expected shell denied in strict sandbox: %+v", result)
	}
}

func TestWriteApprovalDenied(t *testing.T) {
	dir := t.TempDir()
	exec := &Executor{
		WorkDir: dir, Sandbox: "relaxed", ApprovalPolicy: "ask",
		Approve: func(ctx context.Context, req ApprovalRequest) (bool, error) {
			return false, nil
		},
	}
	result := exec.Run(context.Background(), "write_file", `{"path":"a.txt","content":"hello"}`)
	if result.OK || !result.Denied {
		t.Fatalf("expected write denied: %+v", result)
	}
	if _, err := os.Stat(filepath.Join(dir, "a.txt")); !os.IsNotExist(err) {
		t.Fatal("denied write should not create file")
	}
}

func TestAutoApprovesShellButStillGatesWrite(t *testing.T) {
	dir := t.TempDir()
	asked := 0
	exec := &Executor{
		WorkDir: dir, Sandbox: "relaxed", ApprovalPolicy: "auto", Shell: "cmd",
		Approve: func(ctx context.Context, req ApprovalRequest) (bool, error) {
			asked++
			return true, nil
		},
	}
	// shell should auto-run without approval under auto policy
	_ = exec.Run(context.Background(), "shell", `{"command":"echo hi"}`)
	if asked != 0 {
		t.Fatalf("shell should not request approval under auto, asked=%d", asked)
	}
	// write still requests approval
	_ = exec.Run(context.Background(), "write_file", `{"path":"a.txt","content":"hello"}`)
	if asked != 1 {
		t.Fatalf("write should request approval under auto, asked=%d", asked)
	}
}

func TestHooksBeforeFailureBlocksTool(t *testing.T) {
	exec := &Executor{
		WorkDir: t.TempDir(), Sandbox: "relaxed", ApprovalPolicy: "full", Shell: "cmd",
		RunHooks: func(ctx context.Context, event, tool, cwd, payload string) error {
			if event == "before_tool" {
				return context.Canceled
			}
			return nil
		},
	}
	result := exec.Run(context.Background(), "shell", `{"command":"echo hi"}`)
	if result.OK {
		t.Fatalf("before hook failure should block tool: %+v", result)
	}
}
