package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// FileEntry describes a file or directory under a working directory.
type FileEntry struct {
	Name        string `json:"name"`
	Path        string `json:"path"`        // relative to cwd, slash-separated
	AbsPath     string `json:"absPath"`
	IsDirectory bool   `json:"isDirectory"`
	Ext         string `json:"ext"`
}

// maxReadFileBytes caps the size of a single ReadFile response at 1 MiB so a
// huge artefact cannot OOM the renderer or stall the IPC bridge.
const maxReadFileBytes = 1 << 20

// ignoredDirNames are directory names skipped by ListFiles because they are
// almost never useful to browse from the side pane and tend to be huge.
var ignoredDirNames = map[string]struct{}{
	"node_modules": {},
	"dist":         {},
	"build":        {},
	"out":          {},
	"target":       {},
	".git":         {},
	".idea":        {},
	".vscode":      {},
	"vendor":       {},
}

// ListFiles lists files and directories under cwd/dir. Hidden entries (those
// with a leading dot) and common ignored directories are skipped. The result
// is sorted with directories first, then by name. Path is relative to cwd
// using forward slashes for cross-platform stability on the frontend.
func (a *App) ListFiles(cwd string, dir string) ([]FileEntry, error) {
	if cwd == "" {
		return nil, fmt.Errorf("cwd is required")
	}
	root := cwd
	if dir != "" && dir != "." {
		root = filepath.Join(cwd, dir)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	out := make([]FileEntry, 0, len(entries))
	for _, ent := range entries {
		name := ent.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		if ent.IsDir() {
			if _, skip := ignoredDirNames[name]; skip {
				continue
			}
		}
		abs := filepath.Join(root, name)
		rel, relErr := filepath.Rel(cwd, abs)
		if relErr != nil {
			rel = name
		}
		out = append(out, FileEntry{
			Name:        name,
			Path:        filepath.ToSlash(rel),
			AbsPath:     abs,
			IsDirectory: ent.IsDir(),
			Ext:         filepath.Ext(name),
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].IsDirectory != out[j].IsDirectory {
			return out[i].IsDirectory
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

// ReadFile reads the file at absPath and returns its contents as a string.
// Files larger than maxReadFileBytes are rejected to protect the renderer.
func (a *App) ReadFile(absPath string) (string, error) {
	if absPath == "" {
		return "", fmt.Errorf("absPath is required")
	}
	info, err := os.Stat(absPath)
	if err != nil {
		return "", err
	}
	if info.IsDir() {
		return "", fmt.Errorf("path is a directory: %s", absPath)
	}
	if info.Size() > maxReadFileBytes {
		return "", fmt.Errorf("file too large (%d bytes, max %d)", info.Size(), maxReadFileBytes)
	}
	b, err := os.ReadFile(absPath)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// WriteFile writes content to absPath, creating parent directories as needed.
// The file is written with 0o644 permissions, matching the rest of the codebase.
func (a *App) WriteFile(absPath string, content string) error {
	if absPath == "" {
		return fmt.Errorf("absPath is required")
	}
	if err := os.MkdirAll(filepath.Dir(absPath), 0o755); err != nil {
		return err
	}
	return os.WriteFile(absPath, []byte(content), 0o644)
}
