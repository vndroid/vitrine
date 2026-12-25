package metrics

import (
	"errors"
	"math"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestTextFormat(t *testing.T) {
	var c Counter
	c.Inc()
	c.Add(1 << 41)
	c.Add(-5) // never goes down
	var h Histogram
	for _, d := range []time.Duration{time.Millisecond, 5 * time.Millisecond, 200 * time.Millisecond, time.Hour} {
		h.Observe(d)
	}
	var out strings.Builder
	w := NewWriter(&out)
	w.Counter("bytes_total", "Line one\nand a \\.")
	w.Value(float64(c.Value()))
	w.Gauge("info", `Help with "quotes".`)
	w.Value(0.25, Label{"a", "x"}, Label{"b", "back\\slash \"quoted\"\nnew"})
	w.Histogram("seconds", "Times.")
	w.Durations(&h, Label{"type", "x"})
	if err := w.Flush(); err != nil {
		t.Fatal(err)
	}
	want := `# HELP bytes_total Line one\nand a \\.
# TYPE bytes_total counter
bytes_total 2199023255553
# HELP info Help with "quotes".
# TYPE info gauge
info{a="x",b="back\\slash \"quoted\"\nnew"} 0.25
# HELP seconds Times.
# TYPE seconds histogram
seconds_bucket{type="x",le="0.005"} 2
seconds_bucket{type="x",le="0.025"} 2
seconds_bucket{type="x",le="0.1"} 2
seconds_bucket{type="x",le="0.5"} 3
seconds_bucket{type="x",le="2.5"} 3
seconds_bucket{type="x",le="10"} 3
seconds_bucket{type="x",le="60"} 3
seconds_bucket{type="x",le="+Inf"} 4
seconds_sum{type="x"} 3600.206
seconds_count{type="x"} 4
`
	if out.String() != want {
		t.Errorf("got\n%s\nwant\n%s", out.String(), want)
	}
	if h.Count() != 4 {
		t.Errorf("Count = %d", h.Count())
	}
}

func TestFormat(t *testing.T) {
	for v, want := range map[float64]string{
		0: "0", 1: "1", -3: "-3", 0.005: "0.005", 1 << 50: "1125899906842624",
		1e300: "1e+300", math.Inf(1): "+Inf", math.Inf(-1): "-Inf",
	} {
		if got := format(v); got != want {
			t.Errorf("format(%g) = %s, want %s", v, got, want)
		}
	}
	if got := format(math.NaN()); got != "NaN" {
		t.Errorf("format(NaN) = %s", got)
	}
}

type brokenWriter struct{}

func (brokenWriter) Write([]byte) (int, error) { return 0, errors.New("gone") }

func TestFlushReportsErrors(t *testing.T) {
	w := NewWriter(brokenWriter{})
	w.Process()
	if w.Flush() == nil {
		t.Error("error of the writer was lost")
	}
}

func TestConcurrentUse(t *testing.T) {
	var c Counter
	var h Histogram
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for i := range 1000 {
				c.Inc()
				h.Observe(time.Duration(i) * time.Millisecond)
				if i%100 == 0 {
					w := NewWriter(&strings.Builder{})
					w.Histogram("x", "x")
					w.Durations(&h)
				}
			}
		})
	}
	wg.Wait()
	if c.Value() != 8000 || h.Count() != 8000 {
		t.Errorf("counted %d and %d", c.Value(), h.Count())
	}
}

func TestProcess(t *testing.T) {
	var out strings.Builder
	w := NewWriter(&out)
	w.Process()
	w.Flush()
	names := []string{"go_goroutines", "go_memstats_heap_alloc_bytes", "process_start_time_seconds"}
	if runtime.GOOS == "linux" {
		names = append(names, "process_cpu_seconds_total", "process_resident_memory_bytes", "process_open_fds")
	}
	for _, name := range names {
		if !strings.Contains(out.String(), "\n"+name+" ") {
			t.Errorf("%s is missing in\n%s", name, out.String())
		}
	}
}

func TestCPUTicks(t *testing.T) {
	const fields = " S 1 1 1 0 -1 4194560 100 200 0 0 123 45 6 7 20 0 8 0 100 1 2"
	for _, name := range []string{"vitrine", "a b", "x) R 9 9 (y"} {
		if n, ok := cpuTicks("42 (" + name + ")" + fields); !ok || n != 168 {
			t.Errorf("%q: %d %v", name, n, ok)
		}
	}
	for _, stat := range []string{"", "42", "42 (x)", "42 (x) S 1 2", "42 (x) S 1 1 1 0 -1 1 1 2 0 0 a b 6"} {
		if _, ok := cpuTicks(stat); ok {
			t.Errorf("%q accepted", stat)
		}
	}
}
