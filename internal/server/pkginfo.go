package server

import (
	"errors"
	"net/http"

	"github.com/vndroid/vitrine/internal/pkginfo"
)

// package reads in progress, globally and per client
const (
	maxPkgCalls          = 4
	maxPkgCallsPerClient = 2
)

// pkgInfo returns the metadata of an rpm, deb or apk package. A file that
// may not be served gets the same answer as one that is no package.
func (s *Server) pkgInfo(r *http.Request, href string) (*pkginfo.Info, error) {
	release, ok := s.pkgCalls.Acquire(ClientID(s.clientOf(r).addr), maxPkgCalls, maxPkgCallsPerClient)
	if !ok {
		return nil, &apiError{errBusy, "too many package requests", http.StatusTooManyRequests}
	}
	defer release()

	info, err := s.readPkg(href)
	switch {
	case errors.Is(err, pkginfo.ErrAndroid):
		return nil, fail(errPkgAndroid, err.Error())
	case errors.Is(err, pkginfo.ErrVersion):
		return nil, fail(errPkgVersion, err.Error())
	case err != nil:
		return nil, fail(errUnsupported, pkginfo.ErrFormat.Error())
	}
	return info, nil
}

func (s *Server) readPkg(href string) (*pkginfo.Info, error) {
	path, err := s.tree.ToPath(href)
	if err != nil {
		return nil, err
	}
	f, ok := s.tree.OpenManagedFile(path)
	if !ok {
		return nil, pkginfo.ErrFormat
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	return pkginfo.Read(f, fi.Size())
}
