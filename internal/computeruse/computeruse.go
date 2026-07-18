package computeruse

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

type Status struct {
	ChromePath string   `json:"chromePath,omitempty"`
	Allowlist  []string `json:"allowlist"`
	AnyApp     bool     `json:"anyApp"`
	Platform   string   `json:"platform"`
	OCR        string   `json:"ocr"`
}

func DetectChrome() string {
	if runtime.GOOS != "windows" {
		return ""
	}
	for _, base := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), os.Getenv("LocalAppData")} {
		if base == "" {
			continue
		}
		path := filepath.Join(base, "Google", "Chrome", "Application", "chrome.exe")
		if st, err := os.Stat(path); err == nil && !st.IsDir() {
			return path
		}
	}
	return ""
}

func OCRStatus() string {
	for _, candidate := range ocrDataCandidates() {
		if _, err := os.Stat(candidate); err == nil {
			return "tesseract-data-present"
		}
	}
	if path, err := execLookPath("tesseract"); err == nil && path != "" {
		return "tesseract-available"
	}
	if runtime.GOOS == "windows" {
		return "windows-ocr-preferred"
	}
	return "unavailable"
}

func ocrDataCandidates() []string {
	candidates := []string{
		filepath.Join("assets", "eng.traineddata"),
		"eng.traineddata",
	}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(dir, "assets", "eng.traineddata"),
			filepath.Join(dir, "eng.traineddata"),
			filepath.Join(dir, "resources", "eng.traineddata"),
		)
	}
	if wd, err := os.Getwd(); err == nil {
		candidates = append(candidates, filepath.Join(wd, "assets", "eng.traineddata"))
	}
	return candidates
}

func execLookPath(name string) (string, error) {
	return lookPath(name)
}

func NormalizeAllowlist(paths []string) []string {
	out := make([]string, 0, len(paths))
	seen := map[string]bool{}
	for _, p := range paths {
		abs, err := filepath.Abs(strings.TrimSpace(p))
		if err != nil || abs == "" {
			continue
		}
		key := strings.ToLower(abs)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, abs)
	}
	return out
}

func Allowed(target string, anyApp bool, allowlist []string) error {
	if anyApp {
		return nil
	}
	abs, err := filepath.Abs(target)
	if err != nil {
		return err
	}
	for _, allowed := range NormalizeAllowlist(allowlist) {
		if strings.EqualFold(allowed, abs) {
			return nil
		}
	}
	return fmt.Errorf("application %q is not in the computer-use allowlist", abs)
}
