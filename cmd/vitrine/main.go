// Command vitrine serves a folder as a browsable HTML5 directory index.
package main

import (
	"bufio"
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/vndroid/vitrine/internal/analytics"
	"github.com/vndroid/vitrine/internal/auth"
	"github.com/vndroid/vitrine/internal/config"
	"github.com/vndroid/vitrine/internal/drain"
	"github.com/vndroid/vitrine/internal/server"
	"github.com/vndroid/vitrine/internal/tree"
	"github.com/vndroid/vitrine/internal/validate"
	"github.com/vndroid/vitrine/web"
	"golang.org/x/term"
)

// configWatchInterval is how often the config folder is checked.
const configWatchInterval = 2 * time.Second

func main() {
	if isVersionFlag(os.Args[1:]) {
		fmt.Print(currentBuild().format(colorEnabled(os.Stdout)))
		return
	}
	if isHelpFlag(os.Args[1:]) {
		fset, _ := newServerFlags()
		printHelp(os.Stdout, fset)
		return
	}
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "validate":
			os.Exit(validateCmd(os.Args[2:]))
		case "passwd":
			if err := passwd(); err != nil {
				fmt.Fprintln(os.Stderr, "vitrine:", err)
				os.Exit(1)
			}
			return
		}
	}
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "vitrine:", err)
		os.Exit(1)
	}
}

// serverFlags are the options of "vitrine": the flags, also settable as
// VITRINE_<NAME> environment variables.
type serverFlags struct {
	root, listen, confDir, cacheDir, basePath, logFormat, proxies, metrics *string
	follow, accessLog                                                      *bool
}

func newServerFlags() (*flag.FlagSet, *serverFlags) {
	fset := flag.NewFlagSet("vitrine", flag.ContinueOnError)
	f := &serverFlags{
		root:      fset.String("root", env("ROOT", ""), "folder to share (required)"),
		listen:    fset.String("listen", env("LISTEN", ":8080"), "address to listen on"),
		confDir:   fset.String("config", env("CONFIG", ""), "config folder overriding the defaults (options.json, types.json, l10n/, ext/)"),
		cacheDir:  fset.String("cache", env("CACHE", defaultCacheDir()), "cache folder for thumbnails"),
		basePath:  fset.String("base-path", env("BASE_PATH", ""), "URL path vitrine is served below, e.g. /files (default: the site root)"),
		follow:    fset.Bool("follow-symlinks", envBool("FOLLOW_SYMLINKS"), "also serve symbolic links whose target is outside -root (hidden rules still apply)"),
		accessLog: fset.Bool("access-log", envBool("ACCESS_LOG"), "log every request (client, country, method, path, status, bytes, duration)"),
		logFormat: fset.String("log-format", env("LOG_FORMAT", "text"), `log format, "text" or "json"`),
		proxies:   fset.String("trusted-proxy", env("TRUSTED_PROXY", ""), "comma separated IPs/CIDRs of reverse proxies whose X-Real-IP, X-Forwarded-For and X-Forwarded-Proto headers are trusted"),
		metrics:   fset.String("metrics-listen", env("METRICS_LISTEN", ""), "address that serves metrics for Prometheus at /metrics, e.g. 127.0.0.1:8081; without a password, so keep it private (default: off)"),
	}
	fset.Usage = func() { printHelp(fset.Output(), fset) }
	return fset, f
}

func run(args []string) error {
	fset, f := newServerFlags()
	root, listen, confDir, cacheDir, basePath := f.root, f.listen, f.confDir, f.cacheDir, f.basePath
	follow, accessLog, logFormat, proxies := f.follow, f.accessLog, f.logFormat, f.proxies
	if err := fset.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if *root == "" {
		fset.Usage()
		return errors.New("-root is required")
	}

	var log *slog.Logger
	switch *logFormat {
	case "text":
		log = slog.New(slog.NewTextHandler(os.Stderr, nil))
	case "json":
		log = slog.New(slog.NewJSONHandler(os.Stderr, nil))
	default:
		return fmt.Errorf("-log-format %q: use text or json", *logFormat)
	}
	slog.SetDefault(log)

	cfg, err := config.Load(*confDir, web.Conf())
	if err != nil {
		for _, iss := range validate.Config(validateOptions(*confDir)) {
			fmt.Fprintln(os.Stderr, iss)
		}
		return fmt.Errorf("config: %w", err)
	}
	trusted, err := server.ParseTrustedProxies(*proxies)
	if err != nil {
		return err
	}
	if *cacheDir != "" {
		if err := os.MkdirAll(*cacheDir, 0o755); err != nil {
			return fmt.Errorf("cache: %w", err)
		}
	}
	tr, err := tree.New(*root, cfg, *cacheDir, *confDir)
	if err != nil {
		return err
	}
	base, err := tree.NormalizeBase(*basePath)
	if err != nil {
		return fmt.Errorf("-base-path %q: %w", *basePath, err)
	}
	if err := tr.SetBase(base); err != nil {
		return fmt.Errorf("-base-path %q: %w", *basePath, err)
	}
	tr.SetFollowSymlinks(*follow)

	reporter := newReporter(cfg, log)
	srv := server.New(server.Options{
		Tree:           tr,
		Config:         cfg,
		Public:         web.Public(),
		ConfigDir:      *confDir,
		CacheDir:       *cacheDir,
		Version:        buildVersion(),
		TrustedProxies: trusted,
		Logger:         log,
		Analytics:      reporter,
	})
	var handler http.Handler = srv
	if *accessLog {
		handler = srv.AccessLog(srv, log)
	}
	if *f.metrics != "" {
		m := srv.NewMetrics()
		handler = m.Count(handler)
		stop, err := serveMetrics(*f.metrics, m, log)
		if err != nil {
			return err
		}
		defer stop()
	}
	httpSrv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second, // includes the API request body
		IdleTimeout:       2 * time.Minute,
		// no WriteTimeout: downloads may take long, archives enforce limits
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// like h5fs, config changes apply without a restart: the config folder
	// is checked every few seconds, SIGHUP reloads immediately
	checkConfig := func() { logIssues(log, *confDir) }
	checkConfig()
	go cfg.Watch(ctx, configWatchInterval, log, checkConfig)
	go srv.RunThumbExpiry(ctx)
	stopReporter := runReporter(reporter)
	defer stopReporter()
	hup := make(chan os.Signal, 1)
	signal.Notify(hup, syscall.SIGHUP)
	go func() {
		for range hup {
			if err := cfg.Reload(); err != nil {
				log.Error("config reload failed, keeping the current config", "err", err)
			} else {
				log.Info("config reloaded (SIGHUP)")
				checkConfig()
			}
		}
	}()
	ln, err := drain.Listen(cmp.Or(*listen, ":http")) // the default of net/http
	if err != nil {
		return err
	}
	errc := make(chan error, 1)
	go func() {
		log.Info("vitrine started", "version", buildVersion(), "listen", *listen, "root", tr.Root(), "base", base+"/")
		errc <- httpSrv.Serve(ln)
	}()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	log.Info("shutting down")
	// docker stop kills the process after 10 seconds
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 9*time.Second)
	defer cancel()
	if err := httpSrv.Shutdown(shutdownCtx); err != nil {
		return err
	}
	ln.Wait(shutdownCtx) // slow clients are still receiving
	return nil
}

// gaSecretEnv is the API secret of a data stream of Google Analytics. It is no
// option, because the page gets all of those, and no flag, because other users
// of the system can see these.
const gaSecretEnv = "GA_API_SECRET"

// newReporter returns what counts folders and downloads with Google Analytics,
// or nil without a secret.
func newReporter(cfg *config.Config, log *slog.Logger) *analytics.Reporter {
	secret := strings.TrimSpace(env(gaSecretEnv, ""))
	os.Unsetenv("VITRINE_" + gaSecretEnv) // not for ffmpeg and ImageMagick
	if secret == "" {
		return nil
	}
	id := func() string { return cfg.String("google-tag-id.id", "") }
	if analytics.ValidID(id()) {
		log.Info("google analytics: the server counts folders and downloads", "id", id())
	} else {
		log.Warn("google analytics: VITRINE_" + gaSecretEnv + " needs the measurement ID in the option \"google-tag-id.id\"")
	}
	return analytics.New(secret, id, log)
}

// runReporter sends events until stop is called, which sends the last ones.
// Little time is left for them: docker stop kills the process after 10 seconds.
func runReporter(r *analytics.Reporter) (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		r.Run(ctx, 700*time.Millisecond)
		close(done)
	}()
	return func() {
		cancel()
		<-done
	}
}

// serveMetrics serves the metrics on their own address until stop is called.
func serveMetrics(addr string, m http.Handler, log *slog.Logger) (stop func(), err error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("-metrics-listen: %w", err)
	}
	srv := &http.Server{
		Handler:           m,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    16 << 10,
	}
	log.Info("metrics enabled", "listen", ln.Addr().String(), "path", server.MetricsPath)
	go func() {
		if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
			log.Error("metrics stopped", "err", err)
		}
	}()
	return func() { srv.Close() }, nil
}

// passwd reads a password (without echo on a terminal) and prints its
// bcrypt hash for the "passhash" option.
func passwd() error {
	var pass string
	if term.IsTerminal(int(os.Stdin.Fd())) {
		fmt.Fprint(os.Stderr, "Password: ")
		b, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Fprintln(os.Stderr)
		if err != nil {
			return err
		}
		fmt.Fprint(os.Stderr, "Repeat: ")
		again, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Fprintln(os.Stderr)
		if err != nil {
			return err
		}
		if string(b) != string(again) {
			return errors.New("passwords do not match")
		}
		pass = string(b)
	} else {
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil && line == "" {
			return err
		}
		pass = strings.TrimRight(line, "\r\n")
	}
	hash, err := auth.Hash(pass)
	if err != nil {
		return err
	}
	fmt.Println(hash)
	return nil
}

func envBool(name string) bool {
	v, err := strconv.ParseBool(env(name, "false"))
	return err == nil && v
}

func env(name, def string) string {
	if v, ok := os.LookupEnv("VITRINE_" + name); ok {
		return v
	}
	return def
}

func defaultCacheDir() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "vitrine")
}
