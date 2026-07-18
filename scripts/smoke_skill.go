//go:build ignore

package main

import (
	"fmt"
	"os"
	"path/filepath"

	"Codex/internal/skill"
	"Codex/internal/store"
)

func main() {
	// Build a temp skills tree with one SKILL.md.
	root := filepath.Join(os.TempDir(), "codex-smoke-skills")
	_ = os.RemoveAll(root)
	skillDir := filepath.Join(root, "deploy-skill")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		panic(err)
	}
	body := `---
name: deploy
description: Deploy the app to production
triggers: [ship it, deploy, release]
allowed-tools: [shell, apply_patch]
---
Run the deploy pipeline.
`
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte(body), 0o644); err != nil {
		panic(err)
	}

	d := skill.NewDiscoverer(struct{ Dir, Source string }{root, skill.SourceBuiltin})
	skills, err := d.Discover()
	if err != nil {
		panic("discover: " + err.Error())
	}
	if len(skills) != 1 {
		panic(fmt.Sprintf("expected 1 skill, got %d", len(skills)))
	}
	s := skills[0]
	if s.Name != "deploy" {
		panic("name mismatch: " + s.Name)
	}
	if s.Description != "Deploy the app to production" {
		panic("description mismatch: " + s.Description)
	}
	if len(s.Triggers) != 3 || s.Triggers[0] != "ship it" {
		panic("triggers mismatch")
	}
	if len(s.AllowedTools) != 2 || s.AllowedTools[1] != "apply_patch" {
		panic("allowedTools mismatch")
	}
	if s.Body == "" || s.Body != "Run the deploy pipeline." {
		panic("body mismatch: " + s.Body)
	}
	if !s.Builtin {
		panic("should be builtin source")
	}

	// DiscoverInto persists to store.
	st, err := store.Open(filepath.Join(os.TempDir(), "codex-smoke-skill-store"))
	if err != nil {
		panic(err)
	}
	entries, err := d.DiscoverInto(st)
	if err != nil {
		panic("DiscoverInto: " + err.Error())
	}
	if len(entries) != 1 || entries[0].Name != "deploy" {
		panic("store entry mismatch")
	}

	// Fuzzy trigger: "plz deploy" should match "deploy".
	scored := skill.Search(skills, "deploy")
	if len(scored) == 0 {
		panic("search returned no matches")
	}
	fmt.Printf("smoke ok: discovered %q (triggers=%v) top match score=%d\n", s.Name, s.Triggers, scored[0].Score)

	// LoadBody round-trip.
	body2, err := skill.LoadBody(s.SkillEntry)
	if err != nil {
		panic("LoadBody: " + err.Error())
	}
	if body2 != "Run the deploy pipeline." {
		panic("LoadBody mismatch: " + body2)
	}
	fmt.Println("smoke ok: skill LoadBody round-trip")
}
