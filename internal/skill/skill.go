// Package skill discovers and loads markdown skill definitions (SKILL.md)
// from a set of search roots, parses their YAML frontmatter, and provides
// fuzzy-trigger matching so the agent can surface a skill when the user's
// prompt matches its declared triggers.
//
// A skill is a directory containing SKILL.md with frontmatter fields:
//
//	---
//	name: my-skill
//	description: Does a thing
//	triggers: [thing, do thing]
//	allowed-tools: [shell, read_file]
//	---
//
//	Body (instructions) follows the frontmatter.
//
// This mirrors anyboxagent's skill module (gray-matter + fuzzysort) using
// github.com/adrg/frontmatter and github.com/lithammer/fuzzysearch/fuzzy.
package skill

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/adrg/frontmatter"
	"github.com/lithammer/fuzzysearch/fuzzy"

	"Codex/internal/store"
)

// Skill is a parsed skill ready for the UI / agent.
type Skill struct {
	store.SkillEntry
	Body string `json:"body,omitempty"`
}

// Source enumerates where a skill was discovered.
const (
	SourceBuiltin   = "builtin"
	SourceUser      = "user"
	SourceWorkspace = "workspace"
)

// Discoverer scans configured roots and produces a skill catalogue.
type Discoverer struct {
	mu    sync.Mutex
	roots []root
}

type root struct {
	dir    string
	source string
}

// NewDiscoverer builds a discoverer over the given search roots. Each root is
// (directory, source label). Non-existent directories are skipped at scan time.
func NewDiscoverer(roots ...struct{ Dir, Source string }) *Discoverer {
	d := &Discoverer{}
	for _, r := range roots {
		d.roots = append(d.roots, root{dir: r.Dir, source: r.Source})
	}
	return d
}

// DefaultDiscoverer returns a discoverer scanning the conventional locations:
//   - builtin: <exeDir>/skills
//   - user:    <userConfig>/Codex/skills  (i.e. %APPDATA%/Codex/skills)
//   - workspace: ./.codex/skills
func DefaultDiscoverer() *Discoverer {
	var roots []struct{ Dir, Source string }
	if exe, err := os.Executable(); err == nil {
		roots = append(roots, struct{ Dir, Source string }{filepath.Join(filepath.Dir(exe), "skills"), SourceBuiltin})
	}
	if cfg, err := os.UserConfigDir(); err == nil {
		roots = append(roots, struct{ Dir, Source string }{filepath.Join(cfg, "Codex", "skills"), SourceUser})
	}
	if wd, err := os.Getwd(); err == nil {
		roots = append(roots, struct{ Dir, Source string }{filepath.Join(wd, ".codex", "skills"), SourceWorkspace})
	}
	return NewDiscoverer(roots...)
}

// Discover scans all roots and returns the parsed skills. Duplicate names are
// resolved by source precedence: builtin < user < workspace (later wins).
func (d *Discoverer) Discover() ([]Skill, error) {
	d.mu.Lock()
	roots := append([]root(nil), d.roots...)
	d.mu.Unlock()

	byName := map[string]Skill{}
	for _, r := range roots {
		skills, err := scanRoot(r.dir, r.source)
		if err != nil {
			continue
		}
		for _, s := range skills {
			byName[s.Name] = s
		}
	}
	out := make([]Skill, 0, len(byName))
	for _, s := range byName {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// DiscoverInto runs Discover and persists the catalogue index (without bodies)
// into the store's skill list, returning the stored entries.
func (d *Discoverer) DiscoverInto(st *store.Store) ([]store.SkillEntry, error) {
	skills, err := d.Discover()
	if err != nil {
		return nil, err
	}
	entries := make([]store.SkillEntry, 0, len(skills))
	for _, s := range skills {
		e := s.SkillEntry
		e.Enabled = true
		e.UpdatedAt = 0
		entries = append(entries, e)
	}
	if err := st.SaveSkills(entries); err != nil {
		return nil, err
	}
	return entries, nil
}

// scanRoot walks dir for SKILL.md files.
func scanRoot(dir, source string) ([]Skill, error) {
	if _, err := os.Stat(dir); err != nil {
		return nil, nil // missing root is not an error
	}
	var out []Skill
	err := filepath.WalkDir(dir, func(path string, e os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if e.IsDir() || strings.ToLower(filepath.Base(path)) != "skill.md" {
			return nil
		}
		s, err := parseSkillFile(path, source)
		if err != nil {
			return nil
		}
		out = append(out, s)
		return nil
	})
	return out, err
}

// parseSkillFile reads and parses a single SKILL.md.
func parseSkillFile(path, source string) (Skill, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Skill{}, err
	}
	var fm struct {
		Name         string   `yaml:"name"`
		Description  string   `yaml:"description"`
		Triggers     []string `yaml:"triggers"`
		AllowedTools []string `yaml:"allowed-tools"`
	}
	rest, err := frontmatter.Parse(strings.NewReader(string(b)), &fm)
	if err != nil {
		// frontmatter.Parse returns an error when there is no frontmatter;
		// treat the whole file as body with a generated name.
		fm.Name = strings.TrimSuffix(filepath.Base(filepath.Dir(path)), string(os.PathSeparator))
		rest = b
	}
	if fm.Name == "" {
		fm.Name = filepath.Base(filepath.Dir(path))
	}
	return Skill{
		SkillEntry: store.SkillEntry{
			ID:           stableID(source, path),
			Name:         fm.Name,
			Description:  fm.Description,
			Path:         path,
			Source:       source,
			Triggers:     fm.Triggers,
			AllowedTools: fm.AllowedTools,
			Enabled:      true,
			Builtin:      source == SourceBuiltin,
		},
		Body: strings.TrimSpace(string(rest)),
	}, nil
}

// stableID derives a deterministic id from source+path so re-discovery keeps
// the same store key.
func stableID(source, path string) string {
	return source + ":" + path
}

// --- fuzzy triggering -----------------------------------------------------

// Match scores how well a query matches a skill by fuzzy-matching against
// its triggers, name, and description. Higher is better; 0 means no match.
func Match(s Skill, query string) int {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return 0
	}
	best := 0
	candidates := append([]string{}, s.Triggers...)
	candidates = append(candidates, s.Name, s.Description)
	for _, c := range candidates {
		cl := strings.ToLower(c)
		if cl == "" {
			continue
		}
		if cl == q {
			best = maxInt(best, 100)
			continue
		}
		if strings.Contains(cl, q) {
			best = maxInt(best, 80)
			continue
		}
		if fuzzy.Match(q, cl) {
			best = maxInt(best, 60-len(cl)) // shorter candidate that matches ranks higher
		}
	}
	return best
}

// Search returns skills whose triggers match the query, sorted by score desc.
func Search(skills []Skill, query string) []ScoredSkill {
	var scored []ScoredSkill
	for _, s := range skills {
		sc := Match(s, query)
		if sc > 0 {
			scored = append(scored, ScoredSkill{Skill: s, Score: sc})
		}
	}
	sort.Slice(scored, func(i, j int) bool { return scored[i].Score > scored[j].Score })
	return scored
}

// ScoredSkill pairs a skill with its match score.
type ScoredSkill struct {
	Skill
	Score int
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// LoadBody reads the instruction body of a skill from disk (for skills whose
// Body was stripped to save space in the catalogue).
func LoadBody(s store.SkillEntry) (string, error) {
	if s.Path == "" {
		return "", fmt.Errorf("skill: no path for %q", s.Name)
	}
	b, err := os.ReadFile(s.Path)
	if err != nil {
		return "", err
	}
	var fm struct{}
	rest, err := frontmatter.Parse(strings.NewReader(string(b)), &fm)
	if err != nil {
		return strings.TrimSpace(string(b)), nil
	}
	return strings.TrimSpace(string(rest)), nil
}
