package tree

import (
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	// maxSubfolderEntries is how many entries of a folder are read to find
	// a folder among them: one with 50,000 files takes 7 ms to read.
	maxSubfolderEntries = 1000
	// maxSubfolderLinks is how many links are resolved for it.
	maxSubfolderLinks = 20
	// maxSubfolderCache bounds the folders that are remembered.
	maxSubfolderCache = 50000
	// settledAfter is the age from which the time of a folder identifies
	// its content: a change shortly after another one may not change it.
	settledAfter = 2 * time.Second
)

// subfolderCache remembers which folders have folders in them. The time of
// a folder changes with its entries, so an answer holds until then or until
// the configuration, which has the rules for hidden entries, is reloaded.
type subfolderCache struct {
	mu      sync.Mutex
	version any
	folders map[string]subfolderEntry
}

type subfolderEntry struct {
	info fs.FileInfo
	has  *bool
	// found is the folder that must still be readable, with view.hideIf403:
	// its permissions change without the time of the folder it is in
	found string
}

func (c *subfolderCache) get(version any, path string, info fs.FileInfo) (*bool, bool) {
	c.mu.Lock()
	e, ok := c.folders[path]
	ok = ok && c.version == version
	c.mu.Unlock()
	if !ok || e.found != "" && !readable(e.found) || !e.info.ModTime().Equal(info.ModTime()) || !os.SameFile(e.info, info) {
		return nil, false
	}
	return e.has, true
}

func (c *subfolderCache) put(version any, path string, e subfolderEntry) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.folders == nil || c.version != version || len(c.folders) >= maxSubfolderCache {
		c.version, c.folders = version, map[string]subfolderEntry{}
	}
	c.folders[path] = e
}

// hasSubfolder reports whether the listing of a managed folder has a folder
// in it, or nil if it is too large to tell. It uses the rules of ReadDir: a
// hidden folder must not show in the answer.
func (t *Tree) hasSubfolder(folder *Item) *bool {
	version := t.cfg.Version()
	if has, ok := t.subfolders.get(version, folder.Path, folder.info); ok {
		return has
	}
	has, found, lasting := t.findSubfolder(folder)
	if lasting && time.Since(folder.ModTime) > settledAfter {
		t.subfolders.put(version, folder.Path, subfolderEntry{folder.info, has, found})
	}
	return has
}

// findSubfolder looks for the first visible folder. lasting is false if the
// answer can change without the time of the folder: it depends on the target
// of a link, or on a folder that is hidden because it can't be read. found is
// the folder if it would be hidden without the permission to read it.
func (t *Tree) findSubfolder(folder *Item) (has *bool, found string, lasting bool) {
	yes, no := true, false
	f, err := os.Open(folder.Path)
	if err != nil {
		return &no, "", false
	}
	defer f.Close()
	rules := t.rules(folder.Path, folder.real)
	links, unreadable := 0, false
	for read := 0; read < maxSubfolderEntries; {
		entries, err := f.ReadDir(min(250, maxSubfolderEntries-read))
		for _, e := range entries {
			link := e.Type()&fs.ModeSymlink != 0
			if link {
				links++
			}
			if !e.IsDir() && !link || link && links > maxSubfolderLinks {
				continue
			}
			path := filepath.Join(folder.Path, e.Name())
			if !rules.shows(e) {
				unreadable = unreadable || rules.hideIf403 && !readable(path)
				continue
			}
			if !link {
				if rules.hideIf403 {
					found = path
				}
				return &yes, found, true
			}
			if fi, err := t.statItem(path); err == nil && fi.IsDir() {
				return &yes, "", false
			}
		}
		read += len(entries)
		if err != nil || len(entries) == 0 {
			if links > maxSubfolderLinks {
				return nil, "", false
			}
			return &no, "", links == 0 && !unreadable
		}
	}
	return nil, "", links == 0 && !unreadable
}
