package tools

import "testing"

func TestUnifiedDiffShowsChange(t *testing.T) {
	d := unifiedDiff("a.txt", "hello\n", "hello\nworld\n")
	if d == "" {
		t.Fatal("expected diff")
	}
	if !contains(d, "+world") {
		t.Fatalf("missing addition: %s", d)
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(sub) == 0 ||
		(len(s) > 0 && (s[:len(sub)] == sub || contains(s[1:], sub))))
}
