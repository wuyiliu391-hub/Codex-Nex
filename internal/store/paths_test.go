package store

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDataDirDefault(t *testing.T) {
	t.Setenv("CODEX_HOME", "")
	resetDataDirOverride(t)
	home := t.TempDir()
	t.Setenv("USERPROFILE", home)
	t.Setenv("HOME", home)
	want := filepath.Join(home, ".codex-desktop")
	if got := DataDir(); got != want {
		t.Fatalf("DataDir() = %q, want %q", got, want)
	}
	if got := SessionsDir(); got != filepath.Join(want, "sessions") {
		t.Fatalf("SessionsDir() = %q", got)
	}
	if got := EventsDir(); got != filepath.Join(want, "events") {
		t.Fatalf("EventsDir() = %q", got)
	}
	if got := StateFile(); got != filepath.Join(want, "state.json") {
		t.Fatalf("StateFile() = %q", got)
	}
	if got := SettingsFile(); got != filepath.Join(want, "settings.json") {
		t.Fatalf("SettingsFile() = %q", got)
	}
}

func TestDataDirUsesEnvBeforeOverride(t *testing.T) {
	resetDataDirOverride(t)
	override := filepath.Join(t.TempDir(), "override")
	env := filepath.Join(t.TempDir(), "env")
	SetDataDir(override)
	t.Setenv("CODEX_HOME", env)
	if got := DataDir(); got != env {
		t.Fatalf("DataDir() = %q, want %q", got, env)
	}
	if got := SessionFile("abc"); got != filepath.Join(env, "sessions", "abc.json") {
		t.Fatalf("SessionFile() = %q", got)
	}
	if got := SessionEventsFile("abc"); got != filepath.Join(env, "events", "abc.jsonl") {
		t.Fatalf("SessionEventsFile() = %q", got)
	}
}

func TestDataDirUsesSetDataDir(t *testing.T) {
	t.Setenv("CODEX_HOME", "")
	resetDataDirOverride(t)
	dir := filepath.Join(t.TempDir(), "settings")
	SetDataDir(dir)
	if got := DataDir(); got != dir {
		t.Fatalf("DataDir() = %q, want %q", got, dir)
	}
}

func TestDetectLegacyAndMigrateFrom(t *testing.T) {
	t.Setenv("CODEX_HOME", "")
	resetDataDirOverride(t)
	home := t.TempDir()
	t.Setenv("USERPROFILE", home)
	t.Setenv("HOME", home)
	legacy := filepath.Join(home, ".codex")
	if _, ok := DetectLegacy(); ok {
		t.Fatal("DetectLegacy() found missing legacy dir")
	}
	if err := os.MkdirAll(filepath.Join(legacy, "sessions"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacy, "sessions", "one.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	detected, ok := DetectLegacy()
	if !ok || detected != legacy {
		t.Fatalf("DetectLegacy() = %q, %v", detected, ok)
	}
	if err := MigrateFrom(legacy); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(DataDir(), "sessions", "one.json")); err != nil {
		t.Fatalf("migrated file missing: %v", err)
	}
}

func resetDataDirOverride(t *testing.T) {
	t.Helper()
	SetDataDir("")
	t.Cleanup(func() { SetDataDir("") })
}
