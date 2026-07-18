package tools

import (
	"context"
	"encoding/json"
	"fmt"

	"Codex/internal/llm"
)

// BrowserHandlers bridges managed-browser CDP operations into agent tools.
type BrowserHandlers struct {
	Status     func(ctx context.Context) (string, error)
	ListTabs   func(ctx context.Context) (string, error)
	OpenTab    func(ctx context.Context, url string) (string, error)
	Navigate   func(ctx context.Context, url string) (string, error)
	Snapshot   func(ctx context.Context) (string, error)
	Screenshot func(ctx context.Context) (string, error)
	Click      func(ctx context.Context, x, y float64) (string, error)
	Type       func(ctx context.Context, text string) (string, error)
	Evaluate   func(ctx context.Context, expression string) (string, error)
	CloseTab   func(ctx context.Context, id string) (string, error)
}

func BrowserToolDefs() []llm.ToolDef {
	return []llm.ToolDef{
		fn("browser_status", "Report managed browser / CDP status.", map[string]any{}, nil),
		fn("browser_tabs", "List open managed browser tabs.", map[string]any{}, nil),
		fn("browser_open_tab", "Open a new managed browser tab.", map[string]any{
			"url": map[string]any{"type": "string"},
		}, []string{"url"}),
		fn("browser_navigate", "Navigate the active managed browser tab.", map[string]any{
			"url": map[string]any{"type": "string"},
		}, []string{"url"}),
		fn("browser_snapshot", "Capture page title/url/text snapshot from the active tab.", map[string]any{}, nil),
		fn("browser_screenshot", "Capture a screenshot of the active tab as base64.", map[string]any{}, nil),
		fn("browser_click", "Click at viewport coordinates on the active tab.", map[string]any{
			"x": map[string]any{"type": "number"}, "y": map[string]any{"type": "number"},
		}, []string{"x", "y"}),
		fn("browser_type", "Type text into the focused element on the active tab.", map[string]any{
			"text": map[string]any{"type": "string"},
		}, []string{"text"}),
		fn("browser_evaluate", "Evaluate JavaScript in the active tab.", map[string]any{
			"expression": map[string]any{"type": "string"},
		}, []string{"expression"}),
		fn("browser_close_tab", "Close a managed browser tab by id.", map[string]any{
			"id": map[string]any{"type": "string"},
		}, []string{"id"}),
	}
}

func (e *Executor) runBrowser(ctx context.Context, name string, args map[string]any) (Result, bool) {
	if e.Browser == nil {
		switch name {
		case "browser_status", "browser_tabs", "browser_open_tab", "browser_navigate",
			"browser_snapshot", "browser_screenshot", "browser_click", "browser_type",
			"browser_evaluate", "browser_close_tab":
			return Result{OK: false, Output: "browser handlers unavailable"}, true
		default:
			return Result{}, false
		}
	}
	call := func(fn func() (string, error), riskTool string) Result {
		if riskTool != "" {
			if result, requested := e.requestApproval(ctx, riskTool, "", "Browser action "+riskTool, str(args), ""); requested {
				return result
			}
		}
		out, err := fn()
		if err != nil {
			return Result{OK: false, Output: err.Error()}
		}
		return Result{OK: true, Output: out}
	}
	switch name {
	case "browser_status":
		if e.Browser.Status == nil {
			return Result{OK: false, Output: "browser_status unavailable"}, true
		}
		return call(func() (string, error) { return e.Browser.Status(ctx) }, ""), true
	case "browser_tabs":
		if e.Browser.ListTabs == nil {
			return Result{OK: false, Output: "browser_tabs unavailable"}, true
		}
		return call(func() (string, error) { return e.Browser.ListTabs(ctx) }, ""), true
	case "browser_open_tab":
		if e.Browser.OpenTab == nil {
			return Result{OK: false, Output: "browser_open_tab unavailable"}, true
		}
		return call(func() (string, error) { return e.Browser.OpenTab(ctx, str(args["url"])) }, "browser_open_tab"), true
	case "browser_navigate":
		if e.Browser.Navigate == nil {
			return Result{OK: false, Output: "browser_navigate unavailable"}, true
		}
		return call(func() (string, error) { return e.Browser.Navigate(ctx, str(args["url"])) }, "browser_navigate"), true
	case "browser_snapshot":
		if e.Browser.Snapshot == nil {
			return Result{OK: false, Output: "browser_snapshot unavailable"}, true
		}
		return call(func() (string, error) { return e.Browser.Snapshot(ctx) }, ""), true
	case "browser_screenshot":
		if e.Browser.Screenshot == nil {
			return Result{OK: false, Output: "browser_screenshot unavailable"}, true
		}
		return call(func() (string, error) { return e.Browser.Screenshot(ctx) }, ""), true
	case "browser_click":
		if e.Browser.Click == nil {
			return Result{OK: false, Output: "browser_click unavailable"}, true
		}
		return call(func() (string, error) {
			return e.Browser.Click(ctx, num(args["x"]), num(args["y"]))
		}, "browser_click"), true
	case "browser_type":
		if e.Browser.Type == nil {
			return Result{OK: false, Output: "browser_type unavailable"}, true
		}
		return call(func() (string, error) { return e.Browser.Type(ctx, str(args["text"])) }, "browser_type"), true
	case "browser_evaluate":
		if e.Browser.Evaluate == nil {
			return Result{OK: false, Output: "browser_evaluate unavailable"}, true
		}
		return call(func() (string, error) {
			return e.Browser.Evaluate(ctx, str(args["expression"]))
		}, "browser_evaluate"), true
	case "browser_close_tab":
		if e.Browser.CloseTab == nil {
			return Result{OK: false, Output: "browser_close_tab unavailable"}, true
		}
		return call(func() (string, error) { return e.Browser.CloseTab(ctx, str(args["id"])) }, "browser_close_tab"), true
	default:
		return Result{}, false
	}
}

// Must keep json import used for optional future structured browser results.
var _ = json.Marshal
var _ = fmt.Sprintf
