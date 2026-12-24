package server

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vndroid/vitrine/internal/arcinfo"
)

func zipOf(names ...string) string {
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, name := range names {
		w.Create(name)
	}
	w.Close()
	return buf.String()
}

func TestAPIArchive(t *testing.T) {
	s, root := newTestServer(t, fixtureOpts{base: "/files", options: `{"preview-ar": {"enabled": true, "maxFiles": 2}}`})
	two := zipOf("dir/", "dir/<b>.txt")
	for name, content := range map[string]string{
		"two #1.zip":          two,
		"three.zip":           zipOf("a", "b", "c"),
		"broken.zip":          two[:20],
		"secret.rar":          "Rar!\x1a\x07\x01\x00" + "\x00\x00\x00\x00\x02\x04\x00",
		".hidden.zip":         two,
		"site/two.zip":        two, // the folder has an index
		"../outside/two.zip":  two,
		"sub/.hidden/two.zip": two,
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	os.Symlink("../outside/two.zip", filepath.Join(root, "link.zip"))
	os.Symlink(".hidden.zip", filepath.Join(root, "link-hidden.zip"))

	body := func(href string) string {
		rec := do(s, "POST", "/files/", `{"action":"get","ar":`+href+`}`, map[string]string{"Content-Type": "application/json"})
		return strings.TrimSpace(rec.Body.String())
	}
	var res struct{ Ar arcinfo.List }
	got := body(`"/files/two%20%231.zip"`)
	if err := json.Unmarshal([]byte(got), &res); err != nil || res.Ar.Format != "zip" || res.Ar.Total != 2 ||
		len(res.Ar.Entries) != 2 || !res.Ar.Entries[0].Dir || res.Ar.Entries[1].Name != "dir/<b>.txt" {
		t.Errorf("archive = %s, %v", got, err)
	}

	for href, want := range map[string]string{
		`"/files/three.zip"`:  `{"ar":{"format":"zip","total":3}}`,
		`"/files/secret.rar"`: errArcEncrypted,
		`"/files/a.txt"`:      errUnsupported,
		`["/files/two.zip"]`:  errIllegalParam,
	} {
		if got := body(href); !strings.Contains(got, want) || strings.Contains(got, "entries") {
			t.Errorf("%s = %s, want %s", href, got, want)
		}
	}

	// a file that may not be served must not differ from a missing one
	missing := body(`"/files/missing.zip"`)
	for _, href := range []string{
		"/files/broken.zip", "/files/sub/", "/files/", "/", "/three.zip",
		"/files/.hidden.zip", "/files/sub/.hidden/two.zip", "/files/site/two.zip",
		"/files/link.zip", "/files/link-hidden.zip", "/files/file-out",
		"/files/../outside/two.zip", "/files/%2e%2e/outside/two.zip", "/files/..%2foutside/two.zip",
	} {
		if got := body(`"` + href + `"`); got != missing || !strings.Contains(got, errUnsupported) {
			t.Errorf("%q = %s, want %s", href, got, missing)
		}
	}
}

func TestAPIArchiveOptions(t *testing.T) {
	for options, want := range map[string]string{
		`{"preview-ar": {"enabled": false}}`:                 errDisabled,
		`{"preview-ar": {"enabled": true}}`:                  `"entries"`,
		`{"preview-ar": {"enabled": true, "maxFiles": 0}}`:   `{"format":"zip","total":1}`,
		`{"preview-ar": {"enabled": true, "maxFiles": -5}}`:  `{"format":"zip","total":1}`,
		`{"preview-ar": {"enabled": true, "maxFiles": "1"}}`: `"entries"`,
	} {
		s, root := newTestServer(t, fixtureOpts{options: options})
		os.WriteFile(filepath.Join(root, "x.zip"), []byte(zipOf("x")), 0o644)
		rec := do(s, "POST", "/", `{"action":"get","ar":"/x.zip"}`, map[string]string{"Content-Type": "application/json"})
		if got := rec.Body.String(); !strings.Contains(got, want) {
			t.Errorf("%s = %s, want %s", options, got, want)
		}
	}
}

// packages and archives share the limit
func TestAPIArchiveLimits(t *testing.T) {
	s, root := newTestServer(t, fixtureOpts{})
	os.WriteFile(filepath.Join(root, "x.zip"), []byte(zipOf("x")), 0o644)
	body := `{"action":"get","ar":"/x.zip"}`

	var releases []func()
	for range maxDetailCallsPerClient {
		release, _ := s.detailCalls.Acquire("192.0.2.1", maxDetailCalls, maxDetailCallsPerClient)
		releases = append(releases, release)
	}
	rec := do(s, "POST", "/", body, map[string]string{"Content-Type": "application/json"})
	if rec.Code != 429 || !strings.Contains(rec.Body.String(), errBusy) {
		t.Errorf("busy client = %d %s", rec.Code, rec.Body.String())
	}
	for _, release := range releases {
		release()
	}
	for range 2 * maxDetailCalls { // every call has to free its slot
		if res := post(t, s, body); res["ar"] == nil {
			t.Fatalf("after the release = %v", res)
		}
	}
}
