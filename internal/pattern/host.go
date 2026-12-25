package pattern

import (
	"errors"
	"regexp"
	"strings"
)

var hostRE = regexp.MustCompile(`^(\*\.)?([a-z0-9]([a-z0-9-]*[a-z0-9])?\.)*[a-z0-9]([a-z0-9-]*[a-z0-9])?(:[1-9][0-9]{0,4})?$`)

// Host checks a host of "external.allowedHosts" and returns it in lower case:
// a name like "example.com" or "*.example.com", optionally with a port. It
// becomes a part of a Content-Security-Policy, where a space or a semicolon
// would add rules, and "*" would allow everything.
func Host(host string) (string, error) {
	h := strings.ToLower(host)
	name := strings.TrimPrefix(h, "*.")
	switch {
	case hostRE.MatchString(h) && len(name) <= 253:
		return h, nil
	case strings.Contains(h, "/"):
		return "", errors.New(`only the host is needed, like "example.com"`)
	case h == "*":
		return "", errors.New("this would allow every host, leave out the option instead")
	case strings.ContainsFunc(h, func(r rune) bool { return r > 0x7f }):
		return "", errors.New(`write the name in its ASCII form, like "xn--fsqu00a.com"`)
	}
	return "", errors.New(`expected a host like "example.com" or "*.example.com"`)
}
