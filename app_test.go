package main

import (
	"context"
	"testing"

	"Codex/internal/store"
)

func TestSendMessageWithoutRunnerReturnsError(t *testing.T) {
	var app App
	if err := app.SendMessage("session-1", "hello"); err == nil {
		t.Fatal("expected error when runner is not ready")
	}
}

func TestSendMessageWithAttachmentsWithoutRunnerReturnsError(t *testing.T) {
	var app App
	if err := app.SendMessageWithAttachments("session-1", "hello", nil); err == nil {
		t.Fatal("expected error when runner is not ready")
	}
}

func TestSaveSettingsNormalizesInvalidActiveModel(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	app := &App{store: st}
	app.ctx = context.Background()
	if err := app.SaveProvider(store.Provider{
		ID:           "p1",
		Name:         "Provider 1",
		BaseURL:      "https://example.com/v1",
		Protocol:     "openai_chat",
		Models:       []string{"real-model"},
		DefaultModel: "real-model",
	}); err != nil {
		t.Fatal(err)
	}
	settings := st.Settings()
	settings.ActiveProviderID = "p1"
	settings.ActiveModel = "auto"
	if err := app.SaveSettings(settings); err != nil {
		t.Fatal(err)
	}
	got := st.Settings()
	if got.ActiveProviderID != "p1" {
		t.Fatalf("active provider = %q, want p1", got.ActiveProviderID)
	}
	if got.ActiveModel != "real-model" {
		t.Fatalf("active model = %q, want real-model", got.ActiveModel)
	}
}

func TestSaveProviderUpdatesActiveModelForCurrentProvider(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	app := &App{store: st}
	app.ctx = context.Background()
	if err := app.SaveProvider(store.Provider{
		ID:           "p1",
		Name:         "Provider 1",
		BaseURL:      "https://example.com/v1",
		Protocol:     "openai_chat",
		Models:       []string{"real-model"},
		DefaultModel: "real-model",
	}); err != nil {
		t.Fatal(err)
	}
	settings := st.Settings()
	settings.ActiveProviderID = "p1"
	settings.ActiveModel = "real-model"
	if err := app.SaveSettings(settings); err != nil {
		t.Fatal(err)
	}
	if err := app.SaveProvider(store.Provider{
		ID:           "p1",
		Name:         "Provider 1",
		BaseURL:      "https://example.com/v1",
		Protocol:     "openai_chat",
		Models:       []string{"real-model-2"},
		DefaultModel: "real-model-2",
	}); err != nil {
		t.Fatal(err)
	}
	if got := st.Settings().ActiveModel; got != "real-model-2" {
		t.Fatalf("active model = %q, want real-model-2", got)
	}
}

func TestNormalizeActiveModelDropsAuto(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	app := &App{store: st}
	got := app.normalizeActiveModelLocked(store.Settings{ActiveProviderID: "p1", ActiveModel: "auto"})
	if got.ActiveProviderID != "" || got.ActiveModel != "" {
		t.Fatalf("normalized settings = %+v, want empty active provider/model", got)
	}
}
