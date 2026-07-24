package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"Codex/internal/agent"
	"Codex/internal/audio"
	"Codex/internal/automation"
	"Codex/internal/browser"
	"Codex/internal/calendar"
	"Codex/internal/cinema"
	"Codex/internal/codex"
	"Codex/internal/computeruse"
	"Codex/internal/connector"
	"Codex/internal/git"
	"Codex/internal/hooks"
	"Codex/internal/llm"
	lspservice "Codex/internal/lsp"
	mcpservice "Codex/internal/mcp"
	"Codex/internal/notify"
	"Codex/internal/pty"
	"Codex/internal/scheduler"
	"Codex/internal/secrets"
	"Codex/internal/settingsops"
	"Codex/internal/skill"
	"Codex/internal/snapshot"
	sshservice "Codex/internal/ssh"
	"Codex/internal/store"
	"Codex/internal/tools"

	"github.com/google/uuid"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

type App struct {
	ctx        context.Context
	store      *store.Store
	secrets    *secrets.Vault
	runner     *agent.Runner
	ops        *settingsops.Service
	hooks      *hooks.Service
	notify     *notify.Service
	registry   *tools.Registry
	mcp        *mcpservice.Manager
	localMCP   *mcpservice.LocalServer
	pty        *pty.Manager
	ssh        *sshservice.Manager
	snap       *snapshot.Manager
	lsp        *lspservice.Manager
	sched      *scheduler.Service
	autoSvc    *automation.Service
	connectors *connector.Service
	calendar   *calendar.Service
	cinema     *cinema.Service
	cdp        *browser.Controller
}

func NewApp() *App {
	return &App{}
}

func (a *App) runnerReady() bool {
	return a != nil && a.runner != nil
}

func (a *App) normalizedProviderModel(provider store.Provider, preferred string) string {
	models := make([]string, 0, len(provider.Models))
	seen := make(map[string]struct{}, len(provider.Models))
	for _, model := range provider.Models {
		m := strings.TrimSpace(model)
		if m == "" {
			continue
		}
		if _, ok := seen[m]; ok {
			continue
		}
		seen[m] = struct{}{}
		models = append(models, m)
	}
	if len(models) == 0 {
		return ""
	}
	preferred = strings.TrimSpace(preferred)
	if preferred != "" {
		if _, ok := seen[preferred]; ok {
			return preferred
		}
	}
	def := strings.TrimSpace(provider.DefaultModel)
	if def != "" {
		if _, ok := seen[def]; ok {
			return def
		}
	}
	return models[0]
}

func (a *App) normalizeActiveModelLocked(settings store.Settings) store.Settings {
	providers := a.store.Providers()
	if len(providers) == 0 {
		settings.ActiveProviderID = ""
		settings.ActiveModel = ""
		return settings
	}

	selected := providers[0]
	if settings.ActiveProviderID != "" {
		for i := range providers {
			if providers[i].ID == settings.ActiveProviderID {
				selected = providers[i]
				break
			}
		}
	}
	settings.ActiveProviderID = selected.ID
	settings.ActiveModel = a.normalizedProviderModel(selected, settings.ActiveModel)
	if settings.ActiveModel == "" {
		settings.ActiveProviderID = ""
	}
	return settings
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	ensureBundledBinsOnPath()

	dataDir := store.DataDir()
	st, err := store.Open(dataDir)
	if err != nil {
		runtime.LogError(ctx, "store open "+dataDir+": "+err.Error())
		dataDir = "."
		st, err = store.Open(dataDir)
		if err != nil {
			runtime.LogError(ctx, "store fallback open "+dataDir+": "+err.Error())
			return
		}
	}
	a.store = st
	settings := st.Settings()
	settings.DataDir = dataDir
	_ = st.UpdateSettings(settings)
	runtime.LogInfo(ctx, "Codex data directory: "+dataDir)

	vault, err := secrets.Open(dataDir)
	if err != nil {
		runtime.LogError(ctx, "secret vault open "+dataDir+": "+err.Error())
	} else {
		a.secrets = vault
		a.migrateProviderSecrets()
		runtime.LogInfo(ctx, "secret vault opened: "+dataDir)
	}
	a.ops = &settingsops.Service{Store: st}
	a.hooks = &hooks.Service{Store: st, Shell: st.Settings().Shell}
	a.notify = notify.New(st)
	a.registry = tools.NewRegistry()
	a.mcp = mcpservice.NewManager()
	a.localMCP = mcpservice.NewLocalServer()
	a.pty = pty.NewManager()
	a.ssh = sshservice.NewManager()
	a.snap = snapshot.NewManager(st)
	a.lsp = lspservice.NewManager()
	a.sched = scheduler.New(st, a, func(title, body string) { _ = a.notify.Push(title, body) })
	a.resetStaleRuntimes()
	a.runner = agent.New(st)
	a.runner.SetAppContext(ctx)
	a.runner.SetAPIKeyResolver(a.providerAPIKey)
	a.runner.SetToolRegistry(a.registry)
	a.runner.SetHookRunner(func(hookCtx context.Context, event, tool, cwd, payload string) error {
		_, err := a.hooks.Run(hookCtx, event, tool, cwd, payload)
		return err
	})
	a.runner.SetNotifier(func(title, body string) {
		_ = a.notify.Push(title, body)
	})
	a.initStudioServices(ctx, st)

	if err := a.restoreMCPConnections(); err != nil {
		runtime.LogError(ctx, "restore MCP connections: "+err.Error())
	}
	if st.Settings().MCPServer {
		if _, err := a.startLocalMCP(st.Settings().MCPServerPort); err != nil {
			runtime.LogError(ctx, "start local MCP server: "+err.Error())
		}
	}
	a.sched.Start()
	if _, err := skill.DefaultDiscoverer().DiscoverInto(st); err != nil {
		runtime.LogError(ctx, "skill discovery: "+err.Error())
	}
	for _, entry := range st.LSPServers() {
		if !entry.Enabled {
			continue
		}
		if _, err := a.lsp.Start(ctx, lspservice.ServerConfig{
			ID: entry.ID, Name: entry.Name, Languages: entry.Languages,
			Command: entry.Command, Args: entry.Args,
		}); err != nil {
			runtime.LogError(ctx, "lsp start "+entry.ID+": "+err.Error())
		}
	}

}

func providerSecretKey(id string) string {
	return "provider:" + id + ":api-key"
}

func (a *App) providerAPIKey(id string) string {
	if a.secrets == nil {
		return ""
	}
	value, _ := a.secrets.Get(providerSecretKey(id))
	return value
}

func (a *App) migrateProviderSecrets() {
	if a.secrets == nil {
		return
	}
	providers := a.store.Providers()
	for _, provider := range providers {
		if strings.TrimSpace(provider.APIKey) == "" {
			continue
		}
		if err := a.secrets.Set(providerSecretKey(provider.ID), provider.APIKey); err != nil {
			runtime.LogError(a.ctx, "migrate provider secret: "+err.Error())
			return
		}
	}
	for _, provider := range providers {
		_, hasAPIKey := a.secrets.Get(providerSecretKey(provider.ID))
		if err := a.store.SetProviderHasAPIKey(provider.ID, hasAPIKey); err != nil {
			runtime.LogError(a.ctx, "persist provider secret metadata: "+err.Error())
			return
		}
	}
}

// resetStaleRuntimes clears "running" markers left behind by a previous
// process exit so a restarted app never claims work is still in flight.
func (a *App) shutdown(context.Context) {
	if a.runner != nil {
		a.runner.Interrupt()
	}
	if a.mcp != nil {
		a.mcp.DisconnectAll()
	}
	if a.localMCP != nil {
		_ = a.localMCP.Stop(context.Background())
	}
	if a.pty != nil {
		a.pty.CloseAll()
	}
	if a.ssh != nil {
		a.ssh.DisconnectAll()
	}
	if a.lsp != nil {
		a.lsp.StopAll()
	}
	if a.sched != nil {
		_ = a.sched.Stop()
	}
	a.stopStudioServices()
}

func mcpSecretKey(id string) string {
	return "mcp:" + id + ":authorization"
}

func (a *App) mcpAuthorization(id string) string {
	if a.secrets == nil {
		return ""
	}
	value, _ := a.secrets.Get(mcpSecretKey(id))
	return value
}

func (a *App) mcpConfig(entry store.MCPServerEntry) mcpservice.ServerConfig {
	return mcpservice.ServerConfig{
		ID: entry.ID, Name: entry.Name, Transport: entry.Transport,
		Command: entry.Command, Args: entry.Args, CWD: entry.CWD,
		ServerURL: entry.ServerURL, Env: entry.Env, Headers: entry.Headers,
		Authorization: a.mcpAuthorization(entry.ID),
		Timeout:       time.Duration(entry.TimeoutMs) * time.Millisecond,
	}
}

func (a *App) startLocalMCP(port int) (mcpservice.LocalStatus, error) {
	return a.localMCP.Start(port, mcpservice.LocalCallbacks{
		ListProjects: a.store.Projects,
		ListSessions: a.store.Sessions,
		OpenPath: func(path string) error {
			return a.openPath(path)
		},
	})
}

func (a *App) restoreMCPConnections() error {
	for _, entry := range a.store.MCPServers() {
		if !entry.Enabled || entry.Transport == "local" {
			continue
		}
		server, err := a.mcp.Connect(a.ctx, a.mcpConfig(entry))
		if err != nil {
			entry.Status = "error"
			entry.LastError = err.Error()
			_ = a.store.UpsertMCPServer(entry)
			continue
		}
		server.RegisterInto(a.registry)
		entry.Status = "connected"
		entry.LastError = ""
		entry.Tools = server.ToolNames()
		_ = a.store.UpsertMCPServer(entry)
	}
	return nil
}

func (a *App) resetStaleRuntimes() {
	for _, sess := range a.store.Sessions() {
		if sess.Runtime.Status != "running" {
			continue
		}
		_ = a.store.UpdateSession(sess.ID, func(s *store.Session) error {
			s.Runtime.Status = "interrupted"
			s.Runtime.Phase = "interrupted"
			s.Runtime.FinishedAt = time.Now().UnixMilli()
			if s.Runtime.Error == "" {
				s.Runtime.Error = "app restarted"
			}
			return nil
		})
	}
}

func ensureBundledBinsOnPath() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	dir := filepath.Dir(exe)
	candidates := []string{
		dir,
		filepath.Join(dir, "bin"),
		filepath.Join(dir, "resources"),
		filepath.Join(dir, "resources", "bin"),
	}
	// also next to source during dev
	wd, _ := os.Getwd()
	candidates = append(candidates, filepath.Join(wd, "bin"), filepath.Join(wd, "build", "bin"))
	var add []string
	for _, c := range candidates {
		if st, err := os.Stat(c); err == nil && st.IsDir() {
			add = append(add, c)
		}
	}
	if len(add) == 0 {
		return
	}
	path := os.Getenv("Path")
	if path == "" {
		path = os.Getenv("PATH")
	}
	os.Setenv("Path", strings.Join(add, ";")+";"+path)
	os.Setenv("PATH", os.Getenv("Path"))
}

func (a *App) importLegacyProviders() {
	// Disabled on purpose.
	// The legacy codex-desktop provider cache can repopulate placeholder models
	// and undo user-configured provider selections on startup.
}

func jsonUnmarshal(b []byte, v any) error {
	return jsonUnmarshalImpl(b, v)
}

// --- API surface for frontend ---

func (a *App) GetState() store.State {
	state := a.store.Snapshot()
	keys := 0
	for i := range state.Providers {
		state.Providers[i].APIKey = ""
		state.Providers[i].HasAPIKey = a.providerAPIKey(state.Providers[i].ID) != ""
		if state.Providers[i].HasAPIKey {
			keys++
		}
	}
	runtime.LogInfo(a.ctx, fmt.Sprintf("GetState: %d providers, keys in vault: %d", len(state.Providers), keys))
	return state
}

func (a *App) GetSettings() store.Settings {
	return a.store.Settings()
}

func (a *App) SaveSettings(settings store.Settings) error {
	if err := store.ValidateSettings(settings); err != nil {
		return err
	}
	settings = a.normalizeActiveModelLocked(settings)
	previous := a.store.Settings()
	mcpChanged := previous.MCPServer != settings.MCPServer || previous.MCPServerPort != settings.MCPServerPort
	if mcpChanged {
		if settings.MCPServer {
			if _, err := a.startLocalMCP(settings.MCPServerPort); err != nil {
				return err
			}
		} else if err := a.localMCP.Stop(a.ctx); err != nil {
			return err
		}
	}
	if err := a.store.UpdateSettings(settings); err != nil {
		if mcpChanged {
			if previous.MCPServer {
				_, _ = a.startLocalMCP(previous.MCPServerPort)
			} else {
				_ = a.localMCP.Stop(a.ctx)
			}
		}
		return err
	}
	if a.hooks != nil {
		a.hooks.Shell = settings.Shell
	}
	return nil
}

func (a *App) ListProviders() []store.Provider {
	providers := a.store.Providers()
	for i := range providers {
		providers[i].APIKey = ""
		providers[i].HasAPIKey = a.providerAPIKey(providers[i].ID) != ""
	}
	return providers
}

// SetActiveSession persists the currently selected session (and its project)
// so the user returns to the same conversation after restart.
func (a *App) SetActiveSession(id string) error {
	set := a.store.Settings()
	set.ActiveSessionID = id
	set.ActiveProjectID = ""
	if id != "" {
		if sess, ok := a.store.GetSession(id); ok {
			set.ActiveProjectID = sess.ProjectID
		}
	}
	return a.store.UpdateSettings(set)
}

// SetActiveProject persists only the project selection (no active session)
// so the user lands on the correct project after restart when starting fresh.
func (a *App) SetActiveProject(projectID string) error {
	set := a.store.Settings()
	set.ActiveSessionID = ""
	set.ActiveProjectID = projectID
	return a.store.UpdateSettings(set)
}

func (a *App) NormalizeProviderURL(baseURL, protocol string) string {
	return llm.NormalizeBaseURL(baseURL, protocol)
}

func (a *App) DiscoverProviderModels(baseURL, protocol, apiKey string) ([]string, error) {
	key := strings.TrimSpace(apiKey)
	// empty key + existing provider id not passed; allow blank for local ollama
	ctx, cancel := context.WithTimeout(a.ctx, 25*time.Second)
	defer cancel()
	return llm.ListModels(ctx, baseURL, key, protocol)
}

// ProbeProvider tests upstream capabilities. apiKey blank keeps vault secret
// when providerId is set.
func (a *App) ProbeProvider(providerID, baseURL, protocol, apiKey, model string, checkStream, checkTools, checkVision bool) llm.ProbeResult {
	key := strings.TrimSpace(apiKey)
	if key == "" && providerID != "" {
		key = a.providerAPIKey(providerID)
	}
	ctx, cancel := context.WithTimeout(a.ctx, 90*time.Second)
	defer cancel()
	return llm.Probe(ctx, baseURL, key, protocol, model, checkStream, checkTools, checkVision)
}

func (a *App) SaveProvider(p store.Provider) error {
	if p.ID == "" {
		p.ID = uuid.NewString()
	}
	if p.Protocol == "" {
		p.Protocol = "openai_chat"
	}
	p.BaseURL = llm.NormalizeBaseURL(p.BaseURL, p.Protocol)
	if len(p.Models) == 0 && p.DefaultModel != "" {
		p.Models = []string{p.DefaultModel}
	}
	if p.DefaultModel == "" && len(p.Models) > 0 {
		p.DefaultModel = p.Models[0]
	}
	if p.ContextWindow == 0 {
		p.ContextWindow = 128000
	}
	if p.MaxOutput == 0 {
		p.MaxOutput = 8192
	}
	if a.secrets == nil && p.APIKey != "" {
		return fmt.Errorf("secret vault is unavailable")
	}
	secretKey := providerSecretKey(p.ID)
	oldSecret, hadOldSecret := "", false
	if a.secrets != nil {
		oldSecret, hadOldSecret = a.secrets.Get(secretKey)
	}
	if p.APIKey != "" {
		if err := a.secrets.Set(secretKey, p.APIKey); err != nil {
			return err
		}
		runtime.LogInfo(a.ctx, fmt.Sprintf("provider %s API key saved to vault", p.ID))
	}
	p.APIKey = ""
	p.HasAPIKey = p.HasAPIKey || hadOldSecret || a.providerAPIKey(p.ID) != ""
	if err := a.store.UpsertProvider(p); err != nil {
		if a.secrets != nil {
			if hadOldSecret {
				_ = a.secrets.Set(secretKey, oldSecret)
			} else {
				_ = a.secrets.Delete(secretKey)
			}
		}
		return err
	}
	settings := a.store.Settings()
	if settings.ActiveProviderID == p.ID {
		settings = a.normalizeActiveModelLocked(settings)
		if err := a.store.UpdateSettings(settings); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) DeleteProvider(id string) error {
	oldSecret, hadOldSecret := "", false
	if a.secrets != nil {
		oldSecret, hadOldSecret = a.secrets.Get(providerSecretKey(id))
		if err := a.secrets.Delete(providerSecretKey(id)); err != nil {
			return err
		}
	}
	if err := a.store.DeleteProvider(id); err != nil {
		if a.secrets != nil && hadOldSecret {
			_ = a.secrets.Set(providerSecretKey(id), oldSecret)
		}
		return err
	}
	return nil
}

func (a *App) ListProjects() []store.Project {
	return a.store.Projects()
}

func (a *App) AddProject(path string) (store.Project, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return store.Project{}, fmt.Errorf("empty path")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return store.Project{}, err
	}
	st, err := os.Stat(abs)
	if err != nil || !st.IsDir() {
		return store.Project{}, fmt.Errorf("not a directory: %s", abs)
	}
	p := store.Project{Name: filepath.Base(abs), Path: abs}
	return a.store.UpsertProject(p)
}

func (a *App) PickProjectFolder() (store.Project, error) {
	path, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Add project",
	})
	if err != nil || path == "" {
		return store.Project{}, err
	}
	return a.AddProject(path)
}

func (a *App) PickAttachmentFiles() ([]string, error) {
	return runtime.OpenMultipleFilesDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Add files and photos",
	})
}

func (a *App) DeleteProject(id string) error {
	return a.store.DeleteProject(id)
}

func (a *App) ListSessions() []store.Session {
	return a.store.Sessions()
}

func (a *App) GetSession(id string) (store.Session, error) {
	s, ok := a.store.GetSession(id)
	if !ok {
		return store.Session{}, fmt.Errorf("not found")
	}
	return s, nil
}

func (a *App) NewSession(projectID string) (store.Session, error) {
	set := a.store.Settings()
	if projectID == "" && len(a.store.Projects()) > 0 {
		projectID = a.store.Projects()[0].ID
	}
	provID := set.ActiveProviderID
	model := set.ActiveModel
	if provID == "" {
		if p, ok := a.store.ProviderByID(""); ok {
			provID = p.ID
			if model == "" {
				model = p.DefaultModel
			}
		}
	}
	return a.store.CreateSession(projectID, provID, model, "新建任务")
}

func (a *App) DeleteSession(id string) error {
	return a.store.DeleteSession(id)
}

func (a *App) SaveSession(sess store.Session) error {
	current, ok := a.store.GetSession(sess.ID)
	if !ok {
		return fmt.Errorf("session not found")
	}
	current.Title = sess.Title
	current.ProjectID = sess.ProjectID
	current.ProviderID = sess.ProviderID
	current.Model = sess.Model
	current.Pinned = sess.Pinned
	current.Archived = sess.Archived
	current.Context = sess.Context
	current.Tasks = sess.Tasks
	current.TaskExplanation = sess.TaskExplanation
	current.Runtime = sess.Runtime
	return a.store.SaveSession(current)
}

func (a *App) SendMessage(sessionID, text string) error {
	return a.SendMessageWithAttachments(sessionID, text, nil)
}

// SendMessageWithAttachments sends a user message plus zero or more file
// attachments. Each attachment's path is surfaced to the model so it can
// read the file with the read_file tool. Replaces the old SendMessage's
// disconnected attachment flow (the plan's "attachment plumbing" gap).
func (a *App) SendMessageWithAttachments(sessionID, text string, attachments []agent.Attachment) error {
	text = strings.TrimSpace(text)
	if text == "" && len(attachments) == 0 {
		return fmt.Errorf("empty message")
	}
	if !a.runnerReady() {
		return fmt.Errorf("agent runner is not ready")
	}
	if a.runner.IsSessionRunning(sessionID) {
		return fmt.Errorf("session is already running")
	}
	go func() {
		defer func() {
			if rec := recover(); rec != nil {
				runtime.LogError(a.ctx, fmt.Sprintf("agent run panic: %v", rec))
			}
		}()
		if err := a.runner.RunWithAttachments(a.ctx, sessionID, text, attachments); err != nil {
			runtime.LogError(a.ctx, "agent run: "+err.Error())
		}
	}()
	return nil
}

// RunCodexTurn runs a single autonomous turn using the new codex turn engine.
// It supports both Chat and Responses backends and can iterate through multiple
// model->tool->model steps in one turn, matching the codex-rust thread model.
func (a *App) RunCodexTurn(sessionID, text string) error {
	text = strings.TrimSpace(text)
	if text == "" {
		return fmt.Errorf("empty message")
	}
	sess, ok := a.store.GetSession(sessionID)
	if !ok {
		return fmt.Errorf("session not found")
	}
	prov, ok := a.store.ProviderByID(sess.ProviderID)
	if !ok {
		return fmt.Errorf("provider not found")
	}
	settings := a.store.Settings()
	prefs := a.store.Preferences()
	workDir := ""
	if proj, ok := a.store.ProjectByID(sess.ProjectID); ok {
		workDir = proj.Path
	}

	// Reuse the existing tools.Executor with the current sandbox/approval settings.
	exec := &tools.Executor{
		WorkDir:        workDir,
		FullAccess:     settings.FullAccess,
		Shell:          settings.Shell,
		Sandbox:        settings.Sandbox,
		ApprovalPolicy: settings.ApprovalPolicy,
		Registry:       a.registry,
		RunHooks:       nil,
	}
	adapter := &codex.ExecutorAdapter{Exec: exec}

	history := sessionToCodexMessages(sess)
	history = append(history, codex.Message{Role: codex.RoleUser, Content: text})

	cfg := codex.TurnConfig{
		Model:          sess.Model,
		ProviderID:     prov.ID,
		Protocol:       prov.Protocol,
		BaseURL:        prov.BaseURL,
		APIKey:         a.providerAPIKey(prov.ID),
		SystemPrompt:   a.buildSystemPrompt(sess.ProjectID, workDir, settings, prefs),
		Messages:       history,
		Tools:          adapter.ToolDefs(),
		Params:         codex.GenerationParams{Temperature: 0.2, TopP: 1.0, MaxTokens: prov.MaxOutput},
		ApprovalPolicy: codex.ApprovalPolicy(settings.ApprovalPolicy),
		SandboxPolicy:  codex.SandboxPolicy(settings.Sandbox),
		MaxToolSteps:   25,
		ToolExecutor:   adapter,
		OnEvent: func(ev codex.TurnEvent) {
			if a.ctx == nil {
				return
			}
			if ev.Type == "text" {
				runtime.EventsEmit(a.ctx, "agent:event", agent.Event{Type: "delta", SessionID: sessionID, Text: ev.Text})
			} else if ev.Type == "tool_call" {
				runtime.EventsEmit(a.ctx, "agent:event", agent.Event{Type: "tool_call", SessionID: sessionID, Tool: ev.ToolCall.Function.Name, CallID: ev.ToolCall.ID, Args: ev.ToolCall.Function.Arguments})
			} else if ev.Type == "tool_result" {
				runtime.EventsEmit(a.ctx, "agent:runtime", store.RuntimeEvent{Type: "tool_result", SessionID: sessionID, Payload: map[string]any{"output": ev.ToolResult.Output, "tool_call_id": ev.ToolResult.ToolCallID}})
			} else if ev.Type == "phase" {
				runtime.EventsEmit(a.ctx, "agent:runtime", store.RuntimeEvent{Type: "phase", SessionID: sessionID, Payload: map[string]any{"phase": ev.Phase}})
			} else if ev.Type == "error" {
				runtime.EventsEmit(a.ctx, "agent:event", agent.Event{Type: "error", SessionID: sessionID, Error: ev.Error})
			} else if ev.Type == "done" {
				runtime.EventsEmit(a.ctx, "agent:runtime", store.RuntimeEvent{Type: "turn.completed", SessionID: sessionID})
			}
		},
	}

	go func() {
		defer func() {
			if rec := recover(); rec != nil {
				runtime.LogError(a.ctx, fmt.Sprintf("codex turn panic: %v", rec))
			}
		}()
		turn := codex.NewTurn(sessionID, cfg, history)
		if err := turn.Run(a.ctx); err != nil {
			runtime.LogError(a.ctx, "codex turn: "+err.Error())
			runtime.EventsEmit(a.ctx, "agent:event", agent.Event{Type: "error", SessionID: sessionID, Error: err.Error()})
		}
	}()
	return nil
}

func (a *App) buildSystemPrompt(projectID, workDir string, settings store.Settings, prefs store.Preferences) string {
	access := "workspace-only"
	if settings.FullAccess {
		access = "full access"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "You are Codex, a helpful coding assistant. Work directory: %s. Access mode: %s.\n", workDir, access)
	fmt.Fprintf(&b, "Use the provided tools to read files, run shell commands, and edit code. "+
		"When you need to make a change, prefer apply_patch for precise edits. "+
		"Always think step by step and explain your reasoning briefly before acting.")
	return b.String()
}

func sessionToCodexMessages(sess store.Session) []codex.Message {
	out := make([]codex.Message, 0, len(sess.Messages))
	for _, m := range sess.Messages {
		role := codex.Role(m.Role)
		if role == "" {
			role = codex.RoleUser
		}
		msg := codex.Message{Role: role, Content: ""}
		for _, part := range m.Parts {
			if part.Type == "text" {
				msg.Content += part.Text
			}
		}
		out = append(out, msg)
	}
	return out
}

func (a *App) Interrupt() {
	if !a.runnerReady() {
		return
	}
	a.runner.Interrupt()
}

func (a *App) InterruptSession(sessionID string) {
	if !a.runnerReady() {
		return
	}
	a.runner.InterruptSession(sessionID)
}

func (a *App) IsSessionRunning(sessionID string) bool {
	if !a.runnerReady() {
		return false
	}
	return a.runner.IsSessionRunning(sessionID)
}

func (a *App) GetRuntimeEvents(sessionID string) ([]store.RuntimeEvent, error) {
	return a.store.RuntimeEvents(sessionID)
}

func (a *App) CompactSession(sessionID string) (store.Session, error) {
	if !a.runnerReady() {
		return store.Session{}, fmt.Errorf("agent runner is not ready")
	}
	return a.runner.CompactSession(a.ctx, sessionID)
}

func (a *App) ResolveApproval(id string, approved bool) {
	if !a.runnerReady() {
		return
	}
	a.runner.ResolveApproval(id, approved)
}

func (a *App) IsRunning() bool {
	if !a.runnerReady() {
		return false
	}
	return a.runner.IsRunning()
}

func (a *App) OpenPath(path string) error {
	return a.openPath(path)
}

func (a *App) openPath(path string) error {
	path = strings.TrimSpace(path)
	if path == "" {
		return fmt.Errorf("path is required")
	}
	prefs := a.store.Preferences()
	if strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") {
		if !prefs.Browser.Enabled {
			return fmt.Errorf("browser integration is disabled")
		}
		if prefs.Browser.OpenTarget == "managed" || prefs.Browser.OpenTarget == "embedded" {
			if err := browser.OpenManaged(path, prefs.Browser.Downloads); err == nil {
				return nil
			}
		}
		runtime.BrowserOpenURL(a.ctx, path)
		return nil
	}
	if _, err := os.Stat(path); err != nil {
		return err
	}
	switch a.store.Settings().FileOpenDestination {
	case "system", "new-window", "current-window", "editor", "":
		runtime.BrowserOpenURL(a.ctx, "file:///"+filepath.ToSlash(path))
	default:
		runtime.BrowserOpenURL(a.ctx, "file:///"+filepath.ToSlash(path))
	}
	return nil
}

// --- Aggregate preference/catalogue API -----------------------------------

func (a *App) GetPreferences() store.Preferences {
	return a.store.Preferences()
}

func (a *App) SavePreferences(p store.Preferences) error {
	return a.store.UpdatePreferences(p)
}

func (a *App) ListShortcuts() []store.ShortcutBinding {
	return a.store.Shortcuts()
}

func (a *App) SaveShortcuts(in []store.ShortcutBinding) error {
	return a.store.SaveShortcuts(in)
}

func (a *App) ListPluginEntries() []store.PluginEntry {
	return a.store.Plugins()
}

func (a *App) SavePluginEntries(in []store.PluginEntry) error {
	return a.store.SavePlugins(in)
}

func (a *App) ListPets() []store.Pet {
	return a.store.Pets()
}

func (a *App) SavePets(in []store.Pet) error {
	return a.store.SavePets(in)
}

func (a *App) ListConnections() []store.SSHConnection {
	return a.store.Connections()
}

func (a *App) SaveConnections(in []store.SSHConnection) error {
	return a.store.SaveConnections(in)
}

func (a *App) ListScheduledTasks() []store.ScheduledTask {
	return a.store.ScheduledTasks()
}

func (a *App) SaveScheduledTasks(in []store.ScheduledTask) error {
	if err := a.store.SaveScheduledTasks(in); err != nil {
		return err
	}
	if a.sched != nil {
		a.sched.Reconcile()
	}
	return nil
}

func (a *App) RunScheduledTask(id string) error {
	if a.sched == nil {
		return fmt.Errorf("scheduler unavailable")
	}
	return a.sched.RunNow(id)
}

// RunScheduled implements scheduler.Runner by creating/sending a session message.
func (a *App) RunScheduled(ctx context.Context, task store.ScheduledTask) error {
	sess, err := a.NewSession("")
	if err != nil {
		return err
	}
	text := task.Title
	if task.When != "" {
		text = task.Title + " (" + task.When + ")"
	}
	return a.SendMessage(sess.ID, "Scheduled task: "+text)
}

func (a *App) ListPullRequests() []store.PullRequestItem {
	return a.store.PullRequests()
}

func (a *App) SavePullRequests(in []store.PullRequestItem) error {
	return a.store.SavePullRequests(in)
}

// --- Archive --------------------------------------------------------------

func (a *App) ArchiveSession(id string) error {
	return a.store.ArchiveSession(id)
}

func (a *App) UnarchiveSession(id string) error {
	return a.store.UnarchiveSession(id)
}

func (a *App) ListArchivedSessions() []store.Session {
	return a.store.ArchivedSessions()
}

func (a *App) DeleteArchivedSessions() error {
	return a.store.DeleteArchivedSessions()
}

func (a *App) DeleteArchivedSession(id string) error {
	return a.store.DeleteArchivedSession(id)
}

// --- Settings operations ----------------------------------------------------

func (a *App) CheckDependencies() []store.DependencyCheckResult {
	return a.ops.CheckDependencies(a.ctx)
}

func (a *App) ListDependencyChecks() []store.DependencyCheckResult {
	return a.store.Dependencies()
}

func (a *App) ImportSettingsFromFile() (store.State, error) {
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title:   "Import Codex settings",
		Filters: []runtime.FileFilter{{DisplayName: "JSON files (*.json)", Pattern: "*.json"}},
	})
	if err != nil || path == "" {
		return a.store.Snapshot(), err
	}
	return a.ops.ImportSettingsFile(path)
}

func (a *App) ExportSettingsToFile() error {
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "Export Codex settings",
		DefaultFilename: "codex-settings.json",
		Filters:         []runtime.FileFilter{{DisplayName: "JSON files (*.json)", Pattern: "*.json"}},
	})
	if err != nil || path == "" {
		return err
	}
	return a.ops.ExportSettingsFile(path)
}

func (a *App) GetMCPServerStatus() mcpservice.LocalStatus {
	return a.localMCP.Status()
}

func (a *App) SetMCPServerEnabled(enabled bool) (mcpservice.LocalStatus, error) {
	settings := a.store.Settings()
	settings.MCPServer = enabled
	if err := a.SaveSettings(settings); err != nil {
		return a.localMCP.Status(), err
	}
	return a.localMCP.Status(), nil
}

func (a *App) ListMCPServers() []store.MCPServerEntry {
	entries := a.store.MCPServers()
	for i := range entries {
		entries[i].Authorization = ""
		entries[i].HasAuthorization = a.mcpAuthorization(entries[i].ID) != ""
	}
	return entries
}

func (a *App) SaveMCPServer(entry store.MCPServerEntry) (store.MCPServerEntry, error) {
	if entry.ID == "" {
		entry.ID = uuid.NewString()
	}
	if entry.TimeoutMs == 0 {
		entry.TimeoutMs = 30000
	}
	if err := store.ValidateMCPServer(entry); err != nil {
		return entry, err
	}
	secretKey := mcpSecretKey(entry.ID)
	oldSecret, hadOldSecret := "", false
	if a.secrets != nil {
		oldSecret, hadOldSecret = a.secrets.Get(secretKey)
	}
	if entry.Authorization != "" {
		if a.secrets == nil {
			return entry, fmt.Errorf("secret vault is unavailable")
		}
		if err := a.secrets.Set(secretKey, entry.Authorization); err != nil {
			return entry, err
		}
	}
	entry.Authorization = ""
	entry.HasAuthorization = hadOldSecret || a.mcpAuthorization(entry.ID) != ""
	a.registry.UnregisterPrefix("mcp__" + entry.ID + "__")
	_ = a.mcp.Disconnect(entry.ID)
	if entry.Enabled && entry.Transport != "local" {
		server, err := a.mcp.Connect(a.ctx, a.mcpConfig(entry))
		if err != nil {
			entry.Status = "error"
			entry.LastError = err.Error()
		} else {
			server.RegisterInto(a.registry)
			entry.Status = "connected"
			entry.LastError = ""
			entry.Tools = server.ToolNames()
		}
	} else if entry.Transport != "local" {
		entry.Status = "stopped"
		entry.LastError = ""
		entry.Tools = nil
	}
	if err := a.store.UpsertMCPServer(entry); err != nil {
		if a.secrets != nil {
			if hadOldSecret {
				_ = a.secrets.Set(secretKey, oldSecret)
			} else {
				_ = a.secrets.Delete(secretKey)
			}
		}
		return entry, err
	}
	return entry, nil
}

func (a *App) DeleteMCPServer(id string) error {
	if id == "codex-local" {
		return fmt.Errorf("the built-in MCP server cannot be deleted")
	}
	a.registry.UnregisterPrefix("mcp__" + id + "__")
	if err := a.mcp.Disconnect(id); err != nil {
		return err
	}
	if err := a.store.DeleteMCPServer(id); err != nil {
		return err
	}
	if a.secrets != nil {
		return a.secrets.Delete(mcpSecretKey(id))
	}
	return nil
}

func (a *App) TestMCPConnection(entry store.MCPServerEntry) (store.MCPServerEntry, error) {
	entry.Enabled = true
	saved, err := a.SaveMCPServer(entry)
	if err != nil {
		return saved, err
	}
	if saved.Status == "error" {
		return saved, fmt.Errorf("%s", saved.LastError)
	}
	return saved, nil
}

func (a *App) RefreshMCPTools(id string) (store.MCPServerEntry, error) {
	server := a.mcp.Get(id)
	if server == nil {
		return store.MCPServerEntry{}, fmt.Errorf("MCP server %q is not connected", id)
	}
	if err := server.Refresh(a.ctx); err != nil {
		return store.MCPServerEntry{}, err
	}
	for _, entry := range a.store.MCPServers() {
		if entry.ID != id {
			continue
		}
		a.registry.UnregisterPrefix("mcp__" + id + "__")
		server.RegisterInto(a.registry)
		entry.Tools = server.ToolNames()
		entry.Status = server.Status()
		entry.LastError = server.LastError()
		if err := a.store.UpsertMCPServer(entry); err != nil {
			return entry, err
		}
		return entry, nil
	}
	return store.MCPServerEntry{}, fmt.Errorf("MCP server %q is not configured", id)
}

func (a *App) ListAudioInputDevices() []string {
	devices := listAudioInputDevices()
	if len(devices) == 0 {
		return []string{"Default"}
	}
	return devices
}

func (a *App) ListMemoryItems() []store.MemoryItem {
	return a.store.Memory()
}

func (a *App) SaveMemoryItem(item store.MemoryItem) (store.MemoryItem, error) {
	return a.store.UpsertMemory(item)
}

func (a *App) DeleteMemoryItem(id string) error {
	return a.store.DeleteMemory(id)
}

func (a *App) CreateCustomPet() ([]store.Pet, error) {
	path, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: "Choose custom pet folder"})
	if err != nil || path == "" {
		return a.store.Pets(), err
	}
	pets := a.store.Pets()
	pets = append(pets, store.Pet{ID: fmt.Sprintf("custom-%d", time.Now().UnixMilli()), Name: filepath.Base(path), Desc: "Custom pet folder", Thumb: path})
	return pets, a.store.SavePets(pets)
}

func (a *App) WakePet() error {
	prefs := a.store.Preferences()
	if prefs.Pets.Selected == "" {
		for _, pet := range a.store.Pets() {
			if pet.Selected {
				prefs.Pets.Selected = pet.ID
				break
			}
		}
		if prefs.Pets.Selected == "" && len(a.store.Pets()) > 0 {
			prefs.Pets.Selected = a.store.Pets()[0].ID
		}
	}
	prefs.Pets.Asleep = false
	if err := a.store.UpdatePreferences(prefs); err != nil {
		return err
	}
	if a.notify != nil {
		_ = a.notify.Push("Pet", "Your selected pet is awake.")
	}
	return a.store.AddNotification("Pet", "Your selected pet is awake.")
}

func (a *App) TuckPet() error {
	prefs := a.store.Preferences()
	prefs.Pets.Asleep = true
	if err := a.store.UpdatePreferences(prefs); err != nil {
		return err
	}
	if a.notify != nil {
		_ = a.notify.Push("Pet", "Pet tucked away.")
	}
	return a.store.AddNotification("Pet", "Pet tucked away.")
}

func (a *App) GetBrowserStatus() settingsops.BrowserStatus {
	st := browser.StatusInfo()
	return settingsops.BrowserStatus{
		ChromePath:      st.ChromePath,
		ProfilePath:     st.ProfilePath,
		SitePermissions: a.store.SitePermissions(),
	}
}

func (a *App) PickDownloadsFolder() (string, error) {
	return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: "Choose downloads folder"})
}

func (a *App) ClearBrowserData() error {
	return browser.ClearData()
}

func (a *App) AddSitePermission(origin, permission string) ([]store.BrowserSitePermission, error) {
	return a.ops.AddSitePermission(origin, permission)
}

func (a *App) RemoveSitePermission(origin string) ([]store.BrowserSitePermission, error) {
	return a.ops.RemoveSitePermission(origin)
}

func (a *App) GetComputerUseStatus() settingsops.ComputerUseStatus {
	prefs := a.store.Preferences()
	return settingsops.ComputerUseStatus{
		ChromePath: computeruse.DetectChrome(),
		Allowlist:  computeruse.NormalizeAllowlist(prefs.ComputerUse.Allowlist),
	}
}

func (a *App) PickAllowedApp() (string, error) {
	return runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{Title: "Choose app executable"})
}

func (a *App) TestSSHConnection(id string) (store.SSHConnection, error) {
	connections := a.store.Connections()
	idx := -1
	for i, c := range connections {
		if c.ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return store.SSHConnection{}, fmt.Errorf("connection not found")
	}
	c := connections[idx]
	if c.Port == 0 {
		c.Port = 22
	}
	cfg := sshservice.ConnectionConfig{
		ID: c.ID, Host: c.Host, User: c.User, Port: c.Port, Identity: c.Identity,
	}
	err := a.ssh.Test(cfg)
	c.LastCheckedAt = time.Now().UnixMilli()
	if err != nil {
		c.Status = "error"
		c.LastError = err.Error()
	} else {
		c.Status = "ok"
		c.LastError = ""
	}
	connections[idx] = c
	_ = a.store.SaveConnections(connections)
	return c, err
}

func (a *App) ListHooks() []store.HookEntry {
	return a.store.Hooks()
}

func (a *App) SaveHook(h store.HookEntry) (store.HookEntry, error) {
	return a.store.UpsertHook(h)
}

func (a *App) DeleteHook(id string) error {
	return a.store.DeleteHook(id)
}

func (a *App) TestHook(h store.HookEntry) (store.HookEntry, error) {
	if a.hooks == nil {
		a.hooks = &hooks.Service{Store: a.store, Shell: a.store.Settings().Shell}
	}
	return a.hooks.Test(a.ctx, h)
}

func (a *App) GetGitStatus() settingsops.GitStatus {
	return a.ops.GitStatus(a.ctx)
}

func (a *App) GetProjectEnvironment(projectID string) (settingsops.ProjectEnvironmentStatus, error) {
	return a.ops.ProjectEnvironment(a.ctx, projectID)
}

func (a *App) PickWorktreeRoot() (string, error) {
	return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: "Choose worktrees root"})
}

func (a *App) RefreshWorktrees(root string) ([]store.WorktreeEntry, error) {
	return a.ops.ListWorktrees(a.ctx, root)
}

func (a *App) SendTestNotification() error {
	if a.notify == nil {
		a.notify = notify.New(a.store)
	}
	if err := a.notify.Test(); err != nil {
		// Still keep a dialog fallback so the user gets visible feedback if toast fails.
		_, _ = runtime.MessageDialog(a.ctx, runtime.MessageDialogOptions{Title: "Codex", Message: "Notifications are working."})
		return err
	}
	return nil
}

func (a *App) ListNotifications() []store.NotificationEvent {
	return a.store.Notifications()
}

// --- Skills / snapshots / terminal / git ------------------------------------

func (a *App) ListSkills() []store.SkillEntry {
	return a.store.Skills()
}

func (a *App) ReloadSkills() ([]store.SkillEntry, error) {
	return skill.DefaultDiscoverer().DiscoverInto(a.store)
}

func (a *App) GetSkillDetail(id string) (skill.Skill, error) {
	for _, entry := range a.store.Skills() {
		if entry.ID != id {
			continue
		}
		body, err := skill.LoadBody(entry)
		if err != nil {
			return skill.Skill{SkillEntry: entry}, err
		}
		return skill.Skill{SkillEntry: entry, Body: body}, nil
	}
	return skill.Skill{}, fmt.Errorf("skill not found")
}

func (a *App) SetSkillEnabled(id string, enabled bool) (store.SkillEntry, error) {
	entries := a.store.Skills()
	for i, entry := range entries {
		if entry.ID != id {
			continue
		}
		entries[i].Enabled = enabled
		if err := a.store.SaveSkills(entries); err != nil {
			return entry, err
		}
		return entries[i], nil
	}
	return store.SkillEntry{}, fmt.Errorf("skill not found")
}

func (a *App) CreateSnapshot(sessionID, label string) (store.SnapshotEntry, error) {
	sess, ok := a.store.GetSession(sessionID)
	if !ok {
		return store.SnapshotEntry{}, fmt.Errorf("session not found")
	}
	return a.snap.Create(sess, label)
}

func (a *App) ListSnapshots(sessionID string) []store.SnapshotEntry {
	return a.snap.List(sessionID)
}

func (a *App) RestoreSnapshot(snapshotID string) (store.Session, error) {
	return a.snap.Restore(snapshotID)
}

func (a *App) DeleteSnapshot(snapshotID string) error {
	return a.snap.Delete(snapshotID)
}

func (a *App) OpenShell(sessionID, shell, workDir string) error {
	if sessionID == "" {
		return fmt.Errorf("session id is required")
	}
	if shell == "" {
		shell = a.store.Settings().TerminalShell
	}
	if workDir == "" {
		if projects := a.store.Projects(); len(projects) > 0 {
			workDir = projects[0].Path
		}
	}
	_, err := a.pty.Open(pty.Config{ID: sessionID, Shell: shell, WorkDir: workDir})
	return err
}

func (a *App) WriteShell(sessionID, input string) error {
	sess := a.pty.Get(sessionID)
	if sess == nil {
		return fmt.Errorf("shell session not open")
	}
	_, err := sess.Write(input)
	return err
}

func (a *App) ReadShell(sessionID string, timeoutMs int) (string, error) {
	sess := a.pty.Get(sessionID)
	if sess == nil {
		return "", fmt.Errorf("shell session not open")
	}
	if timeoutMs <= 0 {
		timeoutMs = 200
	}
	return sess.Read(time.Duration(timeoutMs) * time.Millisecond)
}

func (a *App) ResizeShell(sessionID string, cols, rows int) error {
	sess := a.pty.Get(sessionID)
	if sess == nil {
		return fmt.Errorf("shell session not open")
	}
	return sess.Resize(cols, rows)
}

func (a *App) CloseShell(sessionID string) error {
	return a.pty.Close(sessionID)
}

func (a *App) GitStatus(path string) ([]git.FileStatus, error) {
	repo, err := git.Open(path)
	if err != nil {
		return nil, err
	}
	return repo.Status()
}

func (a *App) GitLog(path string, n int) ([]git.LogEntry, error) {
	repo, err := git.Open(path)
	if err != nil {
		return nil, err
	}
	return repo.Log(n)
}

func (a *App) GitBranchList(path string) (string, []string, error) {
	repo, err := git.Open(path)
	if err != nil {
		return "", nil, err
	}
	return repo.BranchSummary()
}

// --- LSP ------------------------------------------------------------------

// LSPStartServer launches a configured language server.
func (a *App) LSPStartServer(cfg lspservice.ServerConfig) error {
	ctx, cancel := context.WithTimeout(a.ctx, 30*time.Second)
	defer cancel()
	_, err := a.lsp.Start(ctx, cfg)
	return err
}

// LSPStopServer terminates a language server.
func (a *App) LSPStopServer(id string) error {
	return a.lsp.Stop(id)
}

// LSPDiagnosticsFor opens a file in the matching language server and returns
// diagnostics. serverID selects a configured server; if empty the manager
// picks one by the file's language id.
func (a *App) LSPDiagnosticsFor(serverID, path, text string) ([]lspservice.Diagnostic, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 30*time.Second)
	defer cancel()
	cl := a.lsp.Get(serverID)
	if cl == nil {
		cl = a.lsp.ForLanguage(lspservice.LanguageIDFor(path))
	}
	if cl == nil {
		return nil, fmt.Errorf("no LSP server for this file")
	}
	return cl.DiagnosticsFor(ctx, path, text, lspservice.LanguageIDFor(path))
}

// LSPDefinition returns go-to-definition locations (0-based line/col).
func (a *App) LSPDefinition(serverID, path, text string, line, col int) ([]lspservice.Definition, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 30*time.Second)
	defer cancel()
	cl := a.lsp.Get(serverID)
	if cl == nil {
		cl = a.lsp.ForLanguage(lspservice.LanguageIDFor(path))
	}
	if cl == nil {
		return nil, fmt.Errorf("no LSP server for this file")
	}
	return cl.Definition(ctx, path, text, line, col)
}

// LSPCompletion returns completion labels (0-based line/col).
func (a *App) LSPCompletion(serverID, path, text string, line, col int) ([]string, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 30*time.Second)
	defer cancel()
	cl := a.lsp.Get(serverID)
	if cl == nil {
		cl = a.lsp.ForLanguage(lspservice.LanguageIDFor(path))
	}
	if cl == nil {
		return nil, fmt.Errorf("no LSP server for this file")
	}
	return cl.Completion(ctx, path, text, line, col)
}

// --- Wails event bridge for the agent --------------------------------------

// OnAgentEvent forwards the existing agent:event channel to the JS bus.
func (a *App) OnAgentEvent(cb func(map[string]any)) {
	if cb == nil {
		return
	}
	runtime.EventsOn(a.ctx, "agent:event", func(ev ...interface{}) {
		if len(ev) == 0 {
			return
		}
		if m, ok := ev[0].(map[string]any); ok {
			cb(m)
			return
		}
		b, _ := jsonMarshal(ev[0])
		var m map[string]any
		_ = jsonUnmarshal(b, &m)
		cb(m)
	})
}

// OnAgentRuntime forwards the agent:runtime channel.
func (a *App) OnAgentRuntime(cb func(map[string]any)) {
	if cb == nil {
		return
	}
	runtime.EventsOn(a.ctx, "agent:runtime", func(ev ...interface{}) {
		if len(ev) == 0 {
			return
		}
		if m, ok := ev[0].(map[string]any); ok {
			cb(m)
			return
		}
		b, _ := jsonMarshal(ev[0])
		var m map[string]any
		_ = jsonUnmarshal(b, &m)
		cb(m)
	})
}

// OnAgentPlanMode forwards the agent:plan_mode channel (active true/false).
func (a *App) OnAgentPlanMode(cb func(map[string]any)) {
	if cb == nil {
		return
	}
	runtime.EventsOn(a.ctx, "agent:plan_mode", func(ev ...interface{}) {
		if len(ev) == 0 {
			return
		}
		if m, ok := ev[0].(map[string]any); ok {
			cb(m)
			return
		}
		b, _ := jsonMarshal(ev[0])
		var m map[string]any
		_ = jsonUnmarshal(b, &m)
		cb(m)
	})
}

// OnAgentQuestion forwards the agent:question channel (ask_user_question tool).
func (a *App) OnAgentQuestion(cb func(map[string]any)) {
	if cb == nil {
		return
	}
	runtime.EventsOn(a.ctx, "agent:question", func(ev ...interface{}) {
		if len(ev) == 0 {
			return
		}
		if m, ok := ev[0].(map[string]any); ok {
			cb(m)
			return
		}
		b, _ := jsonMarshal(ev[0])
		var m map[string]any
		_ = jsonUnmarshal(b, &m)
		cb(m)
	})
}

func jsonMarshal(v any) ([]byte, error) {
	return jsonMarshalImpl(v)
}

func listAudioInputDevices() []string { return audio.ListInputDevices() }
