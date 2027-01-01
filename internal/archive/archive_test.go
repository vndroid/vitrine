package archive

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/vndroid/vitrine/internal/config"
	"github.com/vndroid/vitrine/internal/tree"
	"github.com/vndroid/vitrine/web"
)

func fixture(t *testing.T) *tree.Tree {
	t.Helper()
	base, _ := filepath.EvalSymlinks(t.TempDir())
	root := filepath.Join(base, "root")
	long := strings.Repeat("n", 120) + ".txt"
	files := map[string]string{
		"outside/secret.txt":   "secret",
		"root/a.txt":           "hello",
		"root/.env":            "hidden",
		"root/dir/b.txt":       strings.Repeat("b", 1000),
		"root/dir/sub/c.txt":   "c",
		"root/dir/.git/config": "hidden",
		"root/dir/" + long:     "long name",
		"root/site/index.html": "unmanaged",
	}
	for name, content := range files {
		p := filepath.Join(base, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(content), 0o644)
	}
	os.Symlink("../../outside/secret.txt", filepath.Join(root, "dir", "out.txt"))
	os.Symlink("a.txt", filepath.Join(root, "link.txt"))
	cfg, _ := config.Load("", web.Conf())
	tr, err := tree.New(root, cfg)
	if err != nil {
		t.Fatal(err)
	}
	return tr
}

func names(p *Plan) string {
	var n []string
	for _, e := range p.Entries {
		if e.IsDir {
			n = append(n, e.Name+"/")
		} else {
			n = append(n, e.Name)
		}
	}
	sort.Strings(n)
	return strings.Join(n, ",")
}

func TestCollectWholeFolder(t *testing.T) {
	tr := fixture(t)
	p, err := Collect(tr, "/dir/", nil, DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	want := "b.txt," + strings.Repeat("n", 120) + ".txt,sub/,sub/c.txt"
	if got := names(p); got != want {
		t.Errorf("entries = %s\nwant      %s", got, want)
	}
	if p.Bytes != 1000+9+1 {
		t.Errorf("bytes = %d", p.Bytes)
	}
}

func TestCollectSelection(t *testing.T) {
	tr := fixture(t)
	p, err := Collect(tr, "/", []string{"/a.txt", "/dir/sub/", "/.env", "/link.txt", "/dir/out.txt", "/../outside/secret.txt", "/site/index.html", "", "/a.txt"}, DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	if got := names(p); got != "a.txt,dir/sub/,dir/sub/c.txt" {
		t.Errorf("entries = %s", got)
	}
}

func TestCollectRejects(t *testing.T) {
	tr := fixture(t)
	for _, tt := range []struct {
		base  string
		hrefs []string
	}{
		{"/../", nil},
		{"/site/", nil},               // unmanaged
		{"/dir/.git/", nil},           // hidden
		{"/", []string{"/.env"}},      // nothing left
		{"/dir/", []string{"/a.txt"}}, // outside the base
	} {
		if _, err := Collect(tr, tt.base, tt.hrefs, DefaultLimits); !errors.Is(err, ErrRejected) {
			t.Errorf("Collect(%s, %v) = %v, want ErrRejected", tt.base, tt.hrefs, err)
		}
	}
	limits := DefaultLimits
	limits.MaxFiles = 2
	if _, err := Collect(tr, "/", nil, limits); !errors.Is(err, ErrTooLarge) {
		t.Error("file limit not enforced")
	}
	limits = DefaultLimits
	limits.MaxBytes = 100
	if _, err := Collect(tr, "/", nil, limits); !errors.Is(err, ErrTooLarge) {
		t.Error("byte limit not enforced")
	}
}

func TestTarRoundTrip(t *testing.T) {
	tr := fixture(t)
	p, err := Collect(tr, "/", nil, DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := p.WriteTar(&buf); err != nil {
		t.Fatal(err)
	}
	size, err := p.TarSize()
	if err != nil || size != int64(buf.Len()) {
		t.Fatalf("TarSize = %d, written %d (%v)", size, buf.Len(), err)
	}
	got := map[string]string{}
	rd := tar.NewReader(&buf)
	for {
		h, err := rd.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(rd)
		got[h.Name] = string(b)
	}
	long := "dir/" + strings.Repeat("n", 120) + ".txt"
	if got["a.txt"] != "hello" || got[long] != "long name" || got["dir/sub/"] != "" {
		t.Errorf("tar content = %v", got)
	}
	if _, ok := got[".env"]; ok {
		t.Error("hidden file packaged")
	}
}

func TestZipRoundTrip(t *testing.T) {
	tr := fixture(t)
	p, _ := Collect(tr, "/dir/", nil, DefaultLimits)
	var buf bytes.Buffer
	if err := p.WriteZip(&buf); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
		if f.Name == "b.txt" {
			rc, _ := f.Open()
			b, _ := io.ReadAll(rc)
			if len(b) != 1000 {
				t.Errorf("b.txt = %d bytes", len(b))
			}
		}
	}
	sort.Strings(names)
	if strings.Join(names, ",") != "b.txt,"+strings.Repeat("n", 120)+".txt,sub/,sub/c.txt" {
		t.Errorf("zip entries = %v", names)
	}
}

func TestFileShrinkingAfterPlanFails(t *testing.T) {
	tr := fixture(t)
	p, _ := Collect(tr, "/dir/", []string{"/dir/b.txt"}, DefaultLimits)
	os.WriteFile(p.Entries[0].Real, []byte("short"), 0o644)
	if err := p.WriteTar(io.Discard); err == nil {
		t.Error("a shrunken file must fail the download")
	}
}

func TestSlots(t *testing.T) {
	s := NewSlots()
	r1, ok := s.Acquire("a", 2, 1)
	if !ok {
		t.Fatal("first slot")
	}
	if _, ok := s.Acquire("a", 2, 1); ok {
		t.Fatal("per client limit")
	}
	r2, ok := s.Acquire("b", 2, 1)
	if !ok {
		t.Fatal("second client")
	}
	if _, ok := s.Acquire("c", 2, 1); ok {
		t.Fatal("global limit")
	}
	r1()
	r1() // idempotent
	if _, ok := s.Acquire("c", 2, 1); !ok {
		t.Fatal("slot not released")
	}
	r2()
}

func TestRateWriter(t *testing.T) {
	now := time.Unix(0, 0)
	w := &RateWriter{W: io.Discard, MaxDuration: time.Hour, MinRate: 1000, Grace: 10 * time.Second,
		now: func() time.Time { return now }}
	w.Write(make([]byte, 100))
	now = now.Add(5 * time.Second)
	if _, err := w.Write(make([]byte, 100)); err != nil {
		t.Fatal("within grace")
	}
	now = now.Add(10 * time.Second)
	if _, err := w.Write(make([]byte, 100)); !errors.Is(err, ErrTooSlow) {
		t.Fatal("too slow after grace")
	}

	now = time.Unix(0, 0)
	w = &RateWriter{W: io.Discard, MaxDuration: time.Minute, now: func() time.Time { return now }}
	w.Write([]byte("x"))
	now = now.Add(2 * time.Minute)
	if _, err := w.Write([]byte("x")); !errors.Is(err, ErrTooSlow) {
		t.Fatal("max duration")
	}
}

func TestCollectFollowSymlinks(t *testing.T) {
	tr := fixture(t)
	if _, err := Collect(tr, "/", []string{"/dir/out.txt"}, DefaultLimits); !errors.Is(err, ErrRejected) {
		t.Error("links leaving the root must be skipped by default")
	}
	tr.SetFollowSymlinks(true)
	p, err := Collect(tr, "/", []string{"/dir/out.txt", "/link.txt"}, DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	if got := names(p); got != "dir/out.txt,link.txt" {
		t.Errorf("entries = %s", got)
	}
}

// A backslash in a name must not become a separator for a tool that
// unpacks the package: the names of the package have none.
func TestEntryNamesHaveNoBackslash(t *testing.T) {
	tr := fixture(t)
	root := tr.Root()
	// folders are packaged with the names they hold; a selection by href
	// with a backslash is refused by the tree
	os.MkdirAll(filepath.Join(root, "pack"), 0o755)
	os.WriteFile(filepath.Join(root, "pack", `up\..\..\evil.txt`), []byte("x"), 0o644)
	os.MkdirAll(filepath.Join(root, "pack", `d\ir`), 0o755)
	os.WriteFile(filepath.Join(root, "pack", `d\ir`, `a\b.txt`), []byte("y"), 0o644)

	plan, err := Collect(tr, "/pack/", nil, DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Entries) != 3 {
		t.Fatalf("entries = %s", names(plan))
	}
	for _, e := range plan.Entries {
		if strings.Contains(e.Name, `\`) {
			t.Errorf("entry %q has a backslash", e.Name)
		}
	}
	if got := names(plan); !strings.Contains(got, "up_.._.._evil.txt") || !strings.Contains(got, "d_ir/a_b.txt") {
		t.Errorf("entries = %s", got)
	}
	var zipped, tarred bytes.Buffer
	if err := plan.WriteZip(&zipped); err != nil {
		t.Fatal(err)
	}
	zr, _ := zip.NewReader(bytes.NewReader(zipped.Bytes()), int64(zipped.Len()))
	for _, f := range zr.File {
		if strings.Contains(f.Name, `\`) {
			t.Errorf("zip entry %q has a backslash", f.Name)
		}
	}
	if err := plan.WriteTar(&tarred); err != nil {
		t.Fatal(err)
	}
	tr2 := tar.NewReader(&tarred)
	for h, err := tr2.Next(); err == nil; h, err = tr2.Next() {
		if strings.Contains(h.Name, `\`) {
			t.Errorf("tar entry %q has a backslash", h.Name)
		}
	}
}

// A number must not make a name longer than file systems allow.
func TestEntryNamesStayShort(t *testing.T) {
	repeat := strings.Repeat
	for _, c := range []struct{ name, want string }{
		{`a\` + repeat("b", 249) + ".txt", "a_" + repeat("b", 237) + " (2).txt"},
		{`a\` + repeat("b", 233) + ".txt", "a_" + repeat("b", 233) + " (2).txt"},
		{`x\` + repeat("漢", 83) + ".txt", "x_" + repeat("漢", 79) + " (2).txt"},
		{`x\y` + repeat("漢", 82) + ".txt", "x_y" + repeat("漢", 78) + " (2).txt"},
		{`x\` + repeat("🦊", 62) + ".txt", "x_" + repeat("🦊", 59) + " (2).txt"},
		{`.\` + repeat("b", 253), "._" + repeat("b", 241) + " (2)"},
		{`a\b.` + repeat("c", 251), "a_b." + repeat("c", 239) + " (2)"},
		{`a\` + repeat("\xbf", 253), "a_" + repeat("\xbf", 238) + " (2)"}, // no UTF-8
	} {
		taken := entryName(c.name)
		got := entryNames([]string{c.name, taken})
		if got[0] != c.want || got[1] != taken {
			t.Errorf("%q (%d bytes) is %q (%d)", c.name, len(c.name), got[0], len(got[0]))
		}
	}

	// names that are the same after they were cut
	var names []string
	for i := range 20000 {
		name := fmt.Sprintf("%s%05d", repeat("b", 248), i)
		names = append(names, `\`+name, "_"+name)
	}
	start := time.Now()
	seen := map[string]bool{}
	for _, name := range entryNames(names) {
		if len(name) > 255 || seen[name] {
			t.Fatalf("%q has %d bytes, seen before: %v", name, len(name), seen[name])
		}
		seen[name] = true
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("took %v", d)
	}
}

// Names that differ only in a backslash stay different files and folders, and
// the ones without a backslash keep their name.
func TestEntryNamesStayDifferent(t *testing.T) {
	tr := fixture(t)
	pack := filepath.Join(tr.Root(), "pack")
	want := map[string]string{}
	for name, archived := range map[string]string{
		`a\b.txt`:       "a_b (3).txt",
		`a_b.txt`:       "a_b.txt",
		`a_b (2).txt`:   "a_b (2).txt",
		`d\x/same.txt`:  "d_x (2)/same.txt",
		`d_x/same.txt`:  "d_x/same.txt",
		`one\two`:       "one_two",
		`x\y\z`:         "x_y_z",
		`x\y_z`:         "x_y_z (2)",
		`x_y\z`:         "x_y_z (3)",
		`sub/a\b.txt`:   "sub/a_b.txt",
		`sub/plain.txt`: "sub/plain.txt",
	} {
		p := filepath.Join(pack, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
		want[archived] = name
	}
	plan, err := Collect(tr, "/pack/", nil, DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	check := func(kind string, got map[string]string, entries int) {
		t.Helper()
		if entries != len(want)+3 { // the folders
			t.Errorf("%s: %d entries, want %d", kind, entries, len(want)+3)
		}
		for archived, name := range want {
			if got[archived] != name {
				t.Errorf("%s: %q holds %q, want %q", kind, archived, got[archived], name)
			}
		}
	}
	var tarred, zipped bytes.Buffer
	if err := plan.WriteTar(&tarred); err != nil {
		t.Fatal(err)
	}
	got, entries := map[string]string{}, 0
	r := tar.NewReader(&tarred)
	for h, err := r.Next(); err == nil; h, err = r.Next() {
		b, _ := io.ReadAll(r)
		got[h.Name] = string(b)
		entries++
	}
	check("tar", got, entries)
	if err := plan.WriteZip(&zipped); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(zipped.Bytes()), int64(zipped.Len()))
	if err != nil {
		t.Fatal(err)
	}
	got = map[string]string{}
	for _, f := range zr.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		rc.Close()
		got[f.Name] = string(b)
	}
	check("zip", got, len(zr.File))
}

// A package is written long after the plan was made (a download may take
// hours): a file or a folder replaced by a symbolic link in between must not
// put the file it points to into the package.
func TestWriteIgnoresSwappedFiles(t *testing.T) {
	for _, format := range []string{"tar", "zip"} {
		t.Run(format, func(t *testing.T) {
			tr := fixture(t)
			root := tr.Root()
			outside := filepath.Join(filepath.Dir(root), "outside")
			os.WriteFile(filepath.Join(outside, "big-secret.txt"), []byte(strings.Repeat("TOPSECRET", 200)), 0o644)

			plan, err := Collect(tr, "/", []string{"/a.txt", "/dir/b.txt"}, DefaultLimits)
			if err != nil {
				t.Fatal(err)
			}
			// the file is replaced by a link to a file outside of the root,
			// and the folder of the other file by a link to a folder with a
			// file of the same name
			os.Remove(filepath.Join(root, "a.txt"))
			os.Symlink(filepath.Join(outside, "big-secret.txt"), filepath.Join(root, "a.txt"))
			os.WriteFile(filepath.Join(outside, "b.txt"), []byte(strings.Repeat("OTHERSECRET", 200)), 0o644)
			os.RemoveAll(filepath.Join(root, "dir"))
			os.Symlink(outside, filepath.Join(root, "dir"))

			var out bytes.Buffer
			if format == "tar" {
				err = plan.WriteTar(&out)
			} else {
				err = plan.WriteZip(&out)
			}
			if strings.Contains(out.String(), "SECRET") {
				t.Errorf("the package contains files from outside of the root (write error: %v)", err)
			}
			if err == nil {
				t.Error("writing a package whose files were swapped should fail")
			}
		})
	}
}

// A file that is only rewritten in place is still packaged.
func TestWriteAcceptsRewrittenFiles(t *testing.T) {
	tr := fixture(t)
	plan, err := Collect(tr, "/", []string{"/a.txt"}, DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(tr.Root(), "a.txt"), []byte("HELLO"), 0o644) // same size, same file
	var out bytes.Buffer
	if err := plan.WriteTar(&out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "HELLO") {
		t.Error("a file rewritten in place was not packaged")
	}
}

func TestRateWriterSetsDeadlineBeforeWrite(t *testing.T) {
	now := time.Unix(0, 0)
	want := now.Add(11 * time.Second)
	w := &RateWriter{
		W: io.Discard, MaxDuration: time.Minute, MinRate: 100, Grace: 10 * time.Second,
		now: func() time.Time { return now },
		SetWriteDeadline: func(deadline time.Time) error {
			if !deadline.Equal(want) {
				t.Errorf("deadline = %s, want %s", deadline, want)
			}
			return io.ErrClosedPipe
		},
	}
	if n, err := w.Write(make([]byte, 100)); n != 0 || !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("failed deadline returned %d, %v", n, err)
	}
}

// A link to a folder or file that the package also holds under its own
// name must not take that name: the real entries come first, whatever
// the order of the names.
func TestCollectPrefersRealNamesOverLinks(t *testing.T) {
	tr := fixture(t)
	root := tr.Root()
	os.Symlink("dir/sub", filepath.Join(root, "0sub"))
	os.Symlink("a.txt", filepath.Join(root, "0a.txt"))
	p, err := Collect(tr, "/", nil, DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	got := names(p)
	if !strings.Contains(got, "dir/sub/c.txt") || strings.Contains(got, "0sub") {
		t.Errorf("entries = %s, want dir/sub/c.txt and no 0sub", got)
	}
	tr.SetFollowSymlinks(true)
	p, err = Collect(tr, "/", []string{"/0a.txt", "/0sub/", "/a.txt", "/dir/"}, DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	got = names(p)
	if !strings.Contains(got, "a.txt") || strings.Contains(got, "0a.txt") ||
		!strings.Contains(got, "dir/sub/c.txt") || strings.Contains(got, "0sub") {
		t.Errorf("entries = %s, want a.txt and dir/sub/ under their own names", got)
	}
	// a link selected on its own is still packaged under its name
	p, err = Collect(tr, "/", []string{"/0sub/"}, DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	if got := names(p); got != "0sub/,0sub/c.txt" {
		t.Errorf("entries = %s", got)
	}
}
