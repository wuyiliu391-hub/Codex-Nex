package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

type Provider struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	BaseURL       string   `json:"baseUrl"`
	APIKey        string   `json:"apiKey,omitempty"`
	HasAPIKey     bool     `json:"hasApiKey,omitempty"`
	Protocol      string   `json:"protocol"`
	Models        []string `json:"models"`
	DefaultModel  string   `json:"defaultModel"`
	ContextWindow int      `json:"contextWindow"`
	MaxOutput     int      `json:"maxOutputTokens"`
}

type Project struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Path string `json:"path"`
}

type MessagePart struct {
	Type    string `json:"type"` // text | tool_call | tool_result | approval | diff | error
	Text    string `json:"text,omitempty"`
	Tool    string `json:"tool,omitempty"`
	CallID  string `json:"callId,omitempty"`
	Args    string `json:"args,omitempty"`
	Result  string `json:"result,omitempty"`
	Path    string `json:"path,omitempty"`
	Diff    string `json:"diff,omitempty"`
	Status  string `json:"status,omitempty"` // pending | approved | denied | done | error
	Approve string `json:"approveId,omitempty"`
}

type Message struct {
	ID         string        `json:"id"`
	Role       string        `json:"role"` // user | assistant | system
	Parts      []MessagePart `json:"parts"`
	CreatedAt  int64         `json:"createdAt"`
	DurationMs int64         `json:"durationMs,omitempty"` // turn wall-clock duration (assistant only)
	Model      string        `json:"model,omitempty"`      // model id used for this turn
	Source     string        `json:"source,omitempty"`     // provider protocol (openai_chat, anthropic, ollama)
	TokensIn   int           `json:"tokensIn,omitempty"`   // prompt tokens (cumulative across steps)
	TokensOut  int           `json:"tokensOut,omitempty"`  // completion tokens (cumulative across steps)
}

type RuntimeEvent struct {
	EventID   string         `json:"eventId"`
	SessionID string         `json:"sessionId"`
	TurnID    string         `json:"turnId"`
	Seq       int64          `json:"seq"`
	Timestamp int64          `json:"timestamp"`
	Type      string         `json:"type"`
	Payload   map[string]any `json:"payload,omitempty"`
}

type SessionRuntime struct {
	Status       string `json:"status,omitempty"` // idle | running | completed | blocked | cancelled | failed
	Phase        string `json:"phase,omitempty"`  // preparing | waiting_llm | reasoning | executing_tool | waiting_approval | responding | completed | cancelled | failed
	TurnID       string `json:"turnId,omitempty"`
	StartedAt    int64  `json:"startedAt,omitempty"`
	FinishedAt   int64  `json:"finishedAt,omitempty"`
	LastEventSeq int64  `json:"lastEventSeq,omitempty"`
	Error        string `json:"error,omitempty"`
}

type SessionTask struct {
	ID        string `json:"id"`
	Step      string `json:"step"`
	Status    string `json:"status"` // pending | in_progress | completed
	CreatedAt int64  `json:"createdAt"`
	UpdatedAt int64  `json:"updatedAt"`
}

type SessionContext struct {
	Summary         string `json:"summary,omitempty"`
	CompactedAt     int64  `json:"compactedAt,omitempty"`
	CompactionCount int    `json:"compactionCount,omitempty"`
}

type Session struct {
	ID              string         `json:"id"`
	Title           string         `json:"title"`
	ProjectID       string         `json:"projectId"`
	ProviderID      string         `json:"providerId"`
	Model           string         `json:"model"`
	Pinned          bool           `json:"pinned"`
	Archived        bool           `json:"archived,omitempty"`
	ArchivedAt      int64          `json:"archivedAt,omitempty"`
	Messages        []Message      `json:"messages"`
	Runtime         SessionRuntime `json:"runtime,omitempty"`
	Tasks           []SessionTask  `json:"tasks,omitempty"`
	TaskExplanation string         `json:"taskExplanation,omitempty"`
	Context         SessionContext `json:"context,omitempty"`
	RuntimeEvents   []RuntimeEvent `json:"runtimeEvents,omitempty"`
	CreatedAt       int64          `json:"createdAt"`
	UpdatedAt       int64          `json:"updatedAt"`
}

// Preferences is the bag of UI-only settings that do not belong in
// Settings because they describe a screen or a widget, not an agent
// behaviour toggle. Persisted atomically as part of State.
type Preferences struct {
	Appearance      AppearanceSettings      `json:"appearance"`
	Voice           VoiceSettings           `json:"voice"`
	Personalization PersonalizationSettings `json:"personalization"`
	Pets            PetSettings             `json:"pets"`
	Browser         BrowserSettings         `json:"browser"`
	ComputerUse     ComputerUseSettings     `json:"computerUse"`
	Git             GitSettings             `json:"git"`
	Environments    EnvironmentSettings     `json:"environments"`
	Worktrees       WorktreeSettings        `json:"worktrees"`
}

type AppearanceSettings struct {
	Theme          string `json:"theme"`
	Accent         string `json:"accent"`
	UIFontFamily   string `json:"uiFontFamily"`
	CodeFontFamily string `json:"codeFontFamily"`
	UIFontSize     int    `json:"uiFontSize"`
	CodeFontSize   int    `json:"codeFontSize"`
	Contrast       string `json:"contrast"`
	ReduceMotion   bool   `json:"reduceMotion"`
	PointerCursors bool   `json:"pointerCursors"`
	DiffMarkers    bool   `json:"diffMarkers"`
}

type VoiceSettings struct {
	TTS        bool     `json:"tts"`
	Hotkey     string   `json:"hotkey"`
	KeepBar    bool     `json:"keepBar"`
	Dictionary string   `json:"dictionary"`
	Microphone string   `json:"microphone"`
	Recent     []string `json:"recent"`
}

type PersonalizationSettings struct {
	Personality        string `json:"personality"`
	CustomInstructions string `json:"customInstructions"`
	MemoryEnabled      bool   `json:"memoryEnabled"`
}

type PetSettings struct {
	Selected  string `json:"selected"`
	Directory string `json:"directory"`
	Size      int    `json:"size"`
	Asleep    bool   `json:"asleep"`
}

type BrowserSettings struct {
	Enabled       bool              `json:"enabled"`
	OpenTarget    string            `json:"openTarget"`
	Screenshots   string            `json:"screenshots"`
	Downloads     string            `json:"downloads"`
	Permissions   map[string]string `json:"permissions"`
	DeveloperMode bool              `json:"developerMode"`
	FullCDPAccess bool              `json:"fullCdpAccess"`
}

type ComputerUseSettings struct {
	AnyApp    bool     `json:"anyApp"`
	Allowlist []string `json:"allowlist"`
}

type GitSettings struct {
	BranchPrefix       string `json:"branchPrefix"`
	MergeMethod        string `json:"mergeMethod"`
	ForcePush          bool   `json:"forcePush"`
	DraftPR            bool   `json:"draftPR"`
	ReviewDelivery     string `json:"reviewDelivery"`
	CommitInstructions string `json:"commitInstructions"`
}

type EnvironmentSettings struct {
	Projects []string `json:"projects"`
}

type WorktreeSettings struct {
	Root        string `json:"root"`
	AutoCleanup bool   `json:"autoCleanup"`
	Retention   int    `json:"retention"`
}

type ShortcutBinding struct {
	ID    string   `json:"id"`
	Label string   `json:"label"`
	Keys  []string `json:"keys"`
}

type PluginEntry struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Desc        string   `json:"desc"`
	Installed   bool     `json:"installed"`
	Enabled     bool     `json:"enabled"`
	Tag         string   `json:"tag"`
	LogoLetter  string   `json:"logoLetter"`
	Source      string   `json:"source,omitempty"`
	Version     string   `json:"version,omitempty"`
	Manifest    string   `json:"manifest,omitempty"`
	Diagnostics string   `json:"diagnostics,omitempty"`
	MCPServers  []string `json:"mcpServers,omitempty"`
	Skills      []string `json:"skills,omitempty"`
}

type Pet struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Selected bool   `json:"selected"`
	Desc     string `json:"desc"`
	Thumb    string `json:"thumb"`
}

type SSHConnection struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Host          string `json:"host"`
	User          string `json:"user"`
	Port          int    `json:"port"`
	Identity      string `json:"identity"`
	AuthMethod    string `json:"authMethod,omitempty"`
	Status        string `json:"status,omitempty"`
	LastCheckedAt int64  `json:"lastCheckedAt,omitempty"`
	LastError     string `json:"lastError,omitempty"`
}

type DependencyCheckResult struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Command   string `json:"command"`
	Path      string `json:"path,omitempty"`
	Version   string `json:"version,omitempty"`
	Status    string `json:"status"` // ok | missing | error
	Detail    string `json:"detail,omitempty"`
	CheckedAt int64  `json:"checkedAt"`
}

type HookEntry struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Event     string `json:"event"` // before_tool | after_tool
	Tool      string `json:"tool,omitempty"`
	Command   string `json:"command"`
	CWD       string `json:"cwd,omitempty"`
	Enabled   bool   `json:"enabled"`
	LastRun   int64  `json:"lastRun,omitempty"`
	LastError string `json:"lastError,omitempty"`
}

type MCPServerEntry struct {
	ID               string                        `json:"id"`
	Name             string                        `json:"name"`
	Transport        string                        `json:"transport"`
	Command          string                        `json:"command,omitempty"`
	Args             []string                      `json:"args,omitempty"`
	CWD              string                        `json:"cwd,omitempty"`
	Env              map[string]string             `json:"env,omitempty"`
	ServerURL        string                        `json:"serverUrl,omitempty"`
	Headers          map[string]string             `json:"headers,omitempty"`
	Authorization    string                        `json:"authorization,omitempty"`
	HasAuthorization bool                          `json:"hasAuthorization,omitempty"`
	TimeoutMs        int                           `json:"timeoutMs,omitempty"`
	Enabled          bool                          `json:"enabled"`
	Status           string                        `json:"status"`
	LastError        string                        `json:"lastError,omitempty"`
	Tools            []string                      `json:"tools,omitempty"`
	ToolPolicies     map[string]MCPToolPolicyEntry `json:"toolPolicies,omitempty"`
}

type MCPToolPolicyEntry struct {
	Policy string `json:"policy"`
}

type BrowserSitePermission struct {
	Origin     string `json:"origin"`
	Permission string `json:"permission"`
	CreatedAt  int64  `json:"createdAt"`
}

type WorktreeEntry struct {
	Path      string `json:"path"`
	Branch    string `json:"branch,omitempty"`
	ProjectID string `json:"projectId,omitempty"`
	CreatedAt int64  `json:"createdAt,omitempty"`
	Status    string `json:"status"`
}

type NotificationEvent struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Body      string `json:"body"`
	CreatedAt int64  `json:"createdAt"`
}

type MemoryItem struct {
	ID        string `json:"id"`
	Text      string `json:"text"`
	CreatedAt int64  `json:"createdAt"`
	UpdatedAt int64  `json:"updatedAt"`
}

type ScheduledTask struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	When      string `json:"when"`
	Status    string `json:"status"`
	Cron      string `json:"cron"`
	CreatedAt int64  `json:"createdAt"`
}

type PullRequestItem struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Number    int    `json:"number"`
	State     string `json:"state"`
	Author    string `json:"author"`
	UpdatedAt int64  `json:"updatedAt"`
}

type Settings struct {
	Theme               string             `json:"theme"`              // system | light | dark
	DefaultPermissions  string             `json:"defaultPermissions"` // workspace | full
	AutoReview          bool               `json:"autoReview"`
	FullAccess          bool               `json:"fullAccess"`
	DataDir             string             `json:"dataDir,omitempty"`
	ActiveProviderID    string             `json:"activeProviderId"`
	ActiveModel         string             `json:"activeModel"`
	ActiveSessionID     string             `json:"activeSessionId,omitempty"`
	ActiveProjectID     string             `json:"activeProjectId,omitempty"`
	Shell               string             `json:"shell"` // powershell | cmd
	TerminalShell       string             `json:"terminalShell"`
	Language            string             `json:"language"`
	MCPServer           bool               `json:"mcpServer"`
	MCPServerPort       int                `json:"mcpServerPort"`
	FileOpenDestination string             `json:"fileOpenDestination"`
	BottomPanel         bool               `json:"bottomPanel"`
	FollowUpMode        string             `json:"followUpMode"`
	SuggestedPrompts    bool               `json:"suggestedPrompts"`
	NotifyTaskUpdates   bool               `json:"notifyTaskUpdates"`
	NotifyScheduled     bool               `json:"notifyScheduled"`
	ApprovalPolicy      string             `json:"approvalPolicy"`
	Sandbox             string             `json:"sandbox"`
	RuntimeParams       AgentRuntimeParams `json:"runtimeParams,omitempty"`
}

type State struct {
	SchemaVersion   int                     `json:"schemaVersion"`
	Settings        Settings                `json:"settings"`
	Preferences     Preferences             `json:"preferences"`
	Providers       []Provider              `json:"providers"`
	Projects        []Project               `json:"projects"`
	Sessions        []Session               `json:"sessions"`
	Shortcuts       []ShortcutBinding       `json:"shortcuts"`
	Plugins         []PluginEntry           `json:"plugins"`
	Pets            []Pet                   `json:"pets"`
	Connections     []SSHConnection         `json:"connections"`
	Scheduled       []ScheduledTask         `json:"scheduled"`
	PullRequests    []PullRequestItem       `json:"pullRequests"`
	Dependencies    []DependencyCheckResult `json:"dependencies,omitempty"`
	Hooks           []HookEntry             `json:"hooks,omitempty"`
	MCPServers      []MCPServerEntry        `json:"mcpServers,omitempty"`
	SitePermissions []BrowserSitePermission `json:"sitePermissions,omitempty"`
	Worktrees       []WorktreeEntry         `json:"worktrees,omitempty"`
	Notifications   []NotificationEvent     `json:"notifications,omitempty"`
	Memory          []MemoryItem            `json:"memory,omitempty"`
	Snapshots       []SnapshotEntry         `json:"snapshots,omitempty"`
	Skills          []SkillEntry            `json:"skills,omitempty"`
	GitRepos        []GitRepoEntry          `json:"gitRepos,omitempty"`
	LSPServers      []LSPServerEntry        `json:"lspServers,omitempty"`
}

type Store struct {
	mu   sync.RWMutex
	path string
	dir  string
	data State
}

const CurrentSchemaVersion = 2

func Open(dir string) (*Store, error) {
	if strings.TrimSpace(dir) == "" {
		dir = DataDir()
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	s := &Store{path: StateFileFor(dir), dir: dir}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) load() error {
	b, err := os.ReadFile(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			s.data = defaultState()
			return s.saveLocked()
		}
		return err
	}
	if err := json.Unmarshal(b, &s.data); err != nil {
		return fmt.Errorf("decode state: %w", err)
	}
	migrateState(&s.data)
	if s.data.Settings.Theme == "" {
		s.data.Settings.Theme = "light"
	}
	if s.data.Settings.Shell == "" {
		s.data.Settings.Shell = "powershell"
	}
	// no stock providers — empty list means user must add real endpoints
	if s.data.Providers == nil {
		s.data.Providers = []Provider{}
	}
	mergeDefaults(&s.data)
	if err := ValidateState(s.data); err != nil {
		return fmt.Errorf("validate state: %w", err)
	}
	// Spill any legacy embedded Messages / RuntimeEvents to per-session files
	// (pre-split format), then reload payloads from those files into memory.
	if err := s.migrateLegacySessionPayloads(); err != nil {
		return fmt.Errorf("migrate session payloads: %w", err)
	}
	if err := s.loadSessionPayloadsLocked(); err != nil {
		return fmt.Errorf("load session payloads: %w", err)
	}
	// Rewrite state.json without legacy payloads so future loads skip migration.
	return s.saveLocked()
}

func mergeDefaults(s *State) {
	def := defaultState()
	mergeSettings(&s.Settings, def.Settings)
	mergePreferences(&s.Preferences, def.Preferences)
	if len(s.Shortcuts) == 0 {
		s.Shortcuts = def.Shortcuts
	}
	if len(s.Plugins) == 0 {
		s.Plugins = def.Plugins
	}
	if len(s.Pets) == 0 {
		s.Pets = def.Pets
	}
	if s.Preferences.Browser.Permissions == nil {
		s.Preferences.Browser.Permissions = map[string]string{}
	}
}

func mergeSettings(s *Settings, def Settings) {
	if s.Theme == "" {
		s.Theme = def.Theme
	}
	if s.DataDir == "" {
		s.DataDir = def.DataDir
	}
	if s.DefaultPermissions == "" {
		s.DefaultPermissions = def.DefaultPermissions
	}
	if s.Shell == "" {
		s.Shell = def.Shell
	}
	if s.TerminalShell == "" {
		s.TerminalShell = def.TerminalShell
	}
	if s.Language == "" {
		s.Language = def.Language
	}
	if s.MCPServerPort == 0 {
		s.MCPServerPort = def.MCPServerPort
	}
	if s.FileOpenDestination == "" {
		s.FileOpenDestination = def.FileOpenDestination
	}
	if s.FollowUpMode == "" {
		s.FollowUpMode = def.FollowUpMode
	}
	if s.ApprovalPolicy == "" {
		s.ApprovalPolicy = def.ApprovalPolicy
	}
	if s.Sandbox == "" {
		s.Sandbox = def.Sandbox
	}
}

func mergePreferences(p *Preferences, def Preferences) {
	mergeAppearance(&p.Appearance, def.Appearance)
	if p.Voice.Hotkey == "" {
		p.Voice.Hotkey = def.Voice.Hotkey
	}
	if p.Voice.Microphone == "" {
		p.Voice.Microphone = def.Voice.Microphone
	}
	if p.Personalization.Personality == "" {
		p.Personalization.Personality = def.Personalization.Personality
	}
	if p.Pets.Selected == "" {
		p.Pets.Selected = def.Pets.Selected
	}
	if p.Pets.Size == 0 {
		p.Pets.Size = def.Pets.Size
	}
	if p.Browser.OpenTarget == "" {
		p.Browser.OpenTarget = def.Browser.OpenTarget
	}
	if p.Browser.Screenshots == "" {
		p.Browser.Screenshots = def.Browser.Screenshots
	}
	if p.Git.MergeMethod == "" {
		p.Git.MergeMethod = def.Git.MergeMethod
	}
	if p.Git.ReviewDelivery == "" {
		p.Git.ReviewDelivery = def.Git.ReviewDelivery
	}
	if p.Worktrees.Retention == 0 {
		p.Worktrees.Retention = def.Worktrees.Retention
	}
}

func mergeAppearance(a *AppearanceSettings, def AppearanceSettings) {
	if a.Theme == "" {
		a.Theme = def.Theme
	}
	if a.Accent == "" {
		a.Accent = def.Accent
	}
	if a.UIFontFamily == "" {
		a.UIFontFamily = def.UIFontFamily
	}
	if a.CodeFontFamily == "" {
		a.CodeFontFamily = def.CodeFontFamily
	}
	if a.UIFontSize == 0 {
		a.UIFontSize = def.UIFontSize
	}
	if a.CodeFontSize == 0 {
		a.CodeFontSize = def.CodeFontSize
	}
	if a.Contrast == "" {
		a.Contrast = def.Contrast
	}
}

// saveLocked serialises the current state to state.json atomically.
//
// Per-session payloads (Messages, RuntimeEvents) are stripped: they live in
// <dataDir>/sessions/<id>.json and <id>.events.jsonl. This keeps state.json
// small so an atomic tmp+rename on every meta update is cheap.
func (s *Store) saveLocked() error {
	snapshot := s.data
	snapshot.Sessions = stripSessionPayloads(s.data.Sessions)
	b, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func (s *Store) Save() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveLocked()
}

func defaultState() State {
	return State{
		SchemaVersion: CurrentSchemaVersion,
		Settings: Settings{
			Theme:               "light",
			DefaultPermissions:  "workspace",
			AutoReview:          true,
			FullAccess:          false,
			Shell:               "powershell",
			TerminalShell:       "powershell",
			Language:            "en",
			MCPServerPort:       1455,
			FileOpenDestination: "editor",
			BottomPanel:         true,
			FollowUpMode:        "ask",
			SuggestedPrompts:    true,
			NotifyTaskUpdates:   true,
			NotifyScheduled:     true,
			ApprovalPolicy:      "ask",
			Sandbox:             "relaxed",
		},
		Preferences: Preferences{
			Appearance: AppearanceSettings{
				Theme:          "system",
				Accent:         "blue",
				UIFontFamily:   "Segoe UI Variable",
				CodeFontFamily: "Carlito",
				UIFontSize:     15,
				CodeFontSize:   13,
				Contrast:       "standard",
				PointerCursors: true,
				DiffMarkers:    true,
			},
			Voice:           VoiceSettings{TTS: false, Hotkey: "Ctrl+Shift+Space", KeepBar: true, Microphone: "Default"},
			Personalization: PersonalizationSettings{Personality: "friendly", MemoryEnabled: true},
			Pets:            PetSettings{Selected: "codex", Size: 100},
			Browser:         BrowserSettings{Enabled: true, OpenTarget: "embedded", Screenshots: "ask", Permissions: map[string]string{}},
			ComputerUse:     ComputerUseSettings{Allowlist: []string{}},
			Git:             GitSettings{MergeMethod: "squash", ReviewDelivery: "comments"},
			Worktrees:       WorktreeSettings{AutoCleanup: true, Retention: 15},
		},
		Shortcuts:       defaultShortcuts(),
		Plugins:         defaultPlugins(),
		Pets:            defaultPets(),
		Providers:       defaultProviders(),
		Projects:        []Project{},
		Sessions:        []Session{},
		Dependencies:    []DependencyCheckResult{},
		Hooks:           []HookEntry{},
		MCPServers:      defaultMCPServers(),
		SitePermissions: []BrowserSitePermission{},
		Worktrees:       []WorktreeEntry{},
		Notifications:   []NotificationEvent{},
		Memory:          []MemoryItem{},
	}
}

func defaultShortcuts() []ShortcutBinding {
	return []ShortcutBinding{
		{ID: "new-task", Label: "New task", Keys: []string{"Ctrl", "N"}},
		{ID: "new-window", Label: "New window", Keys: []string{"Ctrl", "Shift", "N"}},
		{ID: "open-folder", Label: "Open folder...", Keys: []string{"Ctrl", "O"}},
		{ID: "settings", Label: "Settings", Keys: []string{"Ctrl", ","}},
		{ID: "toggle-sidebar", Label: "Toggle sidebar", Keys: []string{"Ctrl", "B"}},
		{ID: "toggle-panel", Label: "Toggle bottom panel", Keys: []string{"Ctrl", "J"}},
		{ID: "open-terminal", Label: "Open terminal", Keys: []string{"Ctrl", "`"}},
		{ID: "find", Label: "Find", Keys: []string{"Ctrl", "F"}},
		{ID: "previous-task", Label: "Previous task", Keys: []string{"Ctrl", "Shift", "["}},
		{ID: "next-task", Label: "Next task", Keys: []string{"Ctrl", "Shift", "]"}},
		{ID: "back", Label: "Back", Keys: []string{"Ctrl", "["}},
		{ID: "forward", Label: "Forward", Keys: []string{"Ctrl", "]"}},
		{ID: "zoom-in", Label: "Zoom in", Keys: []string{"Ctrl", "Shift", "="}},
		{ID: "zoom-out", Label: "Zoom out", Keys: []string{"Ctrl", "-"}},
		{ID: "actual-size", Label: "Actual size", Keys: []string{"Ctrl", "0"}},
		{ID: "fullscreen", Label: "Toggle fullscreen", Keys: []string{"F11"}},
		{ID: "send", Label: "Send message", Keys: []string{"Enter"}},
		{ID: "approve", Label: "Approve tool call", Keys: []string{"Ctrl", "Enter"}},
	}
}

func defaultPlugins() []PluginEntry {
	return []PluginEntry{
		{ID: "browser", Name: "Browser", Desc: "Open web pages and inspect live content.", Installed: true, Enabled: true, Tag: "Plugins", LogoLetter: "B", Source: "builtin", Version: "1.0.0"},
		{ID: "visualize", Name: "Visualize", Desc: "Create visual previews and diagrams.", Installed: true, Enabled: true, Tag: "Plugins", LogoLetter: "V", Source: "builtin", Version: "1.0.0"},
		{ID: "codex-mcp", Name: "Codex MCP Server", Desc: "Expose Codex capabilities to local MCP clients.", Installed: false, Enabled: false, Tag: "MCPs", LogoLetter: "M", Source: "builtin", Version: "1.0.0", MCPServers: []string{"codex-local"}},
		{ID: "marketplace", Name: "Marketplace", Desc: "Browse and install more plugins.", Installed: false, Enabled: false, Tag: "Marketplace", LogoLetter: "+", Source: "builtin", Version: "1.0.0"},
	}
}

func defaultMCPServers() []MCPServerEntry {
	return []MCPServerEntry{
		{ID: "codex-local", Name: "Codex MCP Server", Transport: "local", Enabled: false, Status: "stopped", Tools: []string{"list_projects", "list_sessions", "open_path"}},
	}
}

func defaultPets() []Pet {
	return []Pet{
		{ID: "codex", Name: "Codex", Selected: true, Desc: "A helpful desk companion.", Thumb: "assets/pets/codex-spritesheet-v6-BRBFriCM.webp"},
		{ID: "dewey", Name: "Dewey", Selected: false, Desc: "Bookworm with a monocle.", Thumb: "assets/pets/dewey-spritesheet-v5-D1KFAW8x.webp"},
		{ID: "bsod", Name: "Bluey", Selected: false, Desc: "Crashes the party (in blue).", Thumb: "assets/pets/bsod-spritesheet-v5-DMVBNs4E.webp"},
		{ID: "fire", Name: "Fireball", Selected: false, Desc: "Hot-headed speed-runner.", Thumb: "assets/pets/fireball-spritesheet-v5-CcKkFG0_.webp"},
		{ID: "hoots", Name: "Hoots", Selected: false, Desc: "Wise owl who plans ahead.", Thumb: "assets/pets/hoots-spritesheet-v8-hys0ZOs6.webp"},
		{ID: "null", Name: "Null Signal", Selected: false, Desc: "Quiet hacker ghost.", Thumb: "assets/pets/null-signal-spritesheet-v7-B59v4kgD.webp"},
		{ID: "rocky", Name: "Rocky", Selected: false, Desc: "Tiny rolling boulder.", Thumb: "assets/pets/rocky-spritesheet-v5-CXtdFM3V.webp"},
		{ID: "seedy", Name: "Seedy", Selected: false, Desc: "Plant-based partner.", Thumb: "assets/pets/seedy-spritesheet-v10-A9vkGoq7.webp"},
		{ID: "stack", Name: "Stacky", Selected: false, Desc: "Tall stack of surprises.", Thumb: "assets/pets/stacky-spritesheet-v6-Y0DWcgq_.webp"},
	}
}

// defaultProviders: empty — model list only from user config / Discover.
func defaultProviders() []Provider {
	return []Provider{}
}

// Snapshot returns a deep copy of the current state. Per-session payloads
// (Messages, RuntimeEvents) are stripped: callers needing them must use
// GetSession / GetRuntimeEvents. This keeps the Wails IPC payload small even
// when hundreds of sessions are loaded.
func (s *Store) Snapshot() State {
	s.mu.RLock()
	defer s.mu.RUnlock()
	snapshot := s.data
	snapshot.Sessions = stripSessionPayloads(s.data.Sessions)
	b, _ := json.Marshal(snapshot)
	var out State
	_ = json.Unmarshal(b, &out)
	return out
}

func (s *Store) Settings() Settings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.data.Settings
}

func (s *Store) UpdateSettings(set Settings) error {
	if err := ValidateSettings(set); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.Settings = set
	return s.saveLocked()
}

func (s *Store) Providers() []Provider {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Provider, len(s.data.Providers))
	copy(out, s.data.Providers)
	return out
}

func (s *Store) UpsertProvider(p Provider) error {
	if p.ID == "" {
		p.ID = uuid.NewString()
	}
	p.BaseURL = strings.TrimRight(strings.TrimSpace(p.BaseURL), "/")
	if err := ValidateProvider(p); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	found := false
	for i := range s.data.Providers {
		if s.data.Providers[i].ID == p.ID {
			s.data.Providers[i] = p
			found = true
			break
		}
	}
	if !found {
		s.data.Providers = append(s.data.Providers, p)
	}
	return s.saveLocked()
}

func (s *Store) ClearProviderAPIKeys() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.data.Providers {
		s.data.Providers[i].APIKey = ""
		s.data.Providers[i].HasAPIKey = true
	}
	return s.saveLocked()
}

func (s *Store) SetProviderHasAPIKey(id string, hasAPIKey bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.data.Providers {
		if s.data.Providers[i].ID != id {
			continue
		}
		s.data.Providers[i].APIKey = ""
		s.data.Providers[i].HasAPIKey = hasAPIKey
		return s.saveLocked()
	}
	return os.ErrNotExist
}

func (s *Store) DeleteProvider(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.data.Providers[:0]
	for _, p := range s.data.Providers {
		if p.ID != id {
			out = append(out, p)
		}
	}
	s.data.Providers = out
	return s.saveLocked()
}

func (s *Store) Projects() []Project {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Project, len(s.data.Projects))
	copy(out, s.data.Projects)
	return out
}

func (s *Store) UpsertProject(p Project) (Project, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p.ID == "" {
		// reuse existing by path
		for _, ex := range s.data.Projects {
			if filepath.Clean(ex.Path) == filepath.Clean(p.Path) {
				p.ID = ex.ID
				break
			}
		}
	}
	if p.ID == "" {
		p.ID = uuid.NewString()
	}
	if p.Name == "" {
		p.Name = filepath.Base(p.Path)
	}
	found := false
	for i := range s.data.Projects {
		if s.data.Projects[i].ID == p.ID {
			s.data.Projects[i] = p
			found = true
			break
		}
	}
	if !found {
		s.data.Projects = append(s.data.Projects, p)
	}
	return p, s.saveLocked()
}

func (s *Store) DeleteProject(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.data.Projects[:0]
	for _, p := range s.data.Projects {
		if p.ID != id {
			out = append(out, p)
		}
	}
	s.data.Projects = out
	// Cascade: drop sessions belonging to the deleted project so the UI never
	// shows orphaned threads under a missing project.
	kept := s.data.Sessions[:0]
	for _, sess := range s.data.Sessions {
		if sess.ProjectID != id {
			kept = append(kept, sess)
		}
	}
	s.data.Sessions = kept
	return s.saveLocked()
}

func (s *Store) Sessions() []Session {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Session, len(s.data.Sessions))
	for i, sess := range s.data.Sessions {
		// strip messages for list
		out[i] = Session{
			ID: sess.ID, Title: sess.Title, ProjectID: sess.ProjectID,
			ProviderID: sess.ProviderID, Model: sess.Model, Pinned: sess.Pinned,
			Runtime: sess.Runtime, Tasks: sess.Tasks, TaskExplanation: sess.TaskExplanation,
			Context: sess.Context, CreatedAt: sess.CreatedAt, UpdatedAt: sess.UpdatedAt,
		}
	}
	return out
}

func (s *Store) GetSession(id string) (Session, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, sess := range s.data.Sessions {
		if sess.ID == id {
			b, _ := json.Marshal(sess)
			var out Session
			_ = json.Unmarshal(b, &out)
			return out, true
		}
	}
	return Session{}, false
}

func (s *Store) CreateSession(projectID, providerID, model, title string) (Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UnixMilli()
	if title == "" {
		title = "新建任务"
	}
	sess := Session{
		ID: uuid.NewString(), Title: title, ProjectID: projectID,
		ProviderID: providerID, Model: model, Messages: []Message{},
		CreatedAt: now, UpdatedAt: now,
	}
	s.data.Sessions = append([]Session{sess}, s.data.Sessions...)
	// No per-session file yet: writeSessionFileLocked would remove an empty
	// file. state.json alone is enough for an empty session.
	return sess, s.saveLocked()
}

func (s *Store) SaveSession(sess Session) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess.UpdatedAt = time.Now().UnixMilli()
	// Persist Messages to the per-session file. state.json only stores meta.
	if err := s.writeSessionFileLocked(sess); err != nil {
		return err
	}
	for i := range s.data.Sessions {
		if s.data.Sessions[i].ID != sess.ID {
			continue
		}
		// Preserve in-memory RuntimeEvents: SaveSession callers do not own
		// the JSONL log. Only meta + Messages are taken from the input.
		events := s.data.Sessions[i].RuntimeEvents
		s.data.Sessions[i] = sess
		s.data.Sessions[i].RuntimeEvents = events
		return s.saveLocked()
	}
	// New session (not previously known): store with empty events.
	sess.RuntimeEvents = nil
	s.data.Sessions = append([]Session{sess}, s.data.Sessions...)
	return s.saveLocked()
}

func (s *Store) DeleteSession(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.data.Sessions[:0]
	removed := false
	for _, sess := range s.data.Sessions {
		if sess.ID == id {
			removed = true
			continue
		}
		out = append(out, sess)
	}
	s.data.Sessions = out
	if !removed {
		return nil
	}
	// Drop per-session payload + event log so a future session reusing the
	// same UUID cannot resurrect old data.
	s.deleteSessionFiles(id)
	return s.saveLocked()
}

func (s *Store) ProviderByID(id string) (Provider, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, p := range s.data.Providers {
		if p.ID == id {
			return p, true
		}
	}
	if len(s.data.Providers) > 0 {
		return s.data.Providers[0], true
	}
	return Provider{}, false
}

func (s *Store) ProjectByID(id string) (Project, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, p := range s.data.Projects {
		if p.ID == id {
			return p, true
		}
	}
	return Project{}, false
}

func NewMessage(role string, parts ...MessagePart) Message {
	return Message{ID: uuid.NewString(), Role: role, Parts: parts, CreatedAt: time.Now().UnixMilli()}
}

const maxRuntimeEvents = 2000

// UpdateSession applies an atomic mutation and persists the result.
func (s *Store) UpdateSession(id string, mutate func(*Session) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.data.Sessions {
		if s.data.Sessions[i].ID != id {
			continue
		}
		if err := mutate(&s.data.Sessions[i]); err != nil {
			return err
		}
		s.data.Sessions[i].UpdatedAt = time.Now().UnixMilli()
		return s.saveLocked()
	}
	return os.ErrNotExist
}

func (s *Store) SetSessionRuntime(id string, runtime SessionRuntime) error {
	return s.UpdateSession(id, func(sess *Session) error {
		sess.Runtime = runtime
		return nil
	})
}

// AppendRuntimeEvent appends one runtime event to the in-memory slice and
// the per-session JSONL log. It does NOT rewrite state.json — the JSONL log
// is the source of truth for events, and Runtime.LastEventSeq is rebuilt
// from the log tail on next load. This makes a tool-event O(1) on disk
// instead of O(state size).
func (s *Store) AppendRuntimeEvent(id string, event RuntimeEvent) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.data.Sessions {
		if s.data.Sessions[i].ID != id {
			continue
		}
		sess := &s.data.Sessions[i]
		sess.Runtime.LastEventSeq = event.Seq
		sess.RuntimeEvents = append(sess.RuntimeEvents, event)
		if len(sess.RuntimeEvents) > maxRuntimeEvents {
			sess.RuntimeEvents = append([]RuntimeEvent(nil), sess.RuntimeEvents[len(sess.RuntimeEvents)-maxRuntimeEvents:]...)
		}
		return s.appendEventToFile(id, event)
	}
	return os.ErrNotExist
}

func (s *Store) RuntimeEvents(id string) ([]RuntimeEvent, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, sess := range s.data.Sessions {
		if sess.ID != id {
			continue
		}
		out := make([]RuntimeEvent, len(sess.RuntimeEvents))
		copy(out, sess.RuntimeEvents)
		return out, nil
	}
	return nil, os.ErrNotExist
}

func (s *Store) SetSessionTasks(id, explanation string, tasks []SessionTask) error {
	return s.UpdateSession(id, func(sess *Session) error {
		sess.TaskExplanation = explanation
		sess.Tasks = append([]SessionTask(nil), tasks...)
		return nil
	})
}

func (s *Store) SetSessionContext(id, summary string, compactedAt int64) error {
	return s.UpdateSession(id, func(sess *Session) error {
		sess.Context.Summary = summary
		sess.Context.CompactedAt = compactedAt
		sess.Context.CompactionCount++
		return nil
	})
}

// --- Preferences / catalogue helpers --------------------------------------

func (s *Store) Preferences() Preferences {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.data.Preferences
}

func (s *Store) UpdatePreferences(p Preferences) error {
	if err := ValidatePreferences(p); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.Preferences = p
	if s.data.Preferences.Browser.Permissions == nil {
		s.data.Preferences.Browser.Permissions = map[string]string{}
	}
	return s.saveLocked()
}

func (s *Store) Shortcuts() []ShortcutBinding {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]ShortcutBinding, len(s.data.Shortcuts))
	copy(out, s.data.Shortcuts)
	return out
}

func (s *Store) SaveShortcuts(in []ShortcutBinding) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.Shortcuts = in
	return s.saveLocked()
}

func (s *Store) Plugins() []PluginEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]PluginEntry, len(s.data.Plugins))
	copy(out, s.data.Plugins)
	return out
}

func (s *Store) SavePlugins(in []PluginEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.Plugins = in
	return s.saveLocked()
}

func (s *Store) Pets() []Pet {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Pet, len(s.data.Pets))
	copy(out, s.data.Pets)
	return out
}

func (s *Store) SavePets(in []Pet) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.Pets = in
	if p := s.data.Preferences; p.Pets.Selected == "" && len(in) > 0 {
		s.data.Preferences.Pets.Selected = in[0].ID
	}
	return s.saveLocked()
}

func (s *Store) Connections() []SSHConnection {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]SSHConnection, len(s.data.Connections))
	copy(out, s.data.Connections)
	return out
}

func (s *Store) SaveConnections(in []SSHConnection) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.Connections = in
	return s.saveLocked()
}

func (s *Store) ScheduledTasks() []ScheduledTask {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]ScheduledTask, len(s.data.Scheduled))
	copy(out, s.data.Scheduled)
	return out
}

func (s *Store) SaveScheduledTasks(in []ScheduledTask) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.Scheduled = in
	return s.saveLocked()
}

func (s *Store) PullRequests() []PullRequestItem {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]PullRequestItem, len(s.data.PullRequests))
	copy(out, s.data.PullRequests)
	return out
}

func (s *Store) SavePullRequests(in []PullRequestItem) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.PullRequests = in
	return s.saveLocked()
}

// --- Archive --------------------------------------------------------------

func (s *Store) ArchiveSession(id string) error {
	return s.UpdateSession(id, func(sess *Session) error {
		sess.Archived = true
		sess.ArchivedAt = time.Now().UnixMilli()
		return nil
	})
}

func (s *Store) UnarchiveSession(id string) error {
	return s.UpdateSession(id, func(sess *Session) error {
		sess.Archived = false
		sess.ArchivedAt = 0
		return nil
	})
}

func (s *Store) DeleteArchivedSessions() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.data.Sessions[:0]
	for _, sess := range s.data.Sessions {
		if sess.Archived {
			s.deleteSessionFiles(sess.ID)
			continue
		}
		out = append(out, sess)
	}
	s.data.Sessions = out
	return s.saveLocked()
}

func (s *Store) ArchivedSessions() []Session {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Session, 0)
	for _, sess := range s.data.Sessions {
		if sess.Archived {
			out = append(out, sess)
		}
	}
	return out
}

func (s *Store) DeleteArchivedSession(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.data.Sessions[:0]
	removed := false
	for _, sess := range s.data.Sessions {
		if sess.ID == id && sess.Archived {
			removed = true
			continue
		}
		out = append(out, sess)
	}
	s.data.Sessions = out
	if !removed {
		return nil
	}
	s.deleteSessionFiles(id)
	return s.saveLocked()
}

func (s *Store) Dependencies() []DependencyCheckResult {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]DependencyCheckResult, len(s.data.Dependencies))
	copy(out, s.data.Dependencies)
	return out
}

func (s *Store) SaveDependencies(in []DependencyCheckResult) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.Dependencies = in
	return s.saveLocked()
}

func (s *Store) Hooks() []HookEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]HookEntry, len(s.data.Hooks))
	copy(out, s.data.Hooks)
	return out
}

func (s *Store) SaveHooks(in []HookEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.Hooks = in
	return s.saveLocked()
}

func (s *Store) UpsertHook(h HookEntry) (HookEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if h.ID == "" {
		h.ID = uuid.NewString()
	}
	found := false
	for i := range s.data.Hooks {
		if s.data.Hooks[i].ID == h.ID {
			s.data.Hooks[i] = h
			found = true
			break
		}
	}
	if !found {
		s.data.Hooks = append(s.data.Hooks, h)
	}
	return h, s.saveLocked()
}

func (s *Store) DeleteHook(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.data.Hooks[:0]
	for _, h := range s.data.Hooks {
		if h.ID != id {
			out = append(out, h)
		}
	}
	s.data.Hooks = out
	return s.saveLocked()
}

func (s *Store) MCPServers() []MCPServerEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]MCPServerEntry, len(s.data.MCPServers))
	copy(out, s.data.MCPServers)
	return out
}

func (s *Store) SaveMCPServers(in []MCPServerEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.MCPServers = in
	return s.saveLocked()
}

func (s *Store) UpsertMCPServer(entry MCPServerEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if entry.ID == "" {
		entry.ID = uuid.NewString()
	}
	found := false
	for i := range s.data.MCPServers {
		if s.data.MCPServers[i].ID == entry.ID {
			s.data.MCPServers[i] = entry
			found = true
			break
		}
	}
	if !found {
		s.data.MCPServers = append(s.data.MCPServers, entry)
	}
	return s.saveLocked()
}

func (s *Store) DeleteMCPServer(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.data.MCPServers[:0]
	found := false
	for _, entry := range s.data.MCPServers {
		if entry.ID == id {
			found = true
			continue
		}
		out = append(out, entry)
	}
	if !found {
		return os.ErrNotExist
	}
	s.data.MCPServers = out
	return s.saveLocked()
}

func (s *Store) SitePermissions() []BrowserSitePermission {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]BrowserSitePermission, len(s.data.SitePermissions))
	copy(out, s.data.SitePermissions)
	return out
}

func (s *Store) SaveSitePermissions(in []BrowserSitePermission) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.SitePermissions = in
	return s.saveLocked()
}

func (s *Store) Worktrees() []WorktreeEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]WorktreeEntry, len(s.data.Worktrees))
	copy(out, s.data.Worktrees)
	return out
}

func (s *Store) SaveWorktrees(in []WorktreeEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.Worktrees = in
	return s.saveLocked()
}

func (s *Store) Notifications() []NotificationEvent {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]NotificationEvent, len(s.data.Notifications))
	copy(out, s.data.Notifications)
	return out
}

func (s *Store) AddNotification(title, body string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.Notifications = append([]NotificationEvent{{ID: uuid.NewString(), Title: title, Body: body, CreatedAt: time.Now().UnixMilli()}}, s.data.Notifications...)
	if len(s.data.Notifications) > 50 {
		s.data.Notifications = s.data.Notifications[:50]
	}
	return s.saveLocked()
}

func (s *Store) Memory() []MemoryItem {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]MemoryItem, len(s.data.Memory))
	copy(out, s.data.Memory)
	return out
}

func (s *Store) UpsertMemory(item MemoryItem) (MemoryItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UnixMilli()
	if item.ID == "" {
		item.ID = uuid.NewString()
		item.CreatedAt = now
	}
	item.UpdatedAt = now
	found := false
	for i := range s.data.Memory {
		if s.data.Memory[i].ID == item.ID {
			if item.CreatedAt == 0 {
				item.CreatedAt = s.data.Memory[i].CreatedAt
			}
			s.data.Memory[i] = item
			found = true
			break
		}
	}
	if !found {
		s.data.Memory = append(s.data.Memory, item)
	}
	return item, s.saveLocked()
}

func (s *Store) DeleteMemory(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.data.Memory[:0]
	for _, item := range s.data.Memory {
		if item.ID != id {
			out = append(out, item)
		}
	}
	s.data.Memory = out
	return s.saveLocked()
}
