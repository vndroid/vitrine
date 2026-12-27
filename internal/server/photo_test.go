package server

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAPIPhoto(t *testing.T) {
	// a TIFF file with one folder: the model of the camera
	photo := []byte("II*\x00\x08\x00\x00\x00\x01\x00\x10\x01\x02\x00")
	photo = binary.LittleEndian.AppendUint32(photo, 6)
	photo = binary.LittleEndian.AppendUint32(photo, 26)
	photo = append(photo, "\x00\x00\x00\x00X-T4\x00\x00"...)

	s, root := newTestServer(t, fixtureOpts{base: "/files"})
	for name, data := range map[string][]byte{
		"my photo.tif": photo, ".hidden.tif": photo, "../outside/photo.tif": photo, "cut.tif": photo[:12], "empty.jpg": nil,
	} {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(name)), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	os.Symlink("../outside/photo.tif", filepath.Join(root, "link-out.tif"))
	os.Symlink(".hidden.tif", filepath.Join(root, "link-hidden.tif"))
	body := func(href string) string {
		rec := do(s, "POST", "/files/", `{"action":"get","photo":`+href+`}`, map[string]string{"Content-Type": "application/json"})
		return strings.TrimSpace(rec.Body.String())
	}
	for href, want := range map[string]string{
		`"/files/my%20photo.tif"`:   `{"photo":{"camera":"X-T4"}}`,
		`"/files/a.txt"`:            `{"photo":{}}`,
		`"/files/cut.tif"`:          `{"photo":{}}`,
		`"/files/empty.jpg"`:        `{"photo":{}}`,
		`["/files/my%20photo.tif"]`: errIllegalParam,
	} {
		if got := body(href); !strings.Contains(got, want) {
			t.Errorf("%s = %s, want %s", href, got, want)
		}
	}

	// a file that may not be served must not differ from a missing one
	missing := body(`"/files/missing.tif"`)
	for _, href := range []string{
		"/files/", "/files/.hidden.tif", "/files/link-out.tif", "/files/link-hidden.tif", "/files/../outside/photo.tif", "/my%20photo.tif",
	} {
		if got := body(`"` + href + `"`); got != missing || !strings.Contains(got, errUnsupported) {
			t.Errorf("%s = %s, a missing file is %s", href, got, missing)
		}
	}

	for _, options := range []string{`{"preview-img": {"photoInfo": false}}`, `{"preview-img": {"enabled": false}}`} {
		off, _ := newTestServer(t, fixtureOpts{options: options})
		rec := do(off, "POST", "/", `{"action":"get","photo":"/a.txt"}`, map[string]string{"Content-Type": "application/json"})
		if !strings.Contains(rec.Body.String(), errDisabled) {
			t.Errorf("%s: %s", options, rec.Body.String())
		}
	}
}
