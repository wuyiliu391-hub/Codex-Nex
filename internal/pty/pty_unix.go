//go:build !windows

package pty

import (
	"fmt"
	"os"
	"os/exec"

	"github.com/creack/pty"
)

// creackBackend adapts github.com/creack/pty to ptyBackend.
type creackBackend struct {
	cmd  *exec.Cmd
	ptmx *os.File
}

func spawnBackend(cfg Config) (ptyBackend, error) {
	shell, args := resolveShell(cfg.Shell)
	cmd := exec.Command(shell, args...)
	if cfg.WorkDir != "" {
		if abs, err := filepath.Abs(cfg.WorkDir); err == nil {
			cmd.Dir = abs
		}
	}
	cmd.Env = mergeEnv(cfg.Env)
	ptmx, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: uint16(orInt(cfg.Cols, 80)), Rows: uint16(orInt(cfg.Rows, 24))})
	if err != nil {
		return nil, fmt.Errorf("pty: start %s: %w", shell, err)
	}
	return &creackBackend{cmd: cmd, ptmx: ptmx}, nil
}

func (b *creackBackend) Write(p []byte) (int, error) { return b.ptmx.Write(p) }
func (b *creackBackend) Read(p []byte) (int, error)  { return b.ptmx.Read(p) }
func (b *creackBackend) Resize(cols, rows int) error {
	return pty.Setsize(b.ptmx, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)})
}
func (b *creackBackend) Close() error {
	if b.cmd != nil && b.cmd.Process != nil {
		_ = b.cmd.Process.Kill()
	}
	if b.ptmx != nil {
		_ = b.ptmx.Close()
	}
	if b.cmd != nil {
		_ = b.cmd.Wait()
	}
	return nil
}

func mergeEnv(extra []string) []string {
	base := os.Environ()
	seen := map[string]bool{}
	out := base
	for _, kv := range extra {
		k := kv
		if i := indexOfByte(kv, '='); i >= 0 {
			k = kv[:i]
		}
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, kv)
	}
	return out
}

func indexOfByte(s string, b byte) int {
	for i := 0; i < len(s); i++ {
		if s[i] == b {
			return i
		}
	}
	return -1
}
