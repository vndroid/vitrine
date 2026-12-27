package server

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/vndroid/vitrine/internal/analytics"
)

// TagPrefix is the address, below the base path, of the script of Google
// Analytics and of what it sends, if "google-tag-id.proxy" is on. vitrine
// passes them on to the entry that Google has for this ("Google tag gateway").
// The script reads its own path from the answer of Google, so all requests
// have to keep their path.
const TagPrefix = "/-/ga/"

const (
	maxTagRequest    = 256 << 10
	maxTagAnswer     = 4 << 20 // the script has 0.5 MB
	maxTagCalls      = 32
	maxTagPerClient  = 8
	tagTimeout       = 10 * time.Second
	maxTagRedirects  = 3
	tagContentPolicy = "sandbox; default-src 'none'; " + frameAncestors
)

// reTagPath is what may follow the prefix, like "" and "ga/g/c".
var reTagPath = regexp.MustCompile(`^[A-Za-z0-9_-]{0,40}(/[A-Za-z0-9_-]{0,40}){0,6}$`)

// tagTypes are the types that the script needs. Everything else becomes plain
// text: a page of another server must not get the rights of this one.
var tagTypes = map[string]bool{
	"application/javascript": true, "text/javascript": true, "application/json": true, "image/gif": true, "text/plain": true,
}

// tagHost is the host of Google for a measurement ID.
func tagHost(id string) string { return "https://" + id + ".fps.goog" }

func newTagClient() *http.Client {
	return &http.Client{
		Timeout: tagTimeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			first := via[0]
			if len(via) > maxTagRedirects || first.Method != http.MethodGet ||
				req.URL.Scheme != first.URL.Scheme || req.URL.Host != first.URL.Host {
				return http.ErrUseLastResponse
			}
			return nil
		},
	}
}

// tagID returns the measurement ID if requests are passed on to Google.
func (s *Server) tagID() (string, bool) {
	id := s.cfg.String("google-tag-id.id", "")
	return id, s.cfg.Bool("google-tag-id.enabled", false) && s.cfg.Bool("google-tag-id.proxy", false) && analytics.ValidID(id)
}

// serveTag answers a request below TagPrefix with what Google answers. It
// returns false if the request is not for it.
func (s *Server) serveTag(w http.ResponseWriter, r *http.Request) bool {
	rel, ok := s.relToBase(r.URL.EscapedPath())
	if !ok {
		return false
	}
	rest, ok := strings.CutPrefix(rel, TagPrefix)
	if !ok {
		return false
	}
	id, ok := s.tagID()
	if !ok {
		return false
	}
	answeredBy(w, handlerAnalytics)
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return true
	}
	// only for the ID of this site
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || !reTagPath.MatchString(rest) || !isOnly(query["id"], id) || !isOnly(query["tid"], id) {
		s.notFound(w)
		return true
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxTagRequest+1))
	if err != nil || len(body) > maxTagRequest {
		http.Error(w, "request too large", http.StatusRequestEntityTooLarge)
		return true
	}
	c := s.clientOf(r)
	release, ok := s.tagCalls.Acquire(ClientID(c.addr), maxTagCalls, maxTagPerClient)
	if !ok {
		http.Error(w, "too many requests", http.StatusTooManyRequests)
		return true
	}
	defer release()

	res, data, err := s.askGoogle(r, id, c, body)
	if err != nil {
		// a visitor who leaves the page is no failure
		if r.Context().Err() == nil && s.tagFailing.CompareAndSwap(false, true) {
			s.log.Warn("google analytics: the script or its requests can't be passed on", "err", analytics.Reason(err))
		}
		http.Error(w, "bad gateway", http.StatusBadGateway)
		return true
	}
	if s.tagFailing.CompareAndSwap(true, false) {
		s.log.Info("google analytics: the script and its requests are passed on again")
	}
	h := w.Header()
	h.Set("Content-Security-Policy", tagContentPolicy)
	h.Set("Cache-Control", "no-store")
	for _, name := range []string{"Cache-Control", "Content-Encoding"} {
		if v := res.Header.Get(name); v != "" {
			h.Set(name, v)
		}
	}
	h.Set("Vary", "Accept-Encoding")
	if len(data) > 0 {
		contentType := res.Header.Get("Content-Type")
		if media, _, err := mime.ParseMediaType(contentType); err != nil || !tagTypes[media] {
			contentType = "text/plain; charset=utf-8"
		}
		h.Set("Content-Type", contentType)
	}
	w.WriteHeader(res.StatusCode)
	w.Write(data)
	return true
}

// isOnly reports whether a parameter is missing or has just this value.
func isOnly(values []string, want string) bool {
	return len(values) == 0 || len(values) == 1 && values[0] == want
}

// askGoogle passes a request on. Of its headers Google only gets what it gets
// without a proxy, too: no cookies, because one of them is the session of the
// admin, and only the origin of the page.
func (s *Server) askGoogle(r *http.Request, id string, c client, body []byte) (*http.Response, []byte, error) {
	target := s.tagHost(id) + r.URL.EscapedPath()
	if r.URL.RawQuery != "" {
		target += "?" + r.URL.RawQuery
	}
	ctx, cancel := context.WithTimeout(r.Context(), tagTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, r.Method, target, bytes.NewReader(body))
	if err != nil {
		return nil, nil, errors.New("the request can't be made")
	}
	for _, name := range []string{"User-Agent", "Accept-Encoding", "Content-Type", "Origin"} {
		req.Header[name] = r.Header[name]
	}
	if u, err := url.Parse(r.Header.Get("Referer")); err == nil && u.Host != "" {
		req.Header.Set("Referer", u.Scheme+"://"+u.Host+"/")
	}
	// Google asks for the address and the place: it would take the ones of
	// this server otherwise
	if c.addr.IsValid() && c.addr.IsGlobalUnicast() && !c.addr.IsPrivate() {
		req.Header.Set("X-Forwarded-For", c.addr.String())
	}
	if c.country != "" {
		req.Header.Set("X-Forwarded-Country", c.country)
		if c.region != "" {
			req.Header.Set("X-Forwarded-Region", c.region)
		}
	}
	res, err := s.tagClient.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, maxTagAnswer+1))
	switch {
	case err != nil:
		return nil, nil, err
	case len(data) > maxTagAnswer:
		return nil, nil, errors.New("the answer is too large")
	case res.StatusCode < 200 || res.StatusCode >= 300 && res.StatusCode < 400 || res.StatusCode >= 500:
		return nil, nil, fmt.Errorf("google answers with status %d", res.StatusCode)
	}
	return res, data, nil
}
