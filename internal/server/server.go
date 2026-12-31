// Package server is the vitrine HTTP server: it serves the frontend, the
// shared files and the h5fs compatible API.
package server

import (
	"io/fs"
	"log/slog"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/vndroid/vitrine/internal/analytics"
	"github.com/vndroid/vitrine/internal/archive"
	"github.com/vndroid/vitrine/internal/auth"
	"github.com/vndroid/vitrine/internal/checksum"
	"github.com/vndroid/vitrine/internal/config"
	"github.com/vndroid/vitrine/internal/thumb"
	"github.com/vndroid/vitrine/internal/tree"
)

// The first path segment below the base path (--base-path) that belongs to
// vitrine is tree.ReservedName: "/-/admin" is the admin page, everything
// else below "/-/" is not found. The tree hides a shared entry of this
// name, so it can't be listed or served.

// AdminPath is the admin page, below the base path.
const AdminPath = "/-/admin"

// Health endpoints, below the base path, like the ones of Prometheus:
// HealthyPath answers 200 while vitrine serves requests, ReadyPath only
// while the shared folder is accessible (503 otherwise). Both are public,
// carry no details and are left out of the access log.
const (
	HealthyPath = "/-/healthy"
	ReadyPath   = "/-/ready"
)

// URL prefixes of the frontend and thumbnails, below the base path; the
// frontend reads the public href from the setup.
const (
	ReservedPrefix = "/_vitrine/"
	PublicHref     = "/_vitrine/public/"
	ThumbsHref     = "/_vitrine/thumbs/"
)

// frameAncestors is the CSP that only lets vitrine frame itself.
const frameAncestors = "frame-ancestors 'self'"

// poweredBy is the value of the X-Powered-By header, which follows the
// version of the program.
func poweredBy(version string) string {
	if version == "" {
		return "vitrine"
	}
	return "vitrine/" + version
}

// Options configure a Server.
type Options struct {
	Tree           *tree.Tree
	Config         *config.Config
	Public         fs.FS  // frontend files
	ConfigDir      string // for the "ext" folder, may be empty
	CacheDir       string
	Version        string
	TrustedProxies []netip.Prefix
	Logger         *slog.Logger
	// Analytics counts folders and downloads, nil is off
	Analytics *analytics.Reporter
}

// Server handles all requests.
type Server struct {
	tree     *tree.Tree
	cfg      *config.Config
	assets   *assets
	public   fs.FS
	extDir   string
	cacheDir string
	version  string
	// poweredBy is the value of the X-Powered-By header: "vitrine/<version>"
	poweredBy string
	trusted   []netip.Prefix
	log       *slog.Logger
	commands  atomic.Pointer[map[string]bool]
	// proxyWarning logs once that proxy headers come without a trusted proxy
	proxyWarning sync.Once
	// rootCheck tests that the shared folder is accessible; readyCheck is
	// the check that is running, readyState remembers the last answer
	rootCheck  func() error
	readyMu    sync.Mutex
	readyCheck *readyCheck
	readyState atomic.Int32
	sessions   *auth.Sessions
	throttle   *auth.Throttle
	loginSlots *archive.Slots
	logins     loginCounts
	slots      *archive.Slots
	// thumbCalls limits concurrent thumbnail requests
	thumbCalls *archive.Slots
	// detailCalls limits concurrent reads of packages and archives
	detailCalls *archive.Slots
	// checksumCalls limits concurrent calculations of checksums
	checksumCalls *archive.Slots
	checksums     *checksum.Service
	thumb         *thumb.Service
	analytics     *analytics.Reporter
	// tagCalls limits requests that are passed on to Google, see serveTag
	tagCalls   *archive.Slots
	tagClient  *http.Client
	tagHost    func(id string) string
	tagFailing atomic.Bool
	// imagesVersion is the "v" parameter of the icons, see serveAsset
	imagesVersion string
}

// New creates a server.
func New(o Options) *Server {
	s := &Server{
		tree:          o.Tree,
		cfg:           o.Config,
		assets:        &assets{fsys: o.Public, cache: map[string]*asset{}},
		public:        o.Public,
		cacheDir:      o.CacheDir,
		version:       o.Version,
		poweredBy:     poweredBy(o.Version),
		trusted:       o.TrustedProxies,
		log:           o.Logger,
		sessions:      auth.NewSessions(o.Tree.Base()),
		throttle:      auth.NewThrottle(),
		loginSlots:    archive.NewSlots(),
		slots:         archive.NewSlots(),
		thumbCalls:    archive.NewSlots(),
		detailCalls:   archive.NewSlots(),
		checksumCalls: archive.NewSlots(),
		checksums:     checksum.New(thumb.SameSource),
		analytics:     o.Analytics,
		tagCalls:      archive.NewSlots(),
		tagClient:     newTagClient(),
		tagHost:       tagHost,
	}
	if s.log == nil {
		s.log = slog.Default()
	}
	if o.ConfigDir != "" {
		s.extDir = filepath.Join(o.ConfigDir, "ext")
	}
	s.imagesVersion = hashFiles(o.Public, "images")
	s.cfg.SetLoginCheck(auth.LoginEnabled)
	s.detectCommands()
	if o.CacheDir != "" {
		ts, err := thumb.New(o.Tree, o.Config, o.CacheDir, s.hasCommand, s.log)
		if err != nil {
			s.log.Warn("thumbnails disabled", "err", err)
		} else {
			s.thumb = ts
		}
	}
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Powered-By", s.poweredBy)
	// no framing by other sites (clickjacking); the frontend itself frames
	// same-origin previews
	h.Set("X-Frame-Options", "SAMEORIGIN")
	h.Set("Content-Security-Policy", frameAncestors)

	if s.serveTag(w, r) {
		return
	}
	if r.Method == http.MethodPost {
		if _, ok := s.relToBase(r.URL.EscapedPath()); !ok {
			s.notFound(w)
			return
		}
		s.handleAPI(w, r)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD, POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	href := r.URL.EscapedPath()
	rel, ok := s.relToBase(href)
	if !ok {
		if href == s.tree.Base() {
			redirectSlash(w, r, href+"/")
		} else {
			s.notFound(w)
		}
		return
	}
	if isReservedName(rel) {
		s.serveBuiltin(w, r, rel)
		return
	}
	if rest, ok := strings.CutPrefix(rel, ReservedPrefix); ok {
		s.serveReserved(w, r, rest)
		return
	}
	s.serveShared(w, r, href)
}

// relToBase strips the base path, which every request has to start with.
func (s *Server) relToBase(href string) (string, bool) {
	base := s.tree.Base()
	if base == "" {
		return href, true
	}
	rest, ok := strings.CutPrefix(href, base)
	if !ok || !strings.HasPrefix(rest, "/") {
		return "", false
	}
	return rest, true
}

func (s *Server) publicHref() string { return s.tree.Base() + PublicHref }

// assetVersion is the "v" parameter of the addresses of the frontend files:
// the version of the program, so a CDN or a browser that caches them by
// address fetches them again after an upgrade.
func (s *Server) assetVersion() string {
	if s.version == "" {
		return "dev"
	}
	return s.version
}

func (s *Server) thumbsHref() string { return s.tree.Base() + ThumbsHref }

// isReservedName reports whether the path (below the base) starts with the
// reserved segment, however it is escaped.
func isReservedName(rel string) bool {
	seg, _, _ := strings.Cut(strings.TrimPrefix(rel, "/"), "/")
	name, err := url.PathUnescape(seg)
	return err == nil && name == tree.ReservedName
}

// serveBuiltin serves the pages below the reserved name: the admin page
// and the health endpoints.
func (s *Server) serveBuiltin(w http.ResponseWriter, r *http.Request, rel string) {
	name, err := unescape(rel)
	if err != nil {
		s.notFound(w)
		return
	}
	switch name {
	case AdminPath, AdminPath + "/":
		answeredBy(w, handlerPage)
		s.renderPage(w, r, "info", "")
	case HealthyPath:
		answeredBy(w, handlerHealth)
		s.probe(w, r, http.StatusOK, "vitrine is healthy.\n")
	case ReadyPath:
		answeredBy(w, handlerHealth)
		if s.isReady() {
			s.probe(w, r, http.StatusOK, "vitrine is ready.\n")
		} else {
			s.probe(w, r, http.StatusServiceUnavailable, "vitrine is not ready.\n")
		}
	default:
		s.notFound(w)
	}
}

// serveReserved serves the frontend and thumbnails.
func (s *Server) serveReserved(w http.ResponseWriter, r *http.Request, rest string) {
	answeredBy(w, handlerAsset)
	name, err := unescape(rest)
	if err != nil {
		s.notFound(w)
		return
	}
	// PDF.js loads its parts by relative addresses, which can't carry the "v"
	// parameter: its folder has the version in the name. Another version is
	// not found, so a cache never keeps these files under its address. The
	// folder itself is only served below its versioned name.
	if strings.HasPrefix(name, "public/pdfjs/") {
		s.notFound(w)
		return
	}
	if file, ok := strings.CutPrefix(name, "public/pdfjs-"+s.assetVersion()+"/"); ok {
		name = "public/pdfjs/" + file
	}
	switch {
	case strings.HasPrefix(name, "public/ext/"):
		s.serveExt(w, r, strings.TrimPrefix(name, "public/ext/"))
	case strings.HasPrefix(name, "public/"):
		s.serveAsset(w, r, strings.TrimPrefix(name, "public/"))
	case strings.HasPrefix(name, "thumbs/"):
		answeredBy(w, handlerThumbnail)
		s.serveThumb(w, r, strings.TrimPrefix(name, "thumbs/"))
	default:
		s.notFound(w)
	}
}

// serveShared serves the index page or the JSON listing of managed folders,
// the index file of unmanaged folders and shared files.
func (s *Server) serveShared(w http.ResponseWriter, r *http.Request, href string) {
	answeredBy(w, handlerFile)
	p, err := s.tree.ToPath(href)
	if err != nil {
		s.notFound(w)
		return
	}
	fi, err := os.Stat(p)
	if err != nil {
		s.notFound(w)
		return
	}
	if fi.IsDir() {
		managed := s.tree.IsManagedPath(p)
		if !strings.HasSuffix(href, "/") {
			// only folders that can be shown are redirected, so the status
			// doesn't tell whether a hidden folder exists; the target is
			// built from the clean path, so "//host" can't leave the site
			if target, ok := s.tree.ToHref(p, true); ok &&
				(managed || s.tree.HasUnmanagedIndex(p)) {
				redirectSlash(w, r, target)
				return
			}
			s.notFound(w)
			return
		}
		if managed {
			// the path below the root, so links keep their hrefs
			w.Header().Set("Vary", "Accept")
			if wantsJSON(r) {
				answeredBy(w, handlerListing)
				s.serveListing(w, p)
			} else {
				answeredBy(w, handlerPage)
				s.renderPage(w, r, "index", p)
			}
			return
		}
		if f, ok := s.tree.OpenUnmanagedIndex(p); ok {
			s.serveFile(w, r, f)
			return
		}
		s.notFound(w)
		return
	}
	if f, ok := s.tree.OpenManagedFile(p); ok {
		s.serveCounted(w, r, f, p)
		return
	}
	s.notFound(w)
}

// redirectSlash redirects folder requests without trailing slash to target,
// an absolute path of the site with a single leading slash. The relative
// Location keeps the scheme and host the client used, which matters behind
// TLS terminating proxies.
func redirectSlash(w http.ResponseWriter, r *http.Request, target string) {
	if r.URL.RawQuery != "" {
		target += "?" + r.URL.RawQuery
	}
	w.Header().Set("Location", target)
	w.WriteHeader(http.StatusMovedPermanently)
}

func (s *Server) notFound(w http.ResponseWriter) {
	http.Error(w, "404 not found", http.StatusNotFound)
}

func unescape(p string) (string, error) {
	var b strings.Builder
	for _, seg := range strings.SplitAfter(p, "/") {
		dec, err := url.PathUnescape(seg)
		if err != nil {
			return "", err
		}
		b.WriteString(dec)
	}
	return b.String(), nil
}

var checkedCommands = []string{"du", "ffmpeg", "magick"}

func (s *Server) detectCommands() {
	cmds := map[string]bool{}
	for _, c := range checkedCommands {
		_, err := exec.LookPath(c)
		cmds[c] = err == nil
	}
	s.commands.Store(&cmds)
}

func (s *Server) hasCommand(name string) bool {
	return (*s.commands.Load())[name]
}

// setupInfo is the "setup" the client reads; the admin keys feed the
// checks of the info page.
func (s *Server) setupInfo(admin bool) map[string]any {
	setup := map[string]any{
		"AS_ADMIN":       admin,
		"PUBLIC_HREF":    s.publicHref(),
		"ASSET_VERSION":  s.assetVersion(),
		"IMAGES_VERSION": s.imagesVersion,
		"ROOT_HREF":      s.tree.Base() + "/",
	}
	if !admin {
		return setup
	}
	setup["VERSION"] = s.version
	setup["GO_VERSION"] = runtime.Version()
	setup["PLATFORM"] = runtime.GOOS + "/" + runtime.GOARCH
	setup["HAS_WRITABLE_CACHE"] = s.cacheDir != "" && dirWritable(s.cacheDir)
	for _, c := range checkedCommands {
		setup["HAS_CMD_"+strings.ToUpper(c)] = s.hasCommand(c)
	}
	return setup
}

func dirWritable(dir string) bool {
	f, err := os.CreateTemp(dir, ".write-test-*")
	if err != nil {
		return false
	}
	name := f.Name()
	f.Close()
	os.Remove(name)
	return true
}

var themeExtensions = map[string]bool{".svg": true, ".png": true, ".jpg": true}

// themeIcons maps icon names to "theme/file" for the configured theme.
func (s *Server) themeIcons() map[string]string {
	theme := s.cfg.String("view.theme", "")
	icons := map[string]string{}
	if theme == "" || strings.ContainsAny(theme, "/\\") || theme == "." || theme == ".." {
		return icons
	}
	entries, err := fs.ReadDir(s.public, "images/themes/"+theme)
	if err != nil {
		return icons
	}
	for _, e := range entries {
		ext := path.Ext(e.Name())
		if !e.IsDir() && themeExtensions[ext] {
			icons[strings.TrimSuffix(e.Name(), ext)] = theme + "/" + e.Name()
		}
	}
	return icons
}
