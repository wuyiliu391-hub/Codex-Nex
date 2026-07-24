package main

import (
	"fmt"
	"time"

	"github.com/google/uuid"

	"Codex/internal/store"
)

// AcceptChanges marks the given hunks as accepted, recording a review.accept
// event in the session events JSONL.
func (a *App) AcceptChanges(sessionId string, hunkIds []string) error {
	if a == nil || a.store == nil {
		return fmt.Errorf("app not initialised")
	}
	return a.appendReviewEvent(sessionId, "review.accept", map[string]any{
		"hunkIds": hunkIds,
	})
}

// RejectChanges marks the given hunks as rejected, recording a review.reject
// event in the session events JSONL.
func (a *App) RejectChanges(sessionId string, hunkIds []string) error {
	if a == nil || a.store == nil {
		return fmt.Errorf("app not initialised")
	}
	return a.appendReviewEvent(sessionId, "review.reject", map[string]any{
		"hunkIds": hunkIds,
	})
}

// CommentOnHunk attaches a comment to the given hunk, recording a
// review.comment event in the session events JSONL.
func (a *App) CommentOnHunk(sessionId string, hunkId string, text string) error {
	if a == nil || a.store == nil {
		return fmt.Errorf("app not initialised")
	}
	return a.appendReviewEvent(sessionId, "review.comment", map[string]any{
		"hunkId": hunkId,
		"text":   text,
	})
}

// appendReviewEvent constructs a RuntimeEvent with the given type and payload
// and appends it to the session's JSONL event log via Store.AppendRuntimeEvent.
// The Seq is derived from the session's last seen event sequence so the log
// stays monotonically ordered.
func (a *App) appendReviewEvent(sessionId, eventType string, payload map[string]any) error {
	if sessionId == "" {
		return fmt.Errorf("sessionId is required")
	}
	seq := int64(1)
	if sess, ok := a.store.GetSession(sessionId); ok {
		seq = sess.Runtime.LastEventSeq + 1
	}
	event := store.RuntimeEvent{
		EventID:   uuid.NewString(),
		SessionID: sessionId,
		TurnID:    "",
		Seq:       seq,
		Timestamp: time.Now().UnixMilli(),
		Type:      eventType,
		Payload:   payload,
	}
	return a.store.AppendRuntimeEvent(sessionId, event)
}
