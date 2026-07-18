package hooks

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"time"

	"Codex/internal/store"
)

type Service struct {
	Store *store.Store
	Shell string
}

type Result struct {
	HookID   string `json:"hookId"`
	Name     string `json:"name"`
	Output   string `json:"output,omitempty"`
	Duration int64  `json:"durationMs"`
}

func (s *Service) Run(ctx context.Context, event, tool, cwd, payload string) ([]Result, error) {
	var results []Result
	for _, hook := range s.Store.Hooks() {
		if !hook.Enabled || hook.Event != event || (hook.Tool != "" && hook.Tool != tool) {
			continue
		}
		result, err := s.runOne(ctx, hook, tool, cwd, payload)
		results = append(results, result)
		if err != nil {
			return results, err
		}
	}
	return results, nil
}

func (s *Service) Test(ctx context.Context, hook store.HookEntry) (store.HookEntry, error) {
	if strings.TrimSpace(hook.Command) == "" {
		return hook, fmt.Errorf("hook command is required")
	}
	_, err := s.runOne(ctx, hook, "test", hook.CWD, "{}")
	for _, item := range s.Store.Hooks() {
		if item.ID == hook.ID {
			return item, err
		}
	}
	return hook, err
}

func (s *Service) runOne(parent context.Context, hook store.HookEntry, tool, cwd, payload string) (Result, error) {
	started := time.Now()
	ctx, cancel := context.WithTimeout(parent, 30*time.Second)
	defer cancel()

	cmd := shellCommand(ctx, s.Shell, hook.Command)
	if hook.CWD != "" {
		cmd.Dir = hook.CWD
	} else if cwd != "" {
		cmd.Dir = cwd
	}
	cmd.Env = append(os.Environ(),
		"CODEX_HOOK_EVENT="+hook.Event,
		"CODEX_HOOK_TOOL="+tool,
		"CODEX_HOOK_PAYLOAD="+payload,
	)
	if runtime.GOOS == "windows" {
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	}
	var output bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &output
	err := cmd.Run()
	text := strings.TrimSpace(output.String())
	if len(text) > 20_000 {
		text = text[:20_000] + "\n...[truncated]"
	}

	hook.LastRun = time.Now().UnixMilli()
	if err != nil {
		hook.LastError = strings.TrimSpace(text + "\n" + err.Error())
	} else {
		hook.LastError = ""
	}
	if _, saveErr := s.Store.UpsertHook(hook); saveErr != nil && err == nil {
		err = saveErr
	}
	result := Result{HookID: hook.ID, Name: hook.Name, Output: text, Duration: time.Since(started).Milliseconds()}
	if err != nil {
		return result, fmt.Errorf("hook %q failed: %w", hook.Name, err)
	}
	return result, nil
}

func shellCommand(ctx context.Context, shell, command string) *exec.Cmd {
	switch shell {
	case "cmd":
		return exec.CommandContext(ctx, "cmd.exe", "/C", command)
	case "bash":
		return exec.CommandContext(ctx, "bash", "-lc", command)
	case "pwsh":
		return exec.CommandContext(ctx, "pwsh", "-NoProfile", "-NonInteractive", "-Command", command)
	default:
		return exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", command)
	}
}
