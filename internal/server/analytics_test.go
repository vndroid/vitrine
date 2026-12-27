package server

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/vndroid/vitrine/internal/analytics"
)

// counted runs requests and returns the events that Google Analytics gets.
func counted(t *testing.T, s *Server, requests func()) []analytics.Event {
	t.Helper()
	var events []analytics.Event
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		var p struct {
			Events   []analytics.Event
			Location struct {
				Country string `json:"country_id"`
			} `json:"user_location"`
		}
		if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
			t.Error(err)
		}
		for _, ev := range p.Events {
			ev.Country = p.Location.Country
			events = append(events, ev)
		}
	}))
	defer srv.Close()
	s.analytics = analytics.New("secret", func() string { return "G-TEST123456" }, slog.New(slog.NewTextHandler(io.Discard, nil)))
	s.analytics.Endpoint = srv.URL
	requests()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	s.analytics.Run(ctx, time.Second)
	return events
}

func TestAnalyticsDownloads(t *testing.T) {
	s, _ := newTestServer(t, fixtureOpts{trusted: "192.0.2.1"})
	browser := func(mode, dest string, more ...string) map[string]string {
		h := map[string]string{"Sec-Fetch-Mode": mode, "Sec-Fetch-Dest": dest, "User-Agent": "Mozilla/5.0"}
		for i := 0; i < len(more); i += 2 {
			h[more[i]] = more[i+1]
		}
		return h
	}
	for _, c := range []struct {
		name, method, target string
		header               map[string]string
		want                 int
	}{
		{"program", "GET", "/a.txt", nil, 1},
		{"link", "GET", "/a.txt", browser("navigate", "document"), 1},
		{"link with the download attribute in Chrome", "GET", "/a.txt", browser("navigate", "empty"), 1},
		{"first part", "GET", "/a.txt", map[string]string{"Range": "bytes=0-4"}, 1},
		{"phone of Cubot", "GET", "/a.txt", map[string]string{"User-Agent": "Mozilla/5.0 (Linux; Android 9; CUBOT X19) AppleWebKit"}, 1},
		{"other part", "GET", "/a.txt", map[string]string{"Range": "bytes=5-"}, 0},
		{"no such part", "GET", "/a.txt", map[string]string{"Range": "bytes=500-"}, 0},
		{"preview by the page", "GET", "/a.txt", browser("cors", "empty"), 0},
		{"image", "GET", "/sub/b.jpg", browser("no-cors", "image"), 0},
		{"video", "GET", "/sub/b.jpg", browser("no-cors", "video", "Range", "bytes=0-"), 0},
		{"page in a frame", "GET", "/page.html", browser("navigate", "iframe"), 0},
		{"in advance", "GET", "/a.txt", browser("navigate", "document", "Sec-Purpose", "prefetch;prerender"), 0},
		{"crawler", "GET", "/a.txt", map[string]string{"User-Agent": "Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)"}, 0},
		{"head", "HEAD", "/a.txt", nil, 0},
		{"missing", "GET", "/none.txt", nil, 0},
		{"hidden", "GET", "/.secret", nil, 0},
		{"folder", "GET", "/", nil, 0},
		{"file of the page", "GET", "/_vitrine/public/js/scripts.js", nil, 0},
	} {
		if got := counted(t, s, func() { do(s, c.method, c.target, "", c.header) }); len(got) != c.want {
			t.Errorf("%s: %d events, want %d", c.name, len(got), c.want)
		}
	}

	// the text preview has loaded the file, now it is opened in a tab
	date := do(s, "GET", "/a.txt", "", nil).Header().Get("Last-Modified")
	if date == "" {
		t.Fatal("no Last-Modified")
	}
	if got := counted(t, s, func() { do(s, "GET", "/a.txt", "", browser("navigate", "document", "If-Modified-Since", date)) }); len(got) != 1 {
		t.Errorf("a file from the cache of the browser: %d events", len(got))
	}
	if got := counted(t, s, func() { do(s, "GET", "/a.txt", "", map[string]string{"If-Modified-Since": date}) }); len(got) != 0 {
		t.Errorf("a program that has the file: %d events", len(got))
	}

	events := counted(t, s, func() {
		do(s, "GET", "/my%20file%231.txt?utm=private", "", map[string]string{"X-Forwarded-Proto": "https", "X-Real-IP": "203.0.113.9", "Referer": "https://example.org/private"})
	})
	got, _ := json.Marshal(events)
	if want := `[{"name":"vitrine_download","params":{"file_extension":"txt","file_name":"my file#1.txt","page_location":"https://example.com/my%20file%231.txt","page_title":"/my file#1.txt"}}]`; string(got) != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestAnalyticsFolders(t *testing.T) {
	s, _ := newTestServer(t, fixtureOpts{})
	jsonBody := map[string]string{"Content-Type": "application/json", "User-Agent": "Mozilla/5.0"}
	get := func(href, more string) func() {
		return func() {
			do(s, "POST", "/", `{"action":"get","items":{"href":"`+href+`","what":1}`+more+`}`, jsonBody)
		}
	}
	for _, c := range []struct {
		href, more string
		want       int
	}{
		{"/sub/", `,"visit":true`, 1},
		{"/sub/", `,"visit":false`, 0},
		{"/sub/", ``, 0},
		{"/none/", `,"visit":true`, 0},
		{"/sub/.hidden/", `,"visit":true`, 0},
		{"/../outside/", `,"visit":true`, 0},
	} {
		events := counted(t, s, get(c.href, c.more))
		if len(events) != c.want {
			t.Errorf("%s %s: %d events, want %d", c.href, c.more, len(events), c.want)
		} else if c.want == 1 && (events[0].Name != "vitrine_folder" || events[0].Params["page_location"] != "http://example.com/sub/" || events[0].Params["page_title"] != "/sub/") {
			t.Errorf("%+v", events[0])
		}
	}

	// the country is only taken from a trusted proxy
	trusted, _ := newTestServer(t, fixtureOpts{trusted: "192.0.2.1"})
	jsonBody["CF-IPCountry"] = "TW"
	for srv, want := range map[*Server]string{trusted: "TW", s: ""} {
		events := counted(t, srv, func() {
			do(srv, "POST", "/", `{"action":"get","items":{"href":"/sub/","what":1},"visit":true}`, jsonBody)
			do(srv, "GET", "/a.txt", "", map[string]string{"CF-IPCountry": "TW"})
		})
		if len(events) != 2 || events[0].Country != want || events[1].Country != want {
			t.Errorf("country %q: %+v", want, events)
		}
	}

	form := map[string]string{"Content-Type": "application/x-www-form-urlencoded"}
	events := counted(t, s, func() {
		do(s, "POST", "/", "action=download&as=anything+private.tar&type=tar&baseHref=/sub/&hrefs=", form)
		do(s, "POST", "/", "action=download&as=x&type=zip&baseHref=/&hrefs=", form)
		do(s, "POST", "/", "action=download&as=x&type=zip&baseHref=/none/&hrefs=", form)
	})
	if len(events) != 2 || events[0].Params["file_name"] != "sub.tar" || events[1].Params["file_name"] != "package.zip" || events[1].Params["page_location"] != "http://example.com/" {
		t.Errorf("packages: %+v", events)
	}
}

func TestAnalyticsLimits(t *testing.T) {
	if got := cutHref("https://a/"+strings.Repeat("%E5", 400), 1000); len(got) != 1000 && len(got) != 999 && len(got) != 998 || strings.HasSuffix(got, "%") || strings.HasSuffix(got, "%E") {
		t.Errorf("%d: ...%s", len(got), got[len(got)-5:])
	}
	for _, c := range []struct{ got, want string }{
		{cutBytes("字字字", 8), "字字"}, {cutBytes("字字字", 9), "字字字"}, {cutBytes("abc", 2), "ab"},
		{lastBytes("/字字/ab", 11), "/字字/ab"}, {lastBytes("/字字/abc", 10), "…字/abc"}, {lastBytes("/字字/abc", 9), "…/abc"},
	} {
		if c.got != c.want {
			t.Errorf("got %q, want %q", c.got, c.want)
		}
	}
	s, root := newTestServer(t, fixtureOpts{})
	for host, want := range map[string]string{
		"files.example.com:8443": "http://files.example.com:8443/a.txt", "[::1]:80": "http://[::1]:80/a.txt",
		"evil.example/x?": "/a.txt", "a b": "/a.txt", "": "/a.txt",
	} {
		r := httptest.NewRequest("GET", "/a.txt", nil)
		r.Host = host
		if got := s.eventParams(r, root+"/a.txt", false)["page_location"]; got != want {
			t.Errorf("host %q: %s", host, got)
		}
	}
}
