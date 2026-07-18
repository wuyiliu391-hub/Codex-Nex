package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenRejectsCorruptStateWithoutOverwriting(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	const corrupt = "{not-json"
	if err := os.WriteFile(path, []byte(corrupt), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(dir); err == nil {
		t.Fatal("expected corrupt state error")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != corrupt {
		t.Fatalf("corrupt state was overwritten: %q", data)
	}
}

func TestOpenMigratesLegacyState(t *testing.T) {
	dir := t.TempDir()
	state := defaultState()
	state.SchemaVersion = 0
	// seed a real user provider (not the old stock stub)
	state.Providers = []Provider{{
		ID: "user-1", Name: "My Route", BaseURL: "https://example.com/v1/",
		Protocol: "", Models: []string{"my-model"}, DefaultModel: "my-model",
	}}
	// plus a stock placeholder that schema v2 must drop
	state.Providers = append(state.Providers, Provider{
		ID: "stock", Name: "OpenAI Compatible", BaseURL: "https://api.openai.com/v1",
		Protocol: "openai_chat", Models: []string{"gpt-4o-mini", "gpt-4o"}, DefaultModel: "gpt-4o-mini",
	})
	state.Settings.ActiveProviderID = "stock"
	state.Settings.ActiveModel = "gpt-4o-mini"
	data, err := jsonMarshal(state)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "state.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	opened, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	migrated := opened.Snapshot()
	if migrated.SchemaVersion != CurrentSchemaVersion {
		t.Fatalf("schema version = %d", migrated.SchemaVersion)
	}
	if len(migrated.Providers) != 1 {
		t.Fatalf("providers = %d, want 1 (stock stub dropped)", len(migrated.Providers))
	}
	if migrated.Providers[0].Protocol != "openai_chat" {
		t.Fatalf("protocol = %q", migrated.Providers[0].Protocol)
	}
	if migrated.Providers[0].BaseURL != "https://example.com/v1" {
		t.Fatalf("base URL not normalized: %q", migrated.Providers[0].BaseURL)
	}
	if migrated.Settings.ActiveProviderID != "user-1" {
		t.Fatalf("active provider not remapped: %q", migrated.Settings.ActiveProviderID)
	}
}

func TestDefaultStateHasNoStockProviders(t *testing.T) {
	st := defaultState()
	if len(st.Providers) != 0 {
		t.Fatalf("default providers = %d, want 0", len(st.Providers))
	}
}

func TestUpdateSettingsValidatesInput(t *testing.T) {
	opened, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	settings := opened.Settings()
	settings.MCPServerPort = 70000
	if err := opened.UpdateSettings(settings); err == nil {
		t.Fatal("expected invalid port error")
	}
	if opened.Settings().MCPServerPort == 70000 {
		t.Fatal("invalid settings were persisted")
	}
}

func jsonMarshal(value any) ([]byte, error) {
	return json.Marshal(value)
}
