package metrics

import (
	"os"
	"runtime"
	runtimemetrics "runtime/metrics"
	"strconv"
	"strings"
	"time"
)

var started = time.Now()

// userHZ is the unit of the times in /proc, the same on every architecture
// that vitrine is built for.
const userHZ = 100

// Process writes the state of the program with the names that all programs
// in Go use, so existing dashboards work. What /proc tells is left out on
// other systems than Linux.
func (w *Writer) Process() {
	w.Gauge("go_goroutines", "Number of goroutines that currently exist.")
	w.Value(float64(runtime.NumGoroutine()))
	heap := []runtimemetrics.Sample{{Name: "/memory/classes/heap/objects:bytes"}}
	runtimemetrics.Read(heap)
	if heap[0].Value.Kind() == runtimemetrics.KindUint64 {
		w.Gauge("go_memstats_heap_alloc_bytes", "Number of heap bytes allocated and currently in use.")
		w.Value(float64(heap[0].Value.Uint64()))
	}
	w.Gauge("process_start_time_seconds", "Start time of the process since unix epoch in seconds.")
	w.Value(float64(started.UnixMilli()) / 1000)

	if stat, err := os.ReadFile("/proc/self/stat"); err == nil {
		if ticks, ok := cpuTicks(string(stat)); ok {
			w.Counter("process_cpu_seconds_total", "Total user and system CPU time spent in seconds, without ffmpeg and ImageMagick.")
			w.Value(float64(ticks) / userHZ)
		}
	}
	if statm, err := os.ReadFile("/proc/self/statm"); err == nil {
		if f := strings.Fields(string(statm)); len(f) > 1 {
			if pages, err := strconv.ParseInt(f[1], 10, 64); err == nil {
				w.Gauge("process_resident_memory_bytes", "Resident memory size in bytes.")
				w.Value(float64(pages * int64(os.Getpagesize())))
			}
		}
	}
	if fds, err := os.ReadDir("/proc/self/fd"); err == nil {
		w.Gauge("process_open_fds", "Number of open file descriptors.")
		w.Value(float64(max(len(fds)-1, 0))) // without the one that reads the folder
	}
}

// cpuTicks returns the user and system time in /proc/<pid>/stat. The second
// field is the name of the program in parentheses, which may have spaces.
func cpuTicks(stat string) (int64, bool) {
	i := strings.LastIndexByte(stat, ')')
	f := strings.Fields(stat[i+1:])
	if i < 0 || len(f) < 13 {
		return 0, false
	}
	user, err1 := strconv.ParseInt(f[11], 10, 64)
	system, err2 := strconv.ParseInt(f[12], 10, 64)
	return user + system, err1 == nil && err2 == nil
}
