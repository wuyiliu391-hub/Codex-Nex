package plugin

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"Codex/internal/store"

	"github.com/google/uuid"
)

var manifestNames = []string{
	filepath.Join(".anybox-plugin", "plugin.json"),
	"plugin.json",
	filepath.Join(".codex-plugin", "plugin.json"),
}

type Manifest struct {
	Name        string        `json:"name"`
	Version     string        `json:"version"`
	Description string        `json:"description"`
	Keywords    []string      `json:"keywords"`
	MCPServers  []ManifestMCP `json:"mcpServers"`
	Skills      any           `json:"skills"`
	Homepage    string        `json:"homepage"`
	Repository  string        `json:"repository"`
}

type ManifestMCP struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Runtime     map[string]any `json:"runtime"`
}

type InstallResult struct {
	Plugin store.PluginEntry `json:"plugin"`
	Root   string            `json:"root"`
}

func InstallDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, "Codex", "plugins", "installed")
	return dir, os.MkdirAll(dir, 0o755)
}

func Discover(roots ...string) ([]store.PluginEntry, error) {
	var out []store.PluginEntry
	seen := map[string]bool{}
	for _, root := range roots {
		if root == "" {
			continue
		}
		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, ent := range entries {
			if !ent.IsDir() {
				continue
			}
			dir := filepath.Join(root, ent.Name())
			manifest, manifestPath, err := readManifest(dir)
			if err != nil {
				continue
			}
			id := strings.ToLower(strings.TrimSpace(manifest.Name))
			if id == "" {
				id = strings.ToLower(ent.Name())
			}
			if seen[id] {
				continue
			}
			seen[id] = true
			out = append(out, store.PluginEntry{
				ID: id, Name: manifest.Name, Desc: manifest.Description,
				Installed: true, Enabled: false, Tag: firstTag(manifest.Keywords),
				LogoLetter: firstLetter(manifest.Name), Source: "local",
				Version: manifest.Version, Manifest: manifestPath,
				MCPServers: mcpIDs(manifest),
			})
		}
	}
	return out, nil
}

func InstallFromDir(src string) (InstallResult, error) {
	manifest, _, err := readManifest(src)
	if err != nil {
		return InstallResult{}, err
	}
	id := strings.ToLower(strings.TrimSpace(manifest.Name))
	if id == "" {
		id = strings.ToLower(filepath.Base(src))
	}
	root, err := InstallDir()
	if err != nil {
		return InstallResult{}, err
	}
	dest := filepath.Join(root, id)
	if err := copyDir(src, dest); err != nil {
		return InstallResult{}, err
	}
	entry := store.PluginEntry{
		ID: id, Name: manifest.Name, Desc: manifest.Description,
		Installed: true, Enabled: true, Tag: firstTag(manifest.Keywords),
		LogoLetter: firstLetter(manifest.Name), Source: "installed",
		Version: manifest.Version, Manifest: filepath.Join(dest, "plugin.json"),
		MCPServers: mcpIDs(manifest),
	}
	return InstallResult{Plugin: entry, Root: dest}, nil
}

func Uninstall(id string) error {
	root, err := InstallDir()
	if err != nil {
		return err
	}
	dest := filepath.Join(root, id)
	return os.RemoveAll(dest)
}

func Enable(st *store.Store, id string, enabled bool) (store.PluginEntry, error) {
	plugins := st.Plugins()
	for i, p := range plugins {
		if p.ID != id {
			continue
		}
		plugins[i].Enabled = enabled
		plugins[i].Installed = plugins[i].Installed || enabled
		if err := st.SavePlugins(plugins); err != nil {
			return p, err
		}
		return plugins[i], nil
	}
	return store.PluginEntry{}, fmt.Errorf("plugin %q not found", id)
}

func UpsertCatalog(st *store.Store, entries []store.PluginEntry) error {
	existing := map[string]store.PluginEntry{}
	for _, p := range st.Plugins() {
		existing[p.ID] = p
	}
	for _, e := range entries {
		if e.ID == "" {
			e.ID = uuid.NewString()
		}
		if old, ok := existing[e.ID]; ok {
			e.Enabled = old.Enabled
			e.Installed = old.Installed || e.Installed
		}
		existing[e.ID] = e
	}
	out := make([]store.PluginEntry, 0, len(existing))
	for _, p := range existing {
		out = append(out, p)
	}
	return st.SavePlugins(out)
}

func readManifest(dir string) (Manifest, string, error) {
	for _, rel := range manifestNames {
		path := filepath.Join(dir, rel)
		b, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var m Manifest
		if err := json.Unmarshal(b, &m); err != nil {
			return Manifest{}, "", err
		}
		if strings.TrimSpace(m.Name) == "" {
			m.Name = filepath.Base(dir)
		}
		return m, path, nil
	}
	return Manifest{}, "", errors.New("plugin manifest not found")
}

func mcpIDs(m Manifest) []string {
	out := make([]string, 0, len(m.MCPServers))
	for _, s := range m.MCPServers {
		id := s.ID
		if id == "" {
			id = s.Name
		}
		if id != "" {
			out = append(out, id)
		}
	}
	return out
}

func firstTag(keywords []string) string {
	if len(keywords) > 0 && keywords[0] != "" {
		return keywords[0]
	}
	return "Plugins"
}

func firstLetter(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "P"
	}
	return strings.ToUpper(name[:1])
}

func copyDir(src, dest string) error {
	if err := os.RemoveAll(dest); err != nil {
		return err
	}
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dest, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		return os.WriteFile(target, b, info.Mode())
	})
}

// Diagnose performs a lightweight package validation.
func Diagnose(dir string) (string, error) {
	m, path, err := readManifest(dir)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("ok %s@%s (%s) scanned at %d", m.Name, m.Version, path, time.Now().UnixMilli()), nil
}
