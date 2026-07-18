//go:build windows

package pty

import (
	"fmt"
	"os"
	"strings"

	"github.com/UserExistsError/conpty"
)

// conptyBackend adapts github.com/UserExistsError/conpty to ptyBackend.
type conptyBackend struct {
	cpty *conpty.ConPty
}

func spawnBackend(cfg Config) (ptyBackend, error) {
	shell, args := resolveShell(cfg.Shell)
	// Build the command line. ConPTY requires a single string.
	cmdLine := shell
	if len(args) > 0 {
		cmdLine += " " + strings.Join(args, " ")
	}
	opts := []conpty.ConPtyOption{
		conpty.ConPtyDimensions(orInt(cfg.Cols, 80), orInt(cfg.Rows, 24)),
	}
	if cfg.WorkDir != "" {
		opts = append(opts, conpty.ConPtyWorkDir(cfg.WorkDir))
	}
	if len(cfg.Env) > 0 {
		opts = append(opts, conpty.ConPtyEnv(cfg.Env))
	} else {
		opts = append(opts, conpty.ConPtyEnv(os.Environ()))
	}
	cpty, err := conpty.Start(cmdLine, opts...)
	if err != nil {
		return nil, fmt.Errorf("pty: conpty start %s: %w", shell, err)
	}
	return &conptyBackend{cpty: cpty}, nil
}

func (b *conptyBackend) Write(p []byte) (int, error) { return b.cpty.Write(p) }
func (b *conptyBackend) Read(p []byte) (int, error)  { return b.cpty.Read(p) }
func (b *conptyBackend) Resize(cols, rows int) error { return b.cpty.Resize(cols, rows) }
func (b *conptyBackend) Close() error                { return b.cpty.Close() }
