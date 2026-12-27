package server

import (
	"io"
	"net/http"
	"runtime"
	"sync/atomic"
	"time"

	"github.com/vndroid/vitrine/internal/metrics"
)

// MetricsPath is the page of the metrics, on their own address only.
const MetricsPath = "/metrics"

// handler tells what answered a request. The metrics use these names
// instead of addresses: a list of addresses would grow without end, and tell
// the names of hidden files.
type handler int

const (
	handlerOther handler = iota
	handlerPage
	handlerListing
	handlerFile
	handlerAsset
	handlerThumbnail
	handlerPackage
	handlerHealth
	handlerAPI
	handlerAPIThumbnails
	handlerAPIDetails
	handlerAPIChecksum
	handlerAPISearch
	handlerAPILogin
	handlerAnalytics
	handlerCount
)

var handlerNames = [handlerCount]string{
	"other", "page", "listing", "file", "asset", "thumbnail", "package", "health",
	"api", "api_thumbnails", "api_details", "api_checksum", "api_search", "api_login",
	"analytics",
}

// classes of the status, by the first digit minus two
var statusClasses = [...]string{"2xx", "3xx", "4xx", "5xx"}

// pieceSize is how much of a file is sent before it is counted. A file goes
// out with a single call, so a download of an hour would otherwise count
// for nothing until its end.
const pieceSize = 1 << 20

// Metrics counts the requests of a server and shows its state in the format
// of Prometheus.
type Metrics struct {
	s         *Server
	inFlight  atomic.Int64
	aborted   metrics.Counter
	requests  [handlerCount][len(statusClasses)]metrics.Counter
	bytes     [handlerCount]metrics.Counter
	firstByte [handlerCount]metrics.Histogram
}

// NewMetrics returns the metrics of the server.
func (s *Server) NewMetrics() *Metrics { return &Metrics{s: s} }

// loginCounts are the results of logins as admin; logins that were refused
// because of too many at once are in the count of the slots.
type loginCounts struct{ success, failure, locked metrics.Counter }

// Count counts every request of next.
func (m *Metrics) Count(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mw := &meter{ResponseWriter: w, m: m, start: time.Now(), noBody: r.Method == http.MethodHead}
		m.inFlight.Add(1)
		defer func() {
			// aborted downloads panic with http.ErrAbortHandler
			p := recover()
			m.inFlight.Add(-1)
			if p == nil {
				mw.begin(http.StatusOK) // an empty answer
			} else {
				mw.begin(http.StatusInternalServerError)
			}
			m.requests[mw.handler][min(max(mw.status/100-2, 0), len(statusClasses)-1)].Inc()
			if p != nil || mw.aborted {
				m.aborted.Inc()
			}
			if p != nil {
				panic(p)
			}
		}()
		next.ServeHTTP(mw, r)
	})
}

// meter counts a response while it is sent. Like recorder it keeps
// io.ReaderFrom (sendfile) and unwraps for http.ResponseController.
type meter struct {
	http.ResponseWriter
	m       *Metrics
	start   time.Time
	handler handler
	status  int
	noBody  bool // net/http drops the body of an answer to HEAD
	aborted bool
}

// answeredBy notes what answers the request, if w counts it.
func answeredBy(w http.ResponseWriter, h handler) {
	for {
		if mw, ok := w.(*meter); ok {
			mw.handler = h
			return
		}
		u, ok := w.(interface{ Unwrap() http.ResponseWriter })
		if !ok {
			return
		}
		w = u.Unwrap()
	}
}

// begin notes the status and the time when the response starts.
func (w *meter) begin(status int) {
	if w.status == 0 && status >= http.StatusOK {
		w.status = status
		w.m.firstByte[w.handler].Observe(time.Since(w.start))
	}
}

func (w *meter) sent(n int64, err error) {
	if !w.noBody {
		w.m.bytes[w.handler].Add(n)
	}
	if err != nil {
		w.aborted = true
	}
}

func (w *meter) WriteHeader(status int) {
	w.begin(status)
	w.ResponseWriter.WriteHeader(status)
}

func (w *meter) Write(b []byte) (int, error) {
	w.begin(http.StatusOK)
	n, err := w.ResponseWriter.Write(b)
	w.sent(int64(n), err)
	return n, err
}

// ReadFrom sends a file in pieces, see pieceSize. Each of them is an
// io.LimitedReader around the file, which is what sendfile needs.
func (w *meter) ReadFrom(src io.Reader) (int64, error) {
	w.begin(http.StatusOK)
	var send func(io.Reader) (int64, error)
	if rf, ok := w.ResponseWriter.(io.ReaderFrom); ok {
		send = rf.ReadFrom
	} else {
		send = func(r io.Reader) (int64, error) { return io.Copy(w.ResponseWriter, r) }
	}
	whole, ok := src.(*io.LimitedReader)
	if !ok {
		n, err := send(src)
		w.sent(n, err)
		return n, err
	}
	var total int64
	for whole.N > 0 {
		size := min(whole.N, pieceSize)
		n, err := send(&io.LimitedReader{R: whole.R, N: size})
		total += n
		whole.N -= n
		w.sent(n, err)
		if err != nil {
			return total, err
		}
		if n < size { // the file became shorter
			w.aborted = true
			break
		}
	}
	return total, nil
}

func (w *meter) Flush() { _ = w.FlushError() }

func (w *meter) FlushError() error { return http.NewResponseController(w.ResponseWriter).Flush() }

func (w *meter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// apiHandler tells the expensive questions of the page from the others.
func apiHandler(action string, p params) handler {
	switch action {
	case "download":
		return handlerPackage
	case "login", "logout":
		return handlerAPILogin
	case "get":
		switch {
		case p.has("thumbs"):
			return handlerAPIThumbnails
		case p.has("pkg"), p.has("ar"), p.has("photo"):
			return handlerAPIDetails
		case p.has("checksum"):
			return handlerAPIChecksum
		case p.has("search"):
			return handlerAPISearch
		}
	}
	return handlerAPI
}

// ServeHTTP answers MetricsPath with the metrics.
func (m *Metrics) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.URL.Path != MetricsPath {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", metrics.ContentType)
	w.Header().Set("Cache-Control", "no-store")
	out := metrics.NewWriter(w)
	m.writeRequests(out)
	m.s.writeLimits(out)
	m.s.writeThumbnails(out)
	m.s.writeState(out)
	out.Process()
	_ = out.Flush() // who asked is gone
}

func boolValue(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

func (m *Metrics) writeRequests(out *metrics.Writer) {
	out.Counter("vitrine_http_requests_total", "Finished requests by what answered them and the class of the status. Some errors of the API have the status 200.")
	for h, name := range handlerNames {
		for c, class := range statusClasses {
			out.Value(float64(m.requests[h][c].Value()), metrics.Label{Name: "handler", Value: name}, metrics.Label{Name: "code", Value: class})
		}
	}
	out.Histogram("vitrine_http_time_to_first_byte_seconds", "Time until a response starts. How long it takes to send it depends on the client.")
	for h, name := range handlerNames {
		out.Durations(&m.firstByte[h], metrics.Label{Name: "handler", Value: name})
	}
	out.Counter("vitrine_http_response_bytes_total", "Bytes of the bodies that were sent, counted while a download runs.")
	for h, name := range handlerNames {
		out.Value(float64(m.bytes[h].Value()), metrics.Label{Name: "handler", Value: name})
	}
	out.Gauge("vitrine_http_requests_in_flight", "Requests that are being answered, with running downloads.")
	out.Value(float64(m.inFlight.Load()))
	out.Counter("vitrine_http_responses_aborted_total", "Responses that were not sent completely, mostly because the client left.")
	out.Value(float64(m.aborted.Value()))
}

func (s *Server) writeLimits(out *metrics.Writer) {
	limits := []struct {
		name  string
		slots interface {
			Active() int
			Refused() uint64
		}
	}{{"package", s.slots}, {"thumbnails", s.thumbCalls}, {"details", s.detailCalls}, {"checksum", s.checksumCalls}, {"login", s.loginSlots}, {"analytics", s.tagCalls}}
	out.Gauge("vitrine_operations_in_progress", "Expensive operations that are running.")
	for _, l := range limits {
		out.Value(float64(l.slots.Active()), metrics.Label{Name: "operation", Value: l.name})
	}
	out.Counter("vitrine_operations_refused_total", "Expensive operations that were refused, because too many were running.")
	for _, l := range limits {
		out.Value(float64(l.slots.Refused()), metrics.Label{Name: "operation", Value: l.name})
	}
	out.Counter("vitrine_admin_logins_total", "Logins as admin; locked are those refused after too many failures.")
	out.Value(float64(s.logins.success.Value()), metrics.Label{Name: "result", Value: "success"})
	out.Value(float64(s.logins.failure.Value()), metrics.Label{Name: "result", Value: "failure"})
	out.Value(float64(s.logins.locked.Value()), metrics.Label{Name: "result", Value: "locked"})
}

func (s *Server) writeThumbnails(out *metrics.Writer) {
	if s.thumb == nil {
		return
	}
	types := []struct{ name, category string }{{"image", "img"}, {"video", "mov"}, {"document", "doc"}}
	out.Counter("vitrine_thumbnail_requests_total", "Thumbnails that were in the cache, created, or could not be created.")
	for _, t := range types {
		stats, label := s.thumb.Stats(t.category), metrics.Label{Name: "type", Value: t.name}
		out.Value(float64(stats.Cached.Value()), label, metrics.Label{Name: "result", Value: "cached"})
		out.Value(float64(stats.Created.Count()), label, metrics.Label{Name: "result", Value: "created"})
		out.Value(float64(stats.Failed.Value()), label, metrics.Label{Name: "result", Value: "failed"})
	}
	out.Histogram("vitrine_thumbnail_creation_seconds", "Time to create a thumbnail, with the time in the queue.")
	for _, t := range types {
		out.Durations(&s.thumb.Stats(t.category).Created, metrics.Label{Name: "type", Value: t.name})
	}
	out.Gauge("vitrine_thumbnails_waiting", "Thumbnails that wait until others are finished.")
	out.Value(float64(s.thumb.Waiting()))
	used, limit := s.thumb.Usage()
	out.Gauge("vitrine_thumbnail_cache_bytes", "Size of the thumbnail cache.")
	out.Value(float64(used))
	out.Gauge("vitrine_thumbnail_cache_limit_bytes", "Size from which on old thumbnails are removed.")
	out.Value(float64(limit))
}

func (s *Server) writeState(out *metrics.Writer) {
	out.Gauge("vitrine_share_accessible", "1 if the shared folder can be read, like "+ReadyPath+".")
	// while another request checks the folder, its last state counts
	out.Value(boolValue(s.isReady() || s.readyState.Load() == readyYes))
	loaded, ok := s.cfg.LastLoad()
	out.Gauge("vitrine_config_last_reload_successful", "0 if the changed configuration has an error and the previous one is still used.")
	out.Value(boolValue(ok))
	out.Gauge("vitrine_config_last_reload_success_timestamp_seconds", "When the current configuration was loaded.")
	out.Value(float64(loaded.UnixMilli()) / 1000)
	out.Gauge("vitrine_build_info", "Version of the program, always 1.")
	out.Value(1, metrics.Label{Name: "version", Value: s.version}, metrics.Label{Name: "goversion", Value: runtime.Version()})
}
