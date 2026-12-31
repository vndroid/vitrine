package config

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/vndroid/vitrine/web"
)

func loadDefaults(t *testing.T) *Config {
	t.Helper()
	c, err := Load("", web.Conf())
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestLoadEmbeddedDefaults(t *testing.T) {
	c := loadDefaults(t)

	if c.Passhash() != "" {
		t.Errorf("default passhash = %q, want empty", c.Passhash())
	}
	if _, ok := c.Options()["passhash"]; ok {
		t.Error("passhash must not be sent to the client")
	}
	if !c.Bool("download.enabled", false) || c.Bool("search.enabled", true) {
		t.Error("unexpected download/search defaults")
	}
	if got := c.Int("download.minRate", 0); got != 32768 {
		t.Errorf("download.minRate = %d", got)
	}
	if got, ok := c.PositiveInt("thumbnails.size"); !ok || got != 240 {
		t.Errorf("thumbnails.size = %d, %v", got, ok)
	}
	if _, ok := c.PositiveInt("preview-img.size"); ok {
		t.Error("preview-img.size is false by default")
	}
	if got := c.String("view.theme", ""); got != "comity" {
		t.Errorf("view.theme = %q", got)
	}
	if len(c.Langs()) < 30 || c.Langs()["zh-cn"] == "" {
		t.Errorf("langs = %v", c.Langs())
	}
	if tr, ok := c.L10n("de"); !ok || tr["isoCode"] != "de" {
		t.Error("l10n de missing isoCode")
	}
}

func TestHidden(t *testing.T) {
	c := loadDefaults(t)
	for _, name := range []string{".", "..", ".git", "_vitrine.header.md"} {
		if !c.IsHidden(name) {
			t.Errorf("%q should be hidden", name)
		}
	}
	for _, name := range []string{"a.txt", "x_vitrine", "movies"} {
		if c.IsHidden(name) {
			t.Errorf("%q should not be hidden", name)
		}
	}
}

func TestFileType(t *testing.T) {
	c := loadDefaults(t)
	tests := map[string]string{
		"a.jpg":      "img-jpg",
		"B.JPEG":     "img-jpg",
		"movie.mp4":  "vid-mp4",
		"doc.pdf":    "x-pdf",
		"Notes.MD":   "txt-md",
		"unknown.xy": "file",

		"compose.yml":        "txt-yaml",
		"Cargo.toml":         "txt-toml",
		"Dockerfile":         "txt-docker",
		"dump.SQL":           "txt-sql",
		"vitrine.iso":        "x-disc",
		"vitrine.iso.sha256": "txt-checksum",
		"SHA256SUMS":         "txt-checksum",
		"backup.tar.gz":      "ar-gz",
		"backup.tar.zst":     "ar",
		"site.html":          "txt-html",
		"libfoo.rlib":        "bin",
		"recording.ts":       "vid-ts",
		"index.d.ts":         "txt-ts",
		"CMakeLists.txt":     "txt-cmake",
		"Jenkinsfile":        "txt-groovy",
		"main.m":             "txt-objc",
		"api.http":           "txt-http",
		"main.zig":           "txt-zig",
		"events.jsonl":       "txt-json",
		"run.bat":            "txt-script",
		"yarn.lock":          "txt",
		"Main.hs":            "txt",

		// the extension says more than the start of the name
		"README":             "txt-readme",
		"readme.md":          "txt-md",
		"readme.pdf":         "x-pdf",
		"INSTALL":            "txt-install",
		"install.sh":         "txt-script",
		"installer.exe":      "bin-exe",
		"install-1.2.tar.gz": "ar-gz",
		"changelog.gz":       "ar-gz",
		"license.png":        "img-png",
		"contributors.zip":   "ar-zip",
	}
	for name, want := range tests {
		if got := c.FileType(name); got != want {
			t.Errorf("FileType(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestTypesKeepOrder(t *testing.T) {
	conf := fstest.MapFS{
		"options.json": {Data: []byte(`{}`)},
		"types.json":   {Data: []byte("{\n\"z\": [\"*.x\"], // first\n\"a\": [\"*.x\"]\n}")},
		"l10n/en.json": {Data: []byte(`{"lang": "english"}`)},
	}
	c, err := Load("", conf)
	if err != nil {
		t.Fatal(err)
	}
	// the last matching type wins, in file order (not alphabetical)
	if got := c.FileType("f.x"); got != "a" {
		t.Errorf("FileType = %q, want a", got)
	}
	var order []string
	dec := json.NewDecoder(jsonReader(c.Types()))
	dec.Token()
	for dec.More() {
		tok, _ := dec.Token()
		order = append(order, tok.(string))
		var skip any
		dec.Decode(&skip)
	}
	if len(order) != 2 || order[0] != "z" {
		t.Errorf("types order = %v", order)
	}
}

func TestOverrideDir(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "options.json"), []byte(`{
		// comment
		"passhash": " $2y$10$abc ",
		"view": {"hidden": ["^secret"]},
		"download": {"enabled": 1, "maxConcurrent": "8"}
	}`), 0o600)
	os.MkdirAll(filepath.Join(dir, "l10n"), 0o755)
	os.WriteFile(filepath.Join(dir, "l10n", "xx.json"), []byte(`{"lang": "test"}`), 0o600)
	os.WriteFile(filepath.Join(dir, "l10n", "../evil.json"), []byte(`{}`), 0o600)

	c, err := Load(dir, web.Conf())
	if err != nil {
		t.Fatal(err)
	}
	if c.Passhash() != "$2y$10$abc" {
		t.Errorf("passhash = %q", c.Passhash())
	}
	if !c.IsHidden("secret.txt") || c.IsHidden(".git") {
		t.Error("override options must replace the default hidden patterns")
	}
	if !c.Bool("download.enabled", false) || c.Int("download.maxConcurrent", 0) != 8 {
		t.Error("PHP-like truthiness / digit strings not handled")
	}
	if c.Langs()["xx"] != "test" || c.Langs()["de"] == "" {
		t.Error("l10n override must be added to the defaults")
	}
	// types.json not overridden: embedded default
	if c.FileType("a.png") != "img-png" {
		t.Error("types.json should fall back to the default")
	}
}

func jsonReader(b []byte) *bytesReader { return &bytesReader{b: b} }

type bytesReader struct{ b []byte }

func (r *bytesReader) Read(p []byte) (int, error) {
	if len(r.b) == 0 {
		return 0, io.EOF
	}
	n := copy(p, r.b)
	r.b = r.b[n:]
	return n, nil
}

func TestPartialOverrideKeepsDefaults(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "options.json"), []byte(`{"passhash": "x", "search": {"enabled": true}}`), 0o600)
	c, err := Load(dir, web.Conf())
	if err != nil {
		t.Fatal(err)
	}
	if !c.IsHidden(".env") || !c.IsHidden("_vitrine.header.md") {
		t.Error("a partial options.json must keep the default hidden patterns")
	}
	if !c.Bool("search.enabled", false) || c.Int("search.debounceTime", 0) != 300 {
		t.Error("objects must be merged key by key")
	}
	if c.String("view.theme", "") != "comity" {
		t.Error("untouched defaults must stay")
	}
}

func TestReload(t *testing.T) {
	dir := t.TempDir()
	opts := filepath.Join(dir, "options.json")
	os.WriteFile(opts, []byte(`{"search": {"enabled": false}}`), 0o600)
	c, err := Load(dir, web.Conf())
	if err != nil {
		t.Fatal(err)
	}
	c.SetLoginCheck(func(h string) bool { return h != "" })
	if c.Bool("search.enabled", true) || c.Options()["hasCustomPasshash"] != false {
		t.Fatal("initial config")
	}

	os.WriteFile(opts, []byte(`{"search": {"enabled": true}, "passhash": "x", "view": {"hidden": ["^secret"]}}`), 0o600)
	if err := c.Reload(); err != nil {
		t.Fatal(err)
	}
	if !c.Bool("search.enabled", false) || !c.IsHidden("secret.txt") || c.Passhash() != "x" {
		t.Error("reload not applied")
	}
	if c.Options()["hasCustomPasshash"] != true {
		t.Error("login check must be applied on reload")
	}

	os.WriteFile(opts, []byte(`{"search": {`), 0o600)
	if err := c.Reload(); err == nil {
		t.Error("broken options.json must fail")
	}
	if !c.Bool("search.enabled", false) {
		t.Error("a failed reload must keep the current config")
	}
}

func TestWatch(t *testing.T) {
	dir := t.TempDir()
	opts := filepath.Join(dir, "options.json")
	os.WriteFile(opts, []byte(`{"title": {"enabled": false}}`), 0o600)
	c, _ := Load(dir, web.Conf())
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go c.Watch(ctx, 10*time.Millisecond, slog.New(slog.NewTextHandler(io.Discard, nil)), nil)

	time.Sleep(30 * time.Millisecond)
	os.WriteFile(opts, []byte(`{"title": {"enabled": true}}`), 0o600)
	deadline := time.Now().Add(2 * time.Second)
	for !c.Bool("title.enabled", false) {
		if time.Now().After(deadline) {
			t.Fatal("change not picked up")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestConcurrentReload(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "options.json"), []byte(`{}`), 0o600)
	c, _ := Load(dir, web.Conf())
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				c.IsHidden(".git")
				c.FileType("a.jpg")
				c.Bool("download.enabled", false)
				_ = c.Options()["view"]
			}
		}()
	}
	for j := 0; j < 20; j++ {
		c.Reload()
	}
	wg.Wait()
}

func TestImageFileTypes(t *testing.T) {
	c := loadDefaults(t)
	for name, want := range map[string]string{
		"a.jpg": "img-jpg", "a.JPEG": "img-jpg", "a.jpe": "img-jpg", "a.jfif": "img-jpg",
		"a.png": "img-png", "a.apng": "img-png", "a.gif": "img-gif", "a.bmp": "img-bmp",
		"a.tif": "img-tiff", "a.TIFF": "img-tiff", "a.webp": "img-webp", "a.avif": "img-avif",
		"a.heic": "img-heic", "a.HEIF": "img-heic", "a.ico": "img-ico", "a.svg": "img-svg",
		"a.jp2": "img-jp2", "a.j2k": "img-jp2", "a.jxl": "img-jxl", "a.tga": "img-tga",
		"a.psd": "x-psd", "a.cr2": "img-raw", "a.cr3": "img-raw", "a.nef": "img-raw",
		"a.arw": "img-raw", "a.dng": "img-raw", "a.raf": "img-raw", "a.orf": "img-raw",
		"a.rw2": "img-raw", "a.pef": "img-raw", "a.srw": "img-raw",
		"jpg": "file", "a.jpgx": "file",
	} {
		if got := c.FileType(name); got != want {
			t.Errorf("FileType(%q) = %q, want %q", name, got, want)
		}
	}
}

// A hidden pattern that does not compile (a PCRE lookahead) must stop the
// load: skipping it would publish the files it was meant to hide.
func TestBadHiddenPatternFails(t *testing.T) {
	dir := t.TempDir()
	opts := filepath.Join(dir, "options.json")
	os.WriteFile(opts, []byte(`{"view": {"hidden": ["^passwd(?!\\.local2)"]}}`), 0o600)
	if _, err := Load(dir, web.Conf()); err == nil || !strings.Contains(err.Error(), "view.hidden") {
		t.Fatalf("Load = %v, want a view.hidden error", err)
	}
}

func TestViewRulesRequireAnArrayOfStrings(t *testing.T) {
	dir := t.TempDir()
	opts := filepath.Join(dir, "options.json")
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(opts, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	const valid = `{"view":{"hidden":["^example$"],"unmanaged":["site.html"]}}`
	write(valid)
	c, err := Load(dir, web.Conf())
	if err != nil {
		t.Fatal(err)
	}
	active := func() bool {
		return c.IsHidden("example") && slices.Equal(c.Strings("view.unmanaged"), []string{"site.html"})
	}
	for _, tc := range []struct{ data, want string }{
		{`{"view":null}`, "view:"},
		{`{"view":[]}`, "view:"},
		{`{"view":{"hidden":null}}`, "view.hidden:"},
		{`{"view":{"hidden":"^example$"}}`, "view.hidden:"},
		{`{"view":{"hidden":["^example$",null]}}`, "view.hidden[1]:"},
		{`{"view":{"unmanaged":null}}`, "view.unmanaged:"},
		{`{"view":{"unmanaged":"index.html"}}`, "view.unmanaged:"},
		{`{"view":{"unmanaged":["index.html",1]}}`, "view.unmanaged[1]:"},
	} {
		write(tc.data)
		if _, err := Load(dir, web.Conf()); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("Load(%s) = %v, want a %q error", tc.data, err, tc.want)
		}
		if err := c.Reload(); err == nil || !active() {
			t.Fatalf("Reload(%s) = %v, want the previous rules to remain active", tc.data, err)
		}
	}
	write(`{"view":{"hidden":[],"unmanaged":[]}}`)
	if err := c.Reload(); err != nil || c.IsHidden("example") || len(c.Strings("view.unmanaged")) != 0 {
		t.Fatalf("explicit empty lists must work, reload returned %v", err)
	}
}

// "null" is valid JSON. A running server keeps the settings it has.
func TestNullIsRefused(t *testing.T) {
	for _, name := range []string{"options.json", "types.json", "l10n/de.json"} {
		dir := t.TempDir()
		c, err := Load(dir, web.Conf())
		if err != nil {
			t.Fatal(err)
		}
		file := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte("null"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(dir, web.Conf()); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s: loaded, error %v", name, err)
		}
		if err := c.Reload(); err == nil {
			t.Errorf("%s: reloaded", name)
		}
		if _, ok := c.L10n("de"); !ok || len(c.Types()) == 0 || !c.Bool("sort.enabled", false) {
			t.Errorf("%s: the settings are gone", name)
		}
	}
}
