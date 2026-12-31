package tree

import (
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/vndroid/vitrine/internal/pattern"
)

const (
	// The advanced search of the page turns "ab" into "a.*?b": up to 5 bytes for
	// each byte of a name, and a name has at most 255.
	maxPatternLength  = 1280
	maxSearchVisited  = 10000
	maxSearchDepth    = 32
	maxSearchDuration = 2 * time.Second
)

// ErrPattern is returned by Search for a pattern that is too long or that does
// not compile.
var ErrPattern = errors.New("bad search pattern")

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
func (t *Tree) Search(href, expr string, ignoreCase bool) (items []*Item, complete bool, err error) {
	return t.search(href, expr, ignoreCase, searchLimits{maxSearchVisited, maxSearchDepth, maxSearchDuration})
}

func (t *Tree) search(href, expr string, ignoreCase bool, limits searchLimits) ([]*Item, bool, error) {
	if expr == "" {
		return []*Item{}, true, nil
	}
	if len(expr) > maxPatternLength {
		return nil, false, ErrPattern
	}
	re, err := pattern.Compile(expr, ignoreCase)
	if err != nil {
		return nil, false, ErrPattern
	}
	path, err := t.ToPath(href)
	if err != nil || !t.IsManagedPath(path) {
		return []*Item{}, true, nil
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
	return t.ItemsForPaths(paths), s.complete, nil
}

type searchState struct {
	visited  int
	seen     map[string]bool
	deadline time.Time
	aborted  bool
	complete bool // no folder was left out
}

func (s *searchState) abort() { s.aborted, s.complete = true, false }
