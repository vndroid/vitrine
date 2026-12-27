package server

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const tagOptions = `{"google-tag-id": {"enabled": true, "proxy": true, "id": "G-TEST123456"}}`

// newTagServer returns a server whose Google is a function.
func newTagServer(t *testing.T, o fixtureOpts, google http.HandlerFunc) *Server {
	t.Helper()
	if o.options == "" {
		o.options = tagOptions
	}
	s, _ := newTestServer(t, o)
	srv := httptest.NewServer(google)
	t.Cleanup(srv.Close)
	s.tagHost = func(id string) string {
		if id != "G-TEST123456" {
			t.Errorf("host for %q", id)
		}
		return srv.URL
	}
	return s
}

func TestTagIsPassedOn(t *testing.T) {
	var got *http.Request
	var body string
	google := func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got, body = r, string(b)
		w.Header().Set("Content-Type", "application/javascript; charset=UTF-8")
		w.Header().Set("Cache-Control", "private, max-age=900")
		w.Header().Set("Content-Encoding", "br")
		w.Header().Set("Set-Cookie", "a=b")
		w.Header().Set("Service-Worker-Allowed", "/")
		io.WriteString(w, "script")
	}
	s := newTagServer(t, fixtureOpts{trusted: "192.0.2.1", base: "/my files/"}, google)
	header := map[string]string{
		"X-Real-IP": "203.0.113.9", "CF-IPCountry": "TW", "CF-Region-Code": "TPE", "User-Agent": "Mozilla/5.0", "Accept-Encoding": "br",
		"Cookie": "vitrine_session=secret; _ga=1", "Authorization": "Basic secret", "Referer": "https://example.com/private/?q=1", "Origin": "https://example.com",
		"Content-Type": "text/plain", "X-Custom": "secret",
	}
	rec := do(s, "POST", "/my%20files/-/ga/ga/g/c?v=2&tid=G-TEST123456&dl=https%3A%2F%2Fexample.com%2F", "en=page_view", header)
	if rec.Code != 200 || rec.Body.String() != "script" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if got.Method != "POST" || got.RequestURI != "/my%20files/-/ga/ga/g/c?v=2&tid=G-TEST123456&dl=https%3A%2F%2Fexample.com%2F" || body != "en=page_view" {
		t.Errorf("%s %s %q", got.Method, got.RequestURI, body)
	}
	for name, want := range map[string]string{
		"X-Forwarded-For": "203.0.113.9", "X-Forwarded-Country": "TW", "X-Forwarded-Region": "TPE", "User-Agent": "Mozilla/5.0", "Accept-Encoding": "br",
		"Referer": "https://example.com/", "Origin": "https://example.com", "Content-Type": "text/plain", "Cookie": "", "Authorization": "", "X-Custom": "",
	} {
		if v := got.Header.Get(name); v != want {
			t.Errorf("google gets %s %q, want %q", name, v, want)
		}
	}
	for name, want := range map[string]string{
		"Content-Type": "application/javascript; charset=UTF-8", "Cache-Control": "private, max-age=900", "Content-Encoding": "br", "Vary": "Accept-Encoding",
		"Set-Cookie": "", "Service-Worker-Allowed": "", "Content-Security-Policy": tagContentPolicy, "X-Content-Type-Options": "nosniff",
	} {
		if v := rec.Header().Get(name); v != want {
			t.Errorf("visitors get %s %q, want %q", name, v, want)
		}
	}
}

func TestTagPlaceOfVisitors(t *testing.T) {
	var got http.Header
	google := func(_ http.ResponseWriter, r *http.Request) { got = r.Header }
	for _, c := range []struct {
		name, trusted string
		header        map[string]string
		ip, country   string
	}{
		{"no trusted proxy", "", map[string]string{"X-Real-IP": "203.0.113.9", "CF-IPCountry": "TW"}, "192.0.2.1", ""},
		{"other proxy", "192.0.2.1", map[string]string{"X-Forwarded-For": "203.0.113.9", "X-Forwarded-Country": "US"}, "203.0.113.9", "US"},
		{"unknown country", "192.0.2.1", map[string]string{"X-Real-IP": "203.0.113.9", "CF-IPCountry": "XX"}, "203.0.113.9", ""},
		{"Tor", "192.0.2.1", map[string]string{"X-Real-IP": "203.0.113.9", "CF-IPCountry": "T1"}, "203.0.113.9", ""},
		{"no country", "192.0.2.1", map[string]string{"X-Real-IP": "203.0.113.9", "CF-IPCountry": "us\", x"}, "203.0.113.9", ""},
		{"own network", "192.0.2.1", map[string]string{"X-Real-IP": "192.168.1.7"}, "", ""},
	} {
		s := newTagServer(t, fixtureOpts{trusted: c.trusted}, google)
		got = nil
		do(s, "GET", "/-/ga/", "", c.header)
		if got.Get("X-Forwarded-For") != c.ip || got.Get("X-Forwarded-Country") != c.country {
			t.Errorf("%s: %q %q", c.name, got.Get("X-Forwarded-For"), got.Get("X-Forwarded-Country"))
		}
	}
}

func TestTagRefuses(t *testing.T) {
	asked := 0
	google := func(http.ResponseWriter, *http.Request) { asked++ }
	s := newTagServer(t, fixtureOpts{}, google)
	for _, c := range []struct {
		method, target string
		code           int
	}{
		{"GET", "/-/ga/?id=GTM-OTHER1", 404},
		{"GET", "/-/ga/?id=G-TEST123456&id=GTM-OTHER1", 404},
		{"GET", "/-/ga/?i%64=GTM-OTHER1", 404},
		{"POST", "/-/ga/ga/g/c?v=2&tid=G-OTHER12345", 404},
		{"GET", "/-/ga/?id=G-TEST123456;id=GTM-OTHER1", 404},
		{"GET", "/-/ga/../admin", 404},
		{"GET", "/-/ga/%2e%2e/x", 404},
		{"GET", "/-/ga//example.com/@x", 404},
		{"GET", "/-/ga/a.html", 404},
		{"PUT", "/-/ga/", 405},
		{"HEAD", "/-/ga/", 405},
		{"GET", "/-/ga", 404},
	} {
		if rec := do(s, c.method, c.target, "", nil); rec.Code != c.code {
			t.Errorf("%s %s: %d, want %d", c.method, c.target, rec.Code, c.code)
		}
	}
	if rec := do(s, "POST", "/-/ga/ga/g/c", strings.Repeat("x", maxTagRequest+1), nil); rec.Code != 413 {
		t.Errorf("large request: %d", rec.Code)
	}
	if asked != 0 {
		t.Errorf("google was asked %d times", asked)
	}

	for _, options := range []string{
		`{}`,
		`{"google-tag-id": {"enabled": true, "id": "G-TEST123456"}}`,
		`{"google-tag-id": {"proxy": true, "id": "G-TEST123456"}}`,
		`{"google-tag-id": {"enabled": true, "proxy": true}}`,
		`{"google-tag-id": {"enabled": true, "proxy": true, "id": "x.example.com/G-TEST123456"}}`,
	} {
		s := newTagServer(t, fixtureOpts{options: options}, google)
		if rec := do(s, "GET", "/-/ga/", "", nil); rec.Code != 404 || asked != 0 {
			t.Errorf("%s: %d, asked %d", options, rec.Code, asked)
		}
	}
}

func TestTagAnswers(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "other server") }))
	defer other.Close()
	mode := ""
	s := newTagServer(t, fixtureOpts{}, func(w http.ResponseWriter, r *http.Request) {
		switch mode {
		case "page":
			w.Header().Set("Content-Type", "text/html")
			io.WriteString(w, "<script>alert(1)</script>")
		case "empty":
			w.WriteHeader(204)
		case "refused":
			http.Error(w, "no such tag", 404)
		case "own redirect":
			if r.URL.Query().Get("fps") == "" {
				http.Redirect(w, r, "/-/ga/?fps=fe", 302)
				return
			}
			w.Header().Set("Content-Type", "text/javascript")
			io.WriteString(w, "script")
		case "loop":
			http.Redirect(w, r, "/-/ga/?fps=fe", 302)
		case "other redirect":
			http.Redirect(w, r, other.URL+"/", 302)
		case "error":
			w.WriteHeader(500)
		case "large":
			w.Write(make([]byte, maxTagAnswer+1))
		}
	})
	var log bytes.Buffer
	s.log = slog.New(slog.NewTextHandler(&log, nil))
	for _, c := range []struct {
		mode, contentType, body, log string
		code                         int
	}{
		{"page", "text/plain; charset=utf-8", "<script>alert(1)</script>", "", 200},
		{"empty", "", "", "", 204},
		{"refused", "text/plain; charset=utf-8", "no such tag\n", "", 404},
		{"own redirect", "text/javascript", "script", "", 200},
		{"loop", "text/plain; charset=utf-8", "bad gateway\n", "status 302", 502},
		{"other redirect", "text/plain; charset=utf-8", "bad gateway\n", "", 502}, // the same failure is logged once
		{"empty", "", "", "passed on again", 204},
		{"error", "text/plain; charset=utf-8", "bad gateway\n", "status 500", 502},
		{"large", "text/plain; charset=utf-8", "bad gateway\n", "", 502},
	} {
		mode = c.mode
		log.Reset()
		rec := do(s, "GET", "/-/ga/?cid=visitor", "", nil)
		if rec.Code != c.code || rec.Body.String() != c.body || rec.Header().Get("Content-Type") != c.contentType {
			t.Errorf("%s: %d %q %q", c.mode, rec.Code, rec.Header().Get("Content-Type"), rec.Body)
		}
		if got := log.String(); !strings.Contains(got, c.log) || c.log == "" && got != "" || strings.Contains(got, "visitor") {
			t.Errorf("%s: log %q", c.mode, got)
		}
	}
	s.tagHost = func(string) string { return "http://127.0.0.1:1" }
	s.tagFailing.Store(false)
	log.Reset()
	if rec := do(s, "GET", "/-/ga/?cid=visitor", "", nil); rec.Code != 502 || !strings.Contains(log.String(), "refused") || strings.Contains(log.String(), "visitor") {
		t.Errorf("%d, log %q", rec.Code, log.String())
	}
}

func TestTagHost(t *testing.T) {
	if got := tagHost("G-TEST123456"); got != "https://G-TEST123456.fps.goog" {
		t.Error(got)
	}
}
