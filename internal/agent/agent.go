package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"Codex/internal/llm"
	"Codex/internal/store"
	"Codex/internal/tools"

	"github.com/google/uuid"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

type execution struct {
	turnID    string
	cancel    context.CancelFunc
	seq       int64
	startedAt int64
	phase     string
}

type approvalWait struct {
	sessionID string
	ch        chan bool
}

type HookRunner func(ctx context.Context, event, tool, cwd, payload string) error

type NotifyFunc func(title, body string)

type Runner struct {
	mu            sync.Mutex
	store         *store.Store
	ctx           context.Context
	resolveAPIKey func(providerID string) string
	registry      *tools.Registry
	runHooks      HookRunner
	notify        NotifyFunc
	extended      *tools.ExtendedHandlers
	browser       *tools.BrowserHandlers
	studio        *tools.StudioHandlers
	approvals     map[string]approvalWait
	executions    map[string]*execution
}

func New(st *store.Store) *Runner {
	return &Runner{
		store:      st,
		approvals:  map[string]approvalWait{},
		executions: map[string]*execution{},
	}
}

func (r *Runner) SetAppContext(ctx context.Context) {
	r.ctx = ctx
}

func (r *Runner) SetAPIKeyResolver(resolve func(providerID string) string) {
	r.resolveAPIKey = resolve
}

func (r *Runner) SetToolRegistry(registry *tools.Registry) {
	r.registry = registry
}

func (r *Runner) SetHookRunner(run HookRunner) {
	r.runHooks = run
}

func (r *Runner) SetNotifier(notify NotifyFunc) {
	r.notify = notify
}

func (r *Runner) SetExtendedHandlers(h *tools.ExtendedHandlers) {
	r.extended = h
}

func (r *Runner) SetBrowserHandlers(h *tools.BrowserHandlers) {
	r.browser = h
}

func (r *Runner) SetStudioHandlers(h *tools.StudioHandlers) {
	r.studio = h
}

func (r *Runner) notifyTask(title, body string) {
	if r.notify == nil || !r.store.Settings().NotifyTaskUpdates {
		return
	}
	r.notify(title, body)
}

func (r *Runner) providerAPIKey(provider store.Provider) string {
	if r.resolveAPIKey != nil {
		if key := r.resolveAPIKey(provider.ID); key != "" {
			return key
		}
	}
	return provider.APIKey
}

func (r *Runner) IsRunning() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.executions) > 0
}

func (r *Runner) IsSessionRunning(sessionID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.executions[sessionID]
	return ok
}

func (r *Runner) Interrupt() {
	r.mu.Lock()
	cancels := make([]context.CancelFunc, 0, len(r.executions))
	for _, run := range r.executions {
		cancels = append(cancels, run.cancel)
	}
	approvals := make([]chan bool, 0, len(r.approvals))
	for id, wait := range r.approvals {
		approvals = append(approvals, wait.ch)
		delete(r.approvals, id)
	}
	r.mu.Unlock()
	for _, cancel := range cancels {
		cancel()
	}
	for _, ch := range approvals {
		select {
		case ch <- false:
		default:
		}
	}
}

func (r *Runner) InterruptSession(sessionID string) {
	r.mu.Lock()
	var cancel context.CancelFunc
	if run := r.executions[sessionID]; run != nil {
		cancel = run.cancel
	}
	approvals := make([]chan bool, 0)
	for id, wait := range r.approvals {
		if wait.sessionID != sessionID {
			continue
		}
		approvals = append(approvals, wait.ch)
		delete(r.approvals, id)
	}
	r.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	for _, ch := range approvals {
		select {
		case ch <- false:
		default:
		}
	}
}

func (r *Runner) ResolveApproval(id string, approved bool) {
	r.mu.Lock()
	wait, ok := r.approvals[id]
	if ok {
		delete(r.approvals, id)
	}
	r.mu.Unlock()
	if ok {
		wait.ch <- approved
	}
}

type Event struct {
	Type      string              `json:"type"`
	SessionID string              `json:"sessionId"`
	TurnID    string              `json:"turnId,omitempty"`
	EventID   string              `json:"eventId,omitempty"`
	Seq       int64               `json:"seq,omitempty"`
	Timestamp int64               `json:"timestamp,omitempty"`
	Phase     string              `json:"phase,omitempty"`
	Text      string              `json:"text,omitempty"`
	Tool      string              `json:"tool,omitempty"`
	CallID    string              `json:"callId,omitempty"`
	Args      string              `json:"args,omitempty"`
	Result    string              `json:"result,omitempty"`
	Path      string              `json:"path,omitempty"`
	Diff      string              `json:"diff,omitempty"`
	ApproveID string              `json:"approveId,omitempty"`
	Status    string              `json:"status,omitempty"`
	Error     string              `json:"error,omitempty"`
	MessageID string              `json:"messageId,omitempty"`
	Tasks     []store.SessionTask `json:"tasks,omitempty"`
}

func (r *Runner) emit(ev Event) {
	if ev.Timestamp == 0 {
		ev.Timestamp = time.Now().UnixMilli()
	}
	if r.ctx != nil {
		runtime.EventsEmit(r.ctx, "agent:event", ev)
	}
}

func (r *Runner) beginExecution(parent context.Context, sessionID string) (context.Context, string, error) {
	ctx, cancel := context.WithCancel(parent)
	turnID := uuid.NewString()
	startedAt := time.Now().UnixMilli()

	r.mu.Lock()
	if _, exists := r.executions[sessionID]; exists {
		r.mu.Unlock()
		cancel()
		return nil, "", fmt.Errorf("session is already running")
	}
	r.executions[sessionID] = &execution{
		turnID:    turnID,
		cancel:    cancel,
		startedAt: startedAt,
	}
	r.mu.Unlock()

	_ = r.store.SetSessionRuntime(sessionID, store.SessionRuntime{
		Status:    "running",
		Phase:     "preparing",
		TurnID:    turnID,
		StartedAt: startedAt,
	})
	return ctx, turnID, nil
}

func (r *Runner) emitRuntime(sessionID, turnID, eventType string, payload map[string]any, persist bool) store.RuntimeEvent {
	timestamp := time.Now().UnixMilli()
	r.mu.Lock()
	var seq int64
	if run := r.executions[sessionID]; run != nil && run.turnID == turnID {
		run.seq++
		seq = run.seq
	}
	r.mu.Unlock()
	if seq == 0 {
		if sess, ok := r.store.GetSession(sessionID); ok {
			seq = sess.Runtime.LastEventSeq + 1
		} else {
			seq = 1
		}
	}
	event := store.RuntimeEvent{
		EventID:   uuid.NewString(),
		SessionID: sessionID,
		TurnID:    turnID,
		Seq:       seq,
		Timestamp: timestamp,
		Type:      eventType,
		Payload:   payload,
	}
	if persist {
		_ = r.store.AppendRuntimeEvent(sessionID, event)
	}
	if r.ctx != nil {
		runtime.EventsEmit(r.ctx, "agent:runtime", event)
	}
	return event
}

func (r *Runner) setPhase(sessionID, turnID, phase string) {
	r.mu.Lock()
	run := r.executions[sessionID]
	if run == nil || run.turnID != turnID || run.phase == phase {
		r.mu.Unlock()
		return
	}
	run.phase = phase
	r.mu.Unlock()

	_ = r.store.UpdateSession(sessionID, func(sess *store.Session) error {
		if sess.Runtime.TurnID != turnID {
			return nil
		}
		sess.Runtime.Status = "running"
		sess.Runtime.Phase = phase
		return nil
	})
	r.emitRuntime(sessionID, turnID, "turn.state_changed", map[string]any{"phase": phase}, true)
	r.emit(Event{Type: "runtime_phase", SessionID: sessionID, TurnID: turnID, Phase: phase})
}

func (r *Runner) finishExecution(sessionID, turnID, status, phase, errorText string, meta map[string]any) {
	finishedAt := time.Now().UnixMilli()
	eventType := "turn.completed"
	if status == "cancelled" {
		eventType = "turn.cancelled"
	} else if status == "failed" {
		eventType = "turn.failed"
	} else if status == "blocked" {
		eventType = "turn.completed"
	}
	payload := map[string]any{
		"status": status,
		"phase":  phase,
		"error":  errorText,
	}
	for k, v := range meta {
		if _, exists := payload[k]; !exists {
			payload[k] = v
		}
	}
	terminal := r.emitRuntime(sessionID, turnID, eventType, payload, true)

	startedAt := int64(0)
	r.mu.Lock()
	if run := r.executions[sessionID]; run != nil && run.turnID == turnID {
		startedAt = run.startedAt
		delete(r.executions, sessionID)
	}
	r.mu.Unlock()

	if status == "completed" || status == "failed" || status == "cancelled" || status == "blocked" {
		title := "Task " + status
		body := "Session " + sessionID
		if errorText != "" {
			body = errorText
		}
		r.notifyTask(title, body)
	}

	_ = r.store.SetSessionRuntime(sessionID, store.SessionRuntime{
		Status:       status,
		Phase:        phase,
		TurnID:       turnID,
		StartedAt:    startedAt,
		FinishedAt:   finishedAt,
		LastEventSeq: terminal.Seq,
		Error:        errorText,
	})
	r.emit(Event{Type: "idle", SessionID: sessionID, TurnID: turnID, Status: status, Phase: phase, Error: errorText})
}

// Attachment is a file the user attached to a message. Path is the absolute
// filesystem path; Caption is an optional note. The agent renders attachments
// into the user message as a MessagePart of type "attachment" so the model
// sees the file path and (for text files) inline content via the read_file
// tool; binary files are referenced by path.
type Attachment struct {
	Path    string `json:"path"`
	Caption string `json:"caption,omitempty"`
}

// Run is the single-message entry point (back-compat: no attachments).
func (r *Runner) Run(parent context.Context, sessionID, userText string) (runErr error) {
	return r.RunWithAttachments(parent, sessionID, userText, nil)
}

// RunWithAttachments runs a turn that first attaches the given files to the
// user message. Mirrors SendMessage's old shape but plumbs attachments end to
// end so the model and the UI both see them (the plan's "attachment plumbing"
// gap is closed here).
func (r *Runner) RunWithAttachments(parent context.Context, sessionID, userText string, attachments []Attachment) (runErr error) {
	ctx, turnID, err := r.beginExecution(parent, sessionID)
	if err != nil {
		return err
	}
	turnStartedAt := time.Now().UnixMilli()
	terminalStatus := "failed"
	terminalPhase := "failed"
	terminalError := ""
	turnMeta := map[string]any{}
	defer func() {
		turnMeta["durationMs"] = time.Now().UnixMilli() - turnStartedAt
		r.finishExecution(sessionID, turnID, terminalStatus, terminalPhase, terminalError, turnMeta)
	}()

	sess, ok := r.store.GetSession(sessionID)
	if !ok {
		terminalError = "session not found"
		return errors.New(terminalError)
	}
	settings := r.store.Settings()
	provID := strings.TrimSpace(settings.ActiveProviderID)
	if provID == "" {
		provID = strings.TrimSpace(sess.ProviderID)
	}
	prov, ok := r.store.ProviderByID(provID)
	if !ok {
		terminalError = "no provider configured"
		return errors.New(terminalError)
	}
	model := strings.TrimSpace(sess.Model)
	if model == "" || strings.EqualFold(model, "auto") {
		model = strings.TrimSpace(settings.ActiveModel)
	}
	if model == "" || strings.EqualFold(model, "auto") {
		model = strings.TrimSpace(prov.DefaultModel)
	}
	if model == "" {
		for _, m := range prov.Models {
			m = strings.TrimSpace(m)
			if m != "" && !strings.EqualFold(m, "auto") {
				model = m
				break
			}
		}
	}
	if model == "" {
		terminalError = "no model configured"
		return errors.New(terminalError)
	}
	project, _ := r.store.ProjectByID(sess.ProjectID)
	workDir := project.Path
	if workDir == "" {
		workDir, _ = os.UserHomeDir()
	}

	parts := []store.MessagePart{}
	for _, att := range attachments {
		parts = append(parts, store.MessagePart{Type: "attachment", Path: att.Path, Text: att.Caption})
	}
	parts = append(parts, store.MessagePart{Type: "text", Text: userText})
	userMsg := store.NewMessage("user", parts...)
	sess.Messages = append(sess.Messages, userMsg)
	if sess.Title == "New task" || sess.Title == "\u65b0\u5efa\u4efb\u52a1" || sess.Title == "" {
		title := strings.TrimSpace(userText)
		if len([]rune(title)) > 48 {
			title = string([]rune(title)[:48]) + "..."
		}
		sess.Title = title
	}
	if err := r.store.SaveSession(sess); err != nil {
		terminalError = err.Error()
		return err
	}

	started := r.emitRuntime(sessionID, turnID, "turn.started", map[string]any{
		"userMessageId": userMsg.ID,
		"model":         map[string]any{"providerId": prov.ID, "modelId": model},
		"modelName":     model,
		"source":        prov.Protocol,
	}, true)
	r.emit(Event{Type: "user", SessionID: sessionID, TurnID: turnID, EventID: started.EventID, Seq: started.Seq, MessageID: userMsg.ID, Text: userText})
	r.setPhase(sessionID, turnID, "preparing")

	turnMeta["model"] = model
	turnMeta["source"] = prov.Protocol

	runtime.LogInfo(r.ctx, fmt.Sprintf("agent turn provider=%s model=%s protocol=%s hasKey=%v", prov.ID, model, prov.Protocol, r.providerAPIKey(prov) != ""))
	params := settings.RuntimeParams
	client := llm.NewClientWithProtocol(prov.BaseURL, r.providerAPIKey(prov), prov.Protocol).SetParams(llm.ChatParams{
		Temperature: params.Temperature,
		TopP:        params.TopP,
		MaxTokens:   params.MaxTokens,
		Seed:        params.Seed,
	})
	threshold := settings.RuntimeParams.CompactThreshold
	if shouldCompact(sess, prov.ContextWindow, threshold) {
		if summary, compactErr := r.compactWithClient(ctx, client, model, sess); compactErr == nil && strings.TrimSpace(summary) != "" {
			now := time.Now().UnixMilli()
			_ = r.store.SetSessionContext(sessionID, summary, now)
			r.emitRuntime(sessionID, turnID, "context.compacted", map[string]any{"summary": summary, "automatic": true}, true)
			sess, _ = r.store.GetSession(sessionID)
		}
	}

	system := buildSystem(project.Name, workDir, settings, r.store.Preferences(), r.store.Memory(), r.store.Skills())
	history := buildHistory(sess, system)

	exec := &tools.Executor{
		WorkDir: workDir, FullAccess: settings.FullAccess, Shell: settings.Shell,
		Sandbox: settings.Sandbox, ApprovalPolicy: settings.ApprovalPolicy,
		Registry: r.registry,
		Extended: r.extended,
		Browser:  r.browser,
		Studio:   r.studio,
		RunHooks: func(hookCtx context.Context, event, tool, cwd, payload string) error {
			if r.runHooks == nil {
				return nil
			}
			return r.runHooks(hookCtx, event, tool, cwd, payload)
		},
		Approve: func(approvalCtx context.Context, req tools.ApprovalRequest) (bool, error) {
			ch := make(chan bool, 1)
			r.mu.Lock()
			r.approvals[req.ID] = approvalWait{sessionID: sessionID, ch: ch}
			r.mu.Unlock()
			r.setPhase(sessionID, turnID, "waiting_approval")
			r.emitRuntime(sessionID, turnID, "tool.waiting_approval", map[string]any{
				"approvalId": req.ID,
				"tool":       req.Tool,
				"path":       req.Path,
				"summary":    req.Summary,
			}, true)
			r.emit(Event{
				Type: "approval", SessionID: sessionID, TurnID: turnID, ApproveID: req.ID,
				Tool: req.Tool, Path: req.Path, Diff: req.Diff, Text: req.Summary, Status: "pending",
			})
			summary := req.Summary
			if summary == "" {
				summary = req.Tool
			}
			r.notifyTask("Approval required", summary)
			select {
			case <-approvalCtx.Done():
				r.mu.Lock()
				delete(r.approvals, req.ID)
				r.mu.Unlock()
				return false, approvalCtx.Err()
			case approved := <-ch:
				status := "denied"
				eventType := "tool.denied"
				if approved {
					status = "approved"
					eventType = "tool.approved"
				}
				r.emitRuntime(sessionID, turnID, eventType, map[string]any{
					"approvalId": req.ID,
					"tool":       req.Tool,
					"path":       req.Path,
				}, true)
				r.emit(Event{Type: "approval", SessionID: sessionID, TurnID: turnID, ApproveID: req.ID, Status: status, Path: req.Path, Diff: req.Diff})
				r.setPhase(sessionID, turnID, "executing_tool")
				return approved, nil
			}
		},
	}

	asstID := uuid.NewString()
	r.emit(Event{Type: "assistant_start", SessionID: sessionID, TurnID: turnID, MessageID: asstID})

	var asstParts []store.MessagePart
	maxSteps := params.MaxSteps
	if maxSteps <= 0 {
		maxSteps = 12
	}
	completedByModel := false
	cancelled := false
	blocked := false
	var loopError error

	for step := 0; step < maxSteps; step++ {
		if ctx.Err() != nil {
			cancelled = true
			asstParts = append(asstParts, store.MessagePart{Type: "text", Text: "\n\n*(interrupted)*"})
			break
		}

		r.setPhase(sessionID, turnID, "waiting_llm")
		var gotMsg *llm.Message
		var firstDelta bool
		textPartID := uuid.NewString()
		streamErr := client.ChatStream(ctx, model, history, tools.AllToolDefs(r.registry), func(stream llm.StreamEvent) {
			switch stream.Type {
			case "delta":
				if !firstDelta {
					firstDelta = true
					r.setPhase(sessionID, turnID, "responding")
					r.emitRuntime(sessionID, turnID, "text.started", map[string]any{
						"messageId": asstID,
						"partId":    textPartID,
						"kind":      "text",
					}, true)
				}
				r.emitRuntime(sessionID, turnID, "text.delta", map[string]any{
					"messageId": asstID,
					"partId":    textPartID,
					"delta":     stream.Text,
				}, false)
				r.emit(Event{Type: "delta", SessionID: sessionID, TurnID: turnID, MessageID: asstID, Text: stream.Text})
			case "done":
				gotMsg = stream.Message
				if stream.Usage != nil {
					curIn, _ := turnMeta["tokensIn"].(int)
					curOut, _ := turnMeta["tokensOut"].(int)
					turnMeta["tokensIn"] = curIn + stream.Usage.PromptTokens
					turnMeta["tokensOut"] = curOut + stream.Usage.CompletionTokens
				}
			case "error":
				loopError = errors.New(stream.Error)
			}
		})
		if streamErr != nil {
			if ctx.Err() != nil {
				cancelled = true
				asstParts = append(asstParts, store.MessagePart{Type: "text", Text: "\n\n*(interrupted)*"})
				break
			}
			loopError = streamErr
		}
		if loopError != nil {
			asstParts = append(asstParts, store.MessagePart{Type: "error", Text: loopError.Error()})
			r.emit(Event{Type: "error", SessionID: sessionID, TurnID: turnID, Error: loopError.Error()})
			break
		}
		if gotMsg == nil {
			loopError = errors.New("model stream completed without a message")
			asstParts = append(asstParts, store.MessagePart{Type: "error", Text: loopError.Error()})
			r.emit(Event{Type: "error", SessionID: sessionID, TurnID: turnID, Error: loopError.Error()})
			break
		}
		if firstDelta {
			r.emitRuntime(sessionID, turnID, "text.completed", map[string]any{
				"messageId": asstID,
				"partId":    textPartID,
				"text":      gotMsg.Content,
			}, true)
		}
		if gotMsg.Content != "" {
			asstParts = append(asstParts, store.MessagePart{Type: "text", Text: gotMsg.Content})
		}
		history = append(history, *gotMsg)
		if len(gotMsg.ToolCalls) == 0 {
			completedByModel = true
			break
		}

		for _, tc := range gotMsg.ToolCalls {
			if ctx.Err() != nil {
				cancelled = true
				break
			}
			callStartedAt := time.Now().UnixMilli()
			asstParts = append(asstParts, store.MessagePart{
				Type: "tool_call", Tool: tc.Function.Name, CallID: tc.ID, Args: tc.Function.Arguments, Status: "running",
			})
			r.setPhase(sessionID, turnID, "executing_tool")
			r.emitRuntime(sessionID, turnID, "tool.started", map[string]any{
				"messageId":  asstID,
				"toolCallId": tc.ID,
				"tool":       tc.Function.Name,
				"args":       tc.Function.Arguments,
			}, true)
			r.emit(Event{
				Type: "tool_call", SessionID: sessionID, TurnID: turnID, MessageID: asstID,
				Tool: tc.Function.Name, CallID: tc.ID, Args: tc.Function.Arguments,
			})

			var result tools.Result
			if tc.Function.Name == "update_plan" {
				result = r.executePlan(sessionID, turnID, tc.Function.Arguments)
			} else {
				result = exec.Run(ctx, tc.Function.Name, tc.Function.Arguments)
			}
			// Single string copy of the result payload; all consumers
			// (assistant part, runtime event, agent event, LLM history)
			// reference this same string. The LLM history additionally
			// truncates to keep context compact.
			resultJSONBytes, _ := json.Marshal(result)
			resultJSON := string(resultJSONBytes)
			if result.Diff != "" {
				asstParts = append(asstParts, store.MessagePart{Type: "diff", Path: result.Path, Diff: result.Diff, Status: "done"})
				r.emitRuntime(sessionID, turnID, "patch.generated", map[string]any{
					"toolCallId": tc.ID,
					"path":       result.Path,
					"diff":       result.Diff,
				}, true)
				r.emit(Event{Type: "diff", SessionID: sessionID, TurnID: turnID, Path: result.Path, Diff: result.Diff})
			}
			status := "done"
			if result.Denied {
				status = "denied"
			} else if !result.OK {
				status = "error"
			}
			asstParts = append(asstParts, store.MessagePart{
				Type: "tool_result", Tool: tc.Function.Name, CallID: tc.ID, Result: resultJSON, Status: status, Path: result.Path,
			})
			r.emitRuntime(sessionID, turnID, "tool.completed", map[string]any{
				"messageId":  asstID,
				"toolCallId": tc.ID,
				"tool":       tc.Function.Name,
				"status":     status,
				"result":     resultJSON,
				"path":       result.Path,
				"durationMs": time.Now().UnixMilli() - callStartedAt,
			}, true)
			r.emit(Event{
				Type: "tool_result", SessionID: sessionID, TurnID: turnID, Tool: tc.Function.Name, CallID: tc.ID,
				Result: resultJSON, Status: status, Path: result.Path,
			})
			history = append(history, llm.Message{
				Role: "tool", ToolCallID: tc.ID, Name: tc.Function.Name,
				Content: truncateForHistory(resultJSON, maxHistoryToolResultBytes),
			})
		}
		if cancelled {
			break
		}
	}

	if !completedByModel && !cancelled && loopError == nil {
		blocked = true
		asstParts = append(asstParts, store.MessagePart{
			Type: "text",
			Text: "\n\nThe execution loop reached its step limit. Review the current results and continue in a new turn.",
		})
	}

	nowMs := time.Now().UnixMilli()
	final := store.Message{
		ID: asstID, Role: "assistant", Parts: asstParts, CreatedAt: nowMs,
		DurationMs: nowMs - turnStartedAt,
		Model:      stringFromMap(turnMeta, "model"),
		Source:     stringFromMap(turnMeta, "source"),
		TokensIn:   intFromMap(turnMeta, "tokensIn"),
		TokensOut:  intFromMap(turnMeta, "tokensOut"),
	}
	if latest, exists := r.store.GetSession(sessionID); exists {
		latest.Messages = append(latest.Messages, final)
		if err := r.store.SaveSession(latest); err != nil && loopError == nil {
			loopError = err
		}
	}
	r.emitRuntime(sessionID, turnID, "message.recorded", map[string]any{"messageId": asstID, "role": "assistant"}, true)
	r.emit(Event{Type: "assistant_done", SessionID: sessionID, TurnID: turnID, MessageID: asstID})

	switch {
	case cancelled:
		terminalStatus = "cancelled"
		terminalPhase = "cancelled"
		return nil
	case loopError != nil:
		terminalStatus = "failed"
		terminalPhase = "failed"
		terminalError = loopError.Error()
		return loopError
	case blocked:
		terminalStatus = "blocked"
		terminalPhase = "blocked"
		return nil
	default:
		terminalStatus = "completed"
		terminalPhase = "completed"
		return nil
	}
}

func (r *Runner) executePlan(sessionID, turnID, argsJSON string) tools.Result {
	var input struct {
		Explanation string `json:"explanation"`
		Plan        []struct {
			Step   string `json:"step"`
			Status string `json:"status"`
		} `json:"plan"`
	}
	if err := json.Unmarshal([]byte(argsJSON), &input); err != nil {
		return tools.Result{OK: false, Output: "invalid plan JSON: " + err.Error()}
	}
	if len(input.Plan) == 0 {
		return tools.Result{OK: false, Output: "plan must contain at least one step"}
	}
	current, _ := r.store.GetSession(sessionID)
	byStep := map[string]store.SessionTask{}
	for _, task := range current.Tasks {
		byStep[task.Step] = task
	}
	now := time.Now().UnixMilli()
	inProgress := 0
	tasks := make([]store.SessionTask, 0, len(input.Plan))
	for _, item := range input.Plan {
		step := strings.TrimSpace(item.Step)
		if step == "" {
			return tools.Result{OK: false, Output: "plan step cannot be empty"}
		}
		if item.Status != "pending" && item.Status != "in_progress" && item.Status != "completed" {
			return tools.Result{OK: false, Output: "invalid plan status: " + item.Status}
		}
		if item.Status == "in_progress" {
			inProgress++
		}
		task, exists := byStep[step]
		if !exists {
			task = store.SessionTask{ID: uuid.NewString(), Step: step, CreatedAt: now}
		}
		task.Status = item.Status
		task.UpdatedAt = now
		tasks = append(tasks, task)
	}
	if inProgress > 1 {
		return tools.Result{OK: false, Output: "at most one plan step may be in_progress"}
	}
	if err := r.store.SetSessionTasks(sessionID, input.Explanation, tasks); err != nil {
		return tools.Result{OK: false, Output: err.Error()}
	}
	r.emitRuntime(sessionID, turnID, "task.state_updated", map[string]any{
		"action":      "replace",
		"explanation": input.Explanation,
		"tasks":       tasks,
	}, true)
	r.emit(Event{Type: "task_state", SessionID: sessionID, TurnID: turnID, Tasks: tasks, Text: input.Explanation})
	out, _ := json.Marshal(map[string]any{"updated": len(tasks), "tasks": tasks})
	return tools.Result{OK: true, Output: string(out)}
}

func (r *Runner) CompactSession(parent context.Context, sessionID string) (store.Session, error) {
	if r.IsSessionRunning(sessionID) {
		return store.Session{}, fmt.Errorf("session is currently running")
	}
	sess, ok := r.store.GetSession(sessionID)
	if !ok {
		return store.Session{}, fmt.Errorf("session not found")
	}
	settings := r.store.Settings()
	providerID := sess.ProviderID
	if providerID == "" {
		providerID = settings.ActiveProviderID
	}
	provider, ok := r.store.ProviderByID(providerID)
	if !ok {
		return store.Session{}, fmt.Errorf("no provider configured")
	}
	model := sess.Model
	if model == "" {
		model = settings.ActiveModel
	}
	if model == "" {
		model = provider.DefaultModel
	}
	runtime.LogInfo(r.ctx, fmt.Sprintf("agent turn provider=%s model=%s protocol=%s hasKey=%v", provider.ID, model, provider.Protocol, r.providerAPIKey(provider) != ""))
	params := settings.RuntimeParams
	client := llm.NewClientWithProtocol(provider.BaseURL, r.providerAPIKey(provider), provider.Protocol).SetParams(llm.ChatParams{
		Temperature: params.Temperature,
		TopP:        params.TopP,
		MaxTokens:   params.MaxTokens,
		Seed:        params.Seed,
	})
	summary, err := r.compactWithClient(parent, client, model, sess)
	if err != nil {
		return store.Session{}, err
	}
	now := time.Now().UnixMilli()
	if err := r.store.SetSessionContext(sessionID, summary, now); err != nil {
		return store.Session{}, err
	}
	turnID := uuid.NewString()
	r.emitRuntime(sessionID, turnID, "context.compacted", map[string]any{"summary": summary, "automatic": false}, true)
	updated, _ := r.store.GetSession(sessionID)
	return updated, nil
}

func (r *Runner) compactWithClient(ctx context.Context, client *llm.Client, model string, sess store.Session) (string, error) {
	transcript := compactTranscript(sess.Messages)
	if strings.TrimSpace(transcript) == "" {
		return "", fmt.Errorf("session has no content to compact")
	}
	messages := []llm.Message{
		{
			Role:    "system",
			Content: "Summarize a coding-agent session so another agent can continue without the full transcript. Preserve goals, repository state, important files and code details, decisions, errors, tool outcomes, current progress, unresolved questions, and next steps. Be concise but concrete.",
		},
		{Role: "user", Content: transcript},
	}
	return client.ChatOnce(ctx, model, messages)
}

// stringFromMap returns the string form of m[key]; empty when missing or not a
// string/[]byte/stringer.
func stringFromMap(m map[string]any, key string) string {
	v, ok := m[key]
	if !ok {
		return ""
	}
	switch s := v.(type) {
	case string:
		return s
	case fmt.Stringer:
		return s.String()
	default:
		return ""
	}
}

// intFromMap returns the int form of m[key]; 0 when missing.
func intFromMap(m map[string]any, key string) int {
	v, ok := m[key]
	if !ok {
		return 0
	}
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	default:
		return 0
	}
}

func shouldCompact(sess store.Session, contextWindow int, threshold float64) bool {
	if contextWindow <= 0 {
		contextWindow = 128000
	}
	if threshold <= 0 || threshold > 1 {
		threshold = 0.7
	}
	chars := 0
	for _, message := range sess.Messages {
		for _, part := range message.Parts {
			chars += len([]rune(part.Text)) + len([]rune(part.Args)) + len([]rune(part.Result)) + len([]rune(part.Diff))
		}
	}
	estimatedTokens := chars / 4
	return float64(estimatedTokens) > float64(contextWindow)*threshold
}

func compactTranscript(messages []store.Message) string {
	var b strings.Builder
	for _, message := range messages {
		fmt.Fprintf(&b, "[%s]\n", message.Role)
		for _, part := range message.Parts {
			switch part.Type {
			case "text", "error":
				b.WriteString(part.Text)
			case "attachment":
				fmt.Fprintf(&b, "\n[attached file: %s]", part.Path)
			case "tool_call":
				fmt.Fprintf(&b, "\nTOOL CALL %s: %s", part.Tool, part.Args)
			case "tool_result":
				fmt.Fprintf(&b, "\nTOOL RESULT %s: %s", part.Tool, part.Result)
			case "diff":
				fmt.Fprintf(&b, "\nPATCH %s:\n%s", part.Path, part.Diff)
			}
			b.WriteByte('\n')
		}
	}
	text := b.String()
	const maxChars = 180000
	if len(text) > maxChars {
		text = text[len(text)-maxChars:]
	}
	return text
}

// History compaction limits. Tool results can be large (file reads, shell
// output); keeping every byte in the LLM history bloats memory and context.
// We keep the most recent results verbatim and trim older ones to a small
// placeholder so the model still sees the call sequence.
const (
	maxHistoryToolResultBytes   = 8 << 10 // 8 KiB cap per tool result in LLM history
	maxFullToolResultsInHistory = 8       // keep this many recent results full
)

// truncateForHistory returns s if it fits within max bytes, otherwise a
// truncated form with a head + tail preview and an omitted marker. The
// returned string is a fresh allocation only when truncation happens.
func truncateForHistory(s string, max int) string {
	if max <= 0 || len(s) <= max {
		return s
	}
	const omitted = "\n...[omitted %d bytes]...\n"
	head := max / 2
	tail := max - head - len(omitted) + 4
	if tail < 0 {
		tail = 0
	}
	return s[:head] + fmt.Sprintf(omitted, len(s)-head-tail) + s[len(s)-tail:]
}

func buildHistory(sess store.Session, system string) []llm.Message {
	history := []llm.Message{{Role: "system", Content: system}}
	if strings.TrimSpace(sess.Context.Summary) != "" {
		history = append(history, llm.Message{
			Role:    "system",
			Content: "Compacted context from earlier turns:\n" + sess.Context.Summary,
		})
	}
	messages := sess.Messages
	if sess.Context.Summary != "" && len(messages) > 8 {
		messages = messages[len(messages)-8:]
	}
	// First pass: build history with full tool results. Track tool-message
	// positions so we can trim old ones in a second pass.
	var toolPositions []int
	for _, message := range messages {
		switch message.Role {
		case "user":
			history = append(history, llm.Message{Role: "user", Content: partsText(message)})
		case "assistant":
			var content strings.Builder
			var calls []llm.ToolCall
			var results []llm.Message
			for _, part := range message.Parts {
				switch part.Type {
				case "text":
					content.WriteString(part.Text)
				case "tool_call":
					calls = append(calls, llm.ToolCall{
						ID: part.CallID, Type: "function",
						Function: llm.FunctionCall{Name: part.Tool, Arguments: part.Args},
					})
				case "tool_result":
					results = append(results, llm.Message{
						Role: "tool", ToolCallID: part.CallID, Content: part.Result, Name: part.Tool,
					})
				}
			}
			if content.Len() > 0 || len(calls) > 0 {
				history = append(history, llm.Message{Role: "assistant", Content: content.String(), ToolCalls: calls})
			}
			startIdx := len(history)
			history = append(history, results...)
			for i := startIdx; i < len(history); i++ {
				toolPositions = append(toolPositions, i)
			}
		}
	}
	// Second pass: keep the last N tool results full, omit the rest. This
	// preserves the call sequence for the model while bounding history size.
	if len(toolPositions) > maxFullToolResultsInHistory {
		cutoff := len(toolPositions) - maxFullToolResultsInHistory
		for _, idx := range toolPositions[:cutoff] {
			history[idx].Content = "[omitted: see prior tool result]"
		}
	}
	return history
}

func partsText(message store.Message) string {
	var b strings.Builder
	for _, part := range message.Parts {
		switch part.Type {
		case "text":
			b.WriteString(part.Text)
		case "attachment":
			// Surface the attached file path so the model can read it via the
			// read_file tool. A caption, if any, is included for context.
			b.WriteString("\n[attached file: ")
			b.WriteString(part.Path)
			if part.Text != "" {
				b.WriteString(" �?")
				b.WriteString(part.Text)
			}
			b.WriteString("]")
		}
	}
	return b.String()
}

func buildSystem(projectName, workDir string, settings store.Settings, prefs store.Preferences, memory []store.MemoryItem, skills []store.SkillEntry) string {
	access := "workspace-only (cannot access files outside the project path)"
	if settings.FullAccess {
		access = "full access (can edit any file and run network commands after tools)"
	}
	var b strings.Builder
	fmt.Fprintf(&b, `You are Codex, a coding agent embedded in a desktop app.
Project: %s
Workspace: %s
Access mode: %s
Approval policy: %s
Sandbox: %s

Rules:
- Use tools to inspect and modify code. Prefer small, reviewable edits.
- Maintain a short user-visible plan with update_plan for multi-step work.
- write_file / apply_patch require user approval unless full access or full approval policy is on.
- After tools, give a concise status of what changed.
- Reply in the user's language when possible.
- Do not invent file contents; read first.
`, projectName, workDir, access, settings.ApprovalPolicy, settings.Sandbox)

	if personality := strings.TrimSpace(prefs.Personalization.Personality); personality != "" {
		fmt.Fprintf(&b, "\nPersonality: %s\n", personality)
	}
	if instructions := strings.TrimSpace(prefs.Personalization.CustomInstructions); instructions != "" {
		fmt.Fprintf(&b, "\nCustom instructions:\n%s\n", instructions)
	}
	if prefs.Personalization.MemoryEnabled {
		var items []string
		for _, item := range memory {
			if text := strings.TrimSpace(item.Text); text != "" {
				items = append(items, "- "+text)
			}
		}
		if len(items) > 0 {
			b.WriteString("\nUser memory:\n")
			b.WriteString(strings.Join(items, "\n"))
			b.WriteByte('\n')
		}
	}
	if commit := strings.TrimSpace(prefs.Git.CommitInstructions); commit != "" {
		fmt.Fprintf(&b, "\nGit commit instructions:\n%s\n", commit)
	}
	if prefix := strings.TrimSpace(prefs.Git.BranchPrefix); prefix != "" {
		fmt.Fprintf(&b, "\nPreferred branch prefix: %s\n", prefix)
	}
	var skillLines []string
	for _, skill := range skills {
		if !skill.Enabled {
			continue
		}
		name := strings.TrimSpace(skill.Name)
		if name == "" {
			name = skill.ID
		}
		desc := strings.TrimSpace(skill.Description)
		if desc == "" {
			skillLines = append(skillLines, "- "+name)
			continue
		}
		skillLines = append(skillLines, "- "+name+": "+desc)
	}
	if len(skillLines) > 0 {
		b.WriteString("\nEnabled skills:\n")
		b.WriteString(strings.Join(skillLines, "\n"))
		b.WriteString("\nLoad skill details only when needed for the task.\n")
	}
	return b.String()
}
