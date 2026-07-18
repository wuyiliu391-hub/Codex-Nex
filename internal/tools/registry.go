package tools

import (
	"context"
	"sort"
	"strings"
	"sync"

	"Codex/internal/llm"
)

// Registry holds dynamically-registered tools (e.g. from MCP servers or
// plugins). It is the seam that lets new backends inject capabilities into the
// agent loop without modifying tools.go.
//
// When Executor.Registry is non-nil, Run() consults the registry for unknown
// tool names after the built-in dispatch, and the agent's ToolDefs() (which
// the agent already calls as a static function) is supplemented by
// Executor.Registry.Defs() in agent.go via the new AllToolDefs helper.
type Registry struct {
	mu    sync.RWMutex
	tools map[string]registeredTool
}

type registeredTool struct {
	Def     llm.ToolDef
	Handler func(ctx context.Context, argsJSON string) Result
}

func NewRegistry() *Registry {
	return &Registry{tools: make(map[string]registeredTool)}
}

// Register adds or replaces a tool. The handler is called with the raw JSON
// arguments string and returns the same Result type the built-in tools do.
func (r *Registry) Register(def llm.ToolDef, handler func(ctx context.Context, argsJSON string) Result) {
	r.mu.Lock()
	defer r.mu.Unlock()
	def.Type = "function"
	r.tools[def.Function.Name] = registeredTool{Def: def, Handler: handler}
}

// Unregister removes a tool by name.
func (r *Registry) Unregister(name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.tools, name)
}

func (r *Registry) UnregisterPrefix(prefix string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for name := range r.tools {
		if strings.HasPrefix(name, prefix) {
			delete(r.tools, name)
		}
	}
}

// Lookup returns the handler for a named tool.
func (r *Registry) Lookup(name string) (func(ctx context.Context, argsJSON string) Result, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	rt, ok := r.tools[name]
	if !ok {
		return nil, false
	}
	return rt.Handler, true
}

// Defs returns the llm.ToolDef slice for every registered tool, in a stable
// (registration-ish) order suitable for sending to the model.
func (r *Registry) Defs() []llm.ToolDef {
	r.mu.RLock()
	defer r.mu.RUnlock()
	names := make([]string, 0, len(r.tools))
	for name := range r.tools {
		names = append(names, name)
	}
	sort.Strings(names)
	out := make([]llm.ToolDef, 0, len(names))
	for _, name := range names {
		out = append(out, r.tools[name].Def)
	}
	return out
}

// AllToolDefs returns the built-in ToolDefs() augmented with any tools
// registered on the registry. This is the helper the agent should call instead
// of the package-level ToolDefs() when it wants the full, dynamic tool set.
func AllToolDefs(r *Registry) []llm.ToolDef {
	out := append(ToolDefs(), ExtendedToolDefs()...)
	out = append(out, BrowserToolDefs()...)
	out = append(out, StudioToolDefs()...)
	if r == nil {
		return out
	}
	return append(out, r.Defs()...)
}
