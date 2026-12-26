package server

import (
	"errors"
	"net/http"
	"os"
	"path"
	"strings"

	"github.com/vndroid/vitrine/internal/pkginfo"
)

// packages and archives that are read at the same time, globally and per client
const (
	maxDetailCalls          = 4
	maxDetailCallsPerClient = 2
)

func (s *Server) acquireDetails(r *http.Request) (release func(), ok bool) {
	return s.detailCalls.Acquire(ClientID(s.clientOf(r).addr), maxDetailCalls, maxDetailCallsPerClient)
}

// openDetails opens a file to read the details in it, if it may be served.
func (s *Server) openDetails(href string) (*os.File, int64, bool) {
	p, err := s.tree.ToPath(href)
	if err != nil {
		return nil, 0, false
	}
	f, ok := s.tree.OpenManagedFile(p)
	if !ok {
		return nil, 0, false
	}
	fi, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, 0, false
	}
	return f, fi.Size(), true
}

// pkgInfo returns the metadata of an rpm, deb, apk, ipk or pacman package. A file
// that may not be served gets the same answer as one that is no package.
func (s *Server) pkgInfo(r *http.Request, href string) (*pkginfo.Info, error) {
	release, ok := s.acquireDetails(r)
	if !ok {
		return nil, &apiError{errBusy, "too many package requests", http.StatusTooManyRequests}
	}
	defer release()

	f, size, ok := s.openDetails(href)
	if !ok {
		return nil, fail(errUnsupported, pkginfo.ErrFormat.Error())
	}
	defer f.Close()
	info, err := pkginfo.Read(f, size)
	switch {
	case errors.Is(err, pkginfo.ErrAndroid):
		return nil, fail(errPkgAndroid, err.Error())
	case errors.Is(err, pkginfo.ErrVersion):
		return nil, fail(errPkgVersion, err.Error())
	case err != nil:
		return nil, fail(errUnsupported, pkginfo.ErrFormat.Error())
	}
	// Yocto makes an ipk like a deb, only the name tells the difference
	if ext := strings.ToLower(path.Ext(href)); info.Format == "deb" && (ext == ".ipk" || ext == ".opk") {
		info.Format = "ipk"
	}
	return info, nil
}
