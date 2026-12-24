package server

import (
	"errors"
	"net/http"

	"github.com/vndroid/vitrine/internal/arcinfo"
)

// how many files and folders of an archive are listed by default
const defaultMaxArcFiles = 1000

// arcInfo returns the list of files in a zip, 7z or rar archive. A file that
// may not be served gets the same answer as one that is no archive.
func (s *Server) arcInfo(r *http.Request, href string) (*arcinfo.List, error) {
	release, ok := s.acquireDetails(r)
	if !ok {
		return nil, &apiError{errBusy, "too many archive requests", http.StatusTooManyRequests}
	}
	defer release()

	f, size, ok := s.openDetails(href)
	if !ok {
		return nil, fail(errUnsupported, arcinfo.ErrFormat.Error())
	}
	defer f.Close()
	list, err := arcinfo.Read(f, size, max(s.cfg.Int("preview-ar.maxFiles", defaultMaxArcFiles), 0))
	switch {
	case errors.Is(err, arcinfo.ErrEncrypted):
		return nil, fail(errArcEncrypted, err.Error())
	case err != nil:
		return nil, fail(errUnsupported, arcinfo.ErrFormat.Error())
	}
	return list, nil
}
