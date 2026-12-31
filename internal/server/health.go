package server

import (
	"io"
	"net/http"
	"os"
	"time"
)

// readyTimeout bounds the check of the shared folder: a lost network mount
// may block instead of failing (a variable for tests).
var readyTimeout = 2 * time.Second

const (
	readyUnknown int32 = iota
	readyYes
	readyNo
)

// probe answers a health request: a fixed text without any details.
func (s *Server) probe(w http.ResponseWriter, r *http.Request, status int, text string) {
	h := w.Header()
	h.Set("Content-Type", "text/plain; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		io.WriteString(w, text)
	}
}

// checkRoot lists the first entry of the shared folder.
func (s *Server) checkRoot() error {
	if s.rootCheck != nil {
		return s.rootCheck()
	}
	f, err := os.Open(s.tree.Root())
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := f.Readdirnames(1); err != nil && err != io.EOF {
		return err
	}
	return nil
}

// readyCheck is a check of the shared folder that is running.
type readyCheck struct {
	started time.Time
	done    chan struct{}
	err     error // when done
}

// isReady reports whether the shared folder is accessible. Only one check
// runs at a time, so a blocked mount can't pile up goroutines: probes that
// come meanwhile wait for its result, but not longer than the first one.
// Changes of the state are logged, the probes themselves are not.
func (s *Server) isReady() bool {
	check := s.startReadyCheck()
	timer := time.NewTimer(readyTimeout - time.Since(check.started))
	defer timer.Stop()
	select {
	case <-check.done:
		if check.err != nil {
			s.noteReady(readyNo, check.err)
			return false
		}
		s.noteReady(readyYes, nil)
		return true
	case <-timer.C:
		s.noteReady(readyNo, os.ErrDeadlineExceeded)
		return false
	}
}

// startReadyCheck returns the check that is running, or a new one.
func (s *Server) startReadyCheck() *readyCheck {
	s.readyMu.Lock()
	defer s.readyMu.Unlock()
	if s.readyCheck != nil {
		return s.readyCheck
	}
	check := &readyCheck{started: time.Now(), done: make(chan struct{})}
	s.readyCheck = check
	go func() {
		check.err = s.checkRoot()
		s.readyMu.Lock()
		s.readyCheck = nil
		s.readyMu.Unlock()
		close(check.done)
	}()
	return check
}

func (s *Server) noteReady(state int32, err error) {
	prev := s.readyState.Swap(state)
	switch {
	case prev == state:
	case state == readyNo:
		s.log.Warn("shared folder not accessible, /-/ready answers 503", "err", err)
	case prev == readyNo:
		s.log.Info("shared folder accessible again, /-/ready answers 200")
	}
}

// isProbe reports whether the request is one of the health endpoints.
func (s *Server) isProbe(r *http.Request) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	rel, ok := s.relToBase(r.URL.EscapedPath())
	return ok && (rel == HealthyPath || rel == ReadyPath)
}
