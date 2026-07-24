package store

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

var dataDirOverride struct {
	sync.RWMutex
	value string
}

func DataDir() string {
	if dir := strings.TrimSpace(os.Getenv("CODEX_HOME")); dir != "" {
		return cleanPath(dir)
	}
	dataDirOverride.RLock()
	dir := dataDirOverride.value
	dataDirOverride.RUnlock()
	if strings.TrimSpace(dir) != "" {
		return cleanPath(dir)
	}
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		home = "."
	}
	return cleanPath(filepath.Join(home, ".codex-desktop"))
}

func SessionsDir() string {
	return SessionsDirFor(DataDir())
}

func SessionFile(id string) string {
	return SessionFileFor(DataDir(), id)
}

func SessionEventsFile(id string) string {
	return SessionEventsFileFor(DataDir(), id)
}

func EventsDir() string {
	return EventsDirFor(DataDir())
}

func StateFile() string {
	return StateFileFor(DataDir())
}

func SettingsFile() string {
	return filepath.Join(DataDir(), "settings.json")
}

func SetDataDir(dir string) {
	dataDirOverride.Lock()
	dataDirOverride.value = strings.TrimSpace(dir)
	dataDirOverride.Unlock()
}

func LegacyDir() string {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		home = "."
	}
	return cleanPath(filepath.Join(home, ".codex"))
}

func DetectLegacy() (string, bool) {
	legacy := LegacyDir()
	if samePath(legacy, DataDir()) {
		return legacy, false
	}
	info, err := os.Stat(legacy)
	if err != nil || !info.IsDir() {
		return legacy, false
	}
	entries, err := os.ReadDir(legacy)
	if err != nil || len(entries) == 0 {
		return legacy, false
	}
	return legacy, true
}

func MigrateFrom(src string) error {
	src = strings.TrimSpace(src)
	if src == "" {
		src = LegacyDir()
	}
	src = cleanPath(src)
	dst := DataDir()
	if samePath(src, dst) {
		return nil
	}
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return os.ErrInvalid
	}
	return copyDir(src, dst)
}

func StateFileFor(dir string) string {
	return filepath.Join(cleanPath(dir), "state.json")
}

func SessionsDirFor(dir string) string {
	return filepath.Join(cleanPath(dir), "sessions")
}

func SessionFileFor(dir, id string) string {
	return filepath.Join(SessionsDirFor(dir), id+".json")
}

func SessionEventsFileFor(dir, id string) string {
	return filepath.Join(EventsDirFor(dir), id+".jsonl")
}

func EventsDirFor(dir string) string {
	return filepath.Join(cleanPath(dir), "events")
}

func SettingsFileFor(dir string) string {
	return filepath.Join(cleanPath(dir), "settings.json")
}

func cleanPath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		path = "."
	}
	if abs, err := filepath.Abs(path); err == nil {
		return filepath.Clean(abs)
	}
	return filepath.Clean(path)
}

func samePath(a, b string) bool {
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}

func copyDir(src, dst string) error {
	return filepath.WalkDir(src, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return os.MkdirAll(dst, 0o755)
		}
		target := filepath.Join(dst, rel)
		if entry.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		if _, err := os.Stat(target); err == nil {
			return nil
		} else if !os.IsNotExist(err) {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		return copyFile(path, target, info.Mode())
	})
}

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode.Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}
