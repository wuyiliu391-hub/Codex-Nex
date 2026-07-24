package hooks

import (
	"testing"
)

// TestMatchPattern tests the matcher pattern matching logic.
func TestMatchPattern(t *testing.T) {
	tests := []struct {
		name    string
		matcher *string
		input   string
		want    bool
	}{
		{"nil matcher matches all", nil, "Bash", true},
		{"empty matcher matches all", strPtr(""), "Bash", true},
		{"star matcher matches all", strPtr("*"), "Edit", true},
		{"exact match", strPtr("Bash"), "Bash", true},
		{"pipe alternatives", strPtr("Edit|Write"), "Edit", true},
		{"pipe alternatives - no match", strPtr("Edit|Write"), "Bash", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := MatchPattern(tt.matcher, &tt.input)
			if got != tt.want {
				t.Errorf("MatchPattern() = %v, want %v", got, tt.want)
			}
		})
	}
}

func strPtr(s string) *string {
	return &s
}
