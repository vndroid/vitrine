package server

import (
	"slices"
	"strings"

	"github.com/vndroid/vitrine/internal/pattern"
)

// documentCSP is the policy of a shared file that a browser opens as a
// document (HTML, SVG, XML): a sandbox without scripts, and with
// "external.allowedHosts" only these other hosts for pictures, styles and
// fonts. The hosts are never for scripts: with one that runs, the policy
// could not keep the content of the file from being sent away.
func (s *Server) documentCSP() string {
	csp := "sandbox; " + frameAncestors
	if hosts, isSet := s.cfg.AllowedHosts(); isSet {
		csp += "; default-src " + sources("'self' 'unsafe-inline' data: blob:", hosts) +
			"; script-src 'none'; object-src 'none'; frame-src 'self' data: blob:"
	}
	return csp
}

// pageCSP is the policy of the page of a folder, which shows Markdown files.
// The script of the page already leaves out what they load from other hosts,
// but it can't see where an allowed host redirects to.
func (s *Server) pageCSP() string {
	hosts, isSet := s.cfg.AllowedHosts()
	if !isSet {
		return frameAncestors
	}
	hosts = slices.Concat(hosts, s.analyticsHosts())
	return frameAncestors + "; img-src " + sources("'self' data: blob:", hosts) +
		"; media-src " + sources("'self' data: blob:", hosts)
}

// analyticsHosts returns the hosts of the analytics tools that are switched
// on: they can send their numbers as the address of a picture.
func (s *Server) analyticsHosts() (hosts []string) {
	if s.cfg.Bool("google-tag-id.enabled", false) {
		hosts = append(hosts, "*.google-analytics.com", "*.googletagmanager.com")
	}
	if s.cfg.Bool("piwik-analytics.enabled", false) {
		name, _, _ := strings.Cut(s.cfg.String("piwik-analytics.baseURL", ""), "/")
		if host, err := pattern.Host(name); err == nil {
			hosts = append(hosts, host)
		}
	}
	return hosts
}

func sources(own string, hosts []string) string {
	return strings.Join(append([]string{own}, hosts...), " ")
}
