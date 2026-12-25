package config

import "github.com/vndroid/vitrine/internal/pattern"

// MaxAllowedHosts limits "external.allowedHosts": the hosts are sent in the
// header of every page, and proxies refuse headers that are too large.
const MaxAllowedHosts = 50

// allowedHosts returns the hosts that files may load something from, and
// whether there is a list at all: without one the limits are the usual ones.
// Whatever is wrong is left out, so a mistake never allows more: a value that
// is no list is an empty one.
func allowedHosts(options map[string]any) (hosts []string, isSet bool) {
	external, present := options["external"]
	if !present || external == nil {
		return nil, false
	}
	hosts = []string{}
	m, ok := external.(map[string]any)
	if !ok {
		return hosts, true
	}
	list := m["allowedHosts"]
	if list == nil {
		return nil, false
	}
	items, _ := list.([]any)
	for _, item := range items {
		s, _ := item.(string)
		if host, err := pattern.Host(s); err == nil && len(hosts) < MaxAllowedHosts {
			hosts = append(hosts, host)
		}
	}
	return hosts, true
}

// AllowedHosts returns the usable hosts of "external.allowedHosts", and
// whether the option is set.
func (c *Config) AllowedHosts() (hosts []string, isSet bool) {
	s := c.snap()
	return s.allowedHosts, s.allowedHosts != nil
}
