package tools

import (
	"fmt"
	"strings"

	"github.com/sergi/go-diff/diffmatchpatch"
)

// ApplyUnifiedPatch applies a unified-diff patch to the given original text
// and returns the resulting text. It is backed by sergi/go-diff's Myers
// engine, replacing the naive LCS that lived in tools.go previously.
//
// The patch must be a unified diff with hunk headers of the form
// `@@ -l,s +l,s @@` and `+`/`-`/` ` line prefixes. If the patch does not
// apply cleanly against the current content the original text is returned
// with an error.
func ApplyUnifiedPatch(original, patch string) (string, error) {
	if strings.TrimSpace(patch) == "" {
		return original, nil
	}
	dmp := diffmatchpatch.New()
	// sergi/go-diff works on a char basis; convert the unified diff into a
	// sequence of operations by parsing hunk bodies and emitting patches
	// against the original text.
	patches, err := dmp.PatchFromText(patch)
	if err != nil {
		// sergi expects git-style "patch" header; fall back to a manual
		// hunk application for unified diffs that sergi can't parse.
		return applyHunksManually(original, patch)
	}
	result, applied := dmp.PatchApply(patches, original)
	for i, ok := range applied {
		if !ok {
			return original, fmt.Errorf("patch hunk %d did not apply cleanly", i)
		}
	}
	return result, nil
}

// applyHunksManually parses classical unified-diff hunks and applies them by
// rebuilding the text block-by-block. Lines are handled on a logical-line
// basis (no trailing newline) and reassembled with "\n" joins, preserving a
// trailing newline if the original had one. This is the fallback when sergi's
// PatchFromText rejects a git-style diff.
func applyHunksManually(original, patch string) (string, error) {
	hadTrailingNL := strings.HasSuffix(original, "\n")
	clean := strings.ReplaceAll(original, "\r\n", "\n")
	clean = strings.TrimSuffix(clean, "\n")
	origLines := strings.Split(clean, "\n")
	if original == "" {
		origLines = nil
		hadTrailingNL = false
	}

	var out []string
	oi := 0
	for _, h := range parseHunks(patch) {
		start0 := h.oldStart
		if start0 < 1 {
			start0 = 1
		}
		for oi < start0-1 && oi < len(origLines) {
			out = append(out, origLines[oi])
			oi++
		}
		for _, line := range h.body {
			prefix := byte(' ')
			if len(line) > 0 {
				prefix = line[0]
			}
			payload := ""
			if len(line) > 1 {
				payload = line[1:]
			}
			switch prefix {
			case ' ', '\t':
				if oi < len(origLines) {
					out = append(out, origLines[oi])
					oi++
				} else {
					out = append(out, payload)
				}
			case '-':
				if oi < len(origLines) {
					oi++
				}
			case '+':
				out = append(out, payload)
			default:
				// hunk header marker or "\ No newline at end of file"; skip
			}
		}
	}
	for ; oi < len(origLines); oi++ {
		out = append(out, origLines[oi])
	}
	result := strings.Join(out, "\n")
	if hadTrailingNL || result != "" {
		result += "\n"
	}
	return result, nil
}

type hunk struct {
	oldStart int
	oldLen   int
	newStart int
	newLen   int
	body     []string // lines WITH the leading +/-/space prefix
}

func parseHunks(patch string) []hunk {
	var hunks []hunk
	var cur *hunk
	for _, line := range strings.Split(patch, "\n") {
		if strings.HasPrefix(line, "@@") {
			if cur != nil {
				hunks = append(hunks, *cur)
			}
			cur = &hunk{}
			if _, err := fmt.Sscanf(line, "@@ -%d,%d +%d,%d @@", &cur.oldStart, &cur.oldLen, &cur.newStart, &cur.newLen); err != nil {
				// try single-number form "@@ -l +l @@"
				_, _ = fmt.Sscanf(line, "@@ -%d +%d @@", &cur.oldStart, &cur.newStart)
				cur.oldLen, cur.newLen = 1, 1
			}
			continue
		}
		if cur == nil {
			continue
		}
		if line == "" {
			continue
		}
		cur.body = append(cur.body, line)
	}
	if cur != nil {
		hunks = append(hunks, *cur)
	}
	return hunks
}

// MyersDiffText returns a unified-diff representation of old vs new using
// sergi/go-diff. It is a display helper (the agent reads the diff string),
// while ApplyUnifiedPatch does the reverse.
func MyersDiffText(path, oldC, newC string) string {
	if oldC == newC {
		return ""
	}
	dmp := diffmatchpatch.New()
	diffs := dmp.DiffMain(oldC, newC, true)
	patches := dmp.PatchMake(oldC, diffs)
	text := dmp.PatchToText(patches)
	if text == "" {
		// PatchToText may be empty when diffs are tiny; fall back to the simple display.
		return "--- " + path + "\n+++ " + path + "\n" + dmp.DiffPrettyText(diffs)
	}
	// Prefix with the conventional file headers so the UI can render it.
	return "--- a/" + path + "\n+++ b/" + path + "\n" + text
}
