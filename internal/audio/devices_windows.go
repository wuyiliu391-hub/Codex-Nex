//go:build windows

package audio

import (
	"context"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

func ListInputDevices() []string {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	// Use PowerShell MMDevice enumeration without extra dependencies.
	script := `Get-CimInstance Win32_SoundDevice | Select-Object -ExpandProperty Name`
	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.Output()
	if err != nil {
		return []string{"Default"}
	}
	lines := []string{"Default"}
	for _, line := range strings.Split(string(out), "\n") {
		name := strings.TrimSpace(line)
		if name == "" {
			continue
		}
		lines = append(lines, name)
	}
	return unique(lines)
}

func unique(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, v := range in {
		if seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}
