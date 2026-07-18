package agent

import (
	"strings"
	"testing"

	"Codex/internal/store"
)

func TestBuildSystemIncludesPersonalizationAndSkills(t *testing.T) {
	settings := store.Settings{FullAccess: false, ApprovalPolicy: "ask", Sandbox: "relaxed"}
	prefs := store.Preferences{
		Personalization: store.PersonalizationSettings{
			Personality:        "precise",
			CustomInstructions: "Prefer small diffs.",
			MemoryEnabled:      true,
		},
		Git: store.GitSettings{
			BranchPrefix:       "codex/",
			CommitInstructions: "Use conventional commits.",
		},
	}
	memory := []store.MemoryItem{{Text: "User prefers Go."}, {Text: " "}}
	skills := []store.SkillEntry{
		{ID: "skill-a", Name: "Review", Description: "Review PRs", Enabled: true},
		{ID: "skill-b", Name: "Hidden", Description: "Disabled skill", Enabled: false},
	}

	out := buildSystem("demo", "C:/demo", settings, prefs, memory, skills)
	for _, want := range []string{
		"Access mode: workspace-only",
		"Approval policy: ask",
		"Sandbox: relaxed",
		"Personality: precise",
		"Prefer small diffs.",
		"User prefers Go.",
		"Git commit instructions:",
		"Preferred branch prefix: codex/",
		"Enabled skills:",
		"- Review: Review PRs",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in system prompt:\n%s", want, out)
		}
	}
	if strings.Contains(out, "Hidden") {
		t.Fatal("disabled skill leaked into system prompt")
	}
}

func TestBuildSystemOmitsMemoryWhenDisabled(t *testing.T) {
	settings := store.Settings{ApprovalPolicy: "auto", Sandbox: "strict"}
	prefs := store.Preferences{Personalization: store.PersonalizationSettings{MemoryEnabled: false}}
	out := buildSystem("demo", "C:/demo", settings, prefs, []store.MemoryItem{{Text: "secret fact"}}, nil)
	if strings.Contains(out, "secret fact") || strings.Contains(out, "User memory:") {
		t.Fatalf("memory should be omitted when disabled:\n%s", out)
	}
}

func TestShouldCompactUsesThreshold(t *testing.T) {
	sess := store.Session{Messages: []store.Message{{
		Parts: []store.MessagePart{{Type: "text", Text: strings.Repeat("abcd", 1000)}},
	}}}
	// 1000 tokens estimated; threshold 0.1 of 128000 is 12800, so false.
	if shouldCompact(sess, 128000, 0.1) {
		t.Fatal("expected not compact")
	}
	// threshold 0.001 of 128000 is 128 tokens, so true.
	if !shouldCompact(sess, 128000, 0.001) {
		t.Fatal("expected compact")
	}
}
