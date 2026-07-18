package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"Codex/internal/automation"
	"Codex/internal/browser"
	"Codex/internal/calendar"
	"Codex/internal/cinema"
	"Codex/internal/computeruse"
	"Codex/internal/connector"
	"Codex/internal/plugin"
	"Codex/internal/provider"
	"Codex/internal/skill"
	sshservice "Codex/internal/ssh"
	"Codex/internal/store"
	"Codex/internal/tools"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

type automationExec struct{ app *App }

func (e automationExec) RunAutomation(ctx context.Context, def automation.Definition, run *automation.Run) error {
	sess, err := e.app.NewSession(def.ProjectID)
	if err != nil {
		return err
	}
	run.SessionID = sess.ID
	prompt := def.Prompt
	if prompt == "" {
		prompt = def.Name
	}
	run.Summary = "session " + sess.ID
	return e.app.SendMessage(sess.ID, "[automation] "+prompt)
}

func (a *App) initStudioServices(ctx context.Context, st *store.Store) {
	if svc, err := connector.Open(filepath.Join(store.DefaultDataDir(), "connectors")); err != nil {
		runtime.LogError(ctx, "connector open: "+err.Error())
	} else {
		a.connectors = svc
	}
	if svc, err := calendar.Open(filepath.Join(store.DefaultDataDir(), "calendar")); err != nil {
		runtime.LogError(ctx, "calendar open: "+err.Error())
	} else {
		a.calendar = svc
	}
	if svc, err := cinema.Open(filepath.Join(store.DefaultDataDir(), "cinema")); err != nil {
		runtime.LogError(ctx, "cinema open: "+err.Error())
	} else {
		a.cinema = svc
	}
	autoDir := filepath.Join(store.DefaultDataDir(), "automation")
	if svc, err := automation.Open(autoDir, automationExec{app: a}); err != nil {
		runtime.LogError(ctx, "automation open: "+err.Error())
	} else {
		a.autoSvc = svc
		a.autoSvc.Start()
	}
	a.cdp = browser.NewController("")

	roots := []string{filepath.Join(store.DefaultDataDir(), "plugins", "installed")}
	if abs, err := filepath.Abs(filepath.Join("fanfande_studio", "plugins", "Anybox-Plugins")); err == nil {
		roots = append(roots, abs)
	}
	if entries, err := plugin.Discover(roots...); err == nil {
		_ = plugin.UpsertCatalog(st, entries)
	}

	a.runner.SetExtendedHandlers(&tools.ExtendedHandlers{
		LoadSkill: func(id string) (string, error) {
			for _, entry := range a.store.Skills() {
				if entry.ID == id || entry.Name == id {
					return skill.LoadBody(entry)
				}
			}
			return "", fmt.Errorf("skill not found")
		},
		AskUser: func(ctx context.Context, question string, options []map[string]string) (string, error) {
			payload, _ := jsonMarshal(map[string]any{"question": question, "options": options})
			runtime.EventsEmit(a.ctx, "agent:question", map[string]any{
				"question": question,
				"options":  options,
				"payload":  string(payload),
			})
			return "awaiting-user", nil
		},
		TerminalRun: func(ctx context.Context, sessionID, command string, timeoutMs int) (string, error) {
			if sessionID == "" {
				sessionID = "default"
			}
			if err := a.OpenShell(sessionID, a.store.Settings().TerminalShell, ""); err != nil {
				return "", err
			}
			if err := a.WriteShell(sessionID, command); err != nil {
				return "", err
			}
			if timeoutMs <= 0 {
				timeoutMs = 5000
			}
			return a.ReadShell(sessionID, timeoutMs)
		},
		TerminalRead: func(sessionID string, timeoutMs int) (string, error) {
			if sessionID == "" {
				sessionID = "default"
			}
			return a.ReadShell(sessionID, timeoutMs)
		},
		TerminalWrite: func(sessionID, input string) error {
			if sessionID == "" {
				sessionID = "default"
			}
			return a.WriteShell(sessionID, input)
		},
		TaskCreate: func(title, description string) (string, error) {
			sess, err := a.NewSession("")
			if err != nil {
				return "", err
			}
			_ = a.store.UpdateSession(sess.ID, func(s *store.Session) error {
				s.Title = title
				return nil
			})
			return sess.ID, a.SendMessage(sess.ID, description)
		},
		TaskList: func() (string, error) {
			b, _ := jsonMarshal(a.store.Sessions())
			return string(b), nil
		},
		TaskUpdate: func(id, status, description string) (string, error) {
			err := a.store.UpdateSession(id, func(s *store.Session) error {
				if description != "" {
					s.Title = description
				}
				if status != "" {
					s.Runtime.Status = status
				}
				return nil
			})
			return id, err
		},
		SSHShell: func(ctx context.Context, connectionID, command string) (string, error) {
			var cfg store.SSHConnection
			found := false
			for _, c := range a.store.Connections() {
				if c.ID == connectionID {
					cfg = c
					found = true
					break
				}
			}
			if !found {
				return "", fmt.Errorf("ssh connection not found")
			}
			conn, err := a.ssh.Connect(sshservice.ConnectionConfig{
				ID: cfg.ID, Host: cfg.Host, User: cfg.User, Port: cfg.Port, Identity: cfg.Identity,
			})
			if err != nil {
				return "", err
			}
			stdout, stderr, err := conn.Exec(command)
			out := stdout
			if stderr != "" {
				if out != "" {
					out += "\n"
				}
				out += stderr
			}
			return out, err
		},
		CheckDeps: func(ctx context.Context) (string, error) {
			res := a.ops.CheckDependencies(ctx)
			b, _ := jsonMarshal(res)
			return string(b), nil
		},
	})

	a.runner.SetBrowserHandlers(a.browserHandlers())
	a.runner.SetStudioHandlers(a.studioHandlers())
}

func (a *App) browserHandlers() *tools.BrowserHandlers {
	ctrl := func() *browser.Controller {
		if a.cdp == nil {
			a.cdp = browser.NewController("")
		}
		return a.cdp
	}
	return &tools.BrowserHandlers{
		Status: func(ctx context.Context) (string, error) {
			info := browser.StatusInfo()
			ver, err := ctrl().Client.Version(ctx)
			b, _ := jsonMarshal(map[string]any{"browser": info, "cdp": ver, "error": errString(err)})
			return string(b), nil
		},
		ListTabs: func(ctx context.Context) (string, error) {
			tabs, err := ctrl().Client.ListTargets(ctx)
			if err != nil {
				return "", err
			}
			b, _ := jsonMarshal(tabs)
			return string(b), nil
		},
		OpenTab: func(ctx context.Context, url string) (string, error) {
			t, err := ctrl().Client.NewTab(ctx, url)
			if err != nil {
				return "", err
			}
			b, _ := jsonMarshal(t)
			return string(b), nil
		},
		Navigate: func(ctx context.Context, url string) (string, error) {
			return ctrl().Navigate(ctx, url)
		},
		Snapshot: func(ctx context.Context) (string, error) {
			return ctrl().Snapshot(ctx)
		},
		Screenshot: func(ctx context.Context) (string, error) {
			return ctrl().Screenshot(ctx, "png")
		},
		Click: func(ctx context.Context, x, y float64) (string, error) {
			return ctrl().Click(ctx, x, y)
		},
		Type: func(ctx context.Context, text string) (string, error) {
			return ctrl().TypeText(ctx, text)
		},
		Evaluate: func(ctx context.Context, expression string) (string, error) {
			return ctrl().Evaluate(ctx, expression)
		},
		CloseTab: func(ctx context.Context, id string) (string, error) {
			if err := ctrl().Client.CloseTab(ctx, id); err != nil {
				return "", err
			}
			return "closed " + id, nil
		},
	}
}

func (a *App) studioHandlers() *tools.StudioHandlers {
	return &tools.StudioHandlers{
		SnapshotCreate: func(sessionID, label string) (string, error) {
			if sessionID == "" {
				return "", fmt.Errorf("session_id required")
			}
			sess, ok := a.store.GetSession(sessionID)
			if !ok {
				return "", fmt.Errorf("session not found")
			}
			if label == "" {
				label = "checkpoint"
			}
			entry, err := a.snap.Create(sess, label)
			if err != nil {
				return "", err
			}
			b, _ := jsonMarshal(entry)
			return string(b), nil
		},
		SnapshotList: func(sessionID string) (string, error) {
			b, _ := jsonMarshal(a.snap.List(sessionID))
			return string(b), nil
		},
		SnapshotRestore: func(snapshotID string) (string, error) {
			sess, err := a.snap.Restore(snapshotID)
			if err != nil {
				return "", err
			}
			if err := a.store.SaveSession(sess); err != nil {
				return "", err
			}
			return "restored " + sess.ID, nil
		},
		LSPDiagnostics: func(path, text string) (string, error) {
			if a.lsp == nil {
				return "", fmt.Errorf("lsp unavailable")
			}
			// use first running server; path language inferred by caller config
			for _, entry := range a.store.LSPServers() {
				if !entry.Enabled {
					continue
				}
				diags, err := a.LSPDiagnosticsFor(entry.ID, path, text)
				if err != nil {
					continue
				}
				b, _ := jsonMarshal(diags)
				return string(b), nil
			}
			return "[]", nil
		},
		LSPDefinition: func(path, text string, line, col int) (string, error) {
			for _, entry := range a.store.LSPServers() {
				if !entry.Enabled {
					continue
				}
				defs, err := a.LSPDefinition(entry.ID, path, text, line, col)
				if err != nil {
					continue
				}
				b, _ := jsonMarshal(defs)
				return string(b), nil
			}
			return "[]", nil
		},
		ComputerStatus: func() (string, error) {
			prefs := a.store.Preferences()
			b, _ := jsonMarshal(map[string]any{
				"chrome":    computeruse.DetectChrome(),
				"ocr":       computeruse.OCRStatus(),
				"allowlist": computeruse.NormalizeAllowlist(prefs.ComputerUse.Allowlist),
				"anyApp":    prefs.ComputerUse.AnyApp,
			})
			return string(b), nil
		},
		ComputerAllowed: func(target string) (string, error) {
			prefs := a.store.Preferences()
			if err := computeruse.Allowed(target, prefs.ComputerUse.AnyApp, prefs.ComputerUse.Allowlist); err != nil {
				return "", err
			}
			return "allowed", nil
		},
		EnterPlanMode: func() (string, error) {
			runtime.EventsEmit(a.ctx, "agent:plan_mode", map[string]any{"active": true})
			return "plan mode entered", nil
		},
		ExitPlanMode: func() (string, error) {
			runtime.EventsEmit(a.ctx, "agent:plan_mode", map[string]any{"active": false})
			return "plan mode exited", nil
		},
		ViewImage: func(path string) (string, error) {
			st, err := os.Stat(path)
			if err != nil {
				return "", err
			}
			b, _ := jsonMarshal(map[string]any{
				"path": path, "size": st.Size(), "modTime": st.ModTime().UnixMilli(),
			})
			return string(b), nil
		},
		MCPListResources: func() (string, error) {
			// MCP SDK resource listing is server-dependent; surface connected tool catalog instead.
			out := []map[string]any{}
			for _, s := range a.mcp.Servers() {
				out = append(out, map[string]any{
					"serverId": s.ID(), "name": s.Name(), "tools": s.ToolNames(), "status": s.Status(),
				})
			}
			b, _ := jsonMarshal(out)
			return string(b), nil
		},
		MCPReadResource: func(uri string) (string, error) {
			return "", fmt.Errorf("mcp resource read not supported for uri %s", uri)
		},
	}
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func (a *App) stopStudioServices() {
	if a.autoSvc != nil {
		_ = a.autoSvc.Stop()
	}
}

func (a *App) ListPluginsCatalog() ([]store.PluginEntry, error) {
	root, err := plugin.InstallDir()
	if err != nil {
		return nil, err
	}
	roots := []string{root}
	if abs, err := filepath.Abs(filepath.Join("fanfande_studio", "plugins", "Anybox-Plugins")); err == nil {
		roots = append(roots, abs)
	}
	return plugin.Discover(roots...)
}

func (a *App) InstallPluginFromFolder() (store.PluginEntry, error) {
	path, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: "Install plugin folder"})
	if err != nil || path == "" {
		return store.PluginEntry{}, err
	}
	res, err := plugin.InstallFromDir(path)
	if err != nil {
		return store.PluginEntry{}, err
	}
	_ = plugin.UpsertCatalog(a.store, []store.PluginEntry{res.Plugin})
	return res.Plugin, nil
}

func (a *App) InstallPluginFromZip() (store.PluginEntry, error) {
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title:   "Install plugin ZIP",
		Filters: []runtime.FileFilter{{DisplayName: "Plugin ZIP", Pattern: "*.zip"}},
	})
	if err != nil || path == "" {
		return store.PluginEntry{}, err
	}
	res, err := plugin.InstallFromZIP(path)
	if err != nil {
		return store.PluginEntry{}, err
	}
	_ = plugin.UpsertCatalog(a.store, []store.PluginEntry{res.Plugin})
	return res.Plugin, nil
}

func (a *App) InstallPluginFromURL(url string) (store.PluginEntry, error) {
	res, err := plugin.InstallFromURL(url)
	if err != nil {
		return store.PluginEntry{}, err
	}
	_ = plugin.UpsertCatalog(a.store, []store.PluginEntry{res.Plugin})
	return res.Plugin, nil
}

func (a *App) InstallMarketplacePlugin(id string) (store.PluginEntry, error) {
	studioRoot, _ := filepath.Abs("fanfande_studio")
	res, err := plugin.InstallMarketplaceItem(studioRoot, id)
	if err != nil {
		return store.PluginEntry{}, err
	}
	_ = plugin.UpsertCatalog(a.store, []store.PluginEntry{res.Plugin})
	return res.Plugin, nil
}

func (a *App) SetPluginEnabled(id string, enabled bool) (store.PluginEntry, error) {
	return plugin.Enable(a.store, id, enabled)
}

func (a *App) UninstallPlugin(id string) error {
	if err := plugin.Uninstall(id); err != nil {
		return err
	}
	plugins := a.store.Plugins()
	out := plugins[:0]
	for _, p := range plugins {
		if p.ID == id {
			continue
		}
		out = append(out, p)
	}
	return a.store.SavePlugins(out)
}

func (a *App) ListAutomations() []automation.Definition {
	if a.autoSvc == nil {
		return nil
	}
	return a.autoSvc.List()
}

func (a *App) SaveAutomation(def automation.Definition) (automation.Definition, error) {
	if a.autoSvc == nil {
		return def, fmt.Errorf("automation service unavailable")
	}
	return a.autoSvc.Save(def)
}

func (a *App) DeleteAutomation(id string) error {
	if a.autoSvc == nil {
		return fmt.Errorf("automation service unavailable")
	}
	return a.autoSvc.Delete(id)
}

func (a *App) RunAutomationNow(id string) (automation.Run, error) {
	if a.autoSvc == nil {
		return automation.Run{}, fmt.Errorf("automation service unavailable")
	}
	return a.autoSvc.RunNow(id)
}

func (a *App) ListAutomationRuns(id string) []automation.Run {
	if a.autoSvc == nil {
		return nil
	}
	return a.autoSvc.ListRuns(id)
}

var _ = time.Now

func (a *App) ListConnectors() []connector.Definition {
	if a.connectors == nil {
		return nil
	}
	return a.connectors.List()
}
func (a *App) SaveConnector(item connector.Definition) (connector.Definition, error) {
	if a.connectors == nil {
		return item, fmt.Errorf("connector service unavailable")
	}
	return a.connectors.Save(item)
}
func (a *App) DeleteConnector(id string) error {
	if a.connectors == nil {
		return fmt.Errorf("connector service unavailable")
	}
	return a.connectors.Delete(id)
}
func (a *App) TestConnector(id string) (connector.Definition, error) {
	if a.connectors == nil {
		return connector.Definition{}, fmt.Errorf("connector service unavailable")
	}
	return a.connectors.Test(id)
}

func (a *App) ListCalendarEvents(from, to int64) []calendar.Event {
	if a.calendar == nil {
		return nil
	}
	return a.calendar.List(from, to)
}
func (a *App) SaveCalendarEvent(ev calendar.Event) (calendar.Event, error) {
	if a.calendar == nil {
		return ev, fmt.Errorf("calendar service unavailable")
	}
	return a.calendar.Save(ev)
}
func (a *App) DeleteCalendarEvent(id string) error {
	if a.calendar == nil {
		return fmt.Errorf("calendar service unavailable")
	}
	return a.calendar.Delete(id)
}

func (a *App) ListProviderCatalog() []provider.CatalogItem {
	return provider.BuiltinCatalog()
}

func (a *App) InstallProviderFromCatalog(id string) (store.Provider, error) {
	for _, item := range provider.BuiltinCatalog() {
		if item.ID == id {
			p := provider.ToStoreProvider(item)
			if err := a.SaveProvider(p); err != nil {
				return p, err
			}
			return p, nil
		}
	}
	return store.Provider{}, fmt.Errorf("catalog provider not found")
}

func (a *App) OpenManagedBrowser(url string) error {
	prefs := a.store.Preferences()
	return browser.OpenManaged(url, prefs.Browser.Downloads)
}

func (a *App) OpenManagedBrowserDebug(url string, port int) error {
	prefs := a.store.Preferences()
	return browser.OpenManagedDebug(url, prefs.Browser.Downloads, port)
}

func (a *App) ListBrowserTargets() ([]browser.Target, error) {
	return browser.NewCDP("").ListTargets(a.ctx)
}

func (a *App) BrowserVersion() (map[string]any, error) {
	return browser.NewCDP("").Version(a.ctx)
}

func (a *App) BrowserNavigate(url string) (string, error) {
	if a.cdp == nil {
		a.cdp = browser.NewController("")
	}
	return a.cdp.Navigate(a.ctx, url)
}

func (a *App) BrowserSnapshot() (string, error) {
	if a.cdp == nil {
		a.cdp = browser.NewController("")
	}
	return a.cdp.Snapshot(a.ctx)
}

func (a *App) BrowserScreenshot() (string, error) {
	if a.cdp == nil {
		a.cdp = browser.NewController("")
	}
	return a.cdp.Screenshot(a.ctx, "png")
}

func (a *App) BrowserEvaluate(expression string) (string, error) {
	if a.cdp == nil {
		a.cdp = browser.NewController("")
	}
	return a.cdp.Evaluate(a.ctx, expression)
}

func (a *App) ListCinemaTimelines() []cinema.Timeline {
	if a.cinema == nil {
		return nil
	}
	return a.cinema.ListTimelines()
}

func (a *App) SaveCinemaTimeline(t cinema.Timeline) (cinema.Timeline, error) {
	if a.cinema == nil {
		return t, fmt.Errorf("cinema service unavailable")
	}
	return a.cinema.SaveTimeline(t)
}

func (a *App) DeleteCinemaTimeline(id string) error {
	if a.cinema == nil {
		return fmt.Errorf("cinema service unavailable")
	}
	return a.cinema.DeleteTimeline(id)
}

func (a *App) ListCinemaJobs() []cinema.RenderJob {
	if a.cinema == nil {
		return nil
	}
	return a.cinema.ListJobs()
}

func (a *App) EnqueueCinemaRender(timelineID, outputPath string) (cinema.RenderJob, error) {
	if a.cinema == nil {
		return cinema.RenderJob{}, fmt.Errorf("cinema service unavailable")
	}
	return a.cinema.EnqueueRender(timelineID, outputPath)
}

func (a *App) CancelCinemaJob(id string) error {
	if a.cinema == nil {
		return fmt.Errorf("cinema service unavailable")
	}
	return a.cinema.CancelJob(id)
}

func (a *App) ListAgentTools() []map[string]string {
	defs := tools.AllToolDefs(a.registry)
	out := make([]map[string]string, 0, len(defs))
	for _, d := range defs {
		out = append(out, map[string]string{
			"name": d.Function.Name, "description": d.Function.Description,
		})
	}
	return out
}
