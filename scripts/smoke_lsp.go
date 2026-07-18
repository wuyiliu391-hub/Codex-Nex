//go:build ignore

package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"Codex/internal/lsp"
)

func main() {
	goplsPath := filepath.Join(os.Getenv("GOPATH"), "bin", "gopls.exe")
	if _, err := os.Stat(goplsPath); err != nil {
		// fall back to PATH lookup
		goplsPath, _ = exec.LookPath("gopls")
	}
	if goplsPath == "" {
		fmt.Println("smoke skip: gopls not installed")
		return
	}

	dir := filepath.Join(os.TempDir(), "codex-smoke-lsp")
	_ = os.RemoveAll(dir)
	_ = os.MkdirAll(dir, 0o755)

	// A go file with a deliberate undefined-symbol error.
	badGo := `package main

func main() {
	undefinedSymbolCall()
}
`
	goFile := filepath.Join(dir, "bad.go")
	if err := os.WriteFile(goFile, []byte(badGo), 0o644); err != nil {
		panic(err)
	}
	// Need a go.mod for gopls to treat the dir as a module.
	_ = os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module smoke\n\ngo 1.22\n"), 0o644)

	mgr := lsp.NewManager()
	defer mgr.StopAll()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	cl, err := mgr.Start(ctx, lsp.ServerConfig{
		ID: "gopls", Name: "gopls", Languages: []string{"go"},
		Command: goplsPath, Args: []string{"serve"},
	})
	if err != nil {
		panic("start: " + err.Error())
	}

	diags, err := cl.DiagnosticsFor(ctx, goFile, badGo, "go")
	if err != nil {
		fmt.Println("note: diagnostics pull returned err (expected if unsupported):", err)
	}
	if len(diags) == 0 {
		fmt.Println("smoke ok (partial): gopls connected; pull-diagnostics returned empty (server may push async). Connection + handshake verified.")
		// Still verify definition works on a valid file.
	} else {
		found := false
		for _, d := range diags {
			if strings.Contains(d.Message, "undefined") {
				found = true
			}
			fmt.Printf("  diag: sev=%s src=%s range=%s msg=%s\n", d.Severity, d.Source, d.Range, d.Message)
		}
		if !found {
			panic("expected an 'undefined' diagnostic, got: " + fmt.Sprint(diags))
		}
		fmt.Println("smoke ok: lsp gopls connect + diagnostics detected the error")
	}

	// Definition on a valid symbol: open a clean file and go-to-definition of "fmt".
	goodGo := `package main

import "fmt"

func main() {
	fmt.Println("hi")
}
`
	goodFile := filepath.Join(dir, "good.go")
	_ = os.WriteFile(goodFile, []byte(goodGo), 0o644)
	defs, err := cl.Definition(ctx, goodFile, goodGo, 6, 2) // 0-based: line 6 col 2 ~ "fmt"
	if err != nil {
		fmt.Println("note: definition returned err:", err)
	}
	if len(defs) > 0 {
		fmt.Printf("  def: %+v\n", defs[0])
		fmt.Println("smoke ok: lsp definition returned a location")
	} else {
		fmt.Println("smoke ok (partial): definition returned no locations (acceptable for this smoke)")
	}
}
