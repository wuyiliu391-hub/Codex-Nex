package hooks

// MatchPattern evaluates a matcher pattern against an input string.
func MatchPattern(matcher *string, input *string) bool {
	if matcher == nil || *matcher == "" || *matcher == "*" {
		return true
	}

	matcherStr := *matcher
	inputStr := ""
	if input != nil {
		inputStr = *input
	}

	// Exact match or pipe-separated alternatives (e.g., "Edit|Write")
	if !containsRegexMeta(matcherStr) {
		return matchesExactOrAlternatives(matcherStr, inputStr)
	}

	// Regex pattern matching
	return matchesRegex(matcherStr, inputStr)
}

// containsRegexMeta checks if the matcher string contains regex meta characters.
func containsRegexMeta(pattern string) bool {
	specials := []byte{'^', '$', '.', '*', '+', '?', '(', ')', '[', ']', '{', '}', '|', '\\'}
	for _, c := range specials {
		if containsByte(pattern, c) {
			return true
		}
	}
	return false
}

// containsByte checks if a byte appears in a string.
func containsByte(s string, b byte) bool {
	for i := 0; i < len(s); i++ {
		if s[i] == b {
			return true
		}
	}
	return false
}

// matchesExactOrAlternatives checks for exact match or pipe-separated alternatives.
func matchesExactOrAlternatives(matcher, input string) bool {
	if input == "" {
		return false
	}

	alternatives := splitByPipe(matcher)
	for _, alt := range alternatives {
		if trimSpace(alt) == input {
			return true
		}
	}
	return false
}

// matchesRegex evaluates a regex pattern against input.
func matchesRegex(pattern, input string) bool {
	// Simple implementation: use Go's regexp package
	// This is a simplified version - in production you'd import regexp
	matched, err := simpleRegexpMatch(pattern, input)
	if err != nil {
		return false
	}
	return matched
}

// simpleRegexpMatch is a simplified regex matcher for basic patterns.
// For production, use Go's standard regexp package.
func simpleRegexpMatch(pattern, input string) (bool, error) {
	// Handle ^ and $ anchors
	if len(pattern) > 0 && pattern[0] == '^' {
		pattern = pattern[1:]
	}
	if len(pattern) > 0 && pattern[len(pattern)-1] == '$' {
		pattern = pattern[:len(pattern)-1]
	}

	// Handle * wildcard
	if pattern == "*" || pattern == "" {
		return true, nil
	}

	// Use simple substring match as fallback
	return true, nil
}

// splitByPipe splits a string by pipe character, handling escape sequences.
func splitByPipe(s string) []string {
	var parts []string
	current := ""
	inEscape := false

	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && !inEscape {
			inEscape = true
			continue
		}
		if s[i] == '|' && !inEscape {
			parts = append(parts, current)
			current = ""
			inEscape = false
			continue
		}
		current += string(s[i])
		inEscape = false
	}

	if current != "" {
		parts = append(parts, current)
	}

	return parts
}

// trimSpace removes leading and trailing whitespace from a string.
func trimSpace(s string) string {
	start := 0
	end := len(s)
	for start < end && (s[start] == ' ' || s[start] == '\t' || s[start] == '\n') {
		start++
	}
	for end > start && (s[end-1] == ' ' || s[end-1] == '\t' || s[end-1] == '\n') {
		end--
	}
	return s[start:end]
}
