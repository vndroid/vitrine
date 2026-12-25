package tree

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vndroid/vitrine/internal/config"
	"github.com/vndroid/vitrine/web"
)

// subTree returns a tree with the folders and files in names (folders end
// with a slash), its root, and a function that writes the options.
func subTree(t *testing.T, options string, names ...string) (*Tree, string, func(string)) {
	t.Helper()
	base, _ := filepath.EvalSymlinks(t.TempDir())
	root, conf := filepath.Join(base, "root"), filepath.Join(base, "conf")
	os.MkdirAll(conf, 0o755)
	for _, name := range names {
		p := filepath.Join(root, name)
		if strings.HasSuffix(name, "/") {
			os.MkdirAll(p, 0o755)
			continue
		}
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write := func(s string) {
		if err := os.WriteFile(filepath.Join(conf, "options.json"), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(options)
	cfg, err := config.Load(conf, web.Conf())
	if err != nil {
		t.Fatal(err)
	}
	tr, err := New(root, cfg, filepath.Join(root, "excluded", "cache"))
	if err != nil {
		t.Fatal(err)
	}
	return tr, root, write
}

// subs returns what the items of a folder say about subfolders.
func subs(tr *Tree, href string) map[string]string {
	res := map[string]string{}
	for _, it := range tr.Items(href, 1) {
		b, _ := json.Marshal(it)
		var obj map[string]any
		json.Unmarshal(b, &obj)
		if sub, ok := obj["sub"]; ok {
			res[it.Href] = fmt.Sprint(sub)
		}
	}
	return res
}

func age(t *testing.T, path string) {
	t.Helper()
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
}

func link(t *testing.T, target, path string) {
	t.Helper()
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
}

func TestSubfolders(t *testing.T) {
	tr, root, _ := subTree(t, `{"view": {"hidden": ["^\\.", "^/path/x/$", "^/path/x$"]}}`,
		"yes/a/", "files/a.txt", "empty/", "dot/.git/", "path/x/", "excluded/cache/",
		"page/index.html", "page/a/", "haspage/page/index.html", "links/a.txt",
		"out/a.txt", "tohidden/a.txt", "tofile/a.txt", ".hidden/a/")
	outside := filepath.Join(filepath.Dir(root), "outside")
	os.MkdirAll(filepath.Join(outside, "a"), 0o755)
	link(t, "../yes", filepath.Join(root, "links", "l"))
	link(t, outside, filepath.Join(root, "out", "l"))
	link(t, "../.hidden", filepath.Join(root, "tohidden", "l"))
	link(t, "a.txt", filepath.Join(root, "tofile", "l"))
	link(t, "gone", filepath.Join(root, "tofile", "broken"))
	link(t, "path", filepath.Join(root, "alias"))

	want := map[string]string{
		"/yes/": "true", "/files/": "false", "/empty/": "false",
		// what is not listed must not show
		"/dot/": "false", "/path/": "false", "/alias/": "false", "/excluded/": "false",
		"/out/": "false", "/tohidden/": "false",
		"/haspage/": "true", "/links/": "true", "/tofile/": "false",
	}
	// the second time from the cache
	for range 2 {
		got := subs(tr, "/")
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Fatalf("subfolders = %v\nwant         %v", got, want)
		}
		for href := range want {
			age(t, filepath.Join(root, href))
		}
	}

	// the answer is the one of the listing
	for href, sub := range want {
		has := false
		for _, it := range tr.Items(href, 1) {
			has = has || it.IsFolder && strings.HasPrefix(it.Href, href) && it.Href != href
		}
		if fmt.Sprint(has) != sub {
			t.Errorf("%s: subfolders %s, listed %v", href, sub, has)
		}
	}
}

func TestSubfoldersReservedName(t *testing.T) {
	tr, root, _ := subTree(t, `{}`, "a/b.txt", ReservedName+"/")
	link(t, "..", filepath.Join(root, "a", "top"))
	os.Remove(filepath.Join(root, "a", "b.txt"))
	if got := subs(tr, "/"); got["/a/"] != "true" || len(got) != 1 {
		t.Errorf("subfolders = %v", got)
	}
}

func TestSubfoldersLimit(t *testing.T) {
	var names []string
	for i := range maxSubfolderEntries {
		names = append(names, fmt.Sprintf("large/%04d", i), fmt.Sprintf("full/%04d", i))
	}
	tr, root, _ := subTree(t, `{}`, append(names[:len(names)-1], "many/a.txt")...)
	if err := os.WriteFile(filepath.Join(root, "large", "more"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for i := range maxSubfolderLinks + 1 {
		link(t, "a.txt", filepath.Join(root, "many", fmt.Sprint(i)))
	}
	// large and many are not known, full is just below the limit
	if got := subs(tr, "/"); fmt.Sprint(got) != fmt.Sprint(map[string]string{"/full/": "false"}) {
		t.Errorf("subfolders = %v", got)
	}
}

func TestSubfoldersCache(t *testing.T) {
	tr, root, write := subTree(t, `{}`, "a/f.txt", "new/f.txt", "l/f.txt", "target/x/")
	link(t, "../target", filepath.Join(root, "l", "t"))
	for _, name := range []string{"a", "l", "target"} {
		age(t, filepath.Join(root, name))
	}
	subs(tr, "/")
	cached := func(name string) bool {
		_, ok := tr.subfolders.folders[filepath.Join(root, name)]
		return ok
	}
	if !cached("a") || !cached("target") {
		t.Error("the answer for an old folder is not remembered")
	}
	if cached("new") || cached("l") {
		t.Error("an answer that can change with the same time is remembered")
	}

	// a new entry changes the time of the folder
	os.Mkdir(filepath.Join(root, "a", "sub"), 0o755)
	if got := subs(tr, "/")["/a/"]; got != "true" {
		t.Errorf("new folder: %s", got)
	}

	// another folder with the same name and time
	os.Rename(filepath.Join(root, "target"), filepath.Join(root, "old"))
	os.Mkdir(filepath.Join(root, "target"), 0o755)
	age(t, filepath.Join(root, "target"))
	if got := subs(tr, "/")["/target/"]; got != "false" {
		t.Errorf("replaced folder: %s", got)
	}

	// new rules for hidden entries
	age(t, filepath.Join(root, "a"))
	subs(tr, "/")
	write(`{"view": {"hidden": ["^sub$"]}}`)
	if err := tr.cfg.Reload(); err != nil {
		t.Fatal(err)
	}
	if got := subs(tr, "/")["/a/"]; got != "false" {
		t.Errorf("hidden after a reload: %s", got)
	}

	// not needed without the tree
	write(`{"tree": {"enabled": false}}`)
	if err := tr.cfg.Reload(); err != nil {
		t.Fatal(err)
	}
	if got := subs(tr, "/"); len(got) != 0 {
		t.Errorf("tree disabled: %v", got)
	}
}

func TestSubfoldersPermissions(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can read everything")
	}
	tr, root, _ := subTree(t, `{"view": {"hideIf403": true}}`, "a/x/")
	x := filepath.Join(root, "a", "x")
	age(t, filepath.Join(root, "a"))
	// a change of the permissions keeps the time of the folder
	for _, step := range []struct {
		mode os.FileMode
		want string
	}{{0o755, "true"}, {0, "false"}, {0o755, "true"}} {
		if err := os.Chmod(x, step.mode); err != nil {
			t.Fatal(err)
		}
		for range 2 {
			if got := subs(tr, "/")["/a/"]; got != step.want {
				t.Errorf("mode %o: %s, want %s", step.mode, got, step.want)
			}
		}
	}
}

func TestSubfolderCacheIsBounded(t *testing.T) {
	var c subfolderCache
	fi, _ := os.Stat(t.TempDir())
	for i := range maxSubfolderCache + 5 {
		c.put(1, fmt.Sprint(i), subfolderEntry{info: fi})
	}
	if len(c.folders) != 5 {
		t.Errorf("%d folders", len(c.folders))
	}
}
