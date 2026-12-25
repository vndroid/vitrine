package checksum

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func same(a, b os.FileInfo) bool { return a.Size() == b.Size() && a.ModTime().Equal(b.ModTime()) }

func write(t *testing.T, path, s string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(s), 0o600); err != nil {
		t.Fatal(err)
	}
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

func open(t *testing.T, path string) *os.File {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestService(t *testing.T) {
	path := filepath.Join(t.TempDir(), "f")
	calls := 0
	yes := func() (func(), bool) { calls++; return func() {}, true }
	no := func() (func(), bool) { return nil, false }

	s := New(same)
	want := write(t, path, "one")
	if _, err := s.Get(path, open(t, path), time.Minute, no); !errors.Is(err, ErrBusy) {
		t.Errorf("busy: %v", err)
	}
	for range 2 {
		st, err := s.Get(path, open(t, path), time.Minute, yes)
		if err != nil || st.Sum != want || st.Done != 3 {
			t.Errorf("got %+v, %v", st, err)
		}
	}
	if calls != 1 {
		t.Errorf("calculated %d times", calls)
	}
	want = write(t, path, "three")
	if st, err := s.Get(path, open(t, path), time.Minute, yes); err != nil || st.Sum != want {
		t.Errorf("a changed file: %+v, %v", st, err)
	}
}

// Nobody asks any more: the calculation is given up and can be started again.
func TestAbandoned(t *testing.T) {
	s := New(same)
	j := &job{done: make(chan struct{})}
	s.jobs["f"] = j
	j.asked.Store(time.Now().UnixNano())
	if s.abandon("f", j) {
		t.Error("given up too early")
	}
	j.asked.Store(time.Now().Add(-maxIdle - time.Second).UnixNano())
	if !s.abandon("f", j) || s.jobs["f"] != nil {
		t.Error("not given up")
	}
}

func TestChangedWhileReading(t *testing.T) {
	path := filepath.Join(t.TempDir(), "f")
	write(t, path, "abc")
	f := open(t, path)
	defer f.Close()
	info, _ := f.Stat()
	write(t, path, "abcdef")
	j := &job{info: info}
	j.asked.Store(time.Now().UnixNano())
	if _, err := New(same).sum("f", j, f); !errors.Is(err, ErrChanged) {
		t.Errorf("got %v", err)
	}
}
