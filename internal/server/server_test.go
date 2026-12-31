package server

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/vndroid/vitrine/internal/archive"
	"github.com/vndroid/vitrine/internal/config"
	"github.com/vndroid/vitrine/internal/tree"
	"github.com/vndroid/vitrine/web"
)

type fixtureOpts struct {
	options string // options.json override, empty for the defaults
	trusted string
	base    string // --base-path
}

func newTestServer(t *testing.T, o fixtureOpts) (*Server, string) {
	t.Helper()
	base, _ := filepath.EvalSymlinks(t.TempDir())
	root := filepath.Join(base, "root")
	files := map[string]string{
		"outside/secret.txt":    "secret",
		"root/a.txt":            "hello world",
		"root/.secret":          "s",
		"root/sub/b.jpg":        "b",
		"root/site/index.html":  "<h1>site</h1>",
		"root/page.html":        "<script>alert(1)</script>",
		"root/code.php":         "<?php echo 1;",
		"root/my file#1.txt":    "1",
		"root/sub/.hidden/c.md": "c",
	}
	for name, content := range files {
		p := filepath.Join(base, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(content), 0o644)
	}
	os.Symlink("../outside/secret.txt", filepath.Join(root, "file-out"))

	confDir := ""
	if o.options != "" {
		confDir = filepath.Join(base, "conf")
		os.MkdirAll(confDir, 0o755)
		os.WriteFile(filepath.Join(confDir, "options.json"), []byte(o.options), 0o644)
	}
	cfg, err := config.Load(confDir, web.Conf())
	if err != nil {
		t.Fatal(err)
	}
	cache := filepath.Join(base, "cache")
	os.MkdirAll(cache, 0o755)
	tr, err := tree.New(root, cfg, cache)
	if err != nil {
		t.Fatal(err)
	}
	if o.base != "" {
		base, err := tree.NormalizeBase(o.base)
		if err != nil {
			t.Fatal(err)
		}
		tr.SetBase(base)
	}
	trusted, err := ParseTrustedProxies(o.trusted)
	if err != nil {
		t.Fatal(err)
	}
	return New(Options{
		Tree: tr, Config: cfg, Public: web.Public(), ConfigDir: confDir,
		CacheDir: cache, Version: "test", TrustedProxies: trusted,
	}), root
}

func do(s http.Handler, method, target string, body string, header map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	for k, v := range header {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	return rec
}

func TestIndexPage(t *testing.T) {
	s, _ := newTestServer(t, fixtureOpts{})
	rec := do(s, "GET", "/", "", nil)
	body := rec.Body.String()
	if rec.Code != 200 || !strings.Contains(rec.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("GET / = %d %s", rec.Code, rec.Header().Get("Content-Type"))
	}
	for _, want := range []string{
		`<script src="/_vitrine/public/js/scripts.js?v=test" data-module="index" `,
		`<div id="fallback"><table>`,
		`<a href="/a.txt">a.txt</a>`,
		`<a href="/my%20file%231.txt">my file#1.txt</a>`,
		`family:"Ubuntu"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("index page misses %s", want)
		}
	}
	if strings.Contains(body, ".secret") {
		t.Error("hidden file listed")
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Error("nosniff missing")
	}

	// text browsers get the fallback without scripts
	rec = do(s, "GET", "/", "", map[string]string{"User-Agent": "curl/8.0"})
	if strings.Contains(rec.Body.String(), "scripts.js") || !strings.Contains(rec.Body.String(), "a.txt") {
		t.Error("curl should get the plain fallback listing")
	}
}

func TestSharedFiles(t *testing.T) {
	s, _ := newTestServer(t, fixtureOpts{})
	tests := []struct {
		target string
		code   int
	}{
		{"/a.txt", 200},
		{"/sub/b.jpg", 200},
		{"/my%20file%231.txt", 200},
		{"/.secret", 404},
		{"/sub/.hidden/c.md", 404},
		{"/sub/.hidden/", 404},
		{"/file-out", 404},
		{"/%2e%2e/outside/secret.txt", 404},
		{"/sub%2F..%2Fa.txt", 404},
		{"/missing", 404},
		{"/site/", 200},
	}
	for _, tt := range tests {
		if rec := do(s, "GET", tt.target, "", nil); rec.Code != tt.code {
			t.Errorf("GET %s = %d, want %d", tt.target, rec.Code, tt.code)
		}
	}
	if body := do(s, "GET", "/site/", "", nil).Body.String(); body != "<h1>site</h1>" {
		t.Errorf("unmanaged index = %q", body)
	}
}

func TestRangeAndConditional(t *testing.T) {
	s, _ := newTestServer(t, fixtureOpts{})
	rec := do(s, "GET", "/a.txt", "", map[string]string{"Range": "bytes=0-4"})
	if rec.Code != 206 || rec.Body.String() != "hello" || rec.Header().Get("Content-Range") != "bytes 0-4/11" {
		t.Errorf("range: %d %q %q", rec.Code, rec.Body.String(), rec.Header().Get("Content-Range"))
	}
	lm := do(s, "GET", "/a.txt", "", nil).Header().Get("Last-Modified")
	if rec := do(s, "GET", "/a.txt", "", map[string]string{"If-Modified-Since": lm}); rec.Code != 304 {
		t.Errorf("If-Modified-Since = %d", rec.Code)
	}
	if rec := do(s, "HEAD", "/a.txt", "", nil); rec.Code != 200 || rec.Body.Len() != 0 {
		t.Errorf("HEAD = %d, body %d", rec.Code, rec.Body.Len())
	}
}

func TestActiveContentIsSandboxed(t *testing.T) {
	s, _ := newTestServer(t, fixtureOpts{})
	if csp := do(s, "GET", "/page.html", "", nil).Header().Get("Content-Security-Policy"); csp != "sandbox; frame-ancestors 'self'" {
		t.Errorf("html CSP = %q", csp)
	}
	if csp := do(s, "GET", "/a.txt", "", nil).Header().Get("Content-Security-Policy"); csp != "frame-ancestors 'self'" {
		t.Errorf("txt CSP = %q", csp)
	}
	if ct := do(s, "GET", "/code.php", "", nil).Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
		t.Errorf("php Content-Type = %q", ct)
	}
}

func TestFramingHeaders(t *testing.T) {
	s, _ := newTestServer(t, fixtureOpts{})
	for _, target := range []string{"/", "/a.txt", "/nope", "/-/admin"} {
		h := do(s, "GET", target, "", nil).Header()
		if h.Get("X-Frame-Options") != "SAMEORIGIN" {
			t.Errorf("%s: X-Frame-Options = %q", target, h.Get("X-Frame-Options"))
		}
		if !strings.Contains(h.Get("Content-Security-Policy"), "frame-ancestors 'self'") {
			t.Errorf("%s: CSP = %q", target, h.Get("Content-Security-Policy"))
		}
	}
	h := do(s, "POST", "/", `{"action":"get"}`, map[string]string{"Content-Type": "application/json"}).Header()
	if h.Get("X-Frame-Options") != "SAMEORIGIN" {
		t.Errorf("API: X-Frame-Options = %q", h.Get("X-Frame-Options"))
	}
}

func TestPoweredBy(t *testing.T) {
	s, _ := newTestServer(t, fixtureOpts{})
	const want = "vitrine/test"
	for _, target := range []string{"/", "/a.txt", "/nope", "/sub", "/-/admin", "/-/healthy", "/_vitrine/public/js/scripts.js"} {
		if got := do(s, "GET", target, "", nil).Header().Get("X-Powered-By"); got != want {
			t.Errorf("GET %s: X-Powered-By = %q, want %q", target, got, want)
		}
	}
	rec := do(s, "POST", "/", `{"action":"get"}`, map[string]string{"Content-Type": "application/json"})
	if got := rec.Header().Get("X-Powered-By"); got != want {
		t.Errorf("API: X-Powered-By = %q", got)
	}
	if got := do(s, "PUT", "/a.txt", "", nil).Header().Get("X-Powered-By"); got != want {
		t.Errorf("405: X-Powered-By = %q", got)
	}
}

func TestPoweredByFollowsTheVersion(t *testing.T) {
	for version, want := range map[string]string{"0.4.3": "vitrine/0.4.3", "1.0.0-rc1": "vitrine/1.0.0-rc1", "": "vitrine"} {
		if got := poweredBy(version); got != want {
			t.Errorf("poweredBy(%q) = %q, want %q", version, got, want)
		}
	}
}

func TestRedirects(t *testing.T) {
	s, _ := newTestServer(t, fixtureOpts{})
	for target, want := range map[string]string{
		"/sub":     "/sub/",
		"/sub?x=1": "/sub/?x=1",
	} {
		rec := do(s, "GET", target, "", nil)
		if rec.Code != 301 || rec.Header().Get("Location") != want {
			t.Errorf("GET %s = %d %q, want 301 %q", target, rec.Code, rec.Header().Get("Location"), want)
		}
	}
}

// The Location of a redirect is built from the clean path: a request with
// a leading "//" must not send the browser to another host.
func TestRedirectStaysOnTheSite(t *testing.T) {
	s, root := newTestServer(t, fixtureOpts{})
	os.MkdirAll(filepath.Join(root, "evil.example"), 0o755)
	for target, want := range map[string]string{
		"//evil.example":       "/evil.example/",
		"///evil.example":      "/evil.example/",
		"//evil.example?q=1":   "/evil.example/?q=1",
		"/sub//":               "",
		"//sub":                "/sub/",
		"/my%20file%231.txt/x": "",
	} {
		req := httptest.NewRequest("GET", "/", nil)
		req.URL.Path, req.URL.RawPath, req.URL.RawQuery = target, "", ""
		if path, query, ok := strings.Cut(target, "?"); ok {
			req.URL.Path, req.URL.RawQuery = path, query
		}
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, req)
		if want == "" {
			if rec.Code == 301 {
				t.Errorf("GET %s = 301 %q, want no redirect", target, rec.Header().Get("Location"))
			}
			continue
		}
		if rec.Code != 301 || rec.Header().Get("Location") != want {
			t.Errorf("GET %s = %d %q, want 301 %q", target, rec.Code, rec.Header().Get("Location"), want)
		}
	}
}

// Folders that can't be shown answer 404 with or without the slash, like
// folders that don't exist: the status must not confirm a hidden name.
func TestHiddenFoldersAreNotRedirected(t *testing.T) {
	s, root := newTestServer(t, fixtureOpts{})
	os.MkdirAll(filepath.Join(root, ".git"), 0o755)
	os.Symlink("../outside", filepath.Join(root, "out"))
	for _, target := range []string{"/.git", "/.git/", "/.nope", "/sub/.hidden", "/sub/.hidden/", "/out", "/sub/%2Ehidden"} {
		if rec := do(s, "GET", target, "", nil); rec.Code != 404 {
			t.Errorf("GET %s = %d %q, want 404", target, rec.Code, rec.Header().Get("Location"))
		}
	}
	// a folder that serves its index file is still redirected
	if rec := do(s, "GET", "/site", "", nil); rec.Code != 301 || rec.Header().Get("Location") != "/site/" {
		t.Errorf("GET /site = %d %q", rec.Code, rec.Header().Get("Location"))
	}
}

// An index file that is a link to a hidden entry of its folder is not
// served in place of the listing.
func TestIndexLinkToHiddenFile(t *testing.T) {
	s, root := newTestServer(t, fixtureOpts{})
	dir := filepath.Join(root, "site2")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, ".env"), []byte("DB_PASSWORD=topsecret"), 0o644)
	os.Symlink(".env", filepath.Join(dir, "index.html"))
	rec := do(s, "GET", "/site2/", "", nil)
	if rec.Code != 404 || strings.Contains(rec.Body.String(), "topsecret") {
		t.Errorf("GET /site2/ = %d %q, want 404", rec.Code, rec.Body.String())
	}
	// a link to a visible file of the folder still works
	os.WriteFile(filepath.Join(dir, "home.html"), []byte("<h1>home</h1>"), 0o644)
	os.Remove(filepath.Join(dir, "index.html"))
	os.Symlink("home.html", filepath.Join(dir, "index.html"))
	if rec := do(s, "GET", "/site2/", "", nil); rec.Code != 200 || rec.Body.String() != "<h1>home</h1>" {
		t.Errorf("GET /site2/ = %d %q, want the linked index", rec.Code, rec.Body.String())
	}
}

func TestReservedPaths(t *testing.T) {
	s, _ := newTestServer(t, fixtureOpts{})
	rec := do(s, "GET", "/_vitrine/public/js/scripts.js", "", nil)
	etag := rec.Header().Get("ETag")
	if rec.Code != 200 || etag == "" || !strings.Contains(rec.Header().Get("Content-Type"), "javascript") {
		t.Fatalf("asset = %d etag %q ct %q", rec.Code, etag, rec.Header().Get("Content-Type"))
	}
	if rec := do(s, "GET", "/_vitrine/public/js/scripts.js", "", map[string]string{"If-None-Match": etag}); rec.Code != 304 {
		t.Errorf("If-None-Match = %d", rec.Code)
	}
	for _, target := range []string{"/-/admin", "/-/admin/", "/%2D/admin"} {
		if body := do(s, "GET", target, "", nil).Body.String(); !strings.Contains(body, `data-module="info"`) {
			t.Errorf("GET %s: info page expected", target)
		}
	}
	if rec := post(t, s, `{"action":"get","setup":true}`); rec["setup"] == nil {
		t.Error("API not answered")
	}
	for _, target := range []string{
		"/_vitrine/public/", "/_vitrine/public", "/_vitrine/", "/-", "/-/", "/-/x", "/-/admin/x", "/-/public/js/scripts.js",
		"/_vitrine/public/../../etc/passwd", "/_vitrine/public/%2e%2e/x", "/_vitrine/nope",
		"/_vitrine/public/ext/x.css", "/_vitrine/public/missing.js",
	} {
		if rec := do(s, "GET", target, "", nil); rec.Code != 404 {
			t.Errorf("GET %s = %d, want 404", target, rec.Code)
		}
	}
	if rec := do(s, "PUT", "/a.txt", "", nil); rec.Code != 405 {
		t.Errorf("PUT = %d", rec.Code)
	}
}

func TestReservedNameIsNotShared(t *testing.T) {
	s, root := newTestServer(t, fixtureOpts{})
	os.MkdirAll(filepath.Join(root, "-"), 0o755)
	os.WriteFile(filepath.Join(root, "-", "x.txt"), []byte("x"), 0o644)
	for _, target := range []string{"/-/x.txt", "/%2D/x.txt", "/-/", "/-"} {
		if rec := do(s, "GET", target, "", nil); rec.Code != 404 {
			t.Errorf("GET %s = %d, want 404", target, rec.Code)
		}
	}
	list := post(t, s, `{"action":"get","items":{"href":"/","what":1}}`)
	if b, _ := json.Marshal(list); strings.Contains(string(b), `"/-/"`) {
		t.Errorf("the root lists -: %s", b)
	}
	// the API answers on the admin page URL, where the page posts to
	rec := do(s, "POST", "/-/admin", `{"action":"get","setup":true}`, map[string]string{"Content-Type": "application/json"})
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "PUBLIC_HREF") {
		t.Errorf("POST /-/admin = %d %s", rec.Code, rec.Body.String())
	}
}

func post(t *testing.T, s http.Handler, body string) map[string]any {
	t.Helper()
	rec := do(s, "POST", "/", body, map[string]string{"Content-Type": "application/json"})
	var res map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatalf("POST %s: %v (%s)", body, err, rec.Body.String())
	}
	return res
}

func TestAPIGet(t *testing.T) {
	s, _ := newTestServer(t, fixtureOpts{})
	res := post(t, s, `{"action":"get","setup":true,"options":true,"types":true,"theme":true,"langs":true,"items":{"href":"/","what":1}}`)
	setup := res["setup"].(map[string]any)
	if setup["PUBLIC_HREF"] != PublicHref || setup["ROOT_HREF"] != "/" || setup["AS_ADMIN"] != false || setup["VERSION"] != nil {
		t.Errorf("setup = %v", setup)
	}
	opts := res["options"].(map[string]any)
	if _, ok := opts["passhash"]; ok {
		t.Error("passhash leaked")
	}
	if res["types"].(map[string]any)["img-jpg"] == nil {
		t.Error("types missing")
	}
	if res["theme"].(map[string]any)["txt-go"] != "comity/txt-go.svg" {
		t.Errorf("theme = %v", res["theme"])
	}
	if res["langs"].(map[string]any)["en"] != "english" {
		t.Error("langs missing")
	}
	var hrefs []string
	for _, it := range res["items"].([]any) {
		hrefs = append(hrefs, it.(map[string]any)["href"].(string))
	}
	if got := strings.Join(hrefs, ","); !strings.Contains(got, "/a.txt") || strings.Contains(got, "secret") {
		t.Errorf("items = %s", got)
	}
}

func TestAPIErrors(t *testing.T) {
	s, _ := newTestServer(t, fixtureOpts{})
	tests := map[string]string{
		`{"action":"get","items":{"href":"/"}}`:                errMissingParam,
		`{"action":"get","items":{"href":"/","what":"x"}}`:     errIllegalParam,
		`{"action":"get","items":{"href":[1],"what":1}}`:       errIllegalParam,
		`{"action":"get","search":{"href":"/","pattern":"a"}}`: errDisabled,

		`{"action":"nope"}`: errUnsupported,
		`{}`:                errMissingParam,
		`not json`:          errMissingParam,
	}
	for body, want := range tests {
		if got := post(t, s, body)["err"]; got != want {
			t.Errorf("POST %s: err = %v, want %s", body, got, want)
		}
	}
}

func TestAPIL10n(t *testing.T) {
	s, _ := newTestServer(t, fixtureOpts{})
	res := post(t, s, `{"action":"get","l10n":["de","../../etc/passwd",""]}`)
	l10n := res["l10n"].(map[string]any)
	if len(l10n) != 1 || l10n["de"].(map[string]any)["isoCode"] != "de" {
		t.Errorf("l10n = %v", l10n)
	}
}

func TestAPISearchEnabled(t *testing.T) {
	s, root := newTestServer(t, fixtureOpts{options: `{"search": {"enabled": true}, "view": {"hidden": ["^\\."]}}`})
	res := post(t, s, `{"action":"get","search":{"href":"/","pattern":"b\\.jpg","ignorecase":true}}`)
	items := res["search"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["href"] != "/sub/b.jpg" {
		t.Errorf("search = %v", items)
	}
	if part, ok := res["searchPart"]; ok {
		t.Errorf("searchPart = %v for a search of all folders", part)
	}
	for _, pattern := range []string{"(", strings.Repeat("a", 1281)} {
		res = post(t, s, `{"action":"get","search":{"href":"/","pattern":"`+pattern+`"}}`)
		if res["err"] != errPattern || res["search"] != nil {
			t.Errorf("pattern of %d characters: %v", len(pattern), res)
		}
	}
	// 33 levels of folders are more than a search looks at
	deep := filepath.Join(root, strings.Repeat("deep/", 34))
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	res = post(t, s, `{"action":"get","search":{"href":"/","pattern":"b\\.jpg","ignorecase":true}}`)
	if len(res["search"].([]any)) != 1 || res["searchPart"] != true {
		t.Errorf("search = %v, searchPart = %v", res["search"], res["searchPart"])
	}
}

func TestFormParams(t *testing.T) {
	req := httptest.NewRequest("POST", "/?q=1", strings.NewReader("action=download&hrefs%5B1%5D=%2Fb&hrefs%5B0%5D=%2Fa&as=x.tar"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	p, err := parseParams(req)
	if err != nil {
		t.Fatal(err)
	}
	if a, _ := p.str("action"); a != "download" {
		t.Errorf("action = %q", a)
	}
	hrefs, err := p.array("hrefs")
	if err != nil || len(hrefs) != 2 || hrefs[0] != "/a" || hrefs[1] != "/b" {
		t.Errorf("hrefs = %v, %v", hrefs, err)
	}
	if q, _ := p.str("q"); q != "1" {
		t.Errorf("query param = %q", q)
	}
}

// Headers of a proxy without a trusted proxy are ignored; the one warning
// tells why the client addresses are those of the proxy.
func TestProxyHeadersWithoutATrustedProxyAreReported(t *testing.T) {
	logs := &logBuffer{}
	s, _ := newTestServer(t, fixtureOpts{})
	s.log = slog.New(slog.NewJSONHandler(logs, nil))
	plain := httptest.NewRequest("GET", "/", nil)
	plain.RemoteAddr = "203.0.113.9:1234"
	s.clientOf(plain)
	if n := len(logs.entries(t)); n != 0 {
		t.Fatalf("a request without proxy headers logged %d entries", n)
	}
	for _, header := range []string{"X-Forwarded-Proto", "X-Real-IP", "X-Forwarded-For"} {
		req := httptest.NewRequest("GET", "/", nil)
		req.RemoteAddr = "203.0.113.9:1234"
		req.Header.Set(header, "https")
		if c := s.clientOf(req); c.addr.String() != "203.0.113.9" || c.https {
			t.Errorf("%s was not ignored: %s https=%v", header, c.addr, c.https)
		}
	}
	entries := logs.entries(t)
	if len(entries) != 1 || entries[0]["level"] != "WARN" || !strings.Contains(entries[0]["msg"].(string), "-trusted-proxy") {
		t.Errorf("expected one warning about -trusted-proxy, got %v", entries)
	}

	// with a trusted proxy configured there is nothing to warn about
	logs2 := &logBuffer{}
	t2, _ := newTestServer(t, fixtureOpts{trusted: "10.0.0.1"})
	t2.log = slog.New(slog.NewJSONHandler(logs2, nil))
	req := httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "203.0.113.9:1234"
	req.Header.Set("X-Forwarded-For", "1.2.3.4")
	t2.clientOf(req)
	if n := len(logs2.entries(t)); n != 0 {
		t.Errorf("a configured trusted proxy logged %d entries", n)
	}
}

func TestClientIP(t *testing.T) {
	s, _ := newTestServer(t, fixtureOpts{trusted: "10.0.0.1, 172.16.0.0/12"})
	tests := []struct {
		remote string
		header map[string]string
		want   string
		https  bool
	}{
		{"203.0.113.9:1234", map[string]string{"X-Real-IP": "1.2.3.4", "X-Forwarded-Proto": "https"}, "203.0.113.9", false},
		{"10.0.0.1:1234", map[string]string{"X-Real-IP": "1.2.3.4", "X-Forwarded-Proto": "https"}, "1.2.3.4", true},
		{"172.18.0.1:1234", map[string]string{"X-Forwarded-For": "9.9.9.9, 5.6.7.8, 172.17.0.5"}, "5.6.7.8", false},
		{"172.18.0.1:1234", map[string]string{"X-Real-IP": "garbage"}, "172.18.0.1", false},
		{"[::ffff:10.0.0.1]:1234", map[string]string{"X-Real-IP": "2001:db8::1"}, "2001:db8::1", false},
	}
	for _, tt := range tests {
		req := httptest.NewRequest("GET", "/", nil)
		req.RemoteAddr = tt.remote
		for k, v := range tt.header {
			req.Header.Set(k, v)
		}
		c := s.clientOf(req)
		if c.addr.String() != tt.want || c.https != tt.https {
			t.Errorf("clientOf(%s, %v) = %s https=%v, want %s https=%v", tt.remote, tt.header, c.addr, c.https, tt.want, tt.https)
		}
	}
	if id := ClientID(netip.MustParseAddr("2001:db8:1:2:3:4:5:6")); id != "2001:db8:1:2::/64" {
		t.Errorf("ClientID v6 = %s", id)
	}
}

func TestHeadTagsEscaping(t *testing.T) {
	s, _ := newTestServer(t, fixtureOpts{options: `{"resources": {"styles": ["x.css\"><script>"], "scripts": ["https://cdn.example/a.js"]}, "view": {"fonts": ["A\"</style><script>"]}}`})
	body, _ := io.ReadAll(do(s, "GET", "/", "", nil).Body)
	if strings.Contains(string(body), `"><script>`) || strings.Contains(string(body), `</style><script>`) {
		t.Error("head tags not escaped")
	}
	if !strings.Contains(string(body), `href="/_vitrine/public/ext/x.css&#34;&gt;&lt;script&gt;"`) {
		t.Errorf("relative resource should point to ext")
	}
}

// A server that does not answer must not hold up the page: the script applies
// the stylesheets of other servers when they are loaded, and pages without a
// script do not have them.
func TestStylesOfOtherServers(t *testing.T) {
	s, _ := newTestServer(t, fixtureOpts{options: `{"resources": {"styles": ["own.css", "/pub/a.css", "https://cdn.example/a.css?b&c", "//cdn.example/b.css", "HTTP://cdn.example/c.css"]}}`})
	own := `<link rel="stylesheet" href="/_vitrine/public/ext/own.css" class="x-head"><link rel="stylesheet" href="/pub/a.css" class="x-head">`
	other := `<link rel="stylesheet" href="https://cdn.example/a.css?b&amp;c" class="x-head" media="print" data-media="all">` +
		`<link rel="stylesheet" href="//cdn.example/b.css" class="x-head" media="print" data-media="all">` +
		`<link rel="stylesheet" href="HTTP://cdn.example/c.css" class="x-head" media="print" data-media="all">`
	for _, target := range []string{"/", AdminPath} {
		if body := do(s, "GET", target, "", nil).Body.String(); !strings.Contains(body, own+other+`<style`) {
			t.Errorf("%s has other styles: %s", target, body)
		}
	}
	body := do(s, "GET", "/", "", map[string]string{"User-Agent": "w3m"}).Body.String()
	if !strings.Contains(body, own+`<style`) || strings.Contains(body, "cdn.example") {
		t.Errorf("fallback has other styles: %s", body)
	}
}

func TestFontList(t *testing.T) {
	for _, tt := range []struct {
		fonts []string
		want  string
	}{
		{[]string{"Ubuntu", "Noto Sans TC", "system-ui", "sans-serif"}, `"Ubuntu","Noto Sans TC",system-ui,sans-serif`},
		{[]string{"Monospace", "monospace 2", "serif;}", "ui-monospace"}, `Monospace,"monospace 2","serif;}",ui-monospace`},
		{[]string{`a"b\c`, "</style>"}, `"abc","/style"`},
	} {
		if got := fontList(tt.fonts); got != tt.want {
			t.Errorf("fontList(%q) = %s, want %s", tt.fonts, got, tt.want)
		}
	}
}

func TestFontsForCJK(t *testing.T) {
	for _, tt := range []struct {
		fonts []string
		want  string
	}{
		{[]string{"Ubuntu", "system-ui", "sans-serif"}, `"Ubuntu",var(--fonts-windows,system-ui),system-ui,var(--fonts-cjk,sans-serif),sans-serif`},
		{[]string{"Sans-Serif"}, `var(--fonts-cjk,sans-serif),Sans-Serif`},
		{[]string{"Ubuntu"}, `"Ubuntu",var(--fonts-cjk,sans-serif)`},
		{[]string{"Georgia", "system-ui", "serif"}, `"Georgia",system-ui,serif`},
		{[]string{"sans-serif", "system-ui"}, `var(--fonts-cjk,sans-serif),sans-serif,system-ui`},
	} {
		if got := withCJKFonts(tt.fonts, "sans-serif", "--fonts-cjk"); got != tt.want {
			t.Errorf("withCJKFonts(%q) = %s, want %s", tt.fonts, got, tt.want)
		}
	}
	s, _ := newTestServer(t, fixtureOpts{})
	want := `<style class="x-head">#root,input,select{font-family:"Ubuntu",var(--fonts-windows,system-ui),system-ui,var(--fonts-cjk,sans-serif),sans-serif!important}` +
		`pre,code{font-family:"Ubuntu Mono","Menlo","Consolas",var(--fonts-cjk-mono,monospace),monospace!important}</style>`
	if body := do(s, "GET", "/", "", nil).Body.String(); !strings.Contains(body, want) {
		t.Errorf("page has other fonts: %s", body)
	}
}

// The styles depend on the attribute of the page, the script replaces it with
// the choice of the visitor if that one is allowed.
func TestColorSchemes(t *testing.T) {
	for _, tt := range []struct{ options, def, allowed, meta string }{
		{``, "auto", "auto light dark", "light dark"},
		{`{"view": {"colorSchemes": ["dark", "auto"]}}`, "dark", "dark auto", "dark"},
		{`{"view": {"colorSchemes": ["light"]}}`, "light", "light", "light"},
		{`{"view": {"colorSchemes": ["blue", 1, "\"><script>", "dark"]}}`, "dark", "dark", "dark"},
		{`{"view": {"colorSchemes": []}}`, "auto", "auto", "light dark"},
		{`{"view": {"colorSchemes": "dark"}}`, "auto", "auto", "light dark"},
	} {
		s, _ := newTestServer(t, fixtureOpts{options: tt.options})
		for _, target := range []string{"/", AdminPath} {
			body := do(s, "GET", target, "", nil).Body.String()
			for _, want := range []string{
				`<html class="no-js" lang="en" data-color-scheme="` + tt.def + `">`,
				`<meta name="color-scheme" content="` + tt.meta + `">`,
				` data-color-schemes="` + tt.allowed + `"></script>`,
			} {
				if !strings.Contains(body, want) {
					t.Errorf("%s with %s misses %s", target, tt.options, want)
				}
			}
		}
		// the plain listing has no script, but the same styles
		body := do(s, "GET", "/", "", map[string]string{"User-Agent": "w3m"}).Body.String()
		if !strings.Contains(body, ` data-color-scheme="`+tt.def+`">`) || strings.Contains(body, "data-color-schemes") {
			t.Errorf("the plain listing with %s is wrong", tt.options)
		}
	}
}

// A config directory with a partial options.json once dropped the default
// hidden patterns and served dotfiles (found on a real deployment).
func TestPartialOptionsKeepDotfilesPrivate(t *testing.T) {
	s, _ := newTestServer(t, fixtureOpts{options: `{"search": {"enabled": true}}`})
	if rec := do(s, "GET", "/.secret", "", nil); rec.Code != 404 {
		t.Errorf("GET /.secret = %d", rec.Code)
	}
	if strings.Contains(do(s, "GET", "/", "", nil).Body.String(), ".secret") {
		t.Error(".secret listed")
	}
}

func TestFollowSymlinksServing(t *testing.T) {
	s, _ := newTestServer(t, fixtureOpts{})
	if rec := do(s, "GET", "/file-out", "", nil); rec.Code != 404 {
		t.Fatalf("default: GET /file-out = %d", rec.Code)
	}
	s.tree.SetFollowSymlinks(true)
	if rec := do(s, "GET", "/file-out", "", nil); rec.Code != 200 || rec.Body.String() != "secret" {
		t.Errorf("follow: GET /file-out = %d %q", rec.Code, rec.Body.String())
	}
	if !strings.Contains(do(s, "GET", "/", "", nil).Body.String(), `href="/file-out"`) {
		t.Error("followed link not listed")
	}
}

// The page tells the visitor why there is no package.
func TestDownloadErrors(t *testing.T) {
	s, root := newTestServer(t, fixtureOpts{})
	form := map[string]string{"Content-Type": "application/x-www-form-urlencoded"}
	download := func(href string) (int, string) {
		rec := do(s, "POST", "/", "action=download&as=x.tar&type=tar&baseHref=/&hrefs=&hrefs%5B0%5D="+url.QueryEscape(href), form)
		var res struct{ Err string }
		json.Unmarshal(rec.Body.Bytes(), &res)
		return rec.Code, res.Err
	}
	if code, err := download("/a.txt"); code != http.StatusOK || err != "" {
		t.Errorf("a file: %d %q", code, err)
	}
	// what is hidden must look like what is missing
	for _, href := range []string{"/missing.txt", "/.secret"} {
		if code, err := download(href); code != http.StatusOK || err != errFailed {
			t.Errorf("%s: %d %q, want %s", href, code, err, errFailed)
		}
	}
	if err := os.Mkdir(filepath.Join(root, "many"), 0o755); err != nil {
		t.Fatal(err)
	}
	for i := range archive.DefaultLimits.MaxFiles + 1 {
		if err := os.WriteFile(filepath.Join(root, "many", strconv.Itoa(i)), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if code, err := download("/many/"); code != http.StatusOK || err != errTooLarge {
		t.Errorf("too many files: %d %q, want %s", code, err, errTooLarge)
	}
	release, ok := s.slots.Acquire(ClientID(netip.MustParseAddr("192.0.2.1")), 4, 1)
	if !ok {
		t.Fatal("no slot")
	}
	defer release()
	if code, err := download("/a.txt"); code != http.StatusTooManyRequests || err != errBusy {
		t.Errorf("a second download: %d %q, want 429 %s", code, err, errBusy)
	}
}
