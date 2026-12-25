// Package metrics counts events and writes them in the text format of
// Prometheus. It only has what vitrine needs: the labels are fixed in the
// program, so there is no registry and nothing can grow with the requests.
package metrics

import (
	"bufio"
	"io"
	"math"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// ContentType is the type of the text format.
const ContentType = "text/plain; version=0.0.4; charset=utf-8"

// Counter only goes up. The zero value is ready to use.
type Counter struct{ n atomic.Uint64 }

// Inc adds one.
func (c *Counter) Inc() { c.n.Add(1) }

// Add adds n, which may not be negative.
func (c *Counter) Add(n int64) {
	if n > 0 {
		c.n.Add(uint64(n))
	}
}

// Value returns the count.
func (c *Counter) Value() uint64 { return c.n.Load() }

// bounds are the upper limits of the buckets of a [Histogram] in seconds:
// from a page out of the memory to the thumbnail of a large video.
var bounds = [...]float64{0.005, 0.025, 0.1, 0.5, 2.5, 10, 60}

// Histogram counts durations. The zero value is ready to use.
type Histogram struct {
	buckets [len(bounds) + 1]atomic.Uint64
	sum     atomic.Int64 // nanoseconds
}

// Observe adds a duration.
func (h *Histogram) Observe(d time.Duration) {
	i, seconds := 0, d.Seconds()
	for i < len(bounds) && seconds > bounds[i] {
		i++
	}
	h.buckets[i].Add(1)
	h.sum.Add(int64(d))
}

// Count returns how many durations there are.
func (h *Histogram) Count() uint64 {
	var n uint64
	for i := range h.buckets {
		n += h.buckets[i].Load()
	}
	return n
}

// Label is a name with its value.
type Label struct{ Name, Value string }

// Writer writes metrics. Every family is started once, its samples follow.
type Writer struct {
	w    *bufio.Writer
	name string
}

// NewWriter returns a writer; call Flush at the end.
func NewWriter(w io.Writer) *Writer { return &Writer{w: bufio.NewWriter(w)} }

// Flush writes the rest and returns the first error.
func (w *Writer) Flush() error { return w.w.Flush() }

// Counter starts a family of counters.
func (w *Writer) Counter(name, help string) { w.family(name, "counter", help) }

// Gauge starts a family of values that go up and down.
func (w *Writer) Gauge(name, help string) { w.family(name, "gauge", help) }

// Histogram starts a family of histograms.
func (w *Writer) Histogram(name, help string) { w.family(name, "histogram", help) }

var helpEscaper = strings.NewReplacer(`\`, `\\`, "\n", `\n`)
var valueEscaper = strings.NewReplacer(`\`, `\\`, "\n", `\n`, `"`, `\"`)

func (w *Writer) family(name, typ, help string) {
	w.name = name
	w.w.WriteString("# HELP " + name + " ")
	helpEscaper.WriteString(w.w, help)
	w.w.WriteString("\n# TYPE " + name + " " + typ + "\n")
}

// Value writes a sample of the current family.
func (w *Writer) Value(v float64, labels ...Label) { w.sample("", v, labels) }

// Durations writes the histogram h of the current family.
func (w *Writer) Durations(h *Histogram, labels ...Label) {
	// the sum first: a duration that is added meanwhile is in the count, too
	sum := time.Duration(h.sum.Load()).Seconds()
	withBound := append(append(make([]Label, 0, len(labels)+1), labels...), Label{Name: "le"})
	var n uint64
	for i := range h.buckets {
		n += h.buckets[i].Load()
		bound := math.Inf(1)
		if i < len(bounds) {
			bound = bounds[i]
		}
		withBound[len(labels)].Value = format(bound)
		w.sample("_bucket", float64(n), withBound)
	}
	w.sample("_sum", sum, labels)
	w.sample("_count", float64(n), labels)
}

func (w *Writer) sample(suffix string, v float64, labels []Label) {
	w.w.WriteString(w.name + suffix)
	for i, l := range labels {
		if i == 0 {
			w.w.WriteByte('{')
		} else {
			w.w.WriteByte(',')
		}
		w.w.WriteString(l.Name + `="`)
		valueEscaper.WriteString(w.w, l.Value)
		w.w.WriteByte('"')
	}
	if len(labels) > 0 {
		w.w.WriteByte('}')
	}
	w.w.WriteString(" " + format(v) + "\n")
}

// format writes whole numbers without an exponent, so counts of bytes stay
// readable. Infinity is "+Inf", as the format wants it.
func format(v float64) string {
	if v == math.Trunc(v) && math.Abs(v) < 1<<53 {
		return strconv.FormatInt(int64(v), 10)
	}
	return strconv.FormatFloat(v, 'g', -1, 64)
}
