package tree

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vndroid/vitrine/internal/config"
	"github.com/vndroid/vitrine/web"
)

// fixture builds:
//
//	outside/secret.txt, outside/dir/x.txt
//	root/a.txt, root/.secret, root/my file#1.txt
//	root/_vitrine.headers.md
//	root/sub/b.jpg, root/sub/_vitrine.footer.html, root/sub/.hidden/c.txt
//	root/site/index.html
//	root/cache/t.jpg                  (excluded)
//	root/link-out -> ../outside/dir   (folder outside the root)
//	root/file-out -> ../outside/secret.txt
//	root/link-hidden -> .secret       (visible name, hidden target)
//	root/link-in -> sub               (folder inside the root)
//	root/.hl -> sub                   (hidden name)
//	root/link-cache -> cache          (excluded target)
func fixture(t *testing.T) (*Tree, string) {
	t.Helper()
	base := t.TempDir()
	base, _ = filepath.EvalSymlinks(base)
	root := filepath.Join(base, "root")
	files := map[string]string{
		"outside/secret.txt":            "secret",
		"outside/dir/x.txt":             "x",
		"outside/dir/.dot":              "d",
		"outside/dir/sub2/y.txt":        "y",
		"root/a.txt":                    "aaa",
		"root/.secret":                  "s",
		"root/my file#1.txt":            "1",
		"root/_vitrine.headers.md":      "# header",
		"root/sub/b.jpg":                "b",
		"root/sub/_vitrine.footer.html": "<p>footer</p>",
		"root/sub/.hidden/c.txt":        "c",
		"root/site/index.html":          "<html>",
		"root/cache/t.jpg":              "t",
	}
	for name, content := range files {
		p := filepath.Join(base, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	links := map[string]string{
		"root/link-out":    "../outside/dir",
		"root/file-out":    "../outside/secret.txt",
		"root/link-hidden": ".secret",
		"root/link-in":     "sub",
		"root/.hl":         "sub",   // hidden name, visible target
		"root/link-cache":  "cache", // excluded target
	}
	for name, target := range links {
		if err := os.Symlink(target, filepath.Join(base, name)); err != nil {
			t.Fatal(err)
		}
	}
	cfg, err := config.Load("", web.Conf())
	if err != nil {
		t.Fatal(err)
	}
	tr, err := New(root, cfg, filepath.Join(root, "cache"))
	if err != nil {
		t.Fatal(err)
	}
	return tr, root
}

func TestToPathRejectsTraversal(t *testing.T) {
	tr, root := fixture(t)
	for _, href := range []string{
		"/../outside/secret.txt", "/%2e%2e/outside", "/sub/./b.jpg", "/a%2Fb",
		"/a%5Cb", "relative", "/a%00", "/%zz",
	} {
		if p, err := tr.ToPath(href); err == nil {
			t.Errorf("ToPath(%q) = %q, want error", href, p)
		}
	}
	if p, err := tr.ToPath("/my%20file%231.txt"); err != nil || p != filepath.Join(root, "my file#1.txt") {
		t.Errorf("ToPath = %q, %v", p, err)
	}
	if p, _ := tr.ToPath("//sub//"); p != filepath.Join(root, "sub") {
		t.Errorf("ToPath(//sub//) = %q", p)
	}
}

func TestToHref(t *testing.T) {
	tr, root := fixture(t)
	tests := map[string]string{
		root:                                  "/",
		filepath.Join(root, "my file#1.txt"):  "/my%20file%231.txt",
		filepath.Join(root, "sub", "ä+(x)!~"): "/sub/%C3%A4%2B%28x%29%21~",
	}
	for p, want := range tests {
		if got, ok := tr.ToHref(p, false); !ok || got != want {
			t.Errorf("ToHref(%q) = %q, want %q", p, got, want)
		}
	}
	if got, _ := tr.ToHref(filepath.Join(root, "sub"), true); got != "/sub/" {
		t.Errorf("folder href = %q", got)
	}
	if _, ok := tr.ToHref("/etc", false); ok {
		t.Error("paths outside the root have no href")
	}
}

func TestManagedFolders(t *testing.T) {
	tr, _ := fixture(t)
	tests := map[string]bool{
		"/":             true,
		"/sub/":         true,
		"/link-in/":     true,  // link to a folder inside the root
		"/sub/.hidden/": false, // hidden
		"/site/":        false, // contains index.html
		"/link-out/":    false, // resolves outside the root
		"/cache/":       false, // excluded
		"/missing/":     false,
		"/a.txt":        false, // no folder
	}
	for href, want := range tests {
		if got := tr.IsManagedHref(href); got != want {
			t.Errorf("IsManagedHref(%q) = %v, want %v", href, got, want)
		}
	}
}

func TestResolveManagedFile(t *testing.T) {
	tr, root := fixture(t)
	tests := map[string]bool{
		"a.txt":             true,
		"sub/b.jpg":         true,
		"link-in/b.jpg":     true,
		".secret":           false, // hidden
		"sub/.hidden/c.txt": false, // hidden ancestor
		"file-out":          false, // outside the root
		"link-out/x.txt":    false, // outside the root
		"link-hidden":       false, // target is hidden
		"cache/t.jpg":       false, // excluded
		"site/index.html":   false, // unmanaged folder
		"sub":               false, // no file
	}
	for rel, want := range tests {
		_, got := tr.ResolveManagedFile(filepath.Join(root, rel))
		if got != want {
			t.Errorf("ResolveManagedFile(%q) = %v, want %v", rel, got, want)
		}
	}
}

func TestOpenManagedFile(t *testing.T) {
	tr, root := fixture(t)
	f, ok := tr.OpenManagedFile(filepath.Join(root, "a.txt"))
	if !ok {
		t.Fatal("a.txt not opened")
	}
	if b, _ := io.ReadAll(f); string(b) != "aaa" {
		t.Errorf("a.txt = %q", b)
	}
	f.Close()
	for _, name := range []string{".secret", "sub/.hidden/c.txt", "file-out", "missing.txt"} {
		if f, ok := tr.OpenManagedFile(filepath.Join(root, name)); ok {
			f.Close()
			t.Errorf("%s opened", name)
		}
	}
	if f, ok := tr.OpenUnmanagedIndex(filepath.Join(root, "site")); !ok {
		t.Error("index.html not opened")
	} else {
		f.Close()
	}
}

// The file has to be the one that was checked: a file swapped in after the
// checks (or reached through a link leaving the root) is refused.
func TestOpenCheckedRejectsSwappedFile(t *testing.T) {
	tr, root := fixture(t)
	a := filepath.Join(root, "a.txt")
	checked, err := os.Stat(filepath.Join(root, "my file#1.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if f, ok := tr.OpenChecked(a, checked); ok {
		f.Close()
		t.Error("a different file was opened")
	}
	// a folder link inside the path leads out of the root
	outside := filepath.Join(filepath.Dir(root), "outside", "dir", "x.txt")
	secret, _ := os.Stat(outside)
	if f, ok := tr.OpenChecked(filepath.Join(root, "link-out", "x.txt"), secret); ok {
		f.Close()
		t.Error("a file behind a link leaving the root was opened")
	}
}

func TestUnmanagedIndex(t *testing.T) {
	tr, root := fixture(t)
	if p, ok := tr.ResolveUnmanagedIndex(filepath.Join(root, "site")); !ok || filepath.Base(p) != "index.html" {
		t.Errorf("ResolveUnmanagedIndex(site) = %q, %v", p, ok)
	}
	if _, ok := tr.ResolveUnmanagedIndex(filepath.Join(root, "sub")); ok {
		t.Error("sub has no index")
	}
}

func TestUnmanagedIndexLinkToHiddenEntry(t *testing.T) {
	tr, root := fixture(t)
	dir := filepath.Join(root, "site")
	os.WriteFile(filepath.Join(dir, ".env"), []byte("secret"), 0o644)
	os.Remove(filepath.Join(dir, "index.html"))
	os.Symlink(".env", filepath.Join(dir, "index.html"))
	if p, ok := tr.ResolveUnmanagedIndex(dir); ok {
		t.Errorf("ResolveUnmanagedIndex served the hidden %q", p)
	}
	if items := tr.Items("/"+filepath.Base(dir)+"/", 1); len(items) != 0 {
		t.Error("the items tell about a folder whose index is hidden")
	}
	if f, ok := tr.OpenUnmanagedIndex(dir); ok {
		f.Close()
		t.Error("OpenUnmanagedIndex opened the hidden target")
	}
}

// An entry hidden by its full href stays hidden when its folder is listed
// through a link (an alias inside the root).
func TestReadDirThroughAlias(t *testing.T) {
	base := t.TempDir()
	base, _ = filepath.EvalSymlinks(base)
	root := filepath.Join(base, "root")
	os.MkdirAll(filepath.Join(root, "a"), 0o755)
	os.WriteFile(filepath.Join(root, "a", "secret.txt"), []byte("0123456789"), 0o644)
	os.WriteFile(filepath.Join(root, "a", "ok.txt"), []byte("x"), 0o644)
	os.Symlink("a", filepath.Join(root, "b"))
	os.Symlink(".", filepath.Join(root, "top"))
	os.Mkdir(filepath.Join(root, ReservedName), 0o755)
	conf := filepath.Join(base, "conf")
	os.MkdirAll(conf, 0o755)
	os.WriteFile(filepath.Join(conf, "options.json"), []byte(`{"view": {"hidden": ["^\\.", "^/a/secret\\.txt$"]}}`), 0o644)
	cfg, err := config.Load(conf, web.Conf())
	if err != nil {
		t.Fatal(err)
	}
	tr, err := New(root, cfg)
	if err != nil {
		t.Fatal(err)
	}
	for dir, want := range map[string]string{"a": "ok.txt", "b": "ok.txt"} {
		if got := strings.Join(tr.ReadDir(filepath.Join(root, dir)), ","); got != want {
			t.Errorf("ReadDir(%s) = %q, want %q", dir, got, want)
		}
	}
	// the reserved entry of the root stays hidden under an alias of the root
	for _, name := range tr.ReadDir(filepath.Join(root, "top")) {
		if name == ReservedName {
			t.Error("the reserved entry is listed through an alias of the root")
		}
	}
	for _, it := range tr.Items("/b/", 1) {
		if strings.Contains(it.Href, "secret") {
			t.Errorf("Items(/b/) lists %s", it.Href)
		}
	}
}

func TestReadDir(t *testing.T) {
	tr, root := fixture(t)
	got := strings.Join(tr.ReadDir(root), ",")
	// links leaving the root (file-out, link-out) and the excluded cache
	// folder (and the link to it) are not listed
	want := "a.txt,link-hidden,link-in,my file#1.txt,site,sub"
	if got != want {
		t.Errorf("ReadDir = %s\nwant      %s", got, want)
	}
}

func TestItems(t *testing.T) {
	tr, _ := fixture(t)
	items := tr.Items("/sub/", 1)
	byHref := map[string]*Item{}
	for _, it := range items {
		byHref[it.Href] = it
	}
	for _, href := range []string{"/", "/sub/", "/sub/b.jpg", "/a.txt", "/site/"} {
		if byHref[href] == nil {
			t.Errorf("missing item %s", href)
		}
	}
	if byHref["/sub/.hidden/"] != nil {
		t.Error("hidden folder listed")
	}
	if !byHref["/"].Fetched || !byHref["/sub/"].Fetched || byHref["/site/"].Fetched {
		t.Error("fetched flags wrong")
	}
	if byHref["/site/"].Managed || !byHref["/sub/"].Managed {
		t.Error("managed flags wrong")
	}
	if !items[0].IsFolder {
		t.Error("folders must come first")
	}

	b, _ := json.Marshal(byHref["/a.txt"])
	var file map[string]any
	json.Unmarshal(b, &file)
	if file["size"] != float64(3) || file["time"].(float64) <= 0 || file["managed"] != nil {
		t.Errorf("file json = %s", b)
	}
	b, _ = json.Marshal(byHref["/site/"])
	if !strings.Contains(string(b), `"managed":false`) || !strings.Contains(string(b), `"fetched":false`) {
		t.Errorf("folder json = %s", b)
	}

	if items := tr.Items("/sub/.hidden/", 1); len(items) != 0 {
		t.Error("items of a hidden folder must be empty")
	}
	// the page opens the address of a folder with a page of its own
	if items := tr.Items("/site/", 1); len(items) != 1 || items[0].Href != "/site/" || items[0].Managed || items[0].Fetched {
		t.Errorf("items of a folder with an index file = %v", items)
	}
	deep := tr.Items("/", 2)
	found := false
	for _, it := range deep {
		found = found || it.Href == "/sub/b.jpg"
	}
	if !found {
		t.Error("what=2 must include the content of subfolders")
	}
}

func TestFolderSize(t *testing.T) {
	tr, _ := fixture(t)
	for _, it := range tr.Items("/", 1) {
		if it.Href == "/sub/" {
			// b.jpg (1) + _vitrine.footer.html (13) + .hidden/c.txt (1)
			if it.Size == nil || *it.Size != 15 {
				t.Errorf("sub size = %v", it.Size)
			}
			return
		}
	}
	t.Error("sub not listed")
}

func itemsOf(items []*Item, _ bool, _ error) []*Item { return items }

func TestSearch(t *testing.T) {
	tr, _ := fixture(t)
	hrefs := func(items []*Item) string {
		var s []string
		for _, it := range items {
			s = append(s, it.Href)
		}
		return strings.Join(s, ",")
	}
	if got := hrefs(itemsOf(tr.Search("/", `\.TXT$`, true))); got != "/a.txt,/my%20file%231.txt" {
		t.Errorf("search txt = %s", got)
	}
	if got := hrefs(itemsOf(tr.Search("/", `b\.jpg`, false))); got != "/sub/b.jpg" { // link-in resolves to sub, walked once
		t.Errorf("search jpg = %s", got)
	}
	if got, _, err := tr.Search("/", `(a)\1`, false); len(got) != 0 || !errors.Is(err, ErrPattern) {
		t.Errorf("unsupported pattern: %v, %v", got, err)
	}
	if got, _, _ := tr.Search("/sub/.hidden/", `c`, false); len(got) != 0 {
		t.Error("search in hidden folder")
	}
}

func TestSearchContinuesAfterDeepBranch(t *testing.T) {
	tr, root := fixture(t)
	deep := filepath.Join(root, "000-deep")
	for range maxSearchDepth {
		deep = filepath.Join(deep, "nested")
	}
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{deep, root} {
		if err := os.WriteFile(filepath.Join(dir, "zzz-target.txt"), []byte("target"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	items, complete, _ := tr.Search("/", `^zzz-target\.txt$`, false)
	if len(items) != 1 || items[0].Href != "/zzz-target.txt" {
		t.Fatalf("search = %v, want only the shallow sibling", items)
	}
	if complete {
		t.Error("a folder that is too deep was left out, but the search says it is complete")
	}
}

func TestSearchSaysWhenItStopped(t *testing.T) {
	tr, root := fixture(t)
	dir := filepath.Join(root, "many")
	if err := os.MkdirAll(filepath.Join(dir, "sub", "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"1.txt", "2.txt", "sub/3.txt", "sub/sub/4.txt"} { // 6 entries
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		name     string
		limits   searchLimits
		found    int
		complete bool
	}{
		{"no limit in the way", searchLimits{100, 10, time.Minute}, 4, true},
		{"as many entries as allowed", searchLimits{6, 10, time.Minute}, 4, true},
		{"one entry too many", searchLimits{5, 10, time.Minute}, 3, false},
		{"stopped in the first folder", searchLimits{1, 10, time.Minute}, 1, false},
		{"as deep as allowed", searchLimits{100, 2, time.Minute}, 4, true},
		{"too deep", searchLimits{100, 1, time.Minute}, 3, false},
		{"no time", searchLimits{100, 10, -1}, 0, false},
	} {
		items, complete, _ := tr.search("/many/", `\.txt$`, false, c.limits)
		if len(items) != c.found || complete != c.complete {
			t.Errorf("%s: %d found, complete %v, want %d, %v", c.name, len(items), complete, c.found, c.complete)
		}
	}
	// folders that are not searched on purpose are no reason for the note
	if _, complete, err := tr.Search("/many/", "", false); !complete || err != nil {
		t.Errorf("empty pattern: %v, %v", complete, err)
	}
	if _, complete, _ := tr.Search("/sub/.hidden/", "c", false); !complete {
		t.Error("a hidden folder does not look like a missing one")
	}
}

// The pattern that the page makes for a name of 255 bytes is not too long, and
// one that can't be searched for is no search without results.
func TestSearchPatternLimits(t *testing.T) {
	tr, root := fixture(t)
	name := strings.Repeat(".-", 125) + "x.txt"
	if err := os.WriteFile(filepath.Join(root, "sub", name), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	chars := strings.Split(name, "")
	for i, c := range chars {
		chars[i] = `\` + c
		if c >= "a" {
			chars[i] = c
		}
	}
	if got := itemsOf(tr.Search("/", strings.Join(chars, ".*?"), true)); len(got) != 0 {
		t.Error("the name starts with a dot and is hidden")
	}
	if err := os.Rename(filepath.Join(root, "sub", name), filepath.Join(root, "sub", "_"+name[1:])); err != nil {
		t.Fatal(err)
	}
	chars[0] = "_"
	if got := itemsOf(tr.Search("/", strings.Join(chars, ".*?"), true)); len(got) != 1 {
		t.Errorf("%d found for the longest name", len(got))
	}
	for _, expr := range []string{"(", "a{2,1}", strings.Repeat("a", maxPatternLength+1)} {
		// the answer must not tell a hidden folder from a missing one
		for _, href := range []string{"/", "/sub/.hidden/", "/missing/"} {
			if items, _, err := tr.Search(href, expr, false); len(items) != 0 || !errors.Is(err, ErrPattern) {
				t.Errorf("Search(%s, %d characters) = %v, %v, want ErrPattern", href, len(expr), items, err)
			}
		}
	}
	if _, _, err := tr.Search("/", strings.Repeat("a", maxPatternLength), false); err != nil {
		t.Error(err)
	}
}

func TestNormalizeBase(t *testing.T) {
	for in, want := range map[string]string{
		"": "", "/": "", "files": "/files", "/files/": "/files", "//a//b/": "/a/b", "/my files": "/my%20files",
	} {
		if got, err := NormalizeBase(in); err != nil || got != want {
			t.Errorf("NormalizeBase(%q) = %q, %v, want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"/..", "/a/./b", "/a?b", "/a#b", "/a\\b"} {
		if _, err := NormalizeBase(in); err == nil {
			t.Errorf("NormalizeBase(%q) should fail", in)
		}
	}
}

func TestBaseHrefs(t *testing.T) {
	tr, root := fixture(t)
	tr.SetBase("/files")
	if h, _ := tr.ToHref(filepath.Join(root, "sub"), true); h != "/files/sub/" {
		t.Errorf("ToHref = %s", h)
	}
	if h, _ := tr.ToHref(root, true); h != "/files/" {
		t.Errorf("root href = %s", h)
	}
	if p, err := tr.ToPath("/files/sub/b.jpg"); err != nil || p != filepath.Join(root, "sub", "b.jpg") {
		t.Errorf("ToPath = %s %v", p, err)
	}
	if p, err := tr.ToPath("/files"); err != nil || p != root {
		t.Errorf("ToPath(base) = %s %v", p, err)
	}
	for _, href := range []string{"/sub/b.jpg", "/filesX/sub", "/"} {
		if _, err := tr.ToPath(href); err == nil {
			t.Errorf("ToPath(%s) outside the base must fail", href)
		}
	}
	if !tr.IsManagedHref("/files/sub/") || tr.IsManagedHref("/sub/") {
		t.Error("managed hrefs must include the base")
	}
}

func TestHiddenLinkName(t *testing.T) {
	tr, root := fixture(t)
	if tr.IsManagedHref("/.hl/") {
		t.Error("a link with a hidden name must not be served")
	}
	if _, ok := tr.ResolveManagedFile(filepath.Join(root, ".hl", "b.jpg")); ok {
		t.Error("files below a hidden link must not be served")
	}
}

func TestFollowSymlinks(t *testing.T) {
	tr, root := fixture(t)
	tr.SetFollowSymlinks(true)

	for href, want := range map[string]bool{
		"/link-out/":      true,
		"/link-out/sub2/": true,
		"/.hl/":           false, // hidden name
		"/link-cache/":    false, // excluded target
	} {
		if got := tr.IsManagedHref(href); got != want {
			t.Errorf("IsManagedHref(%s) = %v, want %v", href, got, want)
		}
	}
	for rel, want := range map[string]bool{
		"file-out":         true,
		"link-out/x.txt":   true,
		"link-out/.dot":    false, // hidden in the target
		"link-hidden":      false, // target inside the root is hidden
		"link-cache/t.jpg": false, // excluded
		".hl/b.jpg":        false,
	} {
		if _, got := tr.ResolveManagedFile(filepath.Join(root, rel)); got != want {
			t.Errorf("ResolveManagedFile(%s) = %v, want %v", rel, got, want)
		}
	}
	if got := strings.Join(tr.ReadDir(root), ","); got != "a.txt,file-out,link-hidden,link-in,link-out,my file#1.txt,site,sub" {
		t.Errorf("ReadDir = %s", got)
	}
	if got := strings.Join(tr.ReadDir(filepath.Join(root, "link-out")), ","); got != "sub2,x.txt" {
		t.Errorf("ReadDir(link-out) = %s", got)
	}

	var hrefs []string
	for _, it := range tr.Items("/link-out/", 1) {
		hrefs = append(hrefs, it.Href)
	}
	if !strings.Contains(strings.Join(hrefs, ","), "/link-out/x.txt") {
		t.Errorf("items = %v", hrefs)
	}
	var names []string
	for _, it := range itemsOf(tr.Search("/", `^[xy]\.txt$`, false)) {
		names = append(names, it.Href)
	}
	if strings.Join(names, ",") != "/link-out/sub2/y.txt,/link-out/x.txt" {
		t.Errorf("search = %v", names)
	}
}

func TestLinkedFolderSize(t *testing.T) {
	tr, _ := fixture(t)
	for _, it := range tr.Items("/", 1) {
		if it.Href == "/link-in/" && (it.Size == nil || *it.Size != 15) {
			t.Errorf("size of a linked folder = %v, want 15", it.Size)
		}
	}
}

// An entry named "-" in the root is reserved for the URL "/-/": it is
// hidden and can't be served, whatever the hidden patterns say.
func TestReservedName(t *testing.T) {
	tr, root := fixture(t)
	os.MkdirAll(filepath.Join(root, "-", "in"), 0o755)
	os.WriteFile(filepath.Join(root, "-", "x.txt"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(root, "sub", "-"), []byte("in a folder"), 0o644)
	os.Symlink("-", filepath.Join(root, "alias"))

	for _, name := range tr.ReadDir(root) {
		if name == "-" {
			t.Error("- is listed in the root")
		}
	}
	found := false
	for _, name := range tr.ReadDir(filepath.Join(root, "sub")) {
		found = found || name == "-"
	}
	if !found {
		t.Error("- in a subfolder should be listed")
	}
	if _, ok := tr.ResolveManagedPath(filepath.Join(root, "-")); ok {
		t.Error("folder - resolves")
	}
	if _, ok := tr.ResolveManagedPath(filepath.Join(root, "-", "in")); ok {
		t.Error("folder -/in resolves")
	}
	if _, ok := tr.ResolveManagedFile(filepath.Join(root, "-", "x.txt")); ok {
		t.Error("file -/x.txt resolves")
	}
	if _, ok := tr.ResolveManagedPath(filepath.Join(root, "alias")); ok {
		t.Error("a link to - resolves")
	}
	if f, ok := tr.OpenManagedFile(filepath.Join(root, "-", "x.txt")); ok {
		f.Close()
		t.Error("file -/x.txt opens")
	}
	if _, ok := tr.ResolveManagedFile(filepath.Join(root, "sub", "-")); !ok {
		t.Error("file sub/- should be served")
	}
	for _, it := range itemsOf(tr.Search("/", "^-$", false)) {
		if it.Href == "/-/" || it.Href == "/-" {
			t.Errorf("search found %s", it.Href)
		}
	}
	for _, it := range tr.Items("/", 1) {
		if it.Href == "/-/" {
			t.Error("items lists /-/")
		}
	}
}

// A visible link to a hidden target must not show the metadata of the
// target in the listing.
func TestLinkToHiddenShowsOwnMetadata(t *testing.T) {
	tr, root := fixture(t)
	for name, target := range map[string]string{
		"link-to-hidden-file": "sub/.hidden/c.txt",
		"link-to-hidden-dir":  "sub/.hidden",
	} {
		if err := os.Symlink(target, filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	old := time.Date(2001, 2, 3, 4, 5, 6, 0, time.UTC)
	os.Chtimes(filepath.Join(root, "sub/.hidden/c.txt"), old, old)
	for _, it := range tr.Items("/", 1) {
		switch it.Href {
		case "/link-to-hidden-file", "/link-to-hidden-dir", "/link-to-hidden-dir/":
			if it.ModTime.Equal(old) || it.IsFolder || it.Managed {
				t.Errorf("%s shows the target: folder=%v time=%v", it.Href, it.IsFolder, it.ModTime)
			}
		case "/link-in/":
			if !it.IsFolder {
				t.Error("a link to a visible folder must stay a folder")
			}
		}
	}
}
