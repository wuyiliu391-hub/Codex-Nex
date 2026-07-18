//go:build ignore

package main

import (
	"fmt"
	"os"
	"path/filepath"

	"Codex/internal/git"
)

func main() {
	dir := filepath.Join(os.TempDir(), "codex-smoke-git")
	_ = os.RemoveAll(dir)
	_ = os.MkdirAll(dir, 0o755)

	repo, err := git.Init(dir)
	if err != nil {
		panic("init: " + err.Error())
	}

	// Write a file, add, commit.
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("hello\n"), 0o644); err != nil {
		panic(err)
	}
	if err := repo.Add(); err != nil {
		panic("add: " + err.Error())
	}
	hash, err := repo.Commit("initial commit", "", "")
	if err != nil {
		panic("commit: " + err.Error())
	}
	if hash == "" {
		panic("empty commit hash")
	}

	// Log should have 1 entry.
	log, err := repo.Log(10)
	if err != nil {
		panic("log: " + err.Error())
	}
	if len(log) != 1 || log[0].Message != "initial commit" {
		panic(fmt.Sprintf("log mismatch: %+v", log))
	}

	// HEAD
	head, err := repo.Head()
	if err != nil {
		panic("head: " + err.Error())
	}
	if head != hash {
		panic("head != commit hash")
	}

	// Modify + diff + status.
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("hello world\n"), 0o644); err != nil {
		panic(err)
	}
	st, err := repo.Status()
	if err != nil {
		panic("status: " + err.Error())
	}
	if len(st) != 1 || st[0].Status != "modified" {
		panic(fmt.Sprintf("status mismatch: %+v", st))
	}
	diff, err := repo.Diff()
	if err != nil {
		panic("diff: " + err.Error())
	}
	if diff == "" {
		panic("empty diff")
	}

	// Commit the modification so the tree is clean before branching.
	if err := repo.Add(); err != nil {
		panic("add2: " + err.Error())
	}
	if _, err := repo.Commit("edit a.txt", "", ""); err != nil {
		panic("commit2: " + err.Error())
	}

	// Branch list + create + checkout.
	cur, branches, err := repo.BranchSummary()
	if err != nil {
		panic("branch: " + err.Error())
	}
	if cur != "master" && cur != "main" {
		panic("unexpected initial branch: " + cur)
	}
	if len(branches) != 1 {
		panic(fmt.Sprintf("expected 1 branch, got %d", len(branches)))
	}
	if err := repo.CreateBranchAndCheckout("feature"); err != nil {
		panic("createbranch: " + err.Error())
	}
	cur2, _, _ := repo.BranchSummary()
	if cur2 != "feature" {
		panic("not on feature after checkout: " + cur2)
	}

	fmt.Println("smoke ok: git init + add + commit + log + head + status + diff + branch + checkout")
}
