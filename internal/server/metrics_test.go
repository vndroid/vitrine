package server

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// scrape returns the samples of the metrics by name and labels.
func scrape(t *testing.T, m *Metrics) map[string]float64 {
	t.Helper()
	rec := do(m, "GET", MetricsPath, "", nil)
	if ct := rec.Header().Get("Content-Type"); rec.Code != 200 || ct != "text/plain; version=0.0.4; charset=utf-8" {
		t.Fatalf("metrics = %d %q", rec.Code, ct)
	}
	out := map[string]float64{}
	for line := range strings.Lines(rec.Body.String()) {
		if strings.HasPrefix(line, "#") {
			continue
		}
		i := strings.LastIndexByte(line, ' ')
		v, err := strconv.ParseFloat(strings.TrimSpace(line[i+1:]), 64)
		if err != nil {
			t.Fatalf("line %q: %v", line, err)
		}
		if _, twice := out[line[:i]]; twice {
			t.Errorf("%s appears twice", line[:i])
		}
		out[line[:i]] = v
	}
	return out
}

func requestsOf(handler, code string) string {
	return `vitrine_http_requests_total{handler="` + handler + `",code="` + code + `"}`
}

func TestMetricsTellWhatAnswered(t *testing.T) {
	asJSON := map[string]string{"Content-Type": "application/json"}
	asForm := map[string]string{"Content-Type": "application/x-www-form-urlencoded"}
	for _, c := range []struct {
		method, target, body string
		header               map[string]string
		handler, code        string
	}{
		{"GET", "/", "", nil, "page", "2xx"},
		{"GET", "/-/admin", "", nil, "page", "2xx"},
		{"GET", "/?json", "", nil, "listing", "2xx"},
		{"GET", "/a.txt", "", nil, "file", "2xx"},
		{"GET", "/a.txt", "", map[string]string{"Range": "bytes=0-1"}, "file", "2xx"},
		{"GET", "/site/", "", nil, "file", "2xx"},
		{"GET", "/sub", "", nil, "file", "3xx"},
		{"GET", "/.secret", "", nil, "file", "4xx"},
		{"GET", "/_vitrine/public/js/scripts.js", "", nil, "asset", "2xx"},
		{"GET", "/_vitrine/x", "", nil, "asset", "4xx"},
		{"GET", "/_vitrine/thumbs/x.jpg", "", nil, "thumbnail", "4xx"},
		{"GET", "/-/healthy", "", nil, "health", "2xx"},
		{"GET", "/-/x", "", nil, "other", "4xx"},
		{"BREW", "/a.txt", "", nil, "other", "4xx"},
		{"POST", "/", `{"action":"get","items":{"href":"/","what":1}}`, asJSON, "api", "2xx"},
		{"POST", "/", `{"action":"get","thumbs":[{}]}`, asJSON, "api_thumbnails", "2xx"},
		{"POST", "/", `{"action":"get","pkg":"/a.txt"}`, asJSON, "api_details", "2xx"},
		{"POST", "/", `{"action":"get","photo":"/a.txt"}`, asJSON, "api_details", "2xx"},
		{"POST", "/", `{"action":"get","ar":"/a.txt"}`, asJSON, "api_details", "2xx"},
		{"POST", "/", `{"action":"get","checksum":"/a.txt"}`, asJSON, "api_checksum", "2xx"},
		{"POST", "/", `{"action":"get","search":{"href":"/","pattern":"a"}}`, asJSON, "api_search", "2xx"},
		{"POST", "/", `{"action":"login","pass":"x"}`, asJSON, "api_login", "2xx"},
		{"POST", "/", `{"action":"something"}`, asJSON, "api", "2xx"},
		{"POST", "/", `{}`, asJSON, "api", "2xx"},
		{"POST", "/", "action=download&as=x.tar&type=tar&baseHref=/&hrefs=", asForm, "package", "2xx"},
	} {
		s, _ := newTestServer(t, fixtureOpts{})
		m := s.NewMetrics()
		// the access log is inside, as in the program
		h := m.Count(s.AccessLog(s, slog.New(slog.DiscardHandler)))
		rec := do(h, c.method, c.target, c.body, c.header)
		got := scrape(t, m)
		name := c.method + " " + c.target + " " + c.body
		for key, v := range got {
			if strings.HasPrefix(key, "vitrine_http_requests_total") && v != 0 && key != requestsOf(c.handler, c.code) {
				t.Errorf("%s: counted as %s", name, key)
			}
		}
		if got[requestsOf(c.handler, c.code)] != 1 {
			t.Errorf("%s: not counted as %s %s", name, c.handler, c.code)
		}
		if n := got[`vitrine_http_response_bytes_total{handler="`+c.handler+`"}`]; n != float64(rec.Body.Len()) {
			t.Errorf("%s: %g bytes instead of %d", name, n, rec.Body.Len())
		}
		if n := got[`vitrine_http_time_to_first_byte_seconds_count{handler="`+c.handler+`"}`]; n != 1 {
			t.Errorf("%s: %g times until the first byte", name, n)
		}
		if got["vitrine_http_requests_in_flight"] != 0 || got["vitrine_http_responses_aborted_total"] != 0 {
			t.Errorf("%s: in flight %g, aborted %g", name, got["vitrine_http_requests_in_flight"], got["vitrine_http_responses_aborted_total"])
		}
	}
}

// Nobody can add samples or read names by asking for something: the labels
// come from the program only.
func TestMetricsDoNotGrow(t *testing.T) {
	s, _ := newTestServer(t, fixtureOpts{base: "/files"})
	m := s.NewMetrics()
	h := m.Count(s)
	before := len(scrape(t, m))
	for i := range 200 {
		n := strconv.Itoa(i)
		do(h, "GET", "/files/private-"+n+".txt", "", map[string]string{"User-Agent": "private-" + n})
		do(h, "PRIVATE"+n, "/files/", "", nil)
		do(h, "POST", "/files/", `{"action":"private-`+n+`"}`, map[string]string{"Content-Type": "application/json"})
	}
	if after := len(scrape(t, m)); after != before {
		t.Errorf("%d samples became %d", before, after)
	}
	if body := do(m, "GET", MetricsPath, "", nil).Body.String(); regexp.MustCompile(`(?i)private|192\.0\.2\.1|\.txt`).MatchString(body) {
		t.Errorf("a request can be read in\n%s", body)
	}
}

func TestMetricsPage(t *testing.T) {
	s, _ := newTestServer(t, fixtureOpts{})
	m := s.NewMetrics()
	for target, want := range map[string]int{"/": 404, "/a.txt": 404, "/metrics/": 404, "/-/admin": 404, "/metrics?x=1": 200} {
		if rec := do(m, "GET", target, "", nil); rec.Code != want {
			t.Errorf("GET %s = %d, want %d", target, rec.Code, want)
		}
	}
	if rec := do(m, "POST", MetricsPath, "", nil); rec.Code != 405 || rec.Header().Get("Allow") != "GET, HEAD" {
		t.Errorf("POST = %d", rec.Code)
	}
	// and nothing of it on the address of the share
	for _, target := range []string{"/metrics", "/-/metrics"} {
		if rec := do(m.Count(s), "GET", target, "", nil); rec.Code != 404 {
			t.Errorf("GET %s of the share = %d", target, rec.Code)
		}
	}
}

func TestMetricsHeadHasNoBytes(t *testing.T) {
	s, _ := newTestServer(t, fixtureOpts{})
	m := s.NewMetrics()
	h := m.Count(s)
	for _, target := range []string{"/", "/a.txt", "/x", "/-/healthy"} {
		do(h, "HEAD", target, "", nil)
	}
	for key, v := range scrape(t, m) {
		if strings.HasPrefix(key, "vitrine_http_response_bytes_total") && v != 0 {
			t.Errorf("%s = %g", key, v)
		}
	}
}

// A download counts while it runs, and as aborted when the client leaves.
func TestMetricsFollowADownload(t *testing.T) {
	s, root := newTestServer(t, fixtureOpts{})
	const size = 64 << 20
	if err := os.WriteFile(filepath.Join(root, "big.bin"), make([]byte, size), 0o644); err != nil {
		t.Fatal(err)
	}
	m := s.NewMetrics()
	srv := httptest.NewServer(m.Count(s))
	defer srv.Close()
	const sent = `vitrine_http_response_bytes_total{handler="file"}`
	wait := func(what string, ok func(map[string]float64) bool) {
		t.Helper()
		for range 500 {
			if ok(scrape(t, m)) {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("never: %s", what)
	}

	conn, err := net.Dial("tcp", srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close() // or the server waits for it when a check fails
	conn.(*net.TCPConn).SetReadBuffer(64 << 10)
	io.WriteString(conn, "GET /big.bin HTTP/1.1\r\nHost: x\r\n\r\n")
	if _, err := io.CopyN(io.Discard, conn, 24<<20); err != nil {
		t.Fatal(err)
	}
	wait("bytes of a running download", func(got map[string]float64) bool {
		return got[sent] >= 20<<20 && got[sent] < size && got["vitrine_http_requests_in_flight"] == 1 && got[requestsOf("file", "2xx")] == 0
	})
	conn.Close()
	wait("end of an aborted download", func(got map[string]float64) bool {
		return got["vitrine_http_responses_aborted_total"] == 1 && got["vitrine_http_requests_in_flight"] == 0 && got[requestsOf("file", "2xx")] == 1
	})

	before := scrape(t, m)[sent]
	res, err := http.Get(srv.URL + "/big.bin")
	if err != nil {
		t.Fatal(err)
	}
	n, err := io.Copy(io.Discard, res.Body)
	res.Body.Close()
	if n != size || err != nil {
		t.Fatalf("got %d bytes, %v", n, err)
	}
	wait("a complete download", func(got map[string]float64) bool {
		return got[sent]-before == size && got["vitrine_http_responses_aborted_total"] == 1
	})
}

func TestMetricsAndPanics(t *testing.T) {
	s, _ := newTestServer(t, fixtureOpts{})
	m := s.NewMetrics()
	h := m.Count(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/late" {
			io.WriteString(w, "x")
		}
		panic(http.ErrAbortHandler)
	}))
	for _, target := range []string{"/early", "/late"} {
		func() {
			defer func() {
				if recover() != http.ErrAbortHandler {
					t.Errorf("%s: the panic was swallowed", target)
				}
			}()
			do(h, "GET", target, "", nil)
		}()
	}
	got := scrape(t, m)
	if got[requestsOf("other", "5xx")] != 1 || got[requestsOf("other", "2xx")] != 1 || got["vitrine_http_responses_aborted_total"] != 2 || got["vitrine_http_requests_in_flight"] != 0 {
		t.Errorf("after two panics: %v", got)
	}
}

func TestMetricsOfThumbnails(t *testing.T) {
	s, root := newTestServer(t, fixtureOpts{})
	var buf bytes.Buffer
	png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 32, 32)))
	os.WriteFile(filepath.Join(root, "pic.png"), buf.Bytes(), 0o644)
	m := s.NewMetrics()
	ask := func(name string) {
		post(t, s, `{"action":"get","thumbs":[{"type":"img","href":"/`+name+`","width":240,"height":240}]}`)
	}
	ask("pic.png")
	ask("pic.png")
	ask("pic.png")
	ask("sub/b.jpg")   // no image
	ask("missing.png") // nothing was tried

	// as many as one client may have, and one more
	for range maxThumbCallsPerClient {
		release, _ := s.thumbCalls.Acquire("192.0.2.1", maxThumbCalls, maxThumbCallsPerClient)
		defer release()
	}
	do(s, "POST", "/", `{"action":"get","thumbs":[{}]}`, map[string]string{"Content-Type": "application/json"})

	got := scrape(t, m)
	for key, want := range map[string]float64{
		`vitrine_thumbnail_requests_total{type="image",result="created"}`: 1,
		`vitrine_thumbnail_requests_total{type="image",result="cached"}`:  2,
		`vitrine_thumbnail_requests_total{type="image",result="failed"}`:  1,
		`vitrine_thumbnail_requests_total{type="video",result="created"}`: 0,
		`vitrine_thumbnail_creation_seconds_count{type="image"}`:          1,
		`vitrine_thumbnails_waiting`:                                      0,
		`vitrine_operations_in_progress{operation="thumbnails"}`:          maxThumbCallsPerClient,
		`vitrine_operations_refused_total{operation="thumbnails"}`:        1,
		`vitrine_operations_refused_total{operation="package"}`:           0,
	} {
		if got[key] != want {
			t.Errorf("%s = %g, want %g", key, got[key], want)
		}
	}
	if used, limit := got["vitrine_thumbnail_cache_bytes"], got["vitrine_thumbnail_cache_limit_bytes"]; used <= 0 || limit <= used {
		t.Errorf("cache: %g of %g bytes", used, limit)
	}
}

func TestMetricsOfLogins(t *testing.T) {
	s := loginServer(t, "")
	m := s.NewMetrics()
	postAs(s, `{"action":"login","pass":"pw"}`, nil)
	for range 6 {
		postAs(s, `{"action":"login","pass":"bad"}`, nil)
	}
	got := scrape(t, m)
	for result, want := range map[string]float64{"success": 1, "failure": 5, "locked": 1} {
		if n := got[`vitrine_admin_logins_total{result="`+result+`"}`]; n != want {
			t.Errorf("%s = %g, want %g", result, n, want)
		}
	}
}

func TestMetricsOfTheState(t *testing.T) {
	s, root := newTestServer(t, fixtureOpts{options: "{}"})
	m := s.NewMetrics()
	state := func() (share, config float64) {
		got := scrape(t, m)
		return got["vitrine_share_accessible"], got["vitrine_config_last_reload_successful"]
	}
	if share, config := state(); share != 1 || config != 1 {
		t.Errorf("at the start: %g %g", share, config)
	}
	loaded, _ := s.cfg.LastLoad()

	conf := filepath.Join(filepath.Dir(s.extDir), "options.json")
	os.WriteFile(conf, []byte("{broken"), 0o644)
	if s.cfg.Reload() == nil {
		t.Fatal("a broken file was accepted")
	}
	os.Rename(root, root+".gone")
	if share, config := state(); share != 0 || config != 0 {
		t.Errorf("with a broken file and no folder: %g %g", share, config)
	}
	if at, _ := s.cfg.LastLoad(); !at.Equal(loaded) {
		t.Error("a failed attempt changed the time")
	}

	os.WriteFile(conf, []byte("{}"), 0o644)
	os.Rename(root+".gone", root)
	time.Sleep(2 * time.Millisecond)
	if err := s.cfg.Reload(); err != nil {
		t.Fatal(err)
	}
	if share, config := state(); share != 1 || config != 1 {
		t.Errorf("afterwards: %g %g", share, config)
	}
	if at, _ := s.cfg.LastLoad(); !at.After(loaded) {
		t.Error("the time of the configuration did not change")
	}
	// a check that another request started does not count as a failure
	s.readyBusy.Store(true)
	defer s.readyBusy.Store(false)
	if share, _ := state(); share != 1 {
		t.Error("a running check counts as no access")
	}
}

// The middleware must not hide what the handlers need of the connection.
func TestMetricsKeepTheController(t *testing.T) {
	s, _ := newTestServer(t, fixtureOpts{})
	m := s.NewMetrics()
	errs := make(chan error, 2)
	srv := httptest.NewServer(m.Count(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c := http.NewResponseController(w)
		errs <- c.SetWriteDeadline(time.Now().Add(time.Minute))
		errs <- c.Flush()
	})))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", srv.URL, nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	for range 2 {
		if err := <-errs; err != nil {
			t.Error(err)
		}
	}
}
