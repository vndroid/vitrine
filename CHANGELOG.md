# Changelog

Versions follow `major.minor.patch`: small features and fixes raise the
patch version, larger feature changes the minor version. The version lives
in `cmd/vitrine/version.go`; releases are tagged by hand.

## 0.4.19 - 2026-12-08

- keep thumbnails that another user of a shared cache wrote from expiring
  or being cleaned up while in use: their time is refreshed through a copy
- write video, document and converted image captures to a temporary file
  first, so no process reads one half written, and remove temporary files
  that a render left behind
- keep search and filter results as they are when the folder refreshes
  itself (`autorefresh`); closing them shows the current folder

## 0.4.18 - 2026-12-08

- share the thumbnail folder with the group of the cache folder, so
  `docker run --user www-data` can add thumbnails to a cache volume that
  the default user filled before (and the other way round); a `thumbs`
  folder of an older version is widened the next time vitrine starts as
  its owner, otherwise vitrine logs a warning (`chmod 2775` fixes it)

## 0.4.17 - 2026-12-08

- refuse a configuration whose `view.hidden` or `view.unmanaged` is not an
  array of strings (or whose `view` is not an object) instead of skipping
  it, which dropped the default hidden rules or listed folders meant to be
  served as a site; a reload keeps the current configuration
- end admin sessions when the passhash changes or login is turned off
- keep searching the other folders once one branch reaches the depth limit
- ignore search results, folder listings and custom headers or footers
  that arrive after the visitor moved on to another folder or search

## 0.4.16 - 2026-12-08

- limit HTTP request reads to 30 seconds, including the API request body
- build and run the container on Alpine 3.24, upgrade the base packages
  during the runtime build, and pick up the BusyBox security update
- build with Go 1.27 and report consistent line and column numbers for
  invalid JSON when validating configuration
- use Node.js 26 in frontend CI and update the frontend lockfile, including
  glob, browser compatibility data, and the Undici security update

## 0.4.15 - 2026-12-03

Frontend dependencies, minor and patch updates:

- bundled: DOMPurify 3.5.1 (3.4.18 fixes GHSA-qm7q-q8h9-jg8q, which only
  concerns `SAFE_FOR_TEMPLATES`; vitrine does not use it) and marked
  18.4.0 (Markdown parsing fixes, some documents may render slightly
  differently)
- build and test only: eslint 10.16.0, glob 15.0.0, jsdom 31.0.1,
  postcss 8.5.34, autoprefixer 10.7.1, cross-spawn 7.1.2; `npm audit`
  reports nothing
- the `minimatch` override is gone: eslint now asks for a fixed version

## 0.4.14 - 2026-11-25

- open custom headers and footers within the shared root and limit each
  file to 1 MiB; a larger one is ignored and logged once
- read thumbnail sources through checked files and invalidate cache keys
  when a source changes (existing thumbnails are made again once after the
  upgrade); on Linux and macOS ffmpeg and ImageMagick read the checked
  file through its open descriptor, without a copy and without a new size
  limit
- PDF and PostScript thumbnails run with the ImageMagick resource limits
- serialize password verification per client and limit concurrent
  verifications across clients
- enforce write deadlines on packaged downloads, including blocked writes
- upgrade Alpine runtime packages during image builds

## 0.4.13 - 2026-11-21

Dependencies:

- built with Go 1.26.11, which fixes GO-2026-6859 (a crash of the HTTP/1
  server when `MaxBytesReader` races with a header write). vitrine does
  not use `MaxBytesReader`, so it was not affected, but the published
  0.4.12 image was built with Go 1.26.10
- golang.org/x/crypto 0.59.0 (drops the unmaintained `openpgp` package,
  GO-2026-5932, which vitrine never imported), golang.org/x/image 0.48.0,
  golang.org/x/term 0.48.0, golang.org/x/sys 0.50.0

## 0.4.12 - 2026-11-08

Security fixes:

- a `view.hidden` pattern that does not compile (for example a PCRE
  lookahead like `^passwd(?!\.local2)`, which RE2 does not support) was
  skipped, so what it was meant to hide was listed and served. The
  configuration is now refused instead: vitrine does not start, and a
  reload with such a pattern keeps the current configuration
- a visible symbolic link to a hidden (or excluded) target inside the
  share showed the size, time and type of the target in the listing; it
  now shows its own metadata

## 0.4.11 - 2026-11-03

Security fixes:

- a shared file whose extension has no known type (`.md`, `.markdown`, no
  extension, ...) and whose content starts like HTML was sent as `text/html`
  by the sniffing of the Go library, so a script in such a file ran on the
  origin of vitrine. The type of such a file is now chosen by vitrine and
  content that looks like HTML or XML is sent as plain text; the files that
  are documents by their type (HTML, SVG, XML and every `+xml` type) keep
  the `Content-Security-Policy: sandbox`
- packaged downloads open the files through the tree again, like single
  files: a file, or a folder of it, replaced by a symbolic link after the
  package was planned is no longer followed (the download fails instead)
- a cached thumbnail is only served while its source may be served (not
  deleted, hidden, or in a folder that is not listed anymore); after a restart
  it is served again once a client asked for it
- `foldersize.type` `shell-du` runs `du` without `-L`, so the sizes do not
  include what symbolic links point to
- names in a package have no backslash (replaced by `_`)
- Markdown and custom headers are sanitized without style elements, `id` and
  `name` attributes, and Markdown without style attributes
- `vitrine validate` warns about an unsalted SHA512 `passhash` (still
  accepted); the log has one warning when requests carry proxy headers but no
  trusted proxy is set (client addresses and the Secure cookie flag are then
  those of the proxy)
- frontend tooling: eslint 10.14, marked 18.1.3. `npm audit` lists 6 moderate
  advisories of `minimatch` in the dependencies of eslint, which only runs
  when linting and is not part of the bundled script

## 0.4.10 - 2026-10-28

- update the Go modules golang.org/x/crypto 0.58, x/image 0.47, x/term 0.47
  and x/sys 0.49; `go.mod` keeps naming only the minor version of Go
  (`go 1.26.0`) and the builds use the latest patch release: CI now asks
  for `1.26` instead of the exact version in `go.mod`, which fixes the
  `crypto/x509` advisory GO-2026-6809 (Go 1.26.10) in the CI toolchain, the
  Docker build already used the latest `golang:1.26`
- update the frontend tooling and bundled libraries: marked 18.1.2,
  jsdom 30.1.3, eslint 10.13, eslint-plugin-es-x 10.1, postcss 8.5.32,
  autoprefixer 10.6.2 and glob 14 (the bundled script is rebuilt, the style
  sheet is unchanged)

## 0.4.9 - 2026-10-27

- update DOMPurify to 3.4.17 and rebuild the frontend to include upstream
  sanitizer security fixes; update brace-expansion, source-map-js and
  undici in the frontend tooling to fix denial-of-service and integrity
  validation advisories

## 0.4.8 - 2026-10-03

- thumbnails (and the samples of `preview-img.size`) for TIFF, PSD, ICO,
  JPEG 2000, JPEG XL and TGA images, converted with ImageMagick like AVIF and
  HEIC; they are in the default `thumbnails.img`. ICO was in the list before
  but never got a thumbnail, there was no decoder for it
- ImageMagick conversions are limited: sources above 256 MiB are skipped,
  memory, map, disk and time are capped, transparent areas become white and
  CMYK is converted to sRGB
- more file types: `.tif`, `.jfif`, `.jpe`, `.apng`, the RAW types `cr3`,
  `arw`, `dng`, `raf`, `orf`, `rw2`, `pef` and `srw` (no preview, the browsers
  can't show them), and the new types `img-jp2`, `img-jxl` and `img-tga`

## 0.4.7 - 2026-10-02

- the addresses of the frontend files carry the version of vitrine as
  `?v=<version>` (style sheet, script, favicons and all images, in the page,
  in the plain listing and in the images the script loads), so a CDN that
  caches by address fetches them again after an upgrade. The files are
  served as before (`Cache-Control: no-cache`, `ETag`); the setup answers
  `ASSET_VERSION`, which the script uses

## 0.4.6 - 2026-10-01

- the text of a preview (markdown, text, source code) can be selected with
  the mouse and copied again: the preview overlay cancelled the default
  action of every mouse press, which also kept the browser from starting a
  selection. Mouse events still stay in the overlay, and everything else
  in it (image and video previews, buttons, background) behaves as before

## 0.4.5 - 2026-09-29

- `thumbnails.maxCacheTime`: days after which a thumbnail that was not used
  is removed from the cache, 0 (the default) keeps thumbnails until the
  cache is full (`thumbnails.maxCacheSize`, least recently used first).
  Expired thumbnails are removed when vitrine starts and every hour, the
  option applies without a restart. Using a thumbnail renews it (at most
  once a day)

## 0.4.4 - 2026-09-29

- every response carries `X-Powered-By: vitrine/<version>`, following the
  version of the program; the README shows how to hide it in nginx
  (`proxy_hide_header`) and Caddy (`header_down -X-Powered-By`)

## 0.4.3 - 2026-09-29

- health endpoints like the ones of Prometheus: `/-/healthy` answers 200
  while vitrine serves requests, `/-/ready` answers 200 while the shared
  folder is accessible and 503 otherwise (a check that blocks, e.g. a
  lost network mount, answers 503 after 2 seconds). Both are public, carry
  no details and are not written to the access log
- Docker image: `HEALTHCHECK` on `/-/healthy`, following `VITRINE_LISTEN`
  and `VITRINE_BASE_PATH`

## 0.4.2 - 2026-09-29

- Docker image: an entrypoint passes flags and the commands `validate`,
  `passwd`, `version` and `help` to vitrine, so `docker run vitrine
  validate` works like before; any other command runs unchanged
- Docker image: the user `www-data` (uid/gid 82) exists next to `vitrine`
  (uid/gid 1000) and `vitrine` is a member of its group; `/cache` is
  writable for both (setgid), `--user www-data` runs as the web server
  user. The image still runs as uid 1000 by default
- the image starts in `/share`

## 0.4.1 - 2026-09-29

- `vitrine -h` / `--help` prints all commands and flags, each with its
  `VITRINE_*` environment variable and default, on the standard output

## 0.4.0 - 2026-09-29

- the admin page moved from `/_vitrine/public/` to `/-/admin`; the old
  address is gone (not found). Below `/-/` only the admin page exists.
  The frontend files (`/_vitrine/public/...`) and the thumbnails
  (`/_vitrine/thumbs/...`) keep their addresses
- `-` is a reserved name: an entry called `-` in the root of the shared
  folder is always hidden and not served (a `-` in a subfolder is not
  affected)

## 0.3.1 - 2026-09-29

- frontend build: the unmaintained `cssmin` is replaced by esbuild's CSS
  minifier, the obsolete LESS `ieCompat` option is gone
- frontend dependencies updated (DOMPurify 3.4.16, kjua 0.10, lolight
  1.4.1, jsdom 30, scar 2.3.4, eslint, autoprefixer); the pinned
  versions became `^` ranges

## 0.3.0 - 2026-09-29

Removes the compatibility with h5ai and other deprecated code:

- `_h5ai.` custom header/footer files and the `^_h5ai` hidden pattern
- `download.type` is `tar` or `zip` only (no `php-tar`, `shell-tar`,
  `shell-zip`)
- thumbnails only use `ffmpeg` and ImageMagick 7 (`magick`); `avconv`,
  `convert` and GraphicsMagick (`gm`) are no longer detected or used
- the API error code is spelled `ERR_ILLEGAL_PARAM`
- the frontend no longer takes over preferences stored by h5ai
- thumbnail cache names use SHA-224 instead of SHA-1; files of older
  versions are cleaned up by the cache limit

## 0.2.3 - 2026-09-29

- shared files and folder index files are opened once, after the access
  checks, and have to be the very file that was checked; inside the root
  the open can't leave the root, so replacing a file or folder with a
  symbolic link between the check and the open (TOCTOU) serves nothing
  else

## 0.2.2 - 2026-09-29

- every response carries `X-Frame-Options: SAMEORIGIN` and
  `Content-Security-Policy: frame-ancestors 'self'`, so other sites can't
  frame vitrine (clickjacking); previews framed by vitrine itself keep
  working

## 0.2.1 - 2026-09-29

- `vitrine -v` / `--version` prints the version with branch, revision,
  build date, platform, Go runtime and build tags; labels are gray on
  a terminal (`NO_COLOR` turns colors off)
- the Docker image records the build date and takes the commit as
  `REVISION` and `BRANCH` build arguments

## 0.2.0 - 2026-09-29

- `vitrine validate [-config dir] [-strict]` checks a config folder:
  syntax (with line and column), unknown options with suggestions,
  types, allowed values and ranges, hidden patterns, the password hash
  and references to themes, languages and file types
- the same checks are logged at start and after every config reload;
  config load errors report line and column
- file types for README, LICENSE, AUTHORS, INSTALL and Makefile, whose
  text preview styles were configured but never matched

## 0.1.10 - 2026-09-29

- info page: show the Go runtime and the platform as separate checks

## 0.1.9 - 2026-09-29

- limit thumbnail requests: 2 in progress per client and 16 in total,
  more are answered with 429 ERR_BUSY; at most 32 renders wait for a
  slot; one request stops generating after 30 seconds

## 0.1.8 - 2026-09-29

- `-access-log` logs every request with the real client address (after
  trusted proxies), status, bytes, duration and user agent; aborted
  downloads are marked
- `-log-format json` for structured logs

## 0.1.7 - 2026-09-29

- faster long folder listings in the details view: rows outside the
  viewport are skipped by the browser (content-visibility), rows are
  inserted and sorted in one go; for 5000 entries opening takes ~2.4 s
  instead of ~3.3 s, sorting ~0.6 s instead of ~1.1 s, relayouts ~75 ms
  instead of ~290 ms

## 0.1.6 - 2026-09-29

- update marked from 4.0.10 to 18.0.14 (markdown previews and custom
  header/footer files); headings no longer get automatic ids
- polyfill Array/String.prototype.at and Object.hasOwn for browsers
  without ES2022, the frontend keeps supporting ES2020 browsers
- the frontend build fails if the bundle (dependencies included) uses
  built-ins newer than ES2020 that are not polyfilled

## 0.1.5 - 2026-09-29

- thumbnails for WebP (native), AVIF and HEIC (ImageMagick) images;
  WebP and AVIF previews in the browser
- docs: Caddy reverse proxy configuration

## 0.1.4 - 2026-09-29

- image previews show large images while they load
- images the browser can't open show a message and a download link

## 0.1.3 - 2026-09-29

- syntax highlighting for code blocks in markdown previews

## 0.1.2 - 2026-09-29

- center the message for unplayable media

## 0.1.1 - 2026-09-29

- videos and audio files the browser can't play show a message and a
  download link instead of a spinner that never ends

## 0.1.0 - 2026-09-29

First release: a Go rewrite of the h5ai backend, serving the h5ai frontend.

- single binary serving the frontend, the shared files (with HTTP Range)
  and the h5ai compatible API; Docker image with ffmpeg and ImageMagick
- listing, search, custom header/footer, 35 languages, info page
- packaged tar/zip downloads built natively, with the h5ai limits
- thumbnails for images (EXIF orientation aware), videos and PDFs, with
  a size limited cache; `thumbnails.exif` uses embedded EXIF thumbnails
  that are large enough and not letterboxed
- admin login compatible with h5ai password hashes, `vitrine passwd`
- configuration compatible with h5ai, merged over the defaults and
  reloaded while running (every 2 seconds and on SIGHUP)
- `-base-path` to serve below a path of a site
- `-follow-symlinks` to serve links leaving the shared folder
- `-trusted-proxy` for reverse proxies (real client address, TLS)
- hidden entries are neither listed nor served, shared HTML/SVG files
  are sandboxed
