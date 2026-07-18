package browser

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

// Session is a CDP WebSocket session against one target.
type Session struct {
	mu      sync.Mutex
	conn    *websocket.Conn
	nextID  atomic.Int64
	pending map[int64]chan cdpResponse
	closed  chan struct{}
}

type cdpResponse struct {
	ID     int64           `json:"id"`
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// DialSession opens a CDP websocket at the given debugger URL.
func DialSession(ctx context.Context, wsURL string) (*Session, error) {
	if wsURL == "" {
		return nil, fmt.Errorf("empty websocket debugger url")
	}
	d := websocket.Dialer{HandshakeTimeout: 8 * time.Second}
	conn, _, err := d.DialContext(ctx, wsURL, http.Header{})
	if err != nil {
		return nil, err
	}
	s := &Session{
		conn:    conn,
		pending: map[int64]chan cdpResponse{},
		closed:  make(chan struct{}),
	}
	go s.readLoop()
	return s, nil
}

func (s *Session) readLoop() {
	defer close(s.closed)
	for {
		_, data, err := s.conn.ReadMessage()
		if err != nil {
			s.failAll(err)
			return
		}
		var msg cdpResponse
		if err := json.Unmarshal(data, &msg); err != nil {
			continue
		}
		if msg.ID == 0 {
			continue
		}
		s.mu.Lock()
		ch, ok := s.pending[msg.ID]
		if ok {
			delete(s.pending, msg.ID)
		}
		s.mu.Unlock()
		if ok {
			ch <- msg
		}
	}
}

func (s *Session) failAll(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, ch := range s.pending {
		ch <- cdpResponse{ID: id, Error: &struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		}{Code: -1, Message: err.Error()}}
		delete(s.pending, id)
	}
}

// Call sends a CDP method and waits for the matching response.
func (s *Session) Call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	id := s.nextID.Add(1)
	payload := map[string]any{"id": id, "method": method}
	if params != nil {
		payload["params"] = params
	}
	ch := make(chan cdpResponse, 1)
	s.mu.Lock()
	s.pending[id] = ch
	err := s.conn.WriteJSON(payload)
	s.mu.Unlock()
	if err != nil {
		s.mu.Lock()
		delete(s.pending, id)
		s.mu.Unlock()
		return nil, err
	}
	select {
	case <-ctx.Done():
		s.mu.Lock()
		delete(s.pending, id)
		s.mu.Unlock()
		return nil, ctx.Err()
	case <-s.closed:
		return nil, fmt.Errorf("cdp session closed")
	case resp := <-ch:
		if resp.Error != nil {
			return nil, fmt.Errorf("cdp %s: %s", method, resp.Error.Message)
		}
		return resp.Result, nil
	}
}

func (s *Session) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.conn == nil {
		return nil
	}
	err := s.conn.Close()
	s.conn = nil
	return err
}

// Controller owns a CDP HTTP endpoint and can open page sessions.
type Controller struct {
	Client *CDPClient
}

func NewController(baseURL string) *Controller {
	return &Controller{Client: NewCDP(baseURL)}
}

func (c *Controller) firstPageWS(ctx context.Context) (string, error) {
	targets, err := c.Client.ListTargets(ctx)
	if err != nil {
		return "", err
	}
	for _, t := range targets {
		if t.Type == "page" && t.WebSocketDebuggerURL != "" {
			return t.WebSocketDebuggerURL, nil
		}
	}
	if len(targets) > 0 && targets[0].WebSocketDebuggerURL != "" {
		return targets[0].WebSocketDebuggerURL, nil
	}
	return "", fmt.Errorf("no page target with websocket debugger url")
}

func (c *Controller) withPage(ctx context.Context, fn func(*Session) (string, error)) (string, error) {
	wsURL, err := c.firstPageWS(ctx)
	if err != nil {
		return "", err
	}
	sess, err := DialSession(ctx, wsURL)
	if err != nil {
		return "", err
	}
	defer sess.Close()
	return fn(sess)
}

func (c *Controller) Navigate(ctx context.Context, url string) (string, error) {
	return c.withPage(ctx, func(s *Session) (string, error) {
		_, err := s.Call(ctx, "Page.enable", nil)
		if err != nil {
			return "", err
		}
		_, err = s.Call(ctx, "Page.navigate", map[string]any{"url": url})
		if err != nil {
			return "", err
		}
		return "navigated to " + url, nil
	})
}

func (c *Controller) Evaluate(ctx context.Context, expression string) (string, error) {
	return c.withPage(ctx, func(s *Session) (string, error) {
		raw, err := s.Call(ctx, "Runtime.evaluate", map[string]any{
			"expression":    expression,
			"returnByValue": true,
		})
		if err != nil {
			return "", err
		}
		var out struct {
			Result struct {
				Type  string          `json:"type"`
				Value json.RawMessage `json:"value"`
			} `json:"result"`
			ExceptionDetails any `json:"exceptionDetails"`
		}
		if err := json.Unmarshal(raw, &out); err != nil {
			return string(raw), nil
		}
		if out.ExceptionDetails != nil {
			return "", fmt.Errorf("evaluate exception: %v", out.ExceptionDetails)
		}
		if len(out.Result.Value) == 0 {
			return out.Result.Type, nil
		}
		return string(out.Result.Value), nil
	})
}

func (c *Controller) Screenshot(ctx context.Context, format string) (string, error) {
	if format == "" {
		format = "png"
	}
	return c.withPage(ctx, func(s *Session) (string, error) {
		raw, err := s.Call(ctx, "Page.captureScreenshot", map[string]any{"format": format})
		if err != nil {
			return "", err
		}
		var out struct {
			Data string `json:"data"`
		}
		if err := json.Unmarshal(raw, &out); err != nil {
			return "", err
		}
		return out.Data, nil
	})
}

func (c *Controller) Click(ctx context.Context, x, y float64) (string, error) {
	return c.withPage(ctx, func(s *Session) (string, error) {
		for _, typ := range []string{"mousePressed", "mouseReleased"} {
			_, err := s.Call(ctx, "Input.dispatchMouseEvent", map[string]any{
				"type":       typ,
				"x":          x,
				"y":          y,
				"button":     "left",
				"clickCount": 1,
			})
			if err != nil {
				return "", err
			}
		}
		return fmt.Sprintf("clicked %.0f,%.0f", x, y), nil
	})
}

func (c *Controller) TypeText(ctx context.Context, text string) (string, error) {
	return c.withPage(ctx, func(s *Session) (string, error) {
		for _, r := range text {
			_, err := s.Call(ctx, "Input.dispatchKeyEvent", map[string]any{
				"type": "keyDown", "text": string(r),
			})
			if err != nil {
				return "", err
			}
			_, err = s.Call(ctx, "Input.dispatchKeyEvent", map[string]any{
				"type": "keyUp", "text": string(r),
			})
			if err != nil {
				return "", err
			}
		}
		return "typed " + text, nil
	})
}

func (c *Controller) Snapshot(ctx context.Context) (string, error) {
	return c.Evaluate(ctx, `(() => {
		const title = document.title || "";
		const url = location.href || "";
		const text = (document.body && document.body.innerText || "").slice(0, 8000);
		return JSON.stringify({title, url, text});
	})()`)
}
