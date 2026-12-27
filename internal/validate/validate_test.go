package validate

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vndroid/vitrine/web"
)

func check(t *testing.T, files map[string]string) []Issue {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(content), 0o644)
	}
	return Config(Options{Dir: dir, Defaults: web.Conf(), Themes: []string{"comity", "default"}})
}

// short renders issues without the folder, one per line.
func short(issues []Issue) string {
	var b strings.Builder
	for _, i := range issues {
		i.File = filepath.Base(i.File)
		b.WriteString(i.String() + "\n")
	}
	return b.String()
}

func TestDefaultsAreValid(t *testing.T) {
	files := map[string]string{}
	fs.WalkDir(web.Conf(), ".", func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			b, _ := fs.ReadFile(web.Conf(), path)
			files[path] = string(b)
		}
		return nil
	})
	if issues := check(t, files); len(issues) != 0 {
		t.Errorf("the built-in config has issues:\n%s", short(issues))
	}
}

func TestNoConfigFolder(t *testing.T) {
	if issues := Config(Options{Defaults: web.Conf()}); issues != nil {
		t.Errorf("issues = %v", issues)
	}
}

func TestSyntaxErrorPosition(t *testing.T) {
	got := short(check(t, map[string]string{"options.json": "{\n  /* ok */\n  \"a\": 1\n  \"b\": 2\n}"}))
	if !strings.HasPrefix(got, "options.json:4:3: error: invalid JSON") {
		t.Errorf("got %s", got)
	}
	got = short(check(t, map[string]string{"options.json": "{\"檔案\": 1 \"b\": 2}"}))
	if !strings.HasPrefix(got, "options.json:1:10: error: invalid JSON") {
		t.Errorf("got %s", got)
	}
	got = short(check(t, map[string]string{"options.json": "{} /* comment */ []"}))
	if !strings.HasPrefix(got, "options.json:1:18: error: invalid JSON") {
		t.Errorf("got %s", got)
	}
	got = short(check(t, map[string]string{"options.json": "{\"search\": "}))
	if !strings.Contains(got, "options.json:1:12: error: invalid JSON: unexpected end of file") {
		t.Errorf("got %s", got)
	}
	got = short(check(t, map[string]string{"options.json": "[]"}))
	if !strings.Contains(got, "must contain an object") {
		t.Errorf("got %s", got)
	}
}

func TestOptions(t *testing.T) {
	issues := check(t, map[string]string{
		"options.json": `{
  "passhash": "nope",
  "serach": {},
  "hasCustomPasshash": true, "custom": {"enabled": true},
  "view": {"hidden": ["(?=x)"], "colorSchemes": ["dark", "blue"], "modes": [], "theme": "x", "unmanaged": ["a/b"]},
  "download": {"enabled": 1, "type": "7z", "minRate": "32768"},
  "thumbnails": {"size": 0, "img": ["img-nope"], "doc": ["x-pdf", "img-jpg"]},
  "preview-img": {"size": 5000},
  "preview-txt": {"styles": {"txt": "1"}},
  "sort": {"folders": 3},
  "l10n": {"lang": "zz"},
  "tree": {"maxSubfolders": -1}
}`})
	got := short(issues)
	for _, want := range []string{
		`options.json:2:15: error: passhash: not a bcrypt or argon2 hash`,
		`options.json:3:3: warning: unknown option "serach" (did you mean "search"?), it is ignored`,
		`options.json:4:3: warning: hasCustomPasshash: set by vitrine`,
		`options.json:4:30: warning: custom: custom headers and footers were removed`,
		`error: view.hidden[0]: pattern "(?=x)" is not supported`,
		`error: view.colorSchemes[1]: "blue" is not one of auto, light, dark`,
		`error: view.modes: must not be empty`,
		`error: view.theme: unknown theme "x", available: comity, default`,
		`warning: view.unmanaged[0]: "a/b" is no plain file name`,
		`warning: download.enabled: expected boolean, got number (treated as true)`,
		`error: download.type: "7z" is not one of tar, zip`,
		`warning: download.minRate: expected number, got string "32768"`,
		`error: thumbnails.size: 0 is less than 1`,
		`warning: thumbnails.img[0]: file type "img-nope" is not defined in types.json`,
		`warning: thumbnails.doc[1]: no thumbnails for file type "img-jpg"`,
		`error: preview-img.size: 5000 is more than 4096`,
		`error: preview-txt.styles.txt: expected a style number 0-3, got string`,
		`error: sort.folders: 3 is more than 2`,
		`error: l10n.lang: no translations for "zz"`,
		`error: tree.maxSubfolders: -1 is less than 0`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	if Errors(issues) != 12 || len(issues) != 20 {
		t.Errorf("%d errors, %d issues:\n%s", Errors(issues), len(issues), got)
	}
}

func TestAllowedHosts(t *testing.T) {
	check1 := func(value string) string {
		return short(check(t, map[string]string{"options.json": `{"external": {"allowedHosts": ` + value + `}}`}))
	}
	for _, value := range []string{`null`, `[]`, `["img.shields.io", "*.example.com", "localhost:8080", "10.0.0.1", "XN--FSQU00A.com"]`} {
		if got := check1(value); got != "" {
			t.Errorf("%s: %s", value, got)
		}
	}
	for value, want := range map[string]string{
		`["ok.com", "https://example.com/"]`: `allowedHosts[1]: "https://example.com/" is ignored: only the host is needed`,
		`["*"]`:                              `allowedHosts[0]: "*" is ignored: this would allow every host`,
		`["例子.com"]`:                         `is ignored: write the name in its ASCII form`,
		`["a.com; script-src *"]`:            `is ignored: expected a host like`,
		`[""]`:                               `is ignored: expected a host like`,
		`[1]`:                                `allowedHosts[0]: expected string, got number`,
		`"example.com"`:                      `allowedHosts: expected array, got string`,
		`true`:                               `allowedHosts: expected array, got boolean`,
		"[" + strings.Repeat(`"a.com",`, 51) + `"b.com"]`: `allowedHosts[50]: only 50 hosts are possible`,
	} {
		if got := check1(value); !strings.Contains(got, "error: ") || !strings.Contains(got, want) || strings.Count(got, "\n") > 1 {
			t.Errorf("%s: got %s", value, got)
		}
	}
}

func TestMeasurementID(t *testing.T) {
	for value, want := range map[string]string{
		`"G-ABC123XYZ9"`: "", `"G-0000000000"`: "",
		`"UA-12345-1"`: "warning: google-tag-id.id: \"UA-12345-1\" is no measurement ID", `7`: "error: google-tag-id.id: expected string",
	} {
		got := short(check(t, map[string]string{"options.json": `{"google-tag-id": {"id": ` + value + `}}`}))
		if want == "" && got != "" || !strings.Contains(got, want) {
			t.Errorf("%s: got %q", value, got)
		}
	}
}

func TestMaxIconSize(t *testing.T) {
	for value, want := range map[string]string{
		`null`:  "",
		`40`:    "",
		`0`:     "error: view.maxIconSize: 0 is less than 1",
		`"40"`:  "error: view.maxIconSize: expected null or a size in pixels, got string",
		`false`: "error: view.maxIconSize: expected null or a size in pixels, got boolean",
	} {
		got := short(check(t, map[string]string{"options.json": `{"view": {"maxIconSize": ` + value + `}}`}))
		if want == "" && got != "" || want != "" && !strings.Contains(got, want) {
			t.Errorf("%s: got %q, want %q", value, got, want)
		}
	}
}

func TestPasshashes(t *testing.T) {
	for hash, want := range map[string]string{
		"":                                  "",
		"$2a$12$" + strings.Repeat("a", 53): "",
		// SHA512 of "x"
		"a4abd4448c49562d828115d13a1fccea927f52b4d5459297f8b43e42da89238bc13626e43dcb38ddb082488927ec904fb42057443983e88585179d50551afe62": "error: passhash: SHA512 hashes are no longer supported",
		"A4ABD4448C49562D828115D13A1FCCEA927F52B4D5459297F8B43E42DA89238BC13626E43DCB38DDB082488927EC904FB42057443983E88585179D50551AFE62": "error: passhash: SHA512 hashes are no longer supported",
	} {
		got := short(check(t, map[string]string{"options.json": `{"passhash": "` + hash + `"}`}))
		if want == "" && got != "" || want != "" && !strings.Contains(got, want) {
			t.Errorf("passhash %q: got %q, want %q", hash, got, want)
		}
	}
}

func TestReferencesUseTheConfigFolder(t *testing.T) {
	issues := check(t, map[string]string{
		"types.json":     `{"txt-new": ["*.new"], "empty": [], "bad": "x"}`,
		"l10n/xx.json":   `{"lang": "test"}`,
		"l10n/yy.json":   `{}`,
		"l10n/bad!.json": `{}`,
		"options.json":   `{"l10n": {"lang": "xx"}, "preview-txt": {"styles": {"txt-new": 1, "txt": 1}}}`,
	})
	got := short(issues)
	for _, want := range []string{
		`types.json:1:44: error: bad: expected an array of patterns`,
		`yy.json:1:1: warning: lang: missing the language name`,
		`bad!.json: warning: file name is no language code`,
		// "txt" is not in the folder's types.json, which replaces the default
		`warning: preview-txt.styles.txt: file type "txt" is not defined`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	if strings.Contains(got, "txt-new") || strings.Contains(got, "l10n.lang") {
		t.Errorf("types and languages of the folder must be known:\n%s", got)
	}
}

func TestBrokenTypesFallBackToDefaults(t *testing.T) {
	got := short(check(t, map[string]string{
		"types.json":   `{"x": [`,
		"options.json": `{"thumbnails": {"img": ["img-jpg"]}}`,
	}))
	if !strings.Contains(got, "types.json") || strings.Contains(got, "img-jpg") {
		t.Errorf("got %s", got)
	}
}

func TestSuggest(t *testing.T) {
	keys := []string{"search", "sort", "select", "thumbnails"}
	for in, want := range map[string]string{"serach": "search", "thumbnail": "thumbnails", "Sort": "sort", "zzzzzz": ""} {
		if got := suggest(in, keys); got != want {
			t.Errorf("suggest(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMaxCacheTime(t *testing.T) {
	for options, want := range map[string]string{
		`{"thumbnails": {"maxCacheTime": 30}}`:  "",
		`{"thumbnails": {"maxCacheTime": 0}}`:   "",
		`{"thumbnails": {"maxCacheTime": -1}}`:  "error: thumbnails.maxCacheTime: -1 is less than 0",
		`{"thumbnails": {"maxCacheTime": 1.5}}`: "error: thumbnails.maxCacheTime: expected a whole number, got 1.5",
		`{"thumbnails": {"maxCacheTime": "7"}}`: "thumbnails.maxCacheTime",
	} {
		got := short(check(t, map[string]string{"options.json": options}))
		if want == "" && got != "" || want != "" && !strings.Contains(got, want) {
			t.Errorf("%s:\n got %q\nwant %q", options, got, want)
		}
	}
}
