package server

import (
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
)

// Every address of a frontend file in a page carries the version of the
// program, so a CDN that caches by address fetches the files again after an
// upgrade.
func TestAssetsCarryTheVersion(t *testing.T) {
	s, _ := newTestServer(t, fixtureOpts{})
	for _, target := range []string{"/", "/-/admin"} {
		body := do(s, "GET", target, "", nil).Body.String()
		for _, want := range []string{
			`href="/_vitrine/public/images/favicon/favicon.ico?v=test"`,
			`href="/_vitrine/public/images/favicon/favicon.svg?v=test"`,
			`href="/_vitrine/public/images/favicon/favicon-180.png?v=test"`,
			`href="/_vitrine/public/css/styles.css?v=test"`,
			`<script src="/_vitrine/public/js/scripts.js?v=test"`,
		} {
			if !strings.Contains(body, want) {
				t.Errorf("%s misses %s", target, want)
			}
		}
		// no address of a frontend file without the version
		re := regexp.MustCompile(`(?:src|href)="/_vitrine/public/[^"?]*"`)
		if bare := re.FindAllString(body, -1); len(bare) != 0 {
			t.Errorf("%s: addresses without the version: %v", target, bare)
		}
	}
}

func TestFallbackImagesCarryTheVersion(t *testing.T) {
	s, _ := newTestServer(t, fixtureOpts{})
	body := do(s, "GET", "/sub/", "", nil).Body.String()
	for _, want := range []string{
		`src="/_vitrine/public/images/fallback/folder-parent.png?v=test"`,
		`src="/_vitrine/public/images/fallback/file.png?v=test"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("the listing misses %s", want)
		}
	}
	if regexp.MustCompile(`src="/_vitrine/public/images/fallback/[^"?]*"`).MatchString(body) {
		t.Error("a fallback image without the version")
	}
}

// The client builds the addresses of images from the setup.
func TestSetupHasTheAssetVersion(t *testing.T) {
	s, _ := newTestServer(t, fixtureOpts{})
	setup := post(t, s, `{"action":"get","setup":true}`)["setup"].(map[string]any)
	if setup["ASSET_VERSION"] != "test" {
		t.Errorf("ASSET_VERSION = %v", setup["ASSET_VERSION"])
	}
}

// The parameter does not change what is served: same file, same ETag.
func TestVersionedAssetIsServed(t *testing.T) {
	s, _ := newTestServer(t, fixtureOpts{})
	plain := do(s, "GET", "/_vitrine/public/js/scripts.js", "", nil)
	versioned := do(s, "GET", "/_vitrine/public/js/scripts.js?v=test", "", nil)
	other := do(s, "GET", "/_vitrine/public/js/scripts.js?v=0.0.1", "", nil)
	if versioned.Code != 200 || versioned.Body.String() != plain.Body.String() {
		t.Fatalf("versioned = %d, same body: %v", versioned.Code, versioned.Body.String() == plain.Body.String())
	}
	if versioned.Header().Get("ETag") == "" || versioned.Header().Get("ETag") != plain.Header().Get("ETag") || other.Header().Get("ETag") != plain.Header().Get("ETag") {
		t.Errorf("ETags differ: %q %q %q", plain.Header().Get("ETag"), versioned.Header().Get("ETag"), other.Header().Get("ETag"))
	}
	if rec := do(s, "GET", "/_vitrine/public/js/scripts.js?v=test", "", map[string]string{"If-None-Match": versioned.Header().Get("ETag")}); rec.Code != 304 {
		t.Errorf("If-None-Match = %d", rec.Code)
	}
	if cc := versioned.Header().Get("Cache-Control"); cc != "no-cache" {
		t.Errorf("Cache-Control = %q: the parameter must not change the revalidation", cc)
	}
}

// Only icons with the hash of all images are kept without asking again.
func TestIconsAreKept(t *testing.T) {
	s, _ := newTestServer(t, fixtureOpts{})
	v, _ := post(t, s, `{"action":"get","setup":true}`)["setup"].(map[string]any)["IMAGES_VERSION"].(string)
	if len(v) != 8 {
		t.Fatalf("IMAGES_VERSION = %q", v)
	}
	const icon = "images/themes/default/file.svg"
	for target, kept := range map[string]bool{
		icon + "?v=" + v:                        true,
		icon:                                    false,
		icon + "?v=":                            false,
		icon + "?v=test":                        false,
		icon + "?v=00000000":                    false,
		"js/scripts.js?v=" + v:                  false,
		"css/styles.css?v=test":                 false,
		"images/themes/default/none.svg?v=" + v: false,
	} {
		rec := do(s, "GET", "/_vitrine/public/"+target, "", nil)
		if got := strings.Contains(rec.Header().Get("Cache-Control"), "immutable"); got != kept {
			t.Errorf("%s: %d, Cache-Control = %q", target, rec.Code, rec.Header().Get("Cache-Control"))
		}
	}
	files := fstest.MapFS{"images/a.svg": {Data: []byte("a")}, "images/b/c.svg": {Data: []byte("c")}, "js/x.js": {Data: []byte("x")}}
	before := hashFiles(files, "images")
	files["js/x.js"] = &fstest.MapFile{Data: []byte("y")}
	if hashFiles(files, "images") != before {
		t.Error("the hash depends on other files")
	}
	files["images/b/c.svg"] = &fstest.MapFile{Data: []byte("d")}
	if hashFiles(files, "images") == before {
		t.Error("the hash stays when an image changes")
	}
	if hashFiles(files, "none") != "" {
		t.Error("a hash of nothing")
	}
}

func TestAssetVersionFallbackAndEscaping(t *testing.T) {
	for version, want := range map[string]string{"": "dev", "0.4.7": "0.4.7"} {
		s, _ := newTestServer(t, fixtureOpts{})
		s.version = version
		if got := s.assetVersion(); got != want {
			t.Errorf("assetVersion(%q) = %q, want %q", version, got, want)
		}
	}
	// a version with characters that need escaping stays one parameter
	s, _ := newTestServer(t, fixtureOpts{})
	s.version = `1.0.0-rc1+a&b"<c>`
	body := do(s, "GET", "/-/admin", "", nil).Body.String()
	if !strings.Contains(body, `styles.css?v=1.0.0-rc1%2ba%26b%22%3cc%3e"`) {
		t.Errorf("version not escaped: %s", regexp.MustCompile(`css/styles.css[^"]*"`).FindString(body))
	}
}

// The PDF.js viewer has the version in its path, which its relative
// addresses inherit.
func TestPDFViewerPathHasTheVersion(t *testing.T) {
	s, _ := newTestServer(t, fixtureOpts{})
	for target, want := range map[string]int{
		"/_vitrine/public/pdfjs-test/web/viewer.html":       200,
		"/_vitrine/public/pdfjs-test/build/pdf.worker.mjs":  200,
		"/_vitrine/public/pdfjs-0.0.1/web/viewer.html":      404,
		"/_vitrine/public/pdfjs-test/":                      404,
		"/_vitrine/public/pdfjs/web/viewer.html":            404,
		"/_vitrine/public/pdfjs/build/pdf.worker.mjs":       404,
		"/_vitrine/public/pdfjs-test/../js/scripts.js":      404,
		"/_vitrine/public/pdfjs-test/%2e%2e/js/scripts.js":  404,
		"/_vitrine/public/pdfjs-test/web/does-not-exist.js": 404,
	} {
		if rec := do(s, "GET", target, "", nil); rec.Code != want {
			t.Errorf("%s = %d, want %d", target, rec.Code, want)
		}
	}
}

// An update of PDF.js must carry the options of vitrine forward.
func TestPDFViewerOptions(t *testing.T) {
	s, _ := newTestServer(t, fixtureOpts{})
	body := do(s, "GET", "/_vitrine/public/pdfjs-test/web/viewer.mjs", "", nil).Body.String()
	for _, want := range []string{
		"enableScripting: false,",
		"annotationEditorMode: -1,",
		"externalLinkTarget: 2,",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("viewer.mjs misses %q", want)
		}
	}
}
