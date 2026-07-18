package envload

import (
	"os"
	"os/exec"
	"strings"
	"syscall"
)

// LoadUserShellEnv merges environment variables from a login PowerShell
// into the current process. GUI apps on Windows start with a stripped PATH.
//
// Values are emitted with a unique separator so that '=' or trailing
// whitespace inside a value (legal on Windows) cannot corrupt the parse.
func LoadUserShellEnv() error {
	const sep = "\x1f"
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command",
		"$s=[char]31; "+
			"[Environment]::GetEnvironmentVariables('User').GetEnumerator() | ForEach-Object { $_.Key + $s + $_.Value }; "+
			"[Environment]::GetEnvironmentVariables('Machine').GetEnumerator() | ForEach-Object { $_.Key + $s + $_.Value }")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.Output()
	if err != nil {
		return err
	}
	merged := map[string]string{}
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" {
			continue
		}
		k, v, ok := strings.Cut(line, sep)
		if !ok || k == "" {
			continue
		}
		// Prefer User over Machine when both appear (User listed first above).
		if _, exists := merged[k]; !exists {
			merged[k] = v
		}
	}
	// Rebuild PATH: UserPath + MachinePath + existing extras
	userPath := merged["Path"]
	if userPath == "" {
		userPath = merged["PATH"]
	}
	if userPath != "" {
		cur := os.Getenv("Path")
		if cur == "" {
			cur = os.Getenv("PATH")
		}
		os.Setenv("Path", mergePath(userPath, cur))
		os.Setenv("PATH", os.Getenv("Path"))
	}
	for k, v := range merged {
		if strings.EqualFold(k, "Path") || strings.EqualFold(k, "PATH") {
			continue
		}
		if os.Getenv(k) == "" {
			_ = os.Setenv(k, v)
		}
	}
	return nil
}

func mergePath(primary, secondary string) string {
	seen := map[string]bool{}
	var parts []string
	for _, p := range strings.Split(primary+";"+secondary, ";") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		key := strings.ToLower(p)
		if seen[key] {
			continue
		}
		seen[key] = true
		parts = append(parts, p)
	}
	return strings.Join(parts, ";")
}
