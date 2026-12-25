package server

import (
	"errors"
	"net/http"
	"time"

	"github.com/vndroid/vitrine/internal/checksum"
)

// files that are read for a checksum at the same time, globally and per client
const (
	maxChecksums          = 2
	maxChecksumsPerClient = 1
	// an answer comes after this time at the latest, with the progress
	checksumWait = time.Second
)

// checksum returns the SHA-256 of a file, or how much of it is read. A file
// that may not be served gets the same answer as one that does not exist.
func (s *Server) checksum(r *http.Request, href string) (*checksum.State, error) {
	path, err := s.tree.ToPath(href)
	if err != nil {
		return nil, fail(errUnsupported, "no such file")
	}
	f, ok := s.tree.OpenManagedFile(path)
	if !ok {
		return nil, fail(errUnsupported, "no such file")
	}
	client := ClientID(s.clientOf(r).addr)
	state, err := s.checksums.Get(path, f, checksumWait, func() (func(), bool) {
		return s.checksumCalls.Acquire(client, maxChecksums, maxChecksumsPerClient)
	})
	switch {
	case errors.Is(err, checksum.ErrBusy):
		return nil, &apiError{errBusy, "too many checksum requests", http.StatusTooManyRequests}
	case errors.Is(err, checksum.ErrChanged):
		return nil, fail(errFileChanged, "the file changed")
	case err != nil:
		return nil, fail(errFailed, "the file can't be read")
	}
	return &state, nil
}
