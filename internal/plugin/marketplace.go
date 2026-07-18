package plugin

import (
	"archive/zip"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	maxZipBytes = 80 << 20 // 80 MiB
	maxZipFiles = 5000
	httpTimeout = 60 * time.Second
)

// InstallFromZIP extracts a plugin archive into the install dir after validating
// the package contains a recognized plugin manifest. Paths are sandbox-checked.
func InstallFromZIP(zipPath string) (InstallResult, error) {
	st, err := os.Stat(zipPath)
	if err != nil {
		return InstallResult{}, err
	}
	if st.Size() > maxZipBytes {
		return InstallResult{}, fmt.Errorf("zip exceeds size limit (%d bytes)", maxZipBytes)
	}
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return InstallResult{}, err
	}
	defer r.Close()
	if len(r.File) > maxZipFiles {
		return InstallResult{}, fmt.Errorf("zip has too many entries")
	}

	tmp, err := os.MkdirTemp("", "codex-plugin-*")
	if err != nil {
		return InstallResult{}, err
	}
	defer os.RemoveAll(tmp)

	for _, f := range r.File {
		if err := extractZipEntry(tmp, f); err != nil {
			return InstallResult{}, err
		}
	}

	// support either root-level manifest or single top-level folder
	src := tmp
	if _, _, err := readManifest(tmp); err != nil {
		entries, _ := os.ReadDir(tmp)
		if len(entries) == 1 && entries[0].IsDir() {
			src = filepath.Join(tmp, entries[0].Name())
		}
	}
	return InstallFromDir(src)
}

func extractZipEntry(dest string, f *zip.File) error {
	name := filepath.Clean(f.Name)
	if name == "." || name == ".." || strings.HasPrefix(name, "..") {
		return fmt.Errorf("invalid zip path: %s", f.Name)
	}
	// reject absolute and drive-letter paths
	if filepath.IsAbs(name) || strings.Contains(name, ":") {
		return fmt.Errorf("absolute zip path rejected: %s", f.Name)
	}
	target := filepath.Join(dest, name)
	rel, err := filepath.Rel(dest, target)
	if err != nil || strings.HasPrefix(rel, "..") {
		return fmt.Errorf("zip path escapes destination: %s", f.Name)
	}
	if f.FileInfo().IsDir() {
		return os.MkdirAll(target, 0o755)
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, f.Mode())
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, io.LimitReader(rc, maxZipBytes))
	return err
}

// InstallFromURL downloads an HTTPS zip and installs it.
func InstallFromURL(rawURL string) (InstallResult, error) {
	if !strings.HasPrefix(rawURL, "https://") {
		return InstallResult{}, fmt.Errorf("only https plugin downloads allowed")
	}
	client := &http.Client{Timeout: httpTimeout}
	resp, err := client.Get(rawURL)
	if err != nil {
		return InstallResult{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return InstallResult{}, fmt.Errorf("download failed: HTTP %d", resp.StatusCode)
	}
	tmp, err := os.CreateTemp("", "codex-plugin-*.zip")
	if err != nil {
		return InstallResult{}, err
	}
	defer os.Remove(tmp.Name())
	n, err := io.Copy(tmp, io.LimitReader(resp.Body, maxZipBytes+1))
	tmp.Close()
	if err != nil {
		return InstallResult{}, err
	}
	if n > maxZipBytes {
		return InstallResult{}, fmt.Errorf("download exceeds size limit")
	}
	return InstallFromZIP(tmp.Name())
}

// BuiltinMarketplace returns curated local plugin sources under the studio tree.
func BuiltinMarketplace(studioRoot string) []storePluginRef {
	root := filepath.Join(studioRoot, "plugins", "Anybox-Plugins")
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	var out []storePluginRef
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(root, e.Name())
		m, _, err := readManifest(dir)
		if err != nil {
			continue
		}
		out = append(out, storePluginRef{
			ID: strings.ToLower(m.Name), Name: m.Name, Version: m.Version,
			Description: m.Description, Path: dir, Source: "marketplace",
		})
	}
	return out
}

type storePluginRef struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Version     string `json:"version"`
	Description string `json:"description"`
	Path        string `json:"path"`
	Source      string `json:"source"`
}

// InstallMarketplaceItem installs a discovered local marketplace plugin by id.
func InstallMarketplaceItem(studioRoot, id string) (InstallResult, error) {
	for _, item := range BuiltinMarketplace(studioRoot) {
		if item.ID == id || strings.EqualFold(item.Name, id) {
			return InstallFromDir(item.Path)
		}
	}
	return InstallResult{}, fmt.Errorf("marketplace plugin %q not found", id)
}
