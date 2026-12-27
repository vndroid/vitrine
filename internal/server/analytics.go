package server

import (
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/vndroid/vitrine/internal/analytics"
)

// Names of the events that the server sends to Google Analytics. They differ
// from those of the script ("page_view", "file_download"), so nothing is
// counted twice in one number.
const (
	eventFolder   = "vitrine_folder"
	eventDownload = "vitrine_download"
)

// reBot finds crawlers by their user agent. Programs like curl and apt are no
// bots: they download packages. The "u" is for the phones of Cubot.
var reBot = regexp.MustCompile(`(?i)(^|[^u])bot([/ ;)-]|$)|crawl|spider|slurp|facebookexternalhit`)

// isVisit reports whether a visitor asked for something: no crawler, and
// not a browser that loads it in advance.
func isVisit(r *http.Request) bool {
	return !strings.Contains(r.Header.Get("Sec-Purpose")+r.Header.Get("Purpose"), "prefetch") &&
		!reBot.MatchString(r.UserAgent())
}

// isDownload reports whether a file is downloaded or opened in a tab of its
// own. What the page loads for previews, subtitles or README.md is none. Programs
// and old browsers don't say what they need a file for.
func isDownload(r *http.Request) bool {
	if r.Method != http.MethodGet || !isVisit(r) {
		return false
	}
	switch mode := r.Header.Get("Sec-Fetch-Mode"); mode {
	case "":
		return true
	case "navigate":
		switch r.Header.Get("Sec-Fetch-Dest") {
		case "iframe", "frame", "embed", "object":
			return false
		}
		return true
	default:
		return false
	}
}

// serveCounted serves a shared file and counts the download, once for
// each file and not for every part of it.
func (s *Server) serveCounted(w http.ResponseWriter, r *http.Request, f *os.File, path string) {
	if s.analytics == nil || !isDownload(r) {
		s.serveFile(w, r, f)
		return
	}
	rec := &recorder{ResponseWriter: w}
	s.serveFile(rec, r, f)
	counts := false
	switch rec.status {
	case http.StatusOK:
		counts = true
	case http.StatusPartialContent:
		counts = strings.HasPrefix(w.Header().Get("Content-Range"), "bytes 0-")
	case http.StatusNotModified:
		// a visitor opens a file that the browser has from its preview; a
		// program that only looks for a newer file gets nothing
		counts = r.Header.Get("Sec-Fetch-Mode") == "navigate"
	}
	if counts {
		s.countDownload(r, path, filepath.Base(path), false)
	}
}

// countFolder counts that the page shows another folder.
func (s *Server) countFolder(r *http.Request, href string) {
	if s.analytics == nil || !isVisit(r) {
		return
	}
	path, err := s.tree.ToPath(href)
	if err != nil || !s.tree.IsManagedPath(path) {
		return
	}
	if params := s.eventParams(r, path, true); params != nil {
		s.analytics.Add(analytics.Event{Name: eventFolder, Params: params, Country: s.clientOf(r).country})
	}
}

// countPackage counts a package made of files in a folder. Its name comes from
// the folder, not from the client, who could send any text.
func (s *Server) countPackage(r *http.Request, href, ext string) {
	if s.analytics == nil || !isVisit(r) {
		return
	}
	path, err := s.tree.ToPath(href)
	if err != nil {
		return
	}
	name := "package"
	if path != s.tree.Root() {
		name = filepath.Base(path)
	}
	s.countDownload(r, path, name+ext, true)
}

func (s *Server) countDownload(r *http.Request, path, name string, isFolder bool) {
	if params := s.eventParams(r, path, isFolder); params != nil {
		params["file_name"] = lastBytes(name, maxValue)
		if ext := strings.TrimPrefix(filepath.Ext(name), "."); ext != "" {
			params["file_extension"] = cutBytes(strings.ToLower(ext), maxValue)
		}
		s.analytics.Add(analytics.Event{Name: eventDownload, Params: params, Country: s.clientOf(r).country})
	}
}

// eventParams returns the address and the name of a file or folder, within
// the limits of Google Analytics: longer values would be refused.
func (s *Server) eventParams(r *http.Request, path string, isFolder bool) map[string]string {
	href, ok := s.tree.ToHref(path, isFolder)
	if !ok {
		return nil
	}
	title, err := unescape(href)
	if err != nil {
		return nil
	}
	location := href
	// the client sends the host: only one that is a name or an address
	if reHost.MatchString(r.Host) {
		scheme := "http://"
		if s.clientOf(r).https {
			scheme = "https://"
		}
		location = scheme + r.Host + href
	}
	return map[string]string{"page_location": cutHref(location, maxLocation), "page_title": lastBytes(title, maxValue)}
}

var reHost = regexp.MustCompile(`^([A-Za-z0-9.-]{1,253}|\[[0-9A-Fa-f:.]{2,45}\])(:\d{1,5})?$`)

// Limits of Google Analytics. They count bytes: a Chinese character has three.
const (
	maxValue    = 100
	maxLocation = 1000
)

func cutBytes(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

// lastBytes shortens a name or a path from the left: its end says more.
func lastBytes(s string, n int) string {
	if len(s) <= n {
		return s
	}
	const mark = "…"
	i := len(s) - n + len(mark)
	for i < len(s) && !utf8.RuneStart(s[i]) {
		i++
	}
	return mark + s[i:]
}

// cutHref shortens an address, but not in the middle of an escaped character.
func cutHref(s string, n int) string {
	if len(s) <= n {
		return s
	}
	s = s[:n]
	if i := strings.LastIndexByte(s, '%'); i >= n-2 {
		s = s[:i]
	}
	return s
}
