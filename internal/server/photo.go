package server

import (
	"net/http"

	"github.com/vndroid/vitrine/internal/thumb"
)

// photoInfo returns what the camera wrote about a photo, which is nothing for
// other files. A file that may not be served gets the same answer as one that
// does not exist.
func (s *Server) photoInfo(r *http.Request, href string) (*thumb.Photo, error) {
	release, ok := s.acquireDetails(r)
	if !ok {
		return nil, &apiError{errBusy, "too many photo requests", http.StatusTooManyRequests}
	}
	defer release()

	f, size, ok := s.openDetails(href)
	if !ok {
		return nil, fail(errUnsupported, "no such file")
	}
	defer f.Close()
	photo := thumb.ReadPhoto(f, size)
	return &photo, nil
}
