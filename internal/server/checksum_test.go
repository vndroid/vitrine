package server

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAPIChecksum(t *testing.T) {
	s, root := newTestServer(t, fixtureOpts{base: "/files"})
	os.WriteFile(filepath.Join(root, "empty.bin"), nil, 0o644)
	os.Symlink("../outside/secret.txt", filepath.Join(root, "link-out"))
	os.Symlink(".secret", filepath.Join(root, "link-hidden"))
	body := func(href string) string {
		rec := do(s, "POST", "/files/", `{"action":"get","checksum":`+href+`}`, map[string]string{"Content-Type": "application/json"})
		return strings.TrimSpace(rec.Body.String())
	}
	sum := func(s string) string {
		h := sha256.Sum256([]byte(s))
		return hex.EncodeToString(h[:])
	}
	for href, want := range map[string]string{
		`"/files/a.txt"`:             `{"checksum":{"size":11,"done":11,"sum":"` + sum("hello world") + `"}}`,
		`"/files/my%20file%231.txt"`: sum("1"),
		`"/files/empty.bin"`:         sum(""),
		`["/files/a.txt"]`:           errIllegalParam,
	} {
		if got := body(href); !strings.Contains(got, want) {
			t.Errorf("%s = %s, want %s", href, got, want)
		}
	}

	// a file that may not be served must not differ from a missing one
	missing := body(`"/files/missing"`)
	for _, href := range []string{
		"/files/", "/files/sub/", "/", "/a.txt", "/files/.secret", "/files/sub/.hidden/c.md",
		"/files/link-out", "/files/link-hidden", "/files/../outside/secret.txt", "/files/%2e%2e/outside/secret.txt",
		"/files/_vitrine/public/js/scripts.js",
	} {
		if got := body(`"` + href + `"`); got != missing || !strings.Contains(got, errUnsupported) {
			t.Errorf("%s = %s, a missing file is %s", href, got, missing)
		}
	}

	off, _ := newTestServer(t, fixtureOpts{options: `{"checksum": {"enabled": false}}`})
	rec := do(off, "POST", "/", `{"action":"get","checksum":"/a.txt"}`, map[string]string{"Content-Type": "application/json"})
	if !strings.Contains(rec.Body.String(), errDisabled) {
		t.Errorf("switched off: %s", rec.Body.String())
	}
}
