package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// list requests a folder as JSON and returns its entries.
func list(t *testing.T, s http.Handler, target string, header map[string]string) []listedItem {
	t.Helper()
	rec := do(s, "GET", target, "", header)
	if ct := rec.Header().Get("Content-Type"); rec.Code != 200 || ct != "application/json; charset=utf-8" {
		t.Fatalf("GET %s = %d %s", target, rec.Code, ct)
	}
	var items []listedItem
	if err := json.Unmarshal(rec.Body.Bytes(), &items); err != nil {
		t.Fatalf("GET %s: %v in %s", target, err, rec.Body)
	}
	return items
}

func names(items []listedItem) string {
	var s []string
	for _, it := range items {
		s = append(s, it.Name)
	}
	return strings.Join(s, "|")
}

func TestListing(t *testing.T) {
	s, root := newTestServer(t, fixtureOpts{options: `{"foldersize": {"enabled": false}}`})
	when := time.Date(2026, 3, 7, 15, 6, 17, 500, time.FixedZone("", 8*3600))
	os.Chtimes(filepath.Join(root, "a.txt"), when, when)
	os.Chtimes(filepath.Join(root, "sub"), when, when)

	// one line for each entry, folders first
	rec := do(s, "GET", "/?json", "", nil)
	lines := strings.Split(rec.Body.String(), "\n")
	for i, want := range map[int]string{
		0: `[`,
		2: `{"name":"sub","type":"directory","href":"/sub/","mtime":"2026-03-07T07:06:17Z"},`,
		3: `{"name":"a.txt","type":"file","href":"/a.txt","mtime":"2026-03-07T07:06:17Z","size":11},`,
		7: `]`,
		8: ``,
	} {
		if i >= len(lines) || lines[i] != want {
			t.Errorf("line %d is not %s in\n%s", i, want, rec.Body)
		}
	}
	h := rec.Header()
	if h.Get("Vary") != "Accept" || h.Get("Cache-Control") != "no-cache" || h.Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("headers = %v", h)
	}
	if h.Get("Access-Control-Allow-Origin") != "" {
		t.Error("other sites must not read the listing")
	}

	// hidden entries and links out of the root are missing
	items := list(t, s, "/?json", nil)
	if got := names(items); got != "site|sub|a.txt|code.php|my file#1.txt|page.html" {
		t.Errorf("entries = %s", got)
	}
	if got := names(list(t, s, "/sub/?json", nil)); got != "b.jpg" {
		t.Errorf("entries of sub = %s", got)
	}
	for _, target := range []string{"/sub/.hidden/?json", "/missing/?json", "/file-out/?json", "/%2e%2e/outside/?json", "/-/?json"} {
		if rec := do(s, "GET", target, "", nil); rec.Code != 404 {
			t.Errorf("GET %s = %d, want 404", target, rec.Code)
		}
	}
}

// Every address of the listing works, whatever is in the name.
func TestListingNames(t *testing.T) {
	want := []string{"\"quoted\"\n.txt", "<b>&amp;.txt", "50%.txt", "?json", "a#b.txt", "名前 é.txt"}
	if runtime.GOOS == "linux" {
		want = append(want, "\xff\xfe.txt")
	}
	for _, base := range []string{"", "/files"} {
		s, root := newTestServer(t, fixtureOpts{base: base})
		for _, name := range want {
			os.MkdirAll(filepath.Join(root, "names"), 0o755)
			if err := os.WriteFile(filepath.Join(root, "names", name), []byte(name), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		items := list(t, s, base+"/names/?json", nil)
		if len(items) != len(want) {
			t.Fatalf("%d entries, want %d", len(items), len(want))
		}
		for _, it := range items {
			if !strings.HasPrefix(it.Href, base+"/names/") {
				t.Errorf("href %s of %q", it.Href, it.Name)
			}
			rec := do(s, "GET", it.Href, "", nil)
			if body := rec.Body.String(); rec.Code != 200 || strings.ToValidUTF8(body, "\ufffd\ufffd") != it.Name && body != it.Name {
				t.Errorf("GET %s = %d %q, want %q", it.Href, rec.Code, rec.Body, it.Name)
			}
		}
		for _, it := range list(t, s, base+"/?json", nil) {
			if it.Type == "directory" && it.Name != "site" {
				list(t, s, it.Href+"?json", nil)
			}
		}
	}
}

func TestListingOfOtherFolders(t *testing.T) {
	s, root := newTestServer(t, fixtureOpts{})
	os.MkdirAll(filepath.Join(root, "empty"), 0o755)

	if items := list(t, s, "/empty/?json", nil); items == nil || len(items) != 0 {
		t.Errorf("empty folder = %v", items)
	}
	for _, it := range list(t, s, "/?json", nil) {
		if it.Size == nil || *it.Size == 0 && it.Name != "empty" {
			t.Errorf("no size of %s", it.Name)
		}
	}
	// a folder with an index file is not listed
	if rec := do(s, "GET", "/site/?json", "", nil); rec.Code != 200 || rec.Body.String() != "<h1>site</h1>" {
		t.Errorf("GET /site/?json = %d %s", rec.Code, rec.Body)
	}
	// files are sent as they are
	if rec := do(s, "GET", "/a.txt?json", "", map[string]string{"Accept": "application/json"}); rec.Body.String() != "hello world" {
		t.Errorf("GET /a.txt?json = %s", rec.Body)
	}
	if rec := do(s, "GET", "/sub?json", "", nil); rec.Code != 301 || rec.Header().Get("Location") != "/sub/?json" {
		t.Errorf("GET /sub?json = %d %s", rec.Code, rec.Header().Get("Location"))
	}
}

func TestListingHead(t *testing.T) {
	s, _ := newTestServer(t, fixtureOpts{})
	srv := httptest.NewServer(s)
	defer srv.Close()
	resp, err := http.Head(srv.URL + "/?json")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if want := int64(do(s, "GET", "/?json", "", nil).Body.Len()); resp.StatusCode != 200 || resp.ContentLength != want {
		t.Errorf("HEAD = %d with %d bytes, want %d", resp.StatusCode, resp.ContentLength, want)
	}
}

// Browsers get the page, clients that ask for JSON the listing.
func TestListingAccept(t *testing.T) {
	s, _ := newTestServer(t, fixtureOpts{})
	for accept, want := range map[string]bool{
		"":    false,
		"*/*": false,
		"text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,*/*;q=0.8": false,
		"application/json":                                true,
		"Application/JSON; charset=utf-8":                 true,
		"application/json, text/plain, */*":               true,
		"application/json, text/javascript, */*; q=0.01":  true,
		"application/json;q=0":                            false,
		"application/json;q=x":                            false,
		"text/html, application/json;q=0.9":               false,
		"text/html;q=0.8, application/json;q=0.9":         true,
		"text/html, application/json":                     false,
		"application/jsonp":                               false,
		"application/*":                                   false,
		";;, application/json":                            true,
		"text/plain;q=0.5, application/json;q=0.4, */*;q": true,
	} {
		header := map[string]string{"Accept": accept}
		if accept == "" {
			header = nil
		}
		rec := do(s, "GET", "/", "", header)
		if got := strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json"); got != want || rec.Code != 200 {
			t.Errorf("Accept %q: JSON is %v (%d), want %v", accept, got, rec.Code, want)
		}
		if rec.Header().Get("Vary") != "Accept" {
			t.Errorf("Accept %q: no Vary", accept)
		}
	}
}
