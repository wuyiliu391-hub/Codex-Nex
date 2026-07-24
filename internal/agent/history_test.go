package agent

import (
	"strings"
	"testing"

	"Codex/internal/store"
)

func TestTruncateForHistoryShortStringUntouched(t *testing.T) {
	s := "short result"
	if got := truncateForHistory(s, 8192); got != s {
		t.Fatalf("short string was truncated: %q", got)
	}
}

func TestTruncateForHistoryLongStringTruncated(t *testing.T) {
	s := strings.Repeat("a", 20000)
	got := truncateForHistory(s, 8192)
	if len(got) >= len(s) {
		t.Fatalf("expected truncation, got len=%d", len(got))
	}
	if len(got) > 8192+128 {
		t.Fatalf("truncated result too large: %d", len(got))
	}
	if !strings.Contains(got, "omitted") {
		t.Fatalf("expected omitted marker, got %q", got)
	}
	if !strings.HasPrefix(got, "aaaa") {
		t.Fatalf("expected head preserved, got %q", got[:8])
	}
	if !strings.HasSuffix(got, "aaaa") {
		t.Fatalf("expected tail preserved, got %q", got[len(got)-8:])
	}
}

func TestBuildHistoryTrimsOldToolResults(t *testing.T) {
	// Build a session with more than maxFullToolResultsInHistory tool
	// results, each assistant message carrying one tool_call + tool_result.
	const N = maxFullToolResultsInHistory + 4
	sess := store.Session{}
	for i := 0; i < N; i++ {
		asst := store.NewMessage("assistant",
			store.MessagePart{Type: "tool_call", Tool: "shell", CallID: "c" + strings.Repeat("0", i), Args: "{}"},
			store.MessagePart{Type: "tool_result", CallID: "c" + strings.Repeat("0", i), Tool: "shell", Result: "RESULT-" + string(rune('A'+i))},
		)
		sess.Messages = append(sess.Messages, asst)
	}

	history := buildHistory(sess, "sys")

	// Count tool messages and verify only the last N keep their content.
	toolCount := 0
	fullCount := 0
	omittedCount := 0
	for _, m := range history {
		if m.Role != "tool" {
			continue
		}
		toolCount++
		if strings.HasPrefix(m.Content, "RESULT-") {
			fullCount++
		} else if m.Content == "[omitted: see prior tool result]" {
			omittedCount++
		}
	}
	if toolCount != N {
		t.Fatalf("tool messages = %d, want %d", toolCount, N)
	}
	if fullCount != maxFullToolResultsInHistory {
		t.Fatalf("full tool results = %d, want %d", fullCount, maxFullToolResultsInHistory)
	}
	if omittedCount != 4 {
		t.Fatalf("omitted tool results = %d, want 4", omittedCount)
	}

	// Verify the most recent tool result is preserved.
	last := history[len(history)-1]
	if !strings.HasPrefix(last.Content, "RESULT-") {
		t.Fatalf("most recent tool result was omitted: %q", last.Content)
	}
}

func TestBuildHistoryKeepsAllResultsWhenBelowLimit(t *testing.T) {
	sess := store.Session{}
	for i := 0; i < 3; i++ {
		asst := store.NewMessage("assistant",
			store.MessagePart{Type: "tool_call", Tool: "shell", CallID: "c" + strings.Repeat("0", i), Args: "{}"},
			store.MessagePart{Type: "tool_result", CallID: "c" + strings.Repeat("0", i), Tool: "shell", Result: "RESULT-" + string(rune('A'+i))},
		)
		sess.Messages = append(sess.Messages, asst)
	}
	history := buildHistory(sess, "sys")
	full := 0
	for _, m := range history {
		if m.Role == "tool" && strings.HasPrefix(m.Content, "RESULT-") {
			full++
		}
	}
	if full != 3 {
		t.Fatalf("full tool results = %d, want 3 (below limit)", full)
	}
}
