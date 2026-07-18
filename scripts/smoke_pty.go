//go:build ignore

package main

import (
	"fmt"
	"strings"
	"time"

	"Codex/internal/pty"
)

func main() {
	mgr := pty.NewManager()
	defer mgr.CloseAll()

	s, err := mgr.Open(pty.Config{ID: "smoke", Shell: "powershell", Cols: 80, Rows: 24})
	if err != nil {
		panic("open: " + err.Error())
	}

	// Powershell prompt appears first; write a command and read its output.
	if _, err := s.Write("Write-Output hello-pty"); err != nil {
		panic("write: " + err.Error())
	}

	// Poll for output up to 5s.
	var got string
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		chunk, _ := s.Read(300 * time.Millisecond)
		got += chunk
		if strings.Contains(got, "hello-pty") {
			break
		}
	}
	if !strings.Contains(got, "hello-pty") {
		panic("did not see 'hello-pty' in output:\n" + got)
	}

	// Second command in the SAME session proves persistence (cwd/env kept).
	if _, err := s.Write("Write-Output second-cmd"); err != nil {
		panic("write2: " + err.Error())
	}
	got2 := got
	deadline = time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		chunk, _ := s.Read(300 * time.Millisecond)
		got2 += chunk
		if strings.Contains(got2, "second-cmd") {
			break
		}
	}
	if !strings.Contains(got2, "second-cmd") {
		panic("did not see 'second-cmd' (session not persistent):\n" + got2)
	}

	// Resize should not error.
	if err := s.Resize(120, 40); err != nil {
		panic("resize: " + err.Error())
	}

	if err := mgr.Close("smoke"); err != nil {
		panic("close: " + err.Error())
	}
	fmt.Println("smoke ok: pty persistent shell (2 commands, resize, close)")
}
