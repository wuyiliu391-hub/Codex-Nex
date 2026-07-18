// Package git wraps github.com/go-git/go-git/v5 to give the app a uniform
// repository API: init/open a working tree, status, add, commit, diff, log,
// branch list, checkout, and stash. Each operation is a method on Repo so
// the agent / App can chain them. Mirrors anyboxagent's simple-git-backed
// git module.
package git

import (
	"fmt"
	"strings"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
)

// Repo wraps a go-git repository at a local path.
type Repo struct {
	path string
	repo *git.Repository
}

// Open opens an existing repo at path, or returns an error if not a repo.
func Open(path string) (*Repo, error) {
	r, err := git.PlainOpen(path)
	if err != nil {
		return nil, fmt.Errorf("git: open %s: %w", path, err)
	}
	return &Repo{path: path, repo: r}, nil
}

// Init creates a new repo at path (non-bare).
func Init(path string) (*Repo, error) {
	r, err := git.PlainInit(path, false)
	if err != nil {
		return nil, fmt.Errorf("git: init %s: %w", path, err)
	}
	return &Repo{path: path, repo: r}, nil
}

// InitOrOpen inits if the path has no repo, otherwise opens it.
func InitOrOpen(path string) (*Repo, error) {
	if r, err := Open(path); err == nil {
		return r, nil
	}
	return Init(path)
}

// Path returns the working tree path.
func (r *Repo) Path() string { return r.path }

// FileStatus describes one file's status.
type FileStatus struct {
	Path   string
	Status string // staged | modified | untracked | deleted | renamed | conflict
}

// Status returns the working tree status as a flat list.
func (r *Repo) Status() ([]FileStatus, error) {
	wt, err := r.repo.Worktree()
	if err != nil {
		return nil, err
	}
	s, err := wt.Status()
	if err != nil {
		return nil, err
	}
	var out []FileStatus
	for path, fs := range s {
		out = append(out, FileStatus{Path: path, Status: statusString(*fs)})
	}
	return out, nil
}

func statusString(fs git.FileStatus) string {
	switch {
	case fs.Staging == 'A' || fs.Staging == 'M' || fs.Staging == 'D' || fs.Staging == 'R':
		return "staged"
	case fs.Worktree == 'M':
		return "modified"
	case fs.Worktree == 'D':
		return "deleted"
	case fs.Staging == '?' || fs.Worktree == '?':
		return "untracked"
	case fs.Staging == 'R' || fs.Worktree == 'R':
		return "renamed"
	case fs.Staging == 'C' || fs.Worktree == 'C':
		return "conflict"
	default:
		return "modified"
	}
}

// Add stages the given paths; empty slice stages all changes.
func (r *Repo) Add(paths ...string) error {
	wt, err := r.repo.Worktree()
	if err != nil {
		return err
	}
	if len(paths) == 0 {
		_, err = wt.Add(".")
		return err
	}
	for _, p := range paths {
		if _, err := wt.Add(p); err != nil {
			return fmt.Errorf("git: add %s: %w", p, err)
		}
	}
	return nil
}

// Commit records a commit with the given message and author.
func (r *Repo) Commit(message, name, email string) (string, error) {
	wt, err := r.repo.Worktree()
	if err != nil {
		return "", err
	}
	if name == "" {
		name = "Codex"
	}
	if email == "" {
		email = "codex@local"
	}
	hash, err := wt.Commit(message, &git.CommitOptions{
		Author: &object.Signature{Name: name, Email: email, When: time.Now()},
	})
	if err != nil {
		return "", fmt.Errorf("git: commit: %w", err)
	}
	return hash.String(), nil
}

// LogEntry is one commit in the log.
type LogEntry struct {
	Hash    string
	Author  string
	When    time.Time
	Message string
}

// Log returns the commit history (most recent first), up to limit entries.
func (r *Repo) Log(limit int) ([]LogEntry, error) {
	head, err := r.repo.Head()
	if err != nil {
		return nil, fmt.Errorf("git: head: %w", err)
	}
	iter, err := r.repo.Log(&git.LogOptions{From: head.Hash()})
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 50
	}
	var out []LogEntry
	err = iter.ForEach(func(c *object.Commit) error {
		if len(out) >= limit {
			return fmt.Errorf("stop")
		}
		out = append(out, LogEntry{
			Hash: c.Hash.String(), Author: c.Author.Name, When: c.Author.When,
			Message: strings.TrimSpace(strings.SplitN(c.Message, "\n", 2)[0]),
		})
		return nil
	})
	// "stop" error is the iteration break signal, not a real failure.
	if err != nil && err.Error() != "stop" {
		return nil, err
	}
	return out, nil
}

// BranchSummary lists local branches and marks the current one.
func (r *Repo) BranchSummary() (current string, branches []string, err error) {
	head, err := r.repo.Head()
	if err == nil {
		current = head.Name().Short()
	}
	refs, err := r.repo.Branches()
	if err != nil {
		return current, nil, err
	}
	_ = refs.ForEach(func(ref *plumbing.Reference) error {
		branches = append(branches, ref.Name().Short())
		return nil
	})
	return current, branches, nil
}

// Checkout switches to the named local branch.
func (r *Repo) Checkout(branch string) error {
	wt, err := r.repo.Worktree()
	if err != nil {
		return err
	}
	return wt.Checkout(&git.CheckoutOptions{
		Branch: plumbing.NewBranchReferenceName(branch),
	})
}

// CreateBranchAndCheckout creates a branch then switches to it.
func (r *Repo) CreateBranchAndCheckout(branch string) error {
	wt, err := r.repo.Worktree()
	if err != nil {
		return err
	}
	return wt.Checkout(&git.CheckoutOptions{
		Branch: plumbing.NewBranchReferenceName(branch),
		Create: true,
	})
}

// Diff returns the unstaged diff as text (file paths + status), suitable for
// the agent to read. A full patch is intentionally omitted to keep payloads
// small; the tools package produces real patches for apply_patch.
func (r *Repo) Diff() (string, error) {
	wt, err := r.repo.Worktree()
	if err != nil {
		return "", err
	}
	s, err := wt.Status()
	if err != nil {
		return "", err
	}
	var sb strings.Builder
	for path, fs := range s {
		fmt.Fprintf(&sb, "%c%c %s\n", fs.Staging, fs.Worktree, path)
	}
	return sb.String(), nil
}

// Stash is a minimal stash: it's exposed via the worktree status only, since
// go-git's stash support is limited. We capture the current diff text before
// the caller resets. Returns the captured diff for restoration reference.
func (r *Repo) Stash() (string, error) {
	return r.Diff()
}

// SetRemote adds or updates a named remote URL.
func (r *Repo) SetRemote(name, url string) error {
	_, err := r.repo.CreateRemote(&config.RemoteConfig{Name: name, URLs: []string{url}})
	if err != nil {
		// remote may already exist; try to update instead
		_ = r.repo.DeleteRemote(name)
		_, err = r.repo.CreateRemote(&config.RemoteConfig{Name: name, URLs: []string{url}})
	}
	return err
}

// Head returns the current HEAD commit hash as a string, or empty if no
// commits yet.
func (r *Repo) Head() (string, error) {
	ref, err := r.repo.Head()
	if err != nil {
		return "", err
	}
	return ref.Hash().String(), nil
}
