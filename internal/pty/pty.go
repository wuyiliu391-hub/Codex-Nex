// Package pty provides persistent interactive shell sessions. A session is a
// long-lived shell process keyed by an arbitrary ID; callers write input and
// read accumulated output on demand. This replaces the one-shot exec.Command
// shell in internal/tools with a stateful terminal that keeps environment,
// working directory, and history across multiple invocations — mirroring
// anyboxagent's node-pty backed persistent shell.
//
// The actual pseudo-terminal backend is platform-specific:
//   - Windows: ConPTY via github.com/UserExistsError/conpty
//   - Unix:    posix_openpt via github.com/creack/pty
package pty

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

// Manager owns a set of named PTY sessions.
type Manager struct {
	mu       sync.Mutex
	sessions map[string]*Session
}

func NewManager() *Manager {
	return &Manager{sessions: make(map[string]*Session)}
}

// Session is one long-lived shell process plus a ring buffer of its recent
// output so late readers (e.g. the agent between turns) can see what the
// shell printed.
type Session struct {
	mu      sync.Mutex
	id      string
	backend ptyBackend
	buf     *ringBuffer
	closed  bool
	doneCh  chan struct{}
}

// ptyBackend is the platform-specific terminal. Implementations live in
// pty_windows.go / pty_unix.go.
type ptyBackend interface {
	Write(p []byte) (int, error)
	Read(p []byte) (int, error)
	Resize(cols, rows int) error
	Close() error
}

// Config controls how a session is spawned.
type Config struct {
	ID      string
	Shell   string // powershell | cmd | bash | sh | zsh ; empty -> default for OS
	WorkDir string
	Env     []string
	Cols    int
	Rows    int
}

// Open starts a persistent shell session and returns it. If a session with the
// same ID already exists it is returned as-is (no new process).
func (m *Manager) Open(cfg Config) (*Session, error) {
	if cfg.ID == "" {
		return nil, errors.New("pty: empty session id")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if s, ok := m.sessions[cfg.ID]; ok && !s.closed {
		return s, nil
	}
	be, err := spawnBackend(cfg)
	if err != nil {
		return nil, err
	}
	s := &Session{
		id:      cfg.ID,
		backend: be,
		buf:     newRingBuffer(256 * 1024),
		doneCh:  make(chan struct{}),
	}
	m.sessions[cfg.ID] = s
	go s.pump()
	return s, nil
}

// Get returns an open session by ID, or nil.
func (m *Manager) Get(id string) *Session {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.sessions[id]
}

// Close kills and removes the session.
func (m *Manager) Close(id string) error {
	m.mu.Lock()
	s, ok := m.sessions[id]
	if ok {
		delete(m.sessions, id)
	}
	m.mu.Unlock()
	if !ok {
		return nil
	}
	return s.Close()
}

// CloseAll kills every session (used on app shutdown).
func (m *Manager) CloseAll() {
	m.mu.Lock()
	ids := make([]string, 0, len(m.sessions))
	for id := range m.sessions {
		ids = append(ids, id)
	}
	m.mu.Unlock()
	for _, id := range ids {
		_ = m.Close(id)
	}
}

// pump copies the backend output into the ring buffer in the background so the
// buffer always holds the most recent bytes regardless of whether anyone is
// reading.
func (s *Session) pump() {
	buf := make([]byte, 4096)
	for {
		n, err := s.backend.Read(buf)
		if n > 0 {
			s.buf.Write(buf[:n])
		}
		if err != nil {
			close(s.doneCh)
			return
		}
	}
}

// Write sends input to the shell. A trailing newline is added when missing so
// a command is actually executed.
func (s *Session) Write(input string) (int, error) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return 0, errors.New("pty: session closed")
	}
	s.mu.Unlock()
	if !strings.HasSuffix(input, "\n") && !strings.HasSuffix(input, "\r") {
		input += "\n"
	}
	return s.backend.Write([]byte(input))
}

// Read returns output that arrived since the last Read, blocking up to
// timeout for new data. Returns "" with nil error if nothing arrived in time.
func (s *Session) Read(timeout time.Duration) (string, error) {
	if s.buf.Wait(timeout) {
		return s.buf.Drain(), nil
	}
	return s.buf.Drain(), nil
}

// ReadAll returns the entire buffered output available right now without
// blocking.
func (s *Session) ReadAll() string {
	return s.buf.Drain()
}

// Resize changes the terminal dimensions.
func (s *Session) Resize(cols, rows int) error {
	return s.backend.Resize(cols, rows)
}

// Close terminates the shell process and releases the backend.
func (s *Session) Close() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	s.mu.Unlock()
	return s.backend.Close()
}

// Done returns a channel closed when the underlying shell exits.
func (s *Session) Done() <-chan struct{} { return s.doneCh }

// --- helpers --------------------------------------------------------------

func orInt(v, def int) int {
	if v <= 0 {
		return def
	}
	return v
}

// --- ring buffer ----------------------------------------------------------

// ringBuffer holds the most recent N bytes of output. Writes append (dropping
// oldest when full); Drains reads and clears. Its Write intentionally does not
// satisfy io.Writer (no return counts).
type ringBuffer struct {
	mu   sync.Mutex
	cond *sync.Cond
	data []byte
	cap  int
}

func newRingBuffer(capBytes int) *ringBuffer {
	rb := &ringBuffer{cap: capBytes}
	rb.cond = sync.NewCond(&rb.mu)
	return rb
}

func (rb *ringBuffer) Write(p []byte) {
	rb.mu.Lock()
	defer rb.mu.Unlock()
	rb.data = append(rb.data, p...)
	if len(rb.data) > rb.cap {
		rb.data = rb.data[len(rb.data)-rb.cap:]
	}
	rb.cond.Broadcast()
}

// Wait blocks until either new data is available or timeout elapses.
func (rb *ringBuffer) Wait(timeout time.Duration) bool {
	rb.mu.Lock()
	defer rb.mu.Unlock()
	deadline := time.Now().Add(timeout)
	for len(rb.data) == 0 {
		left := time.Until(deadline)
		if left <= 0 {
			return false
		}
		done := make(chan struct{})
		go func() {
			t := time.NewTimer(left)
			defer t.Stop()
			select {
			case <-t.C:
				rb.cond.Broadcast()
			case <-done:
			}
		}()
		rb.cond.Wait()
		close(done)
	}
	return len(rb.data) > 0
}

// Drain returns and clears all buffered data.
func (rb *ringBuffer) Drain() string {
	rb.mu.Lock()
	defer rb.mu.Unlock()
	if len(rb.data) == 0 {
		return ""
	}
	out := make([]byte, len(rb.data))
	copy(out, rb.data)
	rb.data = rb.data[:0]
	return string(out)
}

// resolveShell maps a friendly shell name to the (program, args) tuple used by
// the platform backend. Backend files may use it.
func resolveShell(name string) (string, []string) {
	switch strings.ToLower(name) {
	case "powershell", "":
		return "powershell.exe", []string{"-NoLogo", "-NoExit"}
	case "cmd":
		return "cmd.exe", []string{"/K"}
	case "bash":
		return "bash", nil
	case "sh":
		return "sh", nil
	case "zsh":
		return "zsh", nil
	case "pwsh":
		return "pwsh", []string{"-NoLogo", "-NoExit"}
	default:
		return name, nil
	}
}

// errBackend is returned when a platform has no usable pty backend.
var errBackend = fmt.Errorf("pty: backend not available on this platform")
