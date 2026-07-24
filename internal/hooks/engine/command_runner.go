package engine

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"time"
)

// ConfiguredHandler is a fully resolved hook handler ready for execution.
type ConfiguredHandler struct {
	EventName    string  `json:"eventName"`
	Matcher      *string `json:"matcher,omitempty"`
	Command      string  `json:"command"`
	CommandWindows *string `json:"commandWindows,omitempty"`
	TimeoutSec   int     `json:"timeoutSec"`
	SourcePath   string  `json:"sourcePath"`
	DisplayOrder int     `json:"displayOrder"`
	Env          map[string]string `json:"env,omitempty"`
}

// CommandRunner executes hook commands and captures their output.
type CommandRunner struct{}

// CommandRunResult contains the result of running a command hook.
type CommandRunResult struct {
	Stdout   string
	Stderr   string
	ExitCode int
	Duration time.Duration
	Error    error
}

// RunCommand executes a shell command with the given input and environment.
func (r *CommandRunner) RunCommand(ctx context.Context, handler *ConfiguredHandler, inputJSON string, cwd string) (*CommandRunResult, error) {
	started := time.Now()

	shell := detectShell(handler.Command)
	args := buildArgs(shell, handler.Command)

	cmd := exec.CommandContext(ctx, shell, args...)
	cmd.Dir = cwd
	cmd.Env = os.Environ()

	// Add hook-specific environment variables
	cmd.Env = append(cmd.Env,
		fmt.Sprintf("CODEX_HOOK_EVENT=%s", handler.EventName),
	)

	if handler.Matcher != nil {
		cmd.Env = append(cmd.Env, fmt.Sprintf("CODEX_HOOK_MATCHER=%s", *handler.Matcher))
	}

	for key, value := range handler.Env {
		cmd.Env = append(cmd.Env, fmt.Sprintf("%s=%s", key, value))
	}

	// Set up I/O
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return &CommandRunResult{Duration: time.Since(started)}, err
	}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return &CommandRunResult{Duration: time.Since(started)}, err
	}

	stderr, err := cmd.StderrPipe()
	if err != nil {
		return &CommandRunResult{Duration: time.Since(started)}, err
	}

	// Start process
	if err := cmd.Start(); err != nil {
		return &CommandRunResult{Duration: time.Since(started)}, err
	}

	// Write input to stdin
	go func() {
		defer stdin.Close()
		if inputJSON != "" {
			_, _ = stdin.Write([]byte(inputJSON))
		}
	}()

	// Capture output
	var stdoutBuf, stderrBuf bytes.Buffer
	go func() {
		_, _ = io.Copy(&stdoutBuf, stdout)
	}()
	go func() {
		_, _ = io.Copy(&stderrBuf, stderr)
	}()

	// Wait for completion
	err = cmd.Wait()

	duration := time.Since(started)

	result := &CommandRunResult{
		Stdout:   strings.TrimSpace(stdoutBuf.String()),
		Stderr:   strings.TrimSpace(stderrBuf.String()),
		ExitCode: cmd.ProcessState.ExitCode(),
		Duration: duration,
		Error:    err,
	}

	// Truncate long outputs
	const maxOutputBytes = 50_000
	if len(result.Stdout) > maxOutputBytes {
		result.Stdout = result.Stdout[:maxOutputBytes] + "\n...[truncated]"
	}
	if len(result.Stderr) > maxOutputBytes {
		result.Stderr = result.Stderr[:maxOutputBytes] + "\n...[truncated]"
	}

	return result, nil
}

// detectShell chooses the appropriate shell for the current platform.
func detectShell(command string) string {
	if strings.Contains(command, "powershell") || strings.Contains(command, "pwsh") {
		return "powershell.exe"
	}

	// Check if it looks like a bash/shell command
	if strings.Contains(command, "/bin/bash") || strings.Contains(command, "/bin/sh") || strings.Contains(command, "bash -c") || strings.HasPrefix(command, "/bin/") {
		return "/bin/sh"
	}

	switch runtime.GOOS {
	case "windows":
		return "cmd.exe"
	case "darwin":
		return "/bin/zsh"
	default:
		return "/bin/bash"
	}
}

// buildArgs constructs shell arguments for executing a command.
func buildArgs(shell, command string) []string {
	switch shell {
	case "powershell.exe", "cmd.exe":
		return []string{"-NoProfile", "-NonInteractive", shell == "cmd.exe" ? "/C" : "/C", command}
	case "/bin/bash", "/bin/zsh":
		return []string{"-c", command}
	default:
		return []string{"-c", command}
	}
}
