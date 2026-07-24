package settingsops

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"Codex/internal/store"
)

type Service struct {
	Store *store.Store
}

type MCPStatus struct {
	Running bool   `json:"running"`
	Host    string `json:"host"`
	Port    int    `json:"port"`
	Error   string `json:"error,omitempty"`
}

type BrowserStatus struct {
	ChromePath      string                        `json:"chromePath,omitempty"`
	ProfilePath     string                        `json:"profilePath"`
	SitePermissions []store.BrowserSitePermission `json:"sitePermissions"`
}

type ComputerUseStatus struct {
	ChromePath string   `json:"chromePath,omitempty"`
	Allowlist  []string `json:"allowlist"`
}

type GitStatus struct {
	Available bool   `json:"available"`
	Version   string `json:"version,omitempty"`
	UserName  string `json:"userName,omitempty"`
	UserEmail string `json:"userEmail,omitempty"`
	Error     string `json:"error,omitempty"`
}

type ProjectEnvironmentStatus struct {
	ProjectID string                        `json:"projectId"`
	Name      string                        `json:"name"`
	Path      string                        `json:"path"`
	Exists    bool                          `json:"exists"`
	Git       GitStatus                     `json:"git"`
	Deps      []store.DependencyCheckResult `json:"dependencies"`
}

func (s Service) CheckDependencies(ctx context.Context) []store.DependencyCheckResult {
	checks := []struct {
		id, name, command, versionArg string
	}{
		{"go", "Go", "go", "version"},
		{"git", "Git", "git", "--version"},
		{"node", "Node.js", "node", "--version"},
		{"wails", "Wails", "wails", "version"},
		{"rg", "ripgrep", "rg", "--version"},
		{"ssh", "OpenSSH", "ssh", "-V"},
		{"tesseract", "Tesseract", "tesseract", "--version"},
	}
	out := make([]store.DependencyCheckResult, 0, len(checks))
	now := time.Now().UnixMilli()
	for _, check := range checks {
		res := store.DependencyCheckResult{ID: check.id, Name: check.name, Command: check.command, CheckedAt: now}
		path, err := exec.LookPath(check.command)
		if err != nil {
			res.Status = "missing"
			res.Detail = err.Error()
			out = append(out, res)
			continue
		}
		res.Path = path
		version, err := commandOutput(ctx, check.command, check.versionArg)
		if err != nil {
			res.Status = "error"
			res.Detail = err.Error()
		} else {
			res.Status = "ok"
			res.Version = firstLine(version)
		}
		out = append(out, res)
	}
	_ = s.Store.SaveDependencies(out)
	return out
}

func (s Service) ImportSettingsFile(path string) (store.State, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return store.State{}, errors.New("empty settings path")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return store.State{}, err
	}
	var imported store.State
	if err := json.Unmarshal(b, &imported); err != nil {
		return store.State{}, err
	}
	if imported.Settings.Theme != "" {
		if err := s.Store.UpdateSettings(imported.Settings); err != nil {
			return store.State{}, err
		}
	}
	if imported.Preferences.Appearance.Theme != "" {
		if err := s.Store.UpdatePreferences(imported.Preferences); err != nil {
			return store.State{}, err
		}
	}
	if len(imported.Shortcuts) > 0 {
		_ = s.Store.SaveShortcuts(imported.Shortcuts)
	}
	if len(imported.Plugins) > 0 {
		_ = s.Store.SavePlugins(imported.Plugins)
	}
	if len(imported.Pets) > 0 {
		_ = s.Store.SavePets(imported.Pets)
	}
	if len(imported.Connections) > 0 {
		_ = s.Store.SaveConnections(imported.Connections)
	}
	return s.Store.Snapshot(), nil
}

func (s Service) ExportSettingsFile(path string) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("empty export path")
	}
	b, err := json.MarshalIndent(s.Store.Snapshot(), "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

func (s Service) MCPStatus() MCPStatus {
	settings := s.Store.Settings()
	status := MCPStatus{Host: "127.0.0.1", Port: settings.MCPServerPort}
	if !settings.MCPServer {
		return status
	}
	addr := fmt.Sprintf("127.0.0.1:%d", settings.MCPServerPort)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		status.Running = true
		return status
	}
	_ = ln.Close()
	status.Error = "enabled but listener is not running"
	return status
}

func (s Service) SetMCPServer(enabled bool) (MCPStatus, error) {
	settings := s.Store.Settings()
	settings.MCPServer = enabled
	if settings.MCPServerPort == 0 {
		settings.MCPServerPort = 1455
	}
	servers := s.Store.MCPServers()
	if len(servers) == 0 {
		servers = []store.MCPServerEntry{{ID: "codex-local", Name: "Codex MCP Server", Transport: "local"}}
	}
	for i := range servers {
		if servers[i].ID == "codex-local" {
			servers[i].Enabled = enabled
			if enabled {
				servers[i].Status = "configured"
			} else {
				servers[i].Status = "stopped"
			}
		}
	}
	if err := s.Store.UpdateSettings(settings); err != nil {
		return MCPStatus{}, err
	}
	_ = s.Store.SaveMCPServers(servers)
	return s.MCPStatus(), nil
}

func (s Service) BrowserStatus() BrowserStatus {
	return BrowserStatus{
		ChromePath:      detectChrome(),
		ProfilePath:     browserProfileDir(),
		SitePermissions: s.Store.SitePermissions(),
	}
}

func (s Service) ClearBrowserData() error {
	return os.RemoveAll(browserProfileDir())
}

func (s Service) AddSitePermission(origin, permission string) ([]store.BrowserSitePermission, error) {
	origin = strings.TrimSpace(origin)
	permission = strings.TrimSpace(permission)
	if origin == "" {
		return nil, errors.New("origin is required")
	}
	if permission == "" {
		permission = "allow"
	}
	items := s.Store.SitePermissions()
	found := false
	for i := range items {
		if strings.EqualFold(items[i].Origin, origin) {
			items[i].Permission = permission
			found = true
			break
		}
	}
	if !found {
		items = append(items, store.BrowserSitePermission{Origin: origin, Permission: permission, CreatedAt: time.Now().UnixMilli()})
	}
	return items, s.Store.SaveSitePermissions(items)
}

func (s Service) RemoveSitePermission(origin string) ([]store.BrowserSitePermission, error) {
	items := s.Store.SitePermissions()
	out := items[:0]
	for _, item := range items {
		if !strings.EqualFold(item.Origin, origin) {
			out = append(out, item)
		}
	}
	return out, s.Store.SaveSitePermissions(out)
}

func (s Service) ComputerUseStatus() ComputerUseStatus {
	prefs := s.Store.Preferences()
	return ComputerUseStatus{ChromePath: detectChrome(), Allowlist: prefs.ComputerUse.Allowlist}
}

func (s Service) GitStatus(ctx context.Context) GitStatus {
	path, err := exec.LookPath("git")
	if err != nil {
		return GitStatus{Available: false, Error: err.Error()}
	}
	version, _ := commandOutput(ctx, "git", "--version")
	name, _ := commandOutput(ctx, "git", "config", "--global", "user.name")
	email, _ := commandOutput(ctx, "git", "config", "--global", "user.email")
	_ = path
	return GitStatus{Available: true, Version: firstLine(version), UserName: strings.TrimSpace(name), UserEmail: strings.TrimSpace(email)}
}

func (s Service) ListWorktrees(ctx context.Context, root string) ([]store.WorktreeEntry, error) {
	root = strings.TrimSpace(root)
	if root == "" {
		if wd, err := os.Getwd(); err == nil {
			root = wd
		}
	}
	outText, err := commandOutputInDir(ctx, root, "git", "worktree", "list", "--porcelain")
	if err != nil {
		return nil, err
	}
	items := parseWorktrees(outText)
	_ = s.Store.SaveWorktrees(items)
	return items, nil
}

func (s Service) TestSSHConnection(ctx context.Context, id string) (store.SSHConnection, error) {
	connections := s.Store.Connections()
	idx := -1
	for i, c := range connections {
		if c.ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return store.SSHConnection{}, errors.New("connection not found")
	}
	c := connections[idx]
	if c.Port == 0 {
		c.Port = 22
	}
	target := c.Host
	if c.User != "" {
		target = c.User + "@" + c.Host
	}
	args := []string{"-o", "BatchMode=yes", "-o", "ConnectTimeout=5", "-p", fmt.Sprintf("%d", c.Port)}
	if c.Identity != "" {
		args = append(args, "-i", c.Identity)
	}
	args = append(args, target, "echo", "ok")
	out, err := commandOutput(ctx, "ssh", args...)
	c.LastCheckedAt = time.Now().UnixMilli()
	if err != nil {
		c.Status = "error"
		c.LastError = strings.TrimSpace(out + " " + err.Error())
	} else {
		c.Status = "ok"
		c.LastError = ""
	}
	connections[idx] = c
	_ = s.Store.SaveConnections(connections)
	return c, err
}

func (s Service) ProjectEnvironment(ctx context.Context, id string) (ProjectEnvironmentStatus, error) {
	p, ok := s.Store.ProjectByID(id)
	if !ok {
		return ProjectEnvironmentStatus{}, errors.New("project not found")
	}
	st, err := os.Stat(p.Path)
	status := ProjectEnvironmentStatus{ProjectID: p.ID, Name: p.Name, Path: p.Path, Exists: err == nil && st.IsDir(), Git: s.GitStatus(ctx)}
	status.Deps = s.CheckDependencies(ctx)
	return status, nil
}

func commandOutput(ctx context.Context, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	if runtime.GOOS == "windows" {
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	}
	b, err := cmd.CombinedOutput()
	return string(b), err
}

func commandOutputInDir(ctx context.Context, dir, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	if runtime.GOOS == "windows" {
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	}
	b, err := cmd.CombinedOutput()
	return string(b), err
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return strings.TrimSpace(s[:i])
	}
	return s
}

func browserProfileDir() string {
	base, err := os.UserConfigDir()
	if err != nil {
		base = "."
	}
	return filepath.Join(base, "Codex", "browser-profile")
}

func detectChrome() string {
	candidates := []string{}
	if runtime.GOOS == "windows" {
		programFiles := []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), os.Getenv("LocalAppData")}
		for _, base := range programFiles {
			if base == "" {
				continue
			}
			candidates = append(candidates,
				filepath.Join(base, "Google", "Chrome", "Application", "chrome.exe"),
				filepath.Join(base, "Microsoft", "Edge", "Application", "msedge.exe"),
			)
		}
	}
	for _, name := range []string{"chrome", "google-chrome", "chromium", "msedge"} {
		if path, err := exec.LookPath(name); err == nil {
			return path
		}
	}
	for _, path := range candidates {
		if st, err := os.Stat(path); err == nil && !st.IsDir() {
			return path
		}
	}
	return ""
}

func parseWorktrees(text string) []store.WorktreeEntry {
	var out []store.WorktreeEntry
	var current store.WorktreeEntry
	flush := func() {
		if current.Path != "" {
			if current.Status == "" {
				current.Status = "active"
			}
			out = append(out, current)
		}
		current = store.WorktreeEntry{}
	}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			flush()
			continue
		}
		if strings.HasPrefix(line, "worktree ") {
			current.Path = strings.TrimSpace(strings.TrimPrefix(line, "worktree "))
		}
		if strings.HasPrefix(line, "branch ") {
			current.Branch = strings.TrimPrefix(strings.TrimSpace(strings.TrimPrefix(line, "branch ")), "refs/heads/")
		}
		if line == "bare" || line == "detached" {
			current.Status = line
		}
	}
	flush()
	return out
}
