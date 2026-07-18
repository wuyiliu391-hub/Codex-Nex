package tools

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"Codex/internal/llm"
)

// ExtendedToolDefs returns the studio-parity built-in tool surface beyond the
// core shell/file/plan tools.
func ExtendedToolDefs() []llm.ToolDef {
	return []llm.ToolDef{
		fn("glob", "Match file and directory paths using a glob pattern.", map[string]any{
			"pattern": map[string]any{"type": "string"}, "path": map[string]any{"type": "string"},
			"type":       map[string]any{"type": "string", "enum": []string{"files", "dirs", "all"}},
			"maxResults": map[string]any{"type": "integer"}, "includeHidden": map[string]any{"type": "boolean"},
		}, []string{"pattern"}),
		fn("grep", "Search file contents with regex or literal pattern.", map[string]any{
			"pattern": map[string]any{"type": "string"}, "path": map[string]any{"type": "string"},
			"glob": map[string]any{"type": "string"}, "literal": map[string]any{"type": "boolean"},
			"caseSensitive": map[string]any{"type": "boolean"}, "maxResults": map[string]any{"type": "integer"},
			"includeHidden": map[string]any{"type": "boolean"},
		}, []string{"pattern"}),
		fn("replace_text", "Replace exact text in one file, or create a file when old_string is empty.", map[string]any{
			"path": map[string]any{"type": "string"}, "old_string": map[string]any{"type": "string"},
			"new_string": map[string]any{"type": "string"}, "replace_all": map[string]any{"type": "boolean"},
		}, []string{"path", "new_string"}),
		fn("web_fetch", "Fetch a public http/https URL and return text content.", map[string]any{
			"url": map[string]any{"type": "string"}, "max_bytes": map[string]any{"type": "integer"},
		}, []string{"url"}),
		fn("load_skill", "Load a skill SKILL.md body by id for the current turn.", map[string]any{
			"id": map[string]any{"type": "string"},
		}, []string{"id"}),
		fn("ask_user_question", "Ask the user a structured multiple-choice question and wait for the answer.", map[string]any{
			"question": map[string]any{"type": "string"},
			"options": map[string]any{"type": "array", "items": map[string]any{"type": "object", "properties": map[string]any{
				"label": map[string]any{"type": "string"}, "value": map[string]any{"type": "string"}, "description": map[string]any{"type": "string"},
			}}},
		}, []string{"question", "options"}),
		fn("terminal_run", "Run a command in a persistent terminal session.", map[string]any{
			"session_id": map[string]any{"type": "string"}, "command": map[string]any{"type": "string"},
			"timeout_ms": map[string]any{"type": "integer"},
		}, []string{"command"}),
		fn("terminal_read", "Read recent output from a persistent terminal session.", map[string]any{
			"session_id": map[string]any{"type": "string"}, "timeout_ms": map[string]any{"type": "integer"},
		}, nil),
		fn("terminal_write", "Write input to a persistent terminal session.", map[string]any{
			"session_id": map[string]any{"type": "string"}, "input": map[string]any{"type": "string"},
		}, []string{"input"}),
		fn("task_create", "Create a tracked agent task.", map[string]any{
			"title": map[string]any{"type": "string"}, "description": map[string]any{"type": "string"},
		}, []string{"title", "description"}),
		fn("task_list", "List tracked agent tasks.", map[string]any{}, nil),
		fn("task_update", "Update a tracked agent task status or description.", map[string]any{
			"id": map[string]any{"type": "string"}, "status": map[string]any{"type": "string"},
			"description": map[string]any{"type": "string"},
		}, []string{"id"}),
		fn("ssh_shell", "Run a command on a configured SSH connection.", map[string]any{
			"connection_id": map[string]any{"type": "string"}, "command": map[string]any{"type": "string"},
		}, []string{"connection_id", "command"}),
		fn("workspace_dependencies", "Check workspace dependency tools and versions.", map[string]any{}, nil),
	}
}

func fn(name, desc string, props map[string]any, required []string) llm.ToolDef {
	params := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		params["required"] = required
	}
	return llm.ToolDef{Type: "function", Function: llm.ToolFunction{Name: name, Description: desc, Parameters: params}}
}

// ExtendedHandlers are optional runtime hooks the executor uses for tools that
// need app services (skills/ssh/terminal/tasks/deps).
type ExtendedHandlers struct {
	LoadSkill     func(id string) (string, error)
	AskUser       func(ctx context.Context, question string, options []map[string]string) (string, error)
	TerminalRun   func(ctx context.Context, sessionID, command string, timeoutMs int) (string, error)
	TerminalRead  func(sessionID string, timeoutMs int) (string, error)
	TerminalWrite func(sessionID, input string) error
	TaskCreate    func(title, description string) (string, error)
	TaskList      func() (string, error)
	TaskUpdate    func(id, status, description string) (string, error)
	SSHShell      func(ctx context.Context, connectionID, command string) (string, error)
	CheckDeps     func(ctx context.Context) (string, error)
}

func (e *Executor) runExtended(ctx context.Context, name string, args map[string]any) (Result, bool) {
	switch name {
	case "glob":
		return e.glob(str(args["pattern"]), str(args["path"]), str(args["type"]), int(num(args["maxResults"])), boolVal(args["includeHidden"])), true
	case "grep":
		return e.grep(str(args["pattern"]), str(args["path"]), str(args["glob"]), boolVal(args["literal"]), boolVal(args["caseSensitive"]), int(num(args["maxResults"])), boolVal(args["includeHidden"])), true
	case "replace_text":
		return e.replaceText(ctx, str(args["path"]), str(args["old_string"]), str(args["new_string"]), boolVal(args["replace_all"])), true
	case "web_fetch":
		return e.webFetch(ctx, str(args["url"]), int(num(args["max_bytes"]))), true
	case "load_skill":
		if e.Extended == nil || e.Extended.LoadSkill == nil {
			return Result{OK: false, Output: "load_skill handler unavailable"}, true
		}
		body, err := e.Extended.LoadSkill(str(args["id"]))
		if err != nil {
			return Result{OK: false, Output: err.Error()}, true
		}
		return Result{OK: true, Output: body}, true
	case "ask_user_question":
		if e.Extended == nil || e.Extended.AskUser == nil {
			return Result{OK: false, Output: "ask_user_question handler unavailable"}, true
		}
		options := []map[string]string{}
		if raw, ok := args["options"].([]any); ok {
			for _, item := range raw {
				if m, ok := item.(map[string]any); ok {
					options = append(options, map[string]string{
						"label": str(m["label"]), "value": str(m["value"]), "description": str(m["description"]),
					})
				}
			}
		}
		answer, err := e.Extended.AskUser(ctx, str(args["question"]), options)
		if err != nil {
			return Result{OK: false, Output: err.Error()}, true
		}
		return Result{OK: true, Output: answer}, true
	case "terminal_run":
		if e.Extended == nil || e.Extended.TerminalRun == nil {
			return Result{OK: false, Output: "terminal_run handler unavailable"}, true
		}
		out, err := e.Extended.TerminalRun(ctx, str(args["session_id"]), str(args["command"]), int(num(args["timeout_ms"])))
		if err != nil {
			return Result{OK: false, Output: err.Error()}, true
		}
		return Result{OK: true, Output: out}, true
	case "terminal_read":
		if e.Extended == nil || e.Extended.TerminalRead == nil {
			return Result{OK: false, Output: "terminal_read handler unavailable"}, true
		}
		out, err := e.Extended.TerminalRead(str(args["session_id"]), int(num(args["timeout_ms"])))
		if err != nil {
			return Result{OK: false, Output: err.Error()}, true
		}
		return Result{OK: true, Output: out}, true
	case "terminal_write":
		if e.Extended == nil || e.Extended.TerminalWrite == nil {
			return Result{OK: false, Output: "terminal_write handler unavailable"}, true
		}
		if err := e.Extended.TerminalWrite(str(args["session_id"]), str(args["input"])); err != nil {
			return Result{OK: false, Output: err.Error()}, true
		}
		return Result{OK: true, Output: "written"}, true
	case "task_create":
		if e.Extended == nil || e.Extended.TaskCreate == nil {
			return Result{OK: false, Output: "task_create handler unavailable"}, true
		}
		out, err := e.Extended.TaskCreate(str(args["title"]), str(args["description"]))
		if err != nil {
			return Result{OK: false, Output: err.Error()}, true
		}
		return Result{OK: true, Output: out}, true
	case "task_list":
		if e.Extended == nil || e.Extended.TaskList == nil {
			return Result{OK: false, Output: "task_list handler unavailable"}, true
		}
		out, err := e.Extended.TaskList()
		if err != nil {
			return Result{OK: false, Output: err.Error()}, true
		}
		return Result{OK: true, Output: out}, true
	case "task_update":
		if e.Extended == nil || e.Extended.TaskUpdate == nil {
			return Result{OK: false, Output: "task_update handler unavailable"}, true
		}
		out, err := e.Extended.TaskUpdate(str(args["id"]), str(args["status"]), str(args["description"]))
		if err != nil {
			return Result{OK: false, Output: err.Error()}, true
		}
		return Result{OK: true, Output: out}, true
	case "ssh_shell":
		if e.Extended == nil || e.Extended.SSHShell == nil {
			return Result{OK: false, Output: "ssh_shell handler unavailable"}, true
		}
		if result, requested := e.requestApproval(ctx, "ssh_shell", "", "Run remote SSH command", str(args["command"]), ""); requested {
			return result, true
		}
		out, err := e.Extended.SSHShell(ctx, str(args["connection_id"]), str(args["command"]))
		if err != nil {
			return Result{OK: false, Output: err.Error()}, true
		}
		return Result{OK: true, Output: out}, true
	case "workspace_dependencies":
		if e.Extended == nil || e.Extended.CheckDeps == nil {
			return Result{OK: false, Output: "workspace_dependencies handler unavailable"}, true
		}
		out, err := e.Extended.CheckDeps(ctx)
		if err != nil {
			return Result{OK: false, Output: err.Error()}, true
		}
		return Result{OK: true, Output: out}, true
	default:
		return Result{}, false
	}
}

func (e *Executor) glob(pattern, path, kind string, maxResults int, includeHidden bool) Result {
	if pattern == "" {
		return Result{OK: false, Output: "pattern is required"}
	}
	if kind == "" {
		kind = "files"
	}
	if maxResults <= 0 {
		maxResults = 200
	}
	root, err := e.resolve(path)
	if err != nil {
		return Result{OK: false, Output: err.Error()}
	}
	var matches []string
	_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || len(matches) >= maxResults {
			return nil
		}
		name := d.Name()
		if !includeHidden && strings.HasPrefix(name, ".") && p != root {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		if rel == "." {
			return nil
		}
		ok, _ := filepath.Match(pattern, rel)
		if !ok {
			ok, _ = filepath.Match(pattern, name)
		}
		if !ok {
			// support ** style by matching base segments
			ok, _ = filepath.Match(pattern, filepath.Base(rel))
		}
		if !ok {
			return nil
		}
		entryKind := "file"
		if d.IsDir() {
			entryKind = "directory"
		}
		if kind == "files" && entryKind != "file" {
			return nil
		}
		if kind == "dirs" && entryKind != "directory" {
			return nil
		}
		matches = append(matches, fmt.Sprintf("[%s] %s", map[string]string{"file": "file", "directory": "dir"}[entryKind], rel))
		return nil
	})
	sort.Strings(matches)
	out := fmt.Sprintf("Path: %s\nPattern: %s\nType: %s\nMatches: %d\n\n%s", root, pattern, kind, len(matches), strings.Join(matches, "\n"))
	if len(matches) == 0 {
		out = fmt.Sprintf("Path: %s\nPattern: %s\nNo paths matched.", root, pattern)
	}
	return Result{OK: true, Output: out, Path: root}
}

func (e *Executor) grep(pattern, path, fileGlob string, literal, caseSensitive bool, maxResults int, includeHidden bool) Result {
	if pattern == "" {
		return Result{OK: false, Output: "pattern is required"}
	}
	if maxResults <= 0 {
		maxResults = 50
	}
	root, err := e.resolve(path)
	if err != nil {
		return Result{OK: false, Output: err.Error()}
	}
	source := pattern
	if literal {
		source = regexp.QuoteMeta(pattern)
	}
	flags := ""
	if !caseSensitive {
		flags = "(?i)"
	}
	re, err := regexp.Compile(flags + source)
	if err != nil {
		return Result{OK: false, Output: "invalid grep pattern: " + err.Error()}
	}
	if fileGlob == "" {
		fileGlob = "*"
	}
	var hits []string
	_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || len(hits) >= maxResults {
			return nil
		}
		name := d.Name()
		if !includeHidden && strings.HasPrefix(name, ".") {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		ok, _ := filepath.Match(fileGlob, rel)
		if !ok {
			ok, _ = filepath.Match(fileGlob, name)
		}
		if !ok {
			return nil
		}
		f, err := os.Open(p)
		if err != nil {
			return nil
		}
		defer f.Close()
		scanner := bufio.NewScanner(f)
		// protect against huge lines
		buf := make([]byte, 0, 64*1024)
		scanner.Buffer(buf, 1024*1024)
		lineNo := 0
		for scanner.Scan() {
			lineNo++
			line := scanner.Text()
			loc := re.FindStringIndex(line)
			if loc == nil {
				continue
			}
			hits = append(hits, fmt.Sprintf("%s:%d:%d: %s", rel, lineNo, loc[0]+1, strings.TrimSpace(line)))
			if len(hits) >= maxResults {
				break
			}
		}
		return nil
	})
	if len(hits) == 0 {
		return Result{OK: true, Output: fmt.Sprintf("No matches for %q under %s", pattern, root), Path: root}
	}
	return Result{OK: true, Output: strings.Join(hits, "\n"), Path: root}
}

func (e *Executor) replaceText(ctx context.Context, path, oldString, newString string, replaceAll bool) Result {
	abs, err := e.resolve(path)
	if err != nil {
		return Result{OK: false, Output: err.Error()}
	}
	current := ""
	if b, err := os.ReadFile(abs); err == nil {
		current = string(b)
	} else if !os.IsNotExist(err) {
		return Result{OK: false, Output: err.Error()}
	}
	next := newString
	if oldString != "" {
		if replaceAll {
			if !strings.Contains(current, oldString) {
				return Result{OK: false, Output: "old_string not found"}
			}
			next = strings.ReplaceAll(current, oldString, newString)
		} else {
			idx := strings.Index(current, oldString)
			if idx < 0 {
				return Result{OK: false, Output: "old_string not found"}
			}
			next = current[:idx] + newString + current[idx+len(oldString):]
		}
	} else if current != "" {
		return Result{OK: false, Output: "old_string is required when file already exists"}
	}
	diff := unifiedDiff(path, current, next)
	if result, requested := e.requestApproval(ctx, "replace_text", abs, "Edit "+path, next, diff); requested {
		return result
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return Result{OK: false, Output: err.Error()}
	}
	if err := os.WriteFile(abs, []byte(next), 0o644); err != nil {
		return Result{OK: false, Output: err.Error()}
	}
	return Result{OK: true, Output: "updated " + abs, Diff: diff, Path: abs}
}

func (e *Executor) webFetch(ctx context.Context, rawURL string, maxBytes int) Result {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return Result{OK: false, Output: "url is required"}
	}
	if !strings.HasPrefix(rawURL, "http://") && !strings.HasPrefix(rawURL, "https://") {
		return Result{OK: false, Output: "only http/https URLs are allowed"}
	}
	if host, err := hostOf(rawURL); err == nil && isBlockedHost(host) {
		return Result{OK: false, Output: "blocked host: " + host}
	}
	if maxBytes <= 0 {
		maxBytes = 200_000
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return Result{OK: false, Output: err.Error()}
	}
	req.Header.Set("User-Agent", "CodexDesktop/1.0")
	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return Result{OK: false, Output: err.Error()}
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, int64(maxBytes+1)))
	if err != nil {
		return Result{OK: false, Output: err.Error()}
	}
	truncated := ""
	if len(body) > maxBytes {
		body = body[:maxBytes]
		truncated = "\n...[truncated]"
	}
	if resp.StatusCode >= 400 {
		return Result{OK: false, Output: fmt.Sprintf("HTTP %d\n%s%s", resp.StatusCode, string(body), truncated)}
	}
	return Result{OK: true, Output: string(body) + truncated}
}

func hostOf(rawURL string) (string, error) {
	// avoid importing net/url just for host extraction failures on weird inputs
	rawURL = strings.TrimPrefix(strings.TrimPrefix(rawURL, "https://"), "http://")
	host := rawURL
	if i := strings.IndexAny(host, "/?#"); i >= 0 {
		host = host[:i]
	}
	if i := strings.Index(host, "@"); i >= 0 {
		host = host[i+1:]
	}
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	return strings.Trim(host, "[]"), nil
}

func isBlockedHost(host string) bool {
	host = strings.ToLower(host)
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast()
}

func boolVal(v any) bool {
	switch t := v.(type) {
	case bool:
		return t
	case string:
		return t == "true" || t == "1"
	case float64:
		return t != 0
	default:
		return false
	}
}
