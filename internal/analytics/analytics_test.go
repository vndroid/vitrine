package analytics

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

const testID, testSecret = "G-TEST123456", "s3cret/+value"

func newTestReporter(t *testing.T, h http.HandlerFunc) (*Reporter, *bytes.Buffer) {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	var log bytes.Buffer
	r := New(testSecret, func() string { return testID }, slog.New(slog.NewTextHandler(&log, nil)))
	r.Endpoint = srv.URL + "/mp/collect"
	return r, &log
}

// finish sends what is in the queue, like at the end of the program.
func finish(r *Reporter) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r.Run(ctx, time.Second)
}

func event(name string) Event {
	return Event{Name: name, Params: map[string]string{"page_location": "https://example.com/a/", "page_title": "/a/"}}
}

func TestReporterSends(t *testing.T) {
	var got []payload
	r, log := newTestReporter(t, func(w http.ResponseWriter, req *http.Request) {
		if q := req.URL.Query(); req.Method != "POST" || req.URL.Path != "/mp/collect" ||
			q.Get("measurement_id") != testID || q.Get("api_secret") != testSecret {
			t.Errorf("%s %s", req.Method, req.URL)
		}
		if ua := req.UserAgent(); ua != "vitrine" {
			t.Errorf("user agent %q", ua)
		}
		var p payload
		d := json.NewDecoder(req.Body)
		d.DisallowUnknownFields()
		if err := d.Decode(&p); err != nil {
			t.Error(err)
		}
		got = append(got, p)
		w.WriteHeader(http.StatusNoContent)
	})
	for range 60 {
		r.Add(event("vitrine_folder"))
	}
	finish(r)
	if len(got) != 3 || len(got[0].Events) != 25 || len(got[2].Events) != 10 {
		t.Fatalf("%d requests", len(got))
	}
	for _, p := range got {
		if p.ClientID != clientID || p.Consent != (consent{"DENIED", "DENIED"}) || p.Events[0].Params["page_title"] != "/a/" {
			t.Errorf("%+v", p)
		}
	}
	finish(r)
	if len(got) != 3 || log.Len() > 0 {
		t.Errorf("%d requests, log %s", len(got), log)
	}
}

// Google takes one place for all events of a request.
func TestReporterCountries(t *testing.T) {
	got := map[string]int{}
	requests := 0
	r, _ := newTestReporter(t, func(_ http.ResponseWriter, req *http.Request) {
		body, _ := io.ReadAll(req.Body)
		var p payload
		json.Unmarshal(body, &p)
		country := ""
		if p.Location != nil {
			country = p.Location.Country
		} else if bytes.Contains(body, []byte("user_location")) {
			t.Errorf("an empty place: %s", body)
		}
		got[country] += len(p.Events)
		requests++
	})
	for i := range 90 {
		ev := event("x")
		ev.Country = []string{"TW", "", "US"}[i%3]
		r.Add(ev)
	}
	finish(r)
	if got["TW"] != 30 || got["US"] != 30 || got[""] != 30 || requests != 6 {
		t.Errorf("%v in %d requests", got, requests)
	}
}

func TestReporterErrors(t *testing.T) {
	status := http.StatusInternalServerError
	r, log := newTestReporter(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) })
	try := func(want string) {
		t.Helper()
		log.Reset()
		r.Add(event("x"))
		finish(r)
		if s := log.String(); want == "" && s != "" || !strings.Contains(s, want) {
			t.Errorf("log %q, want %q", s, want)
		} else if strings.Contains(s, "s3cret") {
			t.Errorf("the secret is in the log: %s", s)
		}
	}
	try("status 500")
	try("") // the same reason is logged once
	status = http.StatusFound
	try("status 302")
	status = http.StatusNoContent
	try("counted again")
	try("")
	r.Endpoint = "http://127.0.0.1:1/mp/collect"
	try("refused")
	r.Endpoint = "http://[bad/mp/collect"
	try("can't be made")
	r.id = func() string { return Placeholder }
	try("not a measurement ID")
}

func TestReporterNeverWaits(t *testing.T) {
	block := make(chan struct{})
	r, log := newTestReporter(t, func(http.ResponseWriter, *http.Request) { <-block })
	defer close(block)
	start := time.Now()
	for range maxQueue + 7 {
		r.Add(event("x"))
	}
	if d := time.Since(start); d > time.Second {
		t.Errorf("adding took %s", d)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	start = time.Now()
	r.Run(ctx, 200*time.Millisecond)
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("the end took %s", d)
	}
	if !strings.Contains(log.String(), "events=7") {
		t.Error(log)
	}
	var off *Reporter
	off.Add(event("x"))
	off.Run(ctx, time.Second)
}

func TestValidID(t *testing.T) {
	for id, want := range map[string]bool{
		"G-ABC123XYZ9": true, Placeholder: false, "": false, "UA-12345-1": false, "G-abc123": false, "G-ABC1&x=1": false, " G-ABC123": false,
	} {
		if ValidID(id) != want {
			t.Errorf("ValidID(%q) = %v", id, !want)
		}
	}
}

// TestGoogle asks the validation server of Google whether the events are
// right. They are in no report. Run it with VITRINE_GA_VALIDATE=1.
func TestGoogle(t *testing.T) {
	if os.Getenv("VITRINE_GA_VALIDATE") == "" {
		t.Skip("needs the network")
	}
	const strict = "ENFORCE_RECOMMENDATIONS"
	check := func(behavior string, ev Event) string {
		t.Helper()
		body, _ := json.Marshal(struct {
			payload
			Behavior string `json:"validation_behavior,omitempty"`
		}{payload{clientID, consent{"DENIED", "DENIED"}, &location{"TW"}, []Event{ev}}, behavior})
		res, err := http.Post("https://www.google-analytics.com/debug/mp/collect?measurement_id="+testID+"&api_secret=test", "application/json", bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return string(b)
	}
	for _, c := range []struct {
		behavior string
		event    Event
	}{
		{strict, event("vitrine_folder")},
		{strict, Event{Name: "vitrine_download", Params: map[string]string{
			"page_location": "https://example.com/a.zip", "page_title": "…" + strings.Repeat("字", 32),
			"file_name": strings.Repeat("a", 100), "file_extension": "zip",
		}}},
		// the strict check does not know that an address can have 1000 bytes
		{"", Event{Name: "vitrine_download", Params: map[string]string{"page_location": "https://example.com/" + strings.Repeat("%E5%AD%97", 108)}}},
	} {
		if s := check(c.behavior, c.event); !strings.Contains(strings.ReplaceAll(s, " ", ""), `"validationMessages":[]`) {
			t.Errorf("refused: %s", s)
		}
	}
	if s := check(strict, Event{Name: "bad name", Params: map[string]string{}}); !strings.Contains(s, "NAME_INVALID") {
		t.Errorf("the server does not check anything: %s", s)
	}
}

// The program ends while events are on their way: the ones after them are for
// the last request, not for the one that was given up.
func TestReporterEndsWhileSending(t *testing.T) {
	arrived, got := make(chan struct{}, 1), make(chan int, 2)
	first := true
	r, _ := newTestReporter(t, func(_ http.ResponseWriter, req *http.Request) {
		var p payload
		json.NewDecoder(req.Body).Decode(&p)
		if first {
			first = false
			arrived <- struct{}{}
			<-req.Context().Done()
			return
		}
		got <- len(p.Events)
	})
	ctx, cancel := context.WithCancel(context.Background())
	r.Add(event("first"))
	done := make(chan struct{})
	go func() { r.flush(ctx); close(done) }()
	<-arrived
	r.Add(event("second"))
	cancel()
	<-done
	finish(r)
	select {
	case n := <-got:
		if n != 1 {
			t.Errorf("%d events", n)
		}
	default:
		t.Error("the event is lost")
	}
}
