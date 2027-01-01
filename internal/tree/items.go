package tree

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
)

// Item is a file or folder as sent to the client.
type Item struct {
	Path     string
	Href     string
	IsFolder bool
	ModTime  time.Time
	Size     *int64
	Fetched  bool
	Managed  bool
	// Subfolders tells whether the listing of a folder that is not fetched
	// has a folder in it, nil if that is not known.
	Subfolders *bool

	info fs.FileInfo
	real string // of a managed folder
}

// MarshalJSON writes the h5fs item format.
func (it *Item) MarshalJSON() ([]byte, error) {
	obj := struct {
		Href    string `json:"href"`
		Time    int64  `json:"time"`
		Size    *int64 `json:"size"`
		Managed *bool  `json:"managed,omitempty"`
		Fetched *bool  `json:"fetched,omitempty"`
		Sub     *bool  `json:"sub,omitempty"`
	}{Href: it.Href, Size: it.Size}
	if !it.ModTime.IsZero() {
		obj.Time = it.ModTime.Unix() * 1000
	}
	if it.IsFolder {
		obj.Managed = &it.Managed
		obj.Fetched = &it.Fetched
		if !it.Fetched {
			obj.Sub = it.Subfolders
		}
	}
	return json.Marshal(obj)
}

// Name returns the base name of the item.
func (it *Item) Name() string { return filepath.Base(it.Path) }

// itemCache collects the items of one request by path.
type itemCache map[string]*Item

func (t *Tree) item(path string, cache itemCache) *Item {
	if !within(path, t.root) {
		return nil
	}
	if it, ok := cache[path]; ok {
		return it
	}
	it := &Item{Path: path}
	if fi, err := t.statItem(path); err == nil {
		it.IsFolder = fi.IsDir()
		it.ModTime = fi.ModTime()
		it.info = fi
		if !it.IsFolder {
			size := fi.Size()
			it.Size = &size
		}
	}
	it.Href, _ = t.ToHref(path, it.IsFolder)
	if it.IsFolder {
		it.real, it.Managed = t.ResolveManagedPath(path)
	}
	cache[path] = it
	return it
}

// statItem returns the metadata shown in a listing. A link whose target
// is inside the root but hidden or excluded shows its own metadata: the
// size and time of the target would publish what the rules hide.
func (t *Tree) statItem(path string) (fs.FileInfo, error) {
	li, err := os.Lstat(path)
	if err != nil || li.Mode()&os.ModeSymlink == 0 {
		return os.Stat(path)
	}
	if real, err := filepath.EvalSymlinks(path); err == nil && within(real, t.root) &&
		(t.isExcluded(real) || !t.visiblePath(real)) {
		return li, nil
	}
	return os.Stat(path)
}

func (t *Tree) parent(it *Item, cache itemCache) *Item {
	p := filepath.Dir(it.Path)
	if p == it.Path || !within(p, t.root) {
		return nil
	}
	return t.item(p, cache)
}

func (t *Tree) content(it *Item, cache itemCache) []*Item {
	if !it.IsFolder || !it.Managed {
		return nil
	}
	names := t.ReadDir(it.Path)
	items := make([]*Item, 0, len(names))
	for _, name := range names {
		if child := t.item(filepath.Join(it.Path, name), cache); child != nil {
			items = append(items, child)
		}
	}
	it.Fetched = true
	return items
}

// Items returns the items of a folder as requested by the client: with
// what >= 1 the content of the folder and of all its parents, with
// what >= 2 additionally the content of its subfolders. A folder with a page of
// its own comes alone, any other one that can't be listed gives no items.
func (t *Tree) Items(href string, what int) []*Item {
	path, err := t.ToPath(href)
	if err != nil {
		return []*Item{}
	}
	cache := itemCache{}
	if !t.IsManagedPath(path) {
		if it := t.item(path, cache); t.HasUnmanagedIndex(path) && it != nil {
			return []*Item{it}
		}
		return []*Item{}
	}
	folder := t.item(path, cache)

	if what >= 2 && folder != nil {
		for _, it := range t.content(folder, cache) {
			t.content(it, cache)
		}
		folder = t.parent(folder, cache)
	}
	for what >= 1 && folder != nil {
		t.content(folder, cache)
		folder = t.parent(folder, cache)
	}
	if t.cfg.Bool("tree.enabled", false) {
		for _, it := range cache {
			if it.IsFolder && it.Managed && !it.Fetched {
				it.Subfolders = t.hasSubfolder(it)
			}
		}
	}
	items := sortedItems(cache)
	// the folder that is shown first: to look into its parents takes longer
	byDepth := slices.Clone(items)
	depth := func(it *Item) int { return strings.Count(it.Path, string(filepath.Separator)) }
	slices.SortStableFunc(byDepth, func(a, b *Item) int { return depth(b) - depth(a) })
	t.addFolderSizes(byDepth, MaxSizeWait)
	return items
}

// Listing returns the sorted visible content of a folder (fallback mode). It
// waits for sizes of folders no longer than sizeWait.
func (t *Tree) Listing(path string, sizeWait time.Duration) (folder *Item, items []*Item, hasParent bool) {
	cache := itemCache{}
	folder = t.item(path, cache)
	if folder == nil {
		return nil, nil, false
	}
	items = t.content(folder, cache)
	sortItems(items)
	t.addFolderSizes(items, sizeWait)
	return folder, items, t.parent(folder, cache) != nil
}

// ItemsForPaths returns the items of the given paths, in order.
func (t *Tree) ItemsForPaths(paths []string) []*Item {
	cache := itemCache{}
	items := make([]*Item, 0, len(paths))
	for _, p := range paths {
		if it := t.item(p, cache); it != nil {
			items = append(items, it)
		}
	}
	t.addFolderSizes(items, MaxSizeWait)
	return items
}

func sortedItems(cache itemCache) []*Item {
	items := make([]*Item, 0, len(cache))
	for _, it := range cache {
		items = append(items, it)
	}
	sortItems(items)
	return items
}

// sortItems orders folders first, then by path ignoring ASCII case, like
// the h5fs Item::cmp.
func sortItems(items []*Item) {
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i], items[j]
		if a.IsFolder != b.IsFolder {
			return a.IsFolder
		}
		return compareFold(a.Path, b.Path) < 0
	})
}

// compareFold compares like PHP's strcasecmp: bytewise, ASCII letters
// lowercased.
func compareFold(a, b string) int {
	for i := 0; i < len(a) && i < len(b); i++ {
		ca, cb := lower(a[i]), lower(b[i])
		if ca != cb {
			return int(ca) - int(cb)
		}
	}
	return len(a) - len(b)
}

func lower(c byte) byte {
	if c >= 'A' && c <= 'Z' {
		return c + 'a' - 'A'
	}
	return c
}
