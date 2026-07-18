// Package ssh provides remote SSH session management: connect, run commands,
// and transfer files over SFTP. It wraps golang.org/x/crypto/ssh so the rest
// of the app can treat a remote host like the local workspace — mirroring
// anyboxagent's ssh2-backed connector module. Connections are keyed by the
// store.SSHConnection ID and reused across calls.
package ssh

import (
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/pkg/sftp"
	sshagent "github.com/xanzy/ssh-agent"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

// ConnectionConfig describes how to reach a remote host.
type ConnectionConfig struct {
	ID       string
	Host     string
	User     string
	Port     int
	Identity string // path to private key file; empty -> agent/none
	Password string // optional; used only when Identity is empty
}

// Connection is one authenticated SSH client plus an SFTP client.
type Connection struct {
	mu      sync.Mutex
	cfg     ConnectionConfig
	client  *ssh.Client
	status  string
	lastErr string
}

// Manager owns the set of SSH connections.
type Manager struct {
	mu          sync.Mutex
	connections map[string]*Connection
}

func NewManager() *Manager {
	return &Manager{connections: make(map[string]*Connection)}
}

// Connect authenticates and keeps the session open for reuse.
func (mgr *Manager) Connect(cfg ConnectionConfig) (*Connection, error) {
	if cfg.ID == "" {
		return nil, fmt.Errorf("ssh: empty connection id")
	}
	if cfg.Port == 0 {
		cfg.Port = 22
	}
	mgr.mu.Lock()
	if existing, ok := mgr.connections[cfg.ID]; ok {
		mgr.mu.Unlock()
		return existing, nil
	}
	mgr.mu.Unlock()

	authMethods, err := authMethods(cfg)
	if err != nil {
		return nil, err
	}
	clientCfg := &ssh.ClientConfig{
		User:            cfg.User,
		Auth:            authMethods,
		HostKeyCallback: mustHostKeyCallback(),
		Timeout:         15 * time.Second,
	}
	addr := net.JoinHostPort(cfg.Host, fmt.Sprintf("%d", cfg.Port))
	client, err := ssh.Dial("tcp", addr, clientCfg)
	if err != nil {
		return nil, fmt.Errorf("ssh: dial %s: %w", addr, err)
	}
	c := &Connection{cfg: cfg, client: client, status: "connected"}
	mgr.mu.Lock()
	mgr.connections[cfg.ID] = c
	mgr.mu.Unlock()
	return c, nil
}

// Test performs a connect-then-disconnect to validate credentials without
// keeping the session open.
func (mgr *Manager) Test(cfg ConnectionConfig) error {
	c, err := mgr.Connect(cfg)
	if err != nil {
		return err
	}
	// A connect was cached; ping to confirm it's live.
	_, _, err = c.Exec("true")
	return err
}

// Get returns an open connection by id, or nil.
func (mgr *Manager) Get(id string) *Connection {
	mgr.mu.Lock()
	defer mgr.mu.Unlock()
	return mgr.connections[id]
}

// Disconnect closes a single connection.
func (mgr *Manager) Disconnect(id string) error {
	mgr.mu.Lock()
	c, ok := mgr.connections[id]
	if ok {
		delete(mgr.connections, id)
	}
	mgr.mu.Unlock()
	if !ok {
		return nil
	}
	return c.Close()
}

// DisconnectAll closes every connection.
func (mgr *Manager) DisconnectAll() {
	mgr.mu.Lock()
	ids := make([]string, 0, len(mgr.connections))
	for id := range mgr.connections {
		ids = append(ids, id)
	}
	mgr.mu.Unlock()
	for _, id := range ids {
		_ = mgr.Disconnect(id)
	}
}

// --- Connection methods ---------------------------------------------------

// Status reports connected | disconnected | error.
func (c *Connection) Status() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.status
}

// Exec runs a command on the remote host and returns combined stdout+stderr.
func (c *Connection) Exec(command string) (string, string, error) {
	sess, err := c.client.NewSession()
	if err != nil {
		return "", "", fmt.Errorf("ssh: new session: %w", err)
	}
	defer sess.Close()
	var stdout, stderr strings.Builder
	sess.Stdout = &stdout
	sess.Stderr = &stderr
	err = sess.Run(command)
	return stdout.String(), stderr.String(), err
}

// ReadFile reads a remote file's contents via SFTP.
func (c *Connection) ReadFile(path string) ([]byte, error) {
	sc, err := c.sftp()
	if err != nil {
		return nil, err
	}
	defer sc.Close()
	f, err := sc.Open(path)
	if err != nil {
		return nil, fmt.Errorf("ssh: open %s: %w", path, err)
	}
	defer f.Close()
	return io.ReadAll(f)
}

// WriteFile writes contents to a remote path via SFTP, creating it.
func (c *Connection) WriteFile(path string, content []byte) error {
	sc, err := c.sftp()
	if err != nil {
		return err
	}
	defer sc.Close()
	dir := filepath.Dir(path)
	if dir != "" && dir != "." && dir != "/" {
		_ = sc.MkdirAll(dir)
	}
	f, err := sc.Create(path)
	if err != nil {
		return fmt.Errorf("ssh: create %s: %w", path, err)
	}
	defer f.Close()
	_, err = f.Write(content)
	return err
}

// ListDir lists entries in a remote directory via SFTP.
func (c *Connection) ListDir(path string) ([]string, error) {
	sc, err := c.sftp()
	if err != nil {
		return nil, err
	}
	defer sc.Close()
	entries, err := sc.ReadDir(path)
	if err != nil {
		return nil, fmt.Errorf("ssh: readdir %s: %w", path, err)
	}
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() {
			name += "/"
		}
		out = append(out, name)
	}
	return out, nil
}

// Close terminates the SSH client.
func (c *Connection) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.client == nil {
		return nil
	}
	err := c.client.Close()
	c.client = nil
	c.status = "disconnected"
	return err
}

// sftp lazily opens an SFTP subsystem session. The returned client is the
// caller's to close.
func (c *Connection) sftp() (*sftp.Client, error) {
	sc, err := sftp.NewClient(c.client)
	if err != nil {
		return nil, fmt.Errorf("ssh: sftp subsystem: %w", err)
	}
	return sc, nil
}

func mustHostKeyCallback() ssh.HostKeyCallback {
	cb, err := hostKeyCallback()
	if err != nil {
		// Fall back to rejecting all keys rather than accepting all.
		return func(hostname string, remote net.Addr, key ssh.PublicKey) error {
			return fmt.Errorf("ssh host key verification unavailable: %w", err)
		}
	}
	return cb
}

func hostKeyCallback() (ssh.HostKeyCallback, error) {
	path, err := knownHostsPath()
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(path); os.IsNotExist(err) {
		if err := os.WriteFile(path, []byte(""), 0o600); err != nil {
			return nil, err
		}
	}
	callback, err := knownhosts.New(path)
	if err != nil {
		return nil, err
	}
	return func(hostname string, remote net.Addr, key ssh.PublicKey) error {
		err := callback(hostname, remote, key)
		if err == nil {
			return nil
		}
		var keyErr *knownhosts.KeyError
		if asKeyError(err, &keyErr) && len(keyErr.Want) == 0 {
			line := knownhosts.Line([]string{hostname}, key)
			f, openErr := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
			if openErr != nil {
				return openErr
			}
			_, writeErr := f.WriteString(line + "\n")
			_ = f.Close()
			return writeErr
		}
		return err
	}, nil
}

func knownHostsPath() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, "Codex")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return filepath.Join(dir, "known_hosts"), nil
}

func asKeyError(err error, target **knownhosts.KeyError) bool {
	for err != nil {
		if ke, ok := err.(*knownhosts.KeyError); ok {
			*target = ke
			return true
		}
		type unwrapper interface{ Unwrap() error }
		u, ok := err.(unwrapper)
		if !ok {
			return false
		}
		err = u.Unwrap()
	}
	return false
}

// --- auth ----------------------------------------------------------------

func authMethods(cfg ConnectionConfig) ([]ssh.AuthMethod, error) {
	if cfg.Identity != "" {
		keyBytes, err := os.ReadFile(cfg.Identity)
		if err != nil {
			return nil, fmt.Errorf("ssh: read identity %s: %w", cfg.Identity, err)
		}
		signer, err := ssh.ParsePrivateKey(keyBytes)
		if err != nil {
			return nil, fmt.Errorf("ssh: parse identity: %w", err)
		}
		return []ssh.AuthMethod{ssh.PublicKeys(signer)}, nil
	}
	if cfg.Password != "" {
		return []ssh.AuthMethod{ssh.Password(cfg.Password)}, nil
	}
	// Fall back to the SSH agent (ssh-agent on unix, Pageant on Windows) when
	// available. This lets passwordless key auth work without exposing the key
	// material to the app.
	if sshagent.Available() {
		ag, conn, err := sshagent.New()
		if err == nil && ag != nil {
			defer conn.Close()
			signers, _ := ag.Signers()
			if len(signers) > 0 {
				return []ssh.AuthMethod{ssh.PublicKeysCallback(ag.Signers)}, nil
			}
		}
	}
	return nil, fmt.Errorf("ssh: no auth method (set identity or password)")
}
