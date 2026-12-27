package server

import (
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"regexp"
	"strings"
)

// ParseTrustedProxies parses a comma separated list of IPs and CIDRs.
func ParseTrustedProxies(list string) ([]netip.Prefix, error) {
	var prefixes []netip.Prefix
	for _, s := range strings.Split(list, ",") {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if strings.Contains(s, "/") {
			p, err := netip.ParsePrefix(s)
			if err != nil {
				return nil, fmt.Errorf("trusted proxy %q: %w", s, err)
			}
			prefixes = append(prefixes, p.Masked())
			continue
		}
		a, err := netip.ParseAddr(s)
		if err != nil {
			return nil, fmt.Errorf("trusted proxy %q: %w", s, err)
		}
		prefixes = append(prefixes, netip.PrefixFrom(a.Unmap(), a.Unmap().BitLen()))
	}
	return prefixes, nil
}

// hasProxyHeaders reports whether a request has the headers of a proxy.
func hasProxyHeaders(r *http.Request) bool {
	for _, h := range []string{"X-Real-IP", "X-Forwarded-For", "X-Forwarded-Proto"} {
		if r.Header.Get(h) != "" {
			return true
		}
	}
	return false
}

// client describes who sent a request, after trusted proxies.
type client struct {
	addr  netip.Addr
	https bool
	// country has two letters, region up to three characters; empty if no
	// trusted proxy tells them
	country, region string
}

var (
	reCountry = regexp.MustCompile(`^[A-Z]{2}$`)
	reRegion  = regexp.MustCompile(`^[A-Z0-9]{1,3}$`)
)

// placeOf reads where a proxy says that a visitor is: the headers of
// Cloudflare, and those that Google names for other proxies.
func placeOf(h http.Header) (country, region string) {
	for _, names := range [][2]string{{"CF-IPCountry", "CF-Region-Code"}, {"X-Forwarded-Country", "X-Forwarded-Region"}} {
		// "XX" is unknown at Cloudflare, "T1" the Tor network
		if c := h.Get(names[0]); reCountry.MatchString(c) && c != "XX" {
			if reg := h.Get(names[1]); reRegion.MatchString(reg) {
				region = reg
			}
			return c, region
		}
	}
	return "", ""
}

func (s *Server) isTrusted(a netip.Addr) bool {
	for _, p := range s.trusted {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// clientOf returns the client address and scheme. Forwarding headers
// (X-Real-IP, X-Forwarded-For, X-Forwarded-Proto) are only used when the
// direct peer is a trusted proxy.
func (s *Server) clientOf(r *http.Request) client {
	c := client{https: r.TLS != nil}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	peer, err := netip.ParseAddr(host)
	if err != nil {
		return c
	}
	c.addr = peer.Unmap()
	if len(s.trusted) == 0 && hasProxyHeaders(r) {
		s.proxyWarning.Do(func() {
			s.log.Warn("a request carries X-Real-IP, X-Forwarded-For or X-Forwarded-Proto, but no trusted proxy is set (-trusted-proxy): " +
				"the headers are ignored, so client addresses (login and download limits) and the Secure flag of the session cookie are those of the proxy")
		})
	}
	if !s.isTrusted(c.addr) {
		return c
	}

	c.country, c.region = placeOf(r.Header)
	if proto := r.Header.Get("X-Forwarded-Proto"); proto != "" {
		c.https = strings.EqualFold(strings.TrimSpace(proto), "https")
	}
	if a, err := netip.ParseAddr(strings.TrimSpace(r.Header.Get("X-Real-IP"))); err == nil {
		c.addr = a.Unmap()
		return c
	}
	// rightmost address that is not a trusted proxy
	hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(hops) - 1; i >= 0; i-- {
		a, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
		if err != nil {
			break
		}
		c.addr = a.Unmap()
		if !s.isTrusted(c.addr) {
			break
		}
	}
	return c
}

// ClientID identifies a client for rate limits; IPv6 clients are grouped
// by /64 since a single client usually controls a whole /64.
func ClientID(a netip.Addr) string {
	if !a.IsValid() {
		return ""
	}
	if a.Is6() {
		p, _ := a.Prefix(64)
		return p.String()
	}
	return a.String()
}
