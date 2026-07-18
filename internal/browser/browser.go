package browser

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

type Status struct {
	ChromePath  string `json:"chromePath,omitempty"`
	ProfilePath string `json:"profilePath"`
	Running     bool   `json:"running"`
}

func ProfileDir() string {
	base, err := os.UserConfigDir()
	if err != nil {
		base = "."
	}
	return filepath.Join(base, "Codex", "browser-profile")
}

func DetectBrowser() string {
	if runtime.GOOS == "windows" {
		for _, base := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), os.Getenv("LocalAppData")} {
			if base == "" {
				continue
			}
			for _, rel := range []string{
				filepath.Join("Google", "Chrome", "Application", "chrome.exe"),
				filepath.Join("Microsoft", "Edge", "Application", "msedge.exe"),
			} {
				path := filepath.Join(base, rel)
				if st, err := os.Stat(path); err == nil && !st.IsDir() {
					return path
				}
			}
		}
	}
	for _, name := range []string{"chrome", "google-chrome", "chromium", "msedge"} {
		if path, err := exec.LookPath(name); err == nil {
			return path
		}
	}
	return ""
}

func EnsureProfile() (string, error) {
	dir := ProfileDir()
	return dir, os.MkdirAll(dir, 0o755)
}

func ClearData() error {
	return os.RemoveAll(ProfileDir())
}

func OpenManaged(url, downloads string) error {
	browser := DetectBrowser()
	if browser == "" {
		return fmt.Errorf("no Chrome/Edge installation detected")
	}
	profile, err := EnsureProfile()
	if err != nil {
		return err
	}
	args := []string{
		"--user-data-dir=" + profile,
		"--no-first-run",
		"--no-default-browser-check",
	}
	if downloads != "" {
		args = append(args, "--download-default-directory="+downloads)
	}
	if strings.TrimSpace(url) != "" {
		args = append(args, url)
	}
	cmd := exec.Command(browser, args...)
	return cmd.Start()
}

func StatusInfo() Status {
	return Status{
		ChromePath:  DetectBrowser(),
		ProfilePath: ProfileDir(),
	}
}
