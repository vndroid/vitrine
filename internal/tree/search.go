package tree

import (
	"os"
	"path/filepath"
	"time"

	"github.com/vndroid/vitrine/internal/pattern"
)

const (
	maxPatternLength  = 256
	maxSearchVisited  = 10000
	maxSearchDepth    = 32
	maxSearchDuration = 2 * time.Second
)

// searchLimits bound a search in visited entries, depth and time.
type searchLimits struct {
	visited  int
	depth    int
	duration time.Duration
}

// Search returns the entries below the folder at href whose name matches
// the pattern, and whether all folders were searched. The search is bounded in
// visited entries, depth and time; RE2 matches in linear time, so patterns
// can't backtrack catastrophically.
func (t *Tree) Search(href, expr string, ignoreCase bool) (items []*Item, complete bool) {
	return t.search(href, expr, ignoreCase, searchLimits{maxSearchVisited, maxSearchDepth, maxSearchDuration})
}

func (t *Tree) search(href, expr string, ignoreCase bool, limits searchLimits) ([]*Item, bool) {
	if expr == "" || len(expr) > maxPatternLength {
		return []*Item{}, true
	}
	path, err := t.ToPath(href)
	if err != nil {
		return []*Item{}, true
	}
	if !t.IsManagedPath(path) {
		return []*Item{}, true
	}
	re, err := pattern.Compile(expr, ignoreCase)
	if err != nil {
		return []*Item{}, true
	}

	s := &searchState{
		seen:     map[string]bool{},
		deadline: time.Now().Add(limits.duration),
		complete: true,
	}
	var paths []string
	var walk func(dir string, depth int)
	walk = func(dir string, depth int) {
		// walk the paths below the root (links stay links), but visit every
		// real folder once, so link cycles end
		real, ok := t.ResolveManagedPath(dir)
		if !ok || s.seen[real] {
			return
		}
		if depth > limits.depth {
			s.complete = false // the other branches are still searched
			return
		}
		if s.visited >= limits.visited || time.Now().After(s.deadline) {
			s.abort()
			return
		}
		s.seen[real] = true
		for _, name := range t.ReadDir(dir) {
			s.visited++
			if s.visited > limits.visited || time.Now().After(s.deadline) {
				s.abort()
				return
			}
			p := filepath.Join(dir, name)
			if re.MatchString(name) {
				paths = append(paths, p)
			}
			if fi, err := os.Stat(p); err == nil && fi.IsDir() && !t.isAliasLink(p) {
				walk(p, depth+1)
			}
			if s.aborted {
				return
			}
		}
	}
	walk(path, 0)
	return t.ItemsForPaths(paths), s.complete
}

type searchState struct {
	visited  int
	seen     map[string]bool
	deadline time.Time
	aborted  bool
	complete bool // no folder was left out
}

func (s *searchState) abort() { s.aborted, s.complete = true, false }
