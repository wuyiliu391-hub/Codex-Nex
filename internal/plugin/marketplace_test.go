package plugin

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func TestInstallFromZIP(t *testing.T) {
	src := t.TempDir()
	manifest := `{"name":"demo-plugin","version":"1.2.3","description":"test plugin"}`
	if err := os.WriteFile(filepath.Join(src, "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	zipPath := filepath.Join(t.TempDir(), "demo.zip")
	if err := writeZip(zipPath, map[string]string{
		"plugin.json": manifest,
		"readme.md":   "hello",
	}); err != nil {
		t.Fatal(err)
	}
	// isolate install dir via HOME/config override is hard; install into real install dir then uninstall
	res, err := InstallFromZIP(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	if res.Plugin.Name != "demo-plugin" {
		t.Fatalf("name=%s", res.Plugin.Name)
	}
	_ = Uninstall(res.Plugin.ID)
}

func TestZipPathTraversalRejected(t *testing.T) {
	zipPath := filepath.Join(t.TempDir(), "evil.zip")
	if err := writeZip(zipPath, map[string]string{
		"../evil.txt": "nope",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := InstallFromZIP(zipPath); err == nil {
		t.Fatal("expected path traversal rejection")
	}
}

func writeZip(path string, files map[string]string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	w := zip.NewWriter(f)
	for name, body := range files {
		fw, err := w.Create(name)
		if err != nil {
			return err
		}
		if _, err := fw.Write([]byte(body)); err != nil {
			return err
		}
	}
	return w.Close()
}
