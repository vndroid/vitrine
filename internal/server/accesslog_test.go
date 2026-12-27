package server

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

type logBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *logBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *logBuffer) entries(t *testing.T) []map[string]any {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(l.buf.String()), "\n") {
		if line == "" {
			continue
		}
		var e map[string]any
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			t.Fatalf("log line %q: %v", line, err)
		}
		out = append(out, e)
	}
	return out
}

func TestAccessLog(t *testing.T) {
	s, _ := newTestServer(t, fixtureOpts{trusted: "127.0.0.1"})
	logs := &logBuffer{}
	ts := httptest.NewServer(s.AccessLog(s, slog.New(slog.NewJSONHandler(logs, nil))))
	defer ts.Close()

	get := func(path string, header map[string]string) {
		req, _ := http.NewRequest("GET", ts.URL+path, nil)
		for k, v := range header {
			req.Header.Set(k, v)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
	}
	get("/a.txt", map[string]string{"X-Real-IP": "203.0.113.7", "User-Agent": "test-agent"})
	get("/missing", nil)
	get("/a.txt", map[string]string{"Range": "bytes=0-4"})

	e := logs.entries(t)
	if len(e) != 3 {
		t.Fatalf("entries = %d", len(e))
	}
	want := []struct {
		client string
		status float64
		bytes  float64
	}{
		{"203.0.113.7", 200, 11},
		{"127.0.0.1", 404, -1},
		{"127.0.0.1", 206, 5},
	}
	for i, w := range want {
		if e[i]["msg"] != "request" || e[i]["client"] != w.client || e[i]["status"] != w.status {
			t.Errorf("entry %d = %v", i, e[i])
		}
		if w.bytes >= 0 && e[i]["bytes"] != w.bytes {
			t.Errorf("entry %d bytes = %v, want %v", i, e[i]["bytes"], w.bytes)
		}
	}
	if e[0]["ua"] != "test-agent" || e[0]["path"] != "/a.txt" || e[0]["method"] != "GET" {
		t.Errorf("entry 0 = %v", e[0])
	}
}

// The country is only there if a trusted proxy tells it, so its absence shows
// that the header does not arrive.
func TestAccessLogCountry(t *testing.T) {
	for _, c := range []struct {
		trusted string
		header  map[string]string
		want    any
	}{
		{"192.0.2.1", map[string]string{"CF-IPCountry": "TW"}, "TW"},
		{"192.0.2.1", map[string]string{"X-Forwarded-Country": "DE", "X-Real-IP": "203.0.113.7"}, "DE"},
		{"192.0.2.1", nil, nil},
		{"192.0.2.1", map[string]string{"CF-IPCountry": "XX"}, nil},
		{"192.0.2.1", map[string]string{"CF-IPCountry": "TW status=500"}, nil},
		{"", map[string]string{"CF-IPCountry": "TW"}, nil},
		{"198.51.100.1", map[string]string{"CF-IPCountry": "TW"}, nil},
	} {
		s, _ := newTestServer(t, fixtureOpts{trusted: c.trusted})
		logs := &logBuffer{}
		req := httptest.NewRequest("GET", "/a.txt", nil) // from 192.0.2.1
		for k, v := range c.header {
			req.Header.Set(k, v)
		}
		s.AccessLog(s, slog.New(slog.NewJSONHandler(logs, nil))).ServeHTTP(httptest.NewRecorder(), req)
		e := logs.entries(t)
		if len(e) != 1 || e[0]["country"] != c.want || e[0]["status"] != float64(200) {
			t.Errorf("trusted %q, %v: %v, want the country %v", c.trusted, c.header, e, c.want)
		}
		if _, ok := e[0]["country"]; ok != (c.want != nil) {
			t.Errorf("%v: an unknown country is left out, got %v", c.header, e[0])
		}
	}
}

func TestAccessLogAbortedRequest(t *testing.T) {
	s, _ := newTestServer(t, fixtureOpts{})
	logs := &logBuffer{}
	aborting := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "100")
		w.Write([]byte("partial"))
		panic(http.ErrAbortHandler)
	})
	ts := httptest.NewServer(s.AccessLog(aborting, slog.New(slog.NewJSONHandler(logs, nil))))
	defer ts.Close()
	resp, err := http.Get(ts.URL + "/x")
	if err == nil {
		_, err = io.ReadAll(resp.Body)
		resp.Body.Close()
	}
	if err == nil {
		t.Error("the client must see the aborted response")
	}
	e := logs.entries(t)
	if len(e) != 1 || e[0]["aborted"] != true || e[0]["bytes"] != float64(7) {
		t.Errorf("entries = %v", e)
	}
}
