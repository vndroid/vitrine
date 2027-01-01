// Package archive builds tar and zip packages of shared folders and files
// for the packaged download, with the limits of h5fs.
package archive

import (
	"archive/tar"
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/vndroid/vitrine/internal/tree"
)

// Limits bound what a single package may contain.
type Limits struct {
	MaxFiles     int
	MaxDirs      int
	MaxDepth     int
	MaxBytes     int64
	ScanDuration time.Duration
}

// DefaultLimits are the h5fs limits.
var DefaultLimits = Limits{
	MaxFiles:     5000,
	MaxDirs:      1000,
	MaxDepth:     32,
	MaxBytes:     2 << 30,
	ScanDuration: 2 * time.Second,
}

var (
	// ErrRejected means there is nothing in the selection to package.
	ErrRejected = errors.New("archive: selection rejected")
	// ErrTooLarge means the selection exceeds the limits.
	ErrTooLarge = errors.New("archive: selection too large")
)

// Entry is a folder or file of a package.
type Entry struct {
	Real    string // resolved path on disk
	Name    string // name inside the package, relative, "/" separated
	ModTime time.Time
	Size    int64
	IsDir   bool
	info    fs.FileInfo // of the file when it was planned
}

// Plan lists the entries of a package.
type Plan struct {
	Entries []Entry
	Bytes   int64
	tr      *tree.Tree
}

type collector struct {
	tr       *tree.Tree
	limits   Limits
	base     string // textual base path
	plan     Plan
	dirs     map[string]bool
	files    map[string]bool
	nDirs    int
	nFiles   int
	deadline time.Time
	aborted  bool
	// links, packaged after every real entry, so that a folder or file
	// keeps its own name even when a link to it comes first
	links []pending
}

type pending struct {
	real, archived string
	depth          int
}

// Collect resolves the selected hrefs below the folder at baseHref. With
// no selection the whole base folder is packaged. Entries are named
// relative to the base folder; anything outside of it, hidden, unmanaged
// or reached through a file symlink is left out.
func Collect(tr *tree.Tree, baseHref string, hrefs []string, limits Limits) (*Plan, error) {
	base, err := tr.ToPath(baseHref)
	if err != nil || !tr.IsManagedPath(base) {
		return nil, ErrRejected
	}
	c := &collector{
		tr: tr, limits: limits, base: base,
		dirs: map[string]bool{}, files: map[string]bool{},
		deadline: time.Now().Add(limits.ScanDuration),
	}
	c.plan.tr = tr

	requested := 0
	for _, href := range hrefs {
		if strings.TrimSpace(href) == "" {
			continue
		}
		requested++
		c.addHref(href)
	}
	if requested == 0 && !c.aborted {
		c.addDir(base, "", 0)
	}
	for len(c.links) > 0 && !c.aborted {
		l := c.links[0]
		c.links = c.links[1:]
		c.addEntry(l.real, l.archived, l.depth)
	}
	if c.aborted {
		return nil, ErrTooLarge
	}
	if len(c.plan.Entries) == 0 {
		return nil, ErrRejected
	}
	return &c.plan, nil
}

func (c *collector) addHref(href string) {
	real, err := c.tr.ToPath(strings.TrimRight(href, "/"))
	if err != nil {
		return
	}
	parent, name := filepath.Dir(real), filepath.Base(real)
	if !c.tr.IsManagedPath(parent) || c.tr.IsHidden(name) {
		return
	}
	rel, err := filepath.Rel(c.base, real)
	if err != nil || rel == "." || !filepath.IsLocal(rel) {
		return
	}
	c.walk(real, entryName(filepath.ToSlash(rel)), 0)
}

// walk adds a folder or file, or keeps it for later when it is a link.
func (c *collector) walk(real, archived string, depth int) {
	if fi, err := os.Lstat(real); err == nil && fi.Mode()&os.ModeSymlink != 0 {
		c.links = append(c.links, pending{real, archived, depth})
		return
	}
	c.addEntry(real, archived, depth)
}

func (c *collector) addEntry(real, archived string, depth int) {
	if fi, err := os.Stat(real); err == nil && fi.IsDir() {
		c.addDir(real, archived, depth)
	} else {
		c.addFile(real, archived)
	}
}

// entryName makes a name safe for the package: a backslash is no character
// of a path in a package, but some tools to unpack on Windows read it as a
// separator, so a name like "..\\x" could leave the folder they unpack to.
func entryName(name string) string {
	return strings.ReplaceAll(name, `\`, "_")
}

const (
	maxNameLength  = 255 // bytes, on most file systems
	maxExtLength   = 32
	maxNumberWidth = len(" (123456789)")
)

// splitName returns the parts of a name between which a number is added. Long
// names get shorter, so that the result can still be unpacked.
func splitName(name string) (stem, ext string) {
	ext = path.Ext(name)
	if len(ext) > maxExtLength {
		ext = "" // just a dot somewhere in the name
	}
	stem = strings.TrimSuffix(name, ext)
	if end := maxNameLength - maxNumberWidth - len(ext); len(stem) > end {
		// not in the middle of a character
		for i := 1; i < utf8.UTFMax && !utf8.RuneStart(stem[end]); i++ {
			end--
		}
		stem = stem[:end]
	}
	return stem, ext
}

// entryNames returns the names that the entries of a folder have in the
// package. "a\b.txt" and "a_b.txt" must not get the same one, the second file
// would replace the first when they are unpacked: a name without a backslash
// stays as it is, and one that is changed gets a number if it is taken.
func entryNames(names []string) []string {
	if !slices.ContainsFunc(names, func(name string) bool { return entryName(name) != name }) {
		return names
	}
	taken := make(map[string]bool, len(names))
	for _, name := range names {
		taken[name] = true
	}
	archived := make([]string, len(names))
	last := map[string]int{} // the last number that was tried for a name
	for i, name := range names {
		safe := entryName(name)
		archived[i] = safe
		if safe == name {
			continue
		}
		stem, ext := splitName(safe)
		for taken[archived[i]] {
			last[stem+ext] = max(last[stem+ext], 1) + 1
			archived[i] = fmt.Sprintf("%s (%d)%s", stem, last[stem+ext], ext)
		}
		taken[archived[i]] = true
	}
	return archived
}

func (c *collector) quotaExceeded() bool {
	if c.aborted || time.Now().After(c.deadline) {
		c.aborted = true
	}
	return c.aborted
}

func (c *collector) addFile(real, archived string) {
	if c.quotaExceeded() {
		return
	}
	// like h5fs, links to files are only packaged when following symlinks
	if fi, err := os.Lstat(real); err != nil || fi.Mode()&os.ModeSymlink != 0 && !c.tr.FollowSymlinks() {
		return
	}
	src, ok := c.tr.ResolveManagedFile(real)
	if !ok || c.files[src] {
		return
	}
	fi, err := os.Stat(src)
	if err != nil {
		return
	}
	if c.nFiles >= c.limits.MaxFiles || fi.Size() > c.limits.MaxBytes-c.plan.Bytes {
		c.aborted = true
		return
	}
	f, err := os.Open(src)
	if err != nil {
		return // not readable
	}
	f.Close()
	c.files[src] = true
	c.nFiles++
	c.plan.Bytes += fi.Size()
	c.plan.Entries = append(c.plan.Entries, Entry{
		Real: src, Name: archived, ModTime: fi.ModTime(), Size: fi.Size(), info: fi,
	})
}

func (c *collector) addDir(real, archived string, depth int) {
	if c.quotaExceeded() || depth > c.limits.MaxDepth {
		c.aborted = true
		return
	}
	resolved, ok := c.tr.ResolveManagedPath(real)
	if !ok || c.dirs[resolved] {
		return
	}
	if c.nDirs >= c.limits.MaxDirs {
		c.aborted = true
		return
	}
	c.dirs[resolved] = true
	c.nDirs++
	if archived != "" {
		var mtime time.Time
		if fi, err := os.Stat(resolved); err == nil {
			mtime = fi.ModTime()
		}
		c.plan.Entries = append(c.plan.Entries, Entry{Real: resolved, Name: archived, ModTime: mtime, IsDir: true})
	}
	// continue below the path, not the link target, so the rules for
	// followed links apply to the entries as well
	names := c.tr.ReadDir(real)
	safe := entryNames(names)
	for i, name := range names {
		if c.quotaExceeded() {
			return
		}
		c.walk(filepath.Join(real, name), path.Join(archived, safe[i]), depth+1)
	}
}

func tarHeader(e Entry) *tar.Header {
	h := &tar.Header{
		Name:    e.Name,
		ModTime: e.ModTime.Truncate(time.Second),
		Mode:    0o644,
		Size:    e.Size,
	}
	if e.IsDir {
		h.Name += "/"
		h.Typeflag = tar.TypeDir
		h.Mode = 0o755
		h.Size = 0
	} else {
		h.Typeflag = tar.TypeReg
	}
	return h
}

// TarSize returns the exact size of the tar WriteTar produces, so the
// download can announce a Content-Length.
func (p *Plan) TarSize() (int64, error) {
	var total int64
	for _, e := range p.Entries {
		cw := &countWriter{}
		if err := tar.NewWriter(cw).WriteHeader(tarHeader(e)); err != nil {
			return 0, err
		}
		total += cw.n
		if !e.IsDir {
			total += (e.Size + 511) / 512 * 512
		}
	}
	return total + 1024, nil // end of archive: two zero blocks
}

// WriteTar writes the package as tar.
func (p *Plan) WriteTar(w io.Writer) error {
	tw := tar.NewWriter(w)
	for _, e := range p.Entries {
		if err := tw.WriteHeader(tarHeader(e)); err != nil {
			return err
		}
		if !e.IsDir {
			if err := p.copyFile(tw, e); err != nil {
				return err
			}
		}
	}
	return tw.Close()
}

// WriteZip writes the package as zip (stored, media rarely compresses).
func (p *Plan) WriteZip(w io.Writer) error {
	zw := zip.NewWriter(w)
	for _, e := range p.Entries {
		h := &zip.FileHeader{Name: e.Name, Method: zip.Store, Modified: e.ModTime}
		if e.IsDir {
			h.Name += "/"
			h.SetMode(0o755 | os.ModeDir)
		} else {
			h.SetMode(0o644)
		}
		fw, err := zw.CreateHeader(h)
		if err != nil {
			return err
		}
		if !e.IsDir {
			if err := p.copyFile(fw, e); err != nil {
				return err
			}
		}
	}
	return zw.Close()
}

// errChanged means a file is not the one that was planned anymore.
var errChanged = errors.New("archive: a file was replaced after the package was planned")

// copyFile copies exactly the planned size, so a file that changed since
// planning can't break the announced length. A package is written long after
// it was planned, so the file is opened by the tree, which makes sure it is
// still the planned file and does not leave the root: a file or folder
// replaced by a symbolic link in between is not followed.
func (p *Plan) copyFile(w io.Writer, e Entry) error {
	f, ok := p.tr.OpenChecked(e.Real, e.info)
	if !ok {
		return errChanged
	}
	defer f.Close()
	_, err := io.CopyN(w, f, e.Size)
	return err
}

type countWriter struct{ n int64 }

func (c *countWriter) Write(p []byte) (int, error) {
	c.n += int64(len(p))
	return len(p), nil
}
