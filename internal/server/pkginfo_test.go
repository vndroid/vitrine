package server

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vndroid/vitrine/internal/pkginfo"
)

// apk returns an Alpine package.
func apk(info string) string {
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	w := tar.NewWriter(z)
	w.WriteHeader(&tar.Header{Name: ".PKGINFO", Mode: 0o644, Size: int64(len(info))})
	io.WriteString(w, info)
	w.Close()
	z.Close()
	return b.String()
}

// deb returns a Debian package without files.
func deb(control string) string {
	var b bytes.Buffer
	w := tar.NewWriter(&b)
	w.WriteHeader(&tar.Header{Name: "control", Mode: 0o644, Size: int64(len(control))})
	io.WriteString(w, control)
	w.Close()
	return fmt.Sprintf("!<arch>\n%-48s%-10d`\n%s", "control.tar", b.Len(), b.String())
}

func TestAPIPkg(t *testing.T) {
	s, root := newTestServer(t, fixtureOpts{base: "/files"})
	pkg := apk("pkgname = hello\npkgver = 1.0-r0\nsize = 4096\ndepend = musl\n")
	deb := deb("Package: hello\nVersion: 1.0-r0\nOE: hello\n")
	for name, content := range map[string]string{
		"hello #1.apk":                pkg,
		"yocto.ipk":                   deb,
		"yocto.OPK":                   deb,
		"debian.deb":                  deb,
		"arch-1:1.0-1-any.pkg.tar.gz": apk("pkgname = hello\npkgbase = hello\npkgver = 1:1.0-1\n"),
		"app.apk":                     "PK\x03\x04 a zip file",
		"next.apk":                    "ADBz compressed",
		"broken.apk":                  pkg[:20],
		".hidden.apk":                 pkg,
		"site/hello.apk":              pkg, // the folder has an index
		"../outside/hello.apk":        pkg,
		"sub/.hidden/hello.apk":       pkg,
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	os.Symlink("../outside/hello.apk", filepath.Join(root, "link.apk"))
	os.Symlink(".hidden.apk", filepath.Join(root, "link-hidden.apk"))

	body := func(href string) string {
		rec := do(s, "POST", "/files/", `{"action":"get","pkg":`+href+`}`, map[string]string{"Content-Type": "application/json"})
		return strings.TrimSpace(rec.Body.String())
	}
	var res struct{ Pkg pkginfo.Info }
	got := body(`"/files/hello%20%231.apk"`)
	if err := json.Unmarshal([]byte(got), &res); err != nil || res.Pkg.Format != "apk" || res.Pkg.Name != "hello" ||
		res.Pkg.Version != "1.0-r0" || res.Pkg.Size != 4096 || len(res.Pkg.Relations) != 1 {
		t.Errorf("package = %s, %v", got, err)
	}

	// the same content is an ipk of Yocto or a deb, the name tells which
	for name, want := range map[string]string{"yocto.ipk": "ipk", "yocto.OPK": "ipk", "debian.deb": "deb", "arch-1:1.0-1-any.pkg.tar.gz": "pacman"} {
		res.Pkg = pkginfo.Info{}
		if err := json.Unmarshal([]byte(body(`"/files/`+name+`"`)), &res); err != nil || res.Pkg.Name != "hello" || res.Pkg.Format != want {
			t.Errorf("%s = %+v, %v, want %s", name, res.Pkg, err, want)
		}
	}

	for href, want := range map[string]string{
		`"/files/app.apk"`:    errPkgAndroid,
		`"/files/next.apk"`:   errPkgVersion,
		`"/files/a.txt"`:      errUnsupported,
		`["/files/next.apk"]`: errIllegalParam,
	} {
		if got := body(href); !strings.Contains(got, want) || strings.Contains(got, `"pkg"`) {
			t.Errorf("%s = %s, want %s", href, got, want)
		}
	}

	// a file that may not be served must not differ from a missing one
	missing := body(`"/files/missing.apk"`)
	for _, href := range []string{
		"/files/broken.apk", "/files/sub/", "/files/", "/", "/hello.apk",
		"/files/.hidden.apk", "/files/sub/.hidden/hello.apk", "/files/site/hello.apk",
		"/files/link.apk", "/files/link-hidden.apk", "/files/file-out",
		"/files/../outside/hello.apk", "/files/%2e%2e/outside/hello.apk", "/files/..%2foutside/hello.apk",
	} {
		if got := body(`"` + href + `"`); got != missing || !strings.Contains(got, errUnsupported) {
			t.Errorf("%q = %s, want %s", href, got, missing)
		}
	}
}

func TestAPIPkgDisabled(t *testing.T) {
	s, root := newTestServer(t, fixtureOpts{options: `{"preview-pkg": {"enabled": false}}`})
	os.WriteFile(filepath.Join(root, "x.apk"), []byte(apk("pkgname = x\n")), 0o644)
	if res := post(t, s, `{"action":"get","pkg":"/x.apk"}`); res["err"] != errDisabled || res["pkg"] != nil {
		t.Errorf("disabled = %v", res)
	}
}

func TestAPIPkgLimits(t *testing.T) {
	s, root := newTestServer(t, fixtureOpts{})
	os.WriteFile(filepath.Join(root, "x.apk"), []byte(apk("pkgname = x\n")), 0o644)
	body := `{"action":"get","pkg":"/x.apk"}`

	// httptest requests come from 192.0.2.1: occupy its two slots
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
		if res := post(t, s, body); res["pkg"] == nil {
			t.Fatalf("after the release = %v", res)
		}
	}
}
