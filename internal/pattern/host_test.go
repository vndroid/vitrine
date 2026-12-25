package pattern

import (
	"strings"
	"testing"
)

func TestHost(t *testing.T) {
	for in, want := range map[string]string{
		"example.com":         "example.com",
		"Img.Shields.IO":      "img.shields.io",
		"*.example.com":       "*.example.com",
		"*.example.com:8443":  "*.example.com:8443",
		"localhost":           "localhost",
		"192.168.1.10:8080":   "192.168.1.10:8080",
		"a-b.xn--fsqu00a.com": "a-b.xn--fsqu00a.com",
	} {
		if got, err := Host(in); err != nil || got != want {
			t.Errorf("Host(%q) = %q, %v", in, got, err)
		}
	}
	// everything else could add something to the policy or allow too much
	for _, in := range []string{
		"", "*", "*.", "**.example.com", "a.*.com", "*example.com", "example.*", ".example.com", "example.com.",
		"example.com;", "example.com; script-src *", "a.com b.com", "a.com,b.com", "a.com\nb.com", "a.com\n", " a.com",
		"https://example.com", "https:", "data:", "example.com/path", "//example.com", "user@example.com",
		"'self'", "'unsafe-inline'", "'none'", "example.com:0", "example.com:", "example.com:*", "example.com:123456",
		"-a.com", "a-.com", "a..com", "a_b.com", "例子.com", "[::1]", "a.com\x00", strings.Repeat("a.", 130) + "com",
	} {
		if got, err := Host(in); err == nil {
			t.Errorf("Host(%q) = %q, want an error", in, got)
		}
	}
}
