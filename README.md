# vitrine

A modern HTML5 directory index for sharing files over the web, shipped as a
single Go binary.

vitrine is a rewrite of [h5ai](https://github.com/lrsjng/h5ai) by Lars Jung. It
replaces the PHP backend—and the web server configuration it depended on—with a
self-contained server that serves files directly.

## Features

- **Flexible browsing:** Browse folders in details, grid, and icon views,
  complete with a directory tree, breadcrumbs, sorting, filtering, and search.
- **Rich previews:** Preview images, audio, video, PDF, plain text, Markdown,
  and source code in the browser. The bundled PDF.js viewer supports page
  navigation, zoom, and search. Disable it with `preview-pdf.enabled`. On a
  touch screen, swipe to the left or right for the next or previous file (not in
  PDF files, web pages, and players: use the buttons there). The back button
  closes a preview.
- **Package details:** Click an RPM, DEB, APK, IPK, or PKG package to see its
  version, license, description, and dependencies before downloading it. APK
  stands for the v2 and v3 formats of Linux distributions like Alpine and
  OpenWrt, not for Android apps. IPK is the format of OpenWrt up to 24.10 and of
  Yocto, PKG (`*.pkg.tar.zst`, `*.pkg.tar.xz`) that of pacman, which Arch Linux
  and MSYS2 use. Disable it with `preview-pkg.enabled`.
- **Archive contents:** Click a ZIP, 7z, or RAR archive to see the files and
  folders in it, with sizes and dates, before downloading it. For archives with
  more than 1000 entries (`preview-ar.maxFiles`), only the number is shown.
  Disable it with `preview-ar.enabled`. Tar files (`.tar`, `.tar.gz`,
  `.tar.xz`, and so on) are left out by design: they have no table of contents,
  so the server would have to read and decompress the whole file to list it. A
  click shows only their name, size, and date.
- **Web pages:** Click an HTML file to see it inside of vitrine. Its scripts do
  not run, just like in a tab of its own. Disable it with
  `preview-html.enabled`.
- **Other files:** Click a file without a preview, like a disk image, to see its
  name, size, and date with a download link. Hold `Ctrl`, `Cmd`, or `Shift` while
  clicking to leave the file to the browser. Disable it with
  `preview-file.enabled`, then a click downloads the file.
- **Checksums:** The fingerprint button in the bar of every preview shows the
  SHA-256 of the file and the command to compare it with your download. The same
  value means that the download is complete, not that you can trust the file. The
  server reads the whole file for it. If there is a list of checksums in the same
  folder, like `SHA256SUMS`, `*-CHECKSUM`, `*_checksums.txt`, or `<file>.sha256`,
  the result is compared with it. Disable it with `checksum.enabled`.
- **RAW photos:** Click a CR2, CR3, NEF, ARW, DNG, RAF, ORF, RW2, PEF, or SRW
  file to see it without a special program. vitrine shows the JPEG image that the
  camera stored in the file, it does not develop the raw data. Some old cameras
  only stored a small image, and a few files have none.
- **Photo details:** The camera button in the bar of the image preview shows the
  camera, lens, time, aperture, shutter speed, and ISO of a photo, from the EXIF
  data of JPEG, HEIC, AVIF, TIFF, PNG, WebP, and RAW files. The panel stays open
  for the next photos. The place is never shown, but if the camera wrote it to the
  file, it is still in there for everybody who downloads it. Disable the button
  with `preview-img.photoInfo`.
- **Subtitles:** SRT and WebVTT files next to a video are in the menu of its
  player if their name starts with the one of the video: `film.srt`,
  `film.en.srt`, or `film.zh-TW.vtt` for `film.mp4`. The file in the language of
  the page is shown at first, or the one without a language. Files that are not in
  UTF-8 are read in the usual encoding of their language. Disable it with
  `preview-vid.subtitles`. Videos start without sound (`preview-vid.muted`).
- **Thumbnail generation & caching:** Generate thumbnails for images (natively
  for JPEG, PNG, GIF, BMP, and WebP; via ImageMagick for AVIF, HEIC, TIFF, PSD,
  ICO, JPEG 2000, JPEG XL, and TGA; EXIF-orientation aware), RAW photos (the
  JPEG image that the camera stored in them), videos (`ffmpeg`),
  and PDF/PostScript files (ImageMagick and Ghostscript). Cached thumbnails are
  bounded by total size (`thumbnails.maxCacheSize`) and can optionally expire
  after a configurable period of inactivity (`thumbnails.maxCacheTime`).
- **Dark mode:** Pages follow the light or dark setting of the system, and
  visitors can choose one in the sidebar (see [Color scheme](#color-scheme)).
- **Streaming archive downloads:** Download multiple files and folders as
  streamed `tar` or `zip` archives, up to 5000 files, 1000 folders, and 2 GiB each.
  The number of downloads at the same time and their speed have configurable limits.
- **README files:** The file `README.md` of a folder is shown below its list (see
  [README files](#readme-files)).
- **JSON listings:** Scripts can read every folder as JSON (see
  [JSON listing](#json-listing)).
- **Metrics:** Prometheus can read requests, traffic, thumbnails, and refused
  operations from an address of its own (see [Metrics](#metrics), with an
  example for Docker Compose and alerts).
- **Localization:** Supports 35 languages.
- **QR codes:** The info panel shows the address of a file or folder as a QR code.
- **Admin interface:** Built-in admin page at `/-/admin` protected by bcrypt
  authentication and rate limiting.

## Quick start

```sh
go install github.com/vndroid/vitrine/cmd/vitrine@latest
vitrine -root /srv/share
```

Then open http://localhost:8080/ in your browser.

> **Note:** Thumbnails of videos need `ffmpeg`, those of extended image formats
> (AVIF, HEIC, TIFF, etc.) ImageMagick 7 (`magick`), and those of PDF/PostScript
> documents ImageMagick and Ghostscript, all in your `PATH`. The Docker image
> already bundles these tools.

### CLI flags & subcommands

| Flag | Environment | Default | Description |
| --- | --- | --- | --- |
| `-root` | `VITRINE_ROOT` | | Directory to share (required) |
| `-listen` | `VITRINE_LISTEN` | `:8080` | Address and port to listen on |
| `-config` | `VITRINE_CONFIG` | | Config directory (see [Configuration](#configuration)) |
| `-cache` | `VITRINE_CACHE` | user cache dir | Thumbnail cache directory |
| `-base-path` | `VITRINE_BASE_PATH` | | URL subpath to serve under, e.g., `/files` |
| `-trusted-proxy` | `VITRINE_TRUSTED_PROXY` | | Trusted reverse proxies (see [Behind a reverse proxy](#behind-a-reverse-proxy)) |
| `-follow-symlinks` | `VITRINE_FOLLOW_SYMLINKS` | `false` | Serve symlinks whose targets lie outside the shared root |
| `-access-log` | `VITRINE_ACCESS_LOG` | `false` | Log every request (client IP, country, method, path, status, bytes, duration) |
| `-log-format` | `VITRINE_LOG_FORMAT` | `text` | Log output format (`text` or `json`) |
| | `VITRINE_GA_API_SECRET` | | Counts folders and downloads with [Google Analytics](#google-analytics), off by default |
| `-metrics-listen` | `VITRINE_METRICS_LISTEN` | | Address and port for Prometheus (see [Metrics](#metrics)), off by default |

Useful commands and flags:

- `vitrine -h` / `--help`: Lists all commands, flags, and corresponding
  environment variables.
- `vitrine validate -config <dir>`: Validates a config directory (exits with
  code `1` on errors; pass `-strict` to fail on warnings as well).
- `vitrine passwd`: Generates a bcrypt password hash for the admin login.
- `vitrine -v` / `--version`: Prints the version and build metadata:

```
vitrine, version 0.2.1 (branch: main, revision: 74661efee79c35ce052924b00690e45d363e4913)
  Built: 2026-09-29T08:00:24Z
  Platform: linux/amd64
  Runtime: go1.26.1
  Tags: netgo
```

Build metadata can be injected with `-ldflags "-X main.revision=... -X
main.branch=... -X main.buildDate=..."`; when omitted, `go build` inside a Git
checkout still records the revision automatically.

### Docker

Multi-arch images (`linux/amd64`, `linux/arm64`) are published to the GitHub
Container Registry for tagged releases:

```sh
docker pull ghcr.io/vndroid/vitrine:latest   # or pin a version, e.g. :0.4.19
```

To build and run the image yourself:

```sh
docker build -t vitrine .
docker run -d -p 8080:8080 \
  -v /srv/share:/share:ro \
  -v /srv/vitrine-config:/config:ro -e VITRINE_CONFIG=/config \
  -v vitrine-cache:/cache \
  vitrine
```

The image bundles `ffmpeg`, ImageMagick, and Ghostscript for video and PDF
thumbnails. The shared directory can safely be mounted read-only.

Timestamps in the log and on the basic page for browsers without JavaScript are
in UTC. Set `TZ` to use another time zone, e.g., `-e TZ=America/New_York`.

#### User permissions & shared cache

By default, the container runs as `vitrine` (UID/GID `1000`, matching the first
user on most Linux hosts so mounted config files can remain private with mode
`0600`). The `www-data` user (UID/GID `82`) is also present, and `vitrine`
belongs to the `www-data` group:

- Files owned by either user are accessible as long as they are group- or
  world-readable (files with mode `0600` can only be read by their owner).
- `/cache` is writable by both users, allowing either to add thumbnails to a
  shared cache volume. Cache volumes created before `0.4.18` are automatically
  updated once `vitrine` starts as its default user (or you can run
  `chmod 2775` on its `thumbs` subdirectory manually).
- To run the container as `www-data` instead, pass `--user www-data`.

#### Entrypoint & health

CLI flags (such as `-access-log`) and the `validate`, `passwd`, `version`, and
`help` subcommands are forwarded directly to `vitrine` (for example,
`docker run --rm vitrine validate`). Any other command is executed as-is.
The image also configures a built-in `HEALTHCHECK`—see
[Health checks](#health-checks).

### Health checks

Like Prometheus, vitrine exposes two public endpoints under its base path. Both
return a fixed plain-text response without sensitive details, are omitted from
access logs, and only accept `GET` and `HEAD` requests:

| Endpoint | Behavior |
| --- | --- |
| `/-/healthy` | Returns `200` while vitrine is serving requests. |
| `/-/ready` | Returns `200` while the shared directory is accessible, or `503` if it is unavailable (such as a dropped network mount). Any check that hangs returns `503` after 2 seconds. |

Use `/-/healthy` as a liveness probe (whether to restart the process) and
`/-/ready` as a readiness probe (whether to route traffic to it—a temporary
mount failure is not a reason to restart). Readiness state transitions are
logged.

The Docker image defines a `HEALTHCHECK` that polls `/-/healthy` every 30
seconds (respecting `VITRINE_LISTEN` and `VITRINE_BASE_PATH`), so `docker ps`
reports `healthy` or `unhealthy`.

### Metrics

vitrine can show its metrics to [Prometheus](https://prometheus.io/). They are
off by default. Give them an address of their own to switch them on:

```sh
vitrine -root /srv/share -metrics-listen 127.0.0.1:8081
curl http://127.0.0.1:8081/metrics
```

They hardly cost anything: about a microsecond of CPU time per request and a
millisecond per GB sent.

The address of the share never shows them, so a reverse proxy cannot make them
public by accident. The metrics have no password: use an address that only
Prometheus can reach. With Docker, put both containers into the same network, set
`VITRINE_METRICS_LISTEN=:8081`, and do not publish the port with `-p`, like in
the [example](#example-with-docker-compose) below.

| Metric | Labels | Meaning |
| --- | --- | --- |
| `vitrine_http_requests_total` | `handler`, `code` | Finished requests |
| `vitrine_http_time_to_first_byte_seconds` | `handler` | Histogram of the time until a response starts |
| `vitrine_http_response_bytes_total` | `handler` | Bytes sent, counted while a download runs |
| `vitrine_http_requests_in_flight` | | Requests being answered, with running downloads |
| `vitrine_http_responses_aborted_total` | | Responses not sent completely |
| `vitrine_operations_in_progress` | `operation` | Expensive operations that are running |
| `vitrine_operations_refused_total` | `operation` | Expensive operations refused because of the limits |
| `vitrine_admin_logins_total` | `result` | Logins as `success`, `failure`, or `locked` |
| `vitrine_thumbnail_requests_total` | `type`, `result` | Thumbnails that were `cached`, `created`, or `failed` |
| `vitrine_thumbnail_creation_seconds` | `type` | Histogram of the time to create a thumbnail |
| `vitrine_thumbnails_waiting` | | Thumbnails waiting for others to finish |
| `vitrine_thumbnail_cache_bytes`, `vitrine_thumbnail_cache_limit_bytes` | | Size of the thumbnail cache and its limit |
| `vitrine_share_accessible` | | `1` if the shared directory can be read, like `/-/ready` |
| `vitrine_config_last_reload_successful` | | `0` if a changed config has an error and the previous one is still used |
| `vitrine_config_last_reload_success_timestamp_seconds` | | When the current config was loaded |
| `vitrine_build_info` | `version`, `goversion` | Always `1` |

The usual `go_*` and `process_*` metrics for goroutines, memory, CPU time, and
open files are there, too.

- `handler` is what answered the request: `page`, `listing` (JSON), `file` (also
  for missing files, with the code `4xx`), `asset` (scripts, styles, icons),
  `thumbnail`, `package` (tar and zip downloads), `health`, `other`, and `api`
  with `api_thumbnails`, `api_details` (contents of packages and archives, photo
  details), `api_checksum`, `api_search`, and `api_login` for questions of the
  page, and `analytics` for requests that are passed on to Google.
- `code` is the class of the status, like `2xx`. The API answers some errors with
  the status 200.
- An aborted response is usually no error: browsers stop a video or a PDF file
  when they have enough of it.
- A refused operation is repeated by the page after a moment. Many of them over a
  long time mean that the limits are too low, or that a client asks too much.
- A broken file counts as `failed` each time somebody opens its folder.

The metrics never contain paths, file names, or addresses of clients. Use the
access log to find out which files are downloaded.

Some useful queries:

```promql
# traffic in bytes per second
sum(rate(vitrine_http_response_bytes_total[5m]))
# 95 % of the folder pages start within this time
histogram_quantile(0.95, sum by (le) (rate(vitrine_http_time_to_first_byte_seconds_bucket{handler="page"}[5m])))
# share of the thumbnails that came from the cache
sum(rate(vitrine_thumbnail_requests_total{result="cached"}[1h])) / sum(rate(vitrine_thumbnail_requests_total[1h]))
```

#### Example with Docker Compose

Put these three files into one folder. The first one starts vitrine and
Prometheus:

```yaml
# compose.yaml
services:
  vitrine:
    image: ghcr.io/vndroid/vitrine:latest
    restart: unless-stopped
    ports:
      - "8080:8080" # not 8081: only Prometheus reads the metrics
    environment:
      VITRINE_CONFIG: /config
      VITRINE_METRICS_LISTEN: ":8081"
    volumes:
      - /srv/share:/share:ro
      - /srv/vitrine-config:/config:ro
      - vitrine-cache:/cache

  prometheus:
    image: prom/prometheus:v3
    restart: unless-stopped
    ports:
      - "127.0.0.1:9090:9090" # no password either
    volumes:
      - ./prometheus.yml:/etc/prometheus/prometheus.yml:ro
      - ./alerts.yml:/etc/prometheus/alerts.yml:ro
      - prometheus-data:/prometheus

volumes:
  vitrine-cache:
  prometheus-data:
```

The second one tells Prometheus where to find vitrine:

```yaml
# prometheus.yml
global:
  scrape_interval: 15s
  evaluation_interval: 15s

rule_files:
  - alerts.yml

scrape_configs:
  - job_name: vitrine
    static_configs:
      - targets: ["vitrine:8081"]
```

Without Docker, use the address of `-metrics-listen` as the target.

The third one has the alerts. Two of them need the job name `vitrine`:

```yaml
# alerts.yml
groups:
  - name: vitrine
    rules:
      - alert: VitrineDown
        expr: up{job="vitrine"} == 0
        for: 2m
        labels:
          severity: critical
        annotations:
          summary: vitrine on {{ $labels.instance }} does not answer

      - alert: VitrineRestarting
        expr: changes(process_start_time_seconds{job="vitrine"}[15m]) > 2
        labels:
          severity: warning
        annotations:
          summary: vitrine on {{ $labels.instance }} starts again and again

      - alert: VitrineShareUnavailable
        expr: vitrine_share_accessible == 0
        for: 2m
        labels:
          severity: critical
        annotations:
          summary: vitrine on {{ $labels.instance }} cannot read the shared directory

      - alert: VitrineConfigRejected
        expr: vitrine_config_last_reload_successful == 0
        for: 5m
        labels:
          severity: warning
        annotations:
          summary: vitrine on {{ $labels.instance }} still uses its previous config, the changed one has an error

      - alert: VitrineErrors
        expr: sum by (job, instance) (increase(vitrine_http_requests_total{code="5xx", handler!="health"}[15m])) > 5
        labels:
          severity: warning
        annotations:
          summary: vitrine on {{ $labels.instance }} answers requests with internal errors, see its log

      - alert: VitrineLoginFailures
        expr: sum by (job, instance) (increase(vitrine_admin_logins_total{result=~"failure|locked"}[15m])) > 20
        labels:
          severity: warning
        annotations:
          summary: somebody tries passwords on the admin page of {{ $labels.instance }}
```

Then start both and open http://localhost:9090/alerts:

```sh
docker compose up -d
```

After a change of the last two files run `docker compose restart prometheus`.
Prometheus runs as another user, so both have to be readable for everyone
(`chmod 644`). It only shows the alerts; to get a message, add an
[Alertmanager](https://prometheus.io/docs/alerting/latest/alertmanager/).

### JSON listing

Add `?json` to the address of a folder to get its entries as JSON:

```sh
curl -s 'https://files.example.com/releases/?json'
```

```json
[
{"name":"old","type":"directory","href":"/releases/old/","mtime":"2026-11-02T09:15:00Z","size":81920},
{"name":"app 1.2.zip","type":"file","href":"/releases/app%201.2.zip","mtime":"2026-12-01T17:30:12Z","size":77364}
]
```

A request with the header `Accept: application/json` gets the same answer
without `?json`. The fields have the names nginx uses (`autoindex_format json`);
`href` comes in addition, and `mtime` is in ISO 8601:

| Field | Content |
| --- | --- |
| `name` | Name of the entry |
| `type` | `file` or `directory` |
| `href` | Path for the next request, escaped and with the base path |
| `mtime` | Time of the last change (UTC) |
| `size` | Bytes; for folders only while `foldersize.enabled` is on (default) and if it is known within 10 seconds |

For example, with [jq](https://jqlang.org/):

```sh
# the newest file of a folder
curl -s 'https://files.example.com/releases/?json' |
    jq -r 'map(select(.type == "file")) | max_by(.mtime).href'

# download all files of a folder
curl -s 'https://files.example.com/releases/?json' |
    jq -r '.[] | select(.type == "file") | "https://files.example.com" + .href' |
    wget -i -
```

The entries are the ones of the page, so hidden files are missing. The content
of subfolders is not included. A folder with an index file of its own
(`view.unmanaged`) answers with that file, not with JSON. Later versions may add
fields. Use `?json` behind a cache that does not respect the `Vary: Accept`
header.

### README files

If a folder has a file with the exact name `README.md`, its text is shown below
the list, e.g., to explain what is in the folder. Other spellings like
`readme.md` and other formats are ordinary files. If the file is hidden by
`view.hidden`, it is not shown.

- Links and images are relative to the folder, and links to a heading work, like
  `[Usage](#usage)`.
- Images, audio, and video from other servers are shown as links. Images would be
  loaded as soon as somebody opens the folder. You can
  [allow some hosts](#content-from-other-servers).
- Scripts, styles, and forms are removed.
- Only the first 100 KB are shown (`readme.maxSize`), with a link to the file.

Set `readme.enabled` to `false` to switch this off:

```json
{"readme": {"enabled": false}}
```

### Content from other servers

Markdown and HTML files can contain images and other content from another server.
That server then sees the IP address of the visitor and the time. By default, this
depends on how the file is shown:

| File | Loaded from other servers |
|---|---|
| `README.md` below a list | nothing |
| Opened Markdown file | images, audio, and video |
| Opened HTML file | everything, but scripts don't run |

With a list of hosts, all of them load content **only** from these hosts:

```json
{"external": {"allowedHosts": ["img.shields.io", "*.example.com"]}}
```

- `*.example.com` stands for all subdomains, but not for `example.com` itself. Add
  a port if it is not the usual one, like `example.com:8443`. Up to 50 hosts are
  possible, and an empty list allows none.
- Markdown files load images, audio, and video from these hosts, HTML files also
  styles and fonts. Scripts never run, whatever the list says.
- If a host redirects to another one, add both. For example, images at
  `github.com/.../raw/...` come from `raw.githubusercontent.com`.
- Only add hosts whose content you trust. On hosts like
  `raw.githubusercontent.com` or `cdn.jsdelivr.net`, everybody can publish files.
- vitrine doesn't tell these hosts which folder is open. Images in Markdown files
  are loaded without a `Referer`.
- The list also applies to images that your own scripts and styles in `resources`
  load. The hosts of Google Analytics and Piwik are allowed when you use them.

`vitrine validate` reports hosts that can't be used. They are ignored.

## Configuration

When `-config` is omitted, vitrine uses its built-in defaults (see
[`web/conf/options.json`](web/conf/options.json), where every option is
documented). A config directory may include:

- `options.json`: Deep-merged over the built-in defaults, so you only need to
  specify the options you want to override:

  ```json
  {
      "passhash": "$2a$12$...",
      "search": {"enabled": true}
  }
  ```

- `types.json`: Replaces the default file-type definitions.
- `l10n/<code>.json`: Adds a language, or replaces the translation of an
  existing one. This does not work for English (`en.json`), whose texts are
  built into the page.
- `ext/`: Static files referenced by the `resources` option (extra scripts and
  stylesheets).

Configuration changes apply without a restart: vitrine polls the config
directory every 2 seconds, or you can send `SIGHUP`
(`docker kill -s HUP <container>`) to trigger an immediate reload. If a file
contains errors, vitrine logs them and keeps the previous configuration active
(at startup, an invalid configuration prevents vitrine from starting).

Rules that hide or exclude entries are never silently skipped: if `view.hidden`
or `view.unmanaged` is not an array of strings, or if a hidden regex pattern
fails to compile, the configuration is rejected.

### Admin password

Admin login on `/-/admin` is disabled until `passhash` is set in
`options.json`. Use a bcrypt hash—`vitrine passwd` prompts for a password twice
(with input hidden) and outputs the hash:

```sh
vitrine passwd
# Or using the Docker image:
docker run --rm -it vitrine passwd
```

Add the resulting `$2a$12$...` string to `options.json`:

```json
{"passhash": "$2a$12$..."}
```

Then verify your config with `vitrine validate -config <dir>`. Notes:

- Passwords are limited to 72 bytes (bcrypt's maximum input length).
- The hash is a plain JSON string in `options.json`. If passing it in a shell
  command, wrap it in single quotes so the `$` characters are not expanded.
- Hashes produced by PHP's `password_hash()` (bcrypt or argon2) are also
  accepted. Unsalted SHA-512 hex digests are no longer supported.
- After 5 failed login attempts within 15 minutes, a client is locked out for 15
  minutes. Behind a reverse proxy, make sure `-trusted-proxy` is configured.
- Changing or removing `passhash` invalidates all active admin sessions as soon
  as the configuration reloads.

### Color scheme

Pages are light or dark, whichever the browser or operating system of the
visitor is set to. Visitors can choose the other one in the sidebar, and their
browser [remembers it](#settings-of-the-visitors). The `view.colorSchemes` option
sets what is available; its first value is the default:

| `view.colorSchemes` | Color scheme |
| --- | --- |
| `["auto", "light", "dark"]` | Follows the system, visitors can change it (default) |
| `["light", "dark"]` | Light, visitors can change it |
| `["light"]` | Always light, no buttons in the sidebar |

For example, to always show light pages:

```json
{"view": {"colorSchemes": ["light"]}}
```

Stylesheets of your own have to work on a dark background too.
Leave the text color alone, or set one for each scheme with the CSS function
`light-dark()`, e.g., `color: light-dark(#b00020, #ff8a80)`. Printed pages are
always light.

### Fonts

Pages use the fonts Ubuntu and Ubuntu Mono, which browsers load from Google
Fonts. A page waits for them for at most 0.2 seconds: if Google does not answer,
visitors see the fonts of their system, and fonts that arrive later replace
them.

To load nothing from other servers and always use the fonts of the system:

```json
{"resources": {"styles": []}}
```

To use other fonts, or a mirror of Google Fonts, set the address of the
stylesheet and the names of the fonts. Put fonts of the system at the end;
`system-ui`, `sans-serif`, `serif`, and `monospace` are keywords for them:

```json
{
    "resources": {
        "styles": ["https://fonts.example.com/css2?family=Noto+Sans:wght@400;700&display=swap"]
    },
    "view": {"fonts": ["Noto Sans", "system-ui", "sans-serif"]}
}
```

vitrine adds fonts for Chinese, Japanese, and Korean itself, in front of
`sans-serif` and `monospace`: PingFang, Microsoft YaHei, Noto Sans CJK, and so
on. The ones of Windows come in front of `system-ui`, because that is a font
with Chinese characters on Windows in Chinese or Japanese. Their order depends
on the language of the page, or else on the languages of the browser, because
the same character looks different in each of them. A font for one of these
languages in your own list is used by all visitors, and for characters that it
does not have, like simplified ones in Noto Sans TC, another font is mixed in.
It is better to leave these fonts out of the list.

With `display=swap` in the address, text is visible while its font is on the
way. Without it, Firefox shows no text for up to 3 seconds.

This applies to all stylesheets of other servers in `resources.styles`: they
take effect when they are loaded, and not at all without JavaScript. Put styles
that a page needs from the start into `ext/`, together with your own fonts if
you like.

### Accessibility

Everything on the page can be reached with the keyboard, and screen readers get
the names and states of the controls in the language of the page.

| Key | Effect |
| --- | --- |
| `Tab` | Next control; the first one skips to the list |
| `Enter` | Open a file or folder, press a button |
| `Space` | Select the focused file or folder, press a button |
| `Esc` | Close the menu, the search, the filter, or a preview |
| `←` `→` | Previous or next file in a preview |

The buttons of the top bar and the previews, and those for the view and the color
scheme in the sidebar, only have an icon. They and the slider for the size show
their name when the mouse is over them or the keyboard focuses them. Set
`view.tooltips` to `false` to switch this off:

```json
{"view": {"tooltips": false}}
```

A preview keeps the focus until it is closed, then the focus goes back to the
file. The page follows two settings of the system: with more contrast, texts and
lines get stronger colors, and with reduced motion, nothing fades.

The texts of the page have the contrast that WCAG 2.2 AA asks for. The colors of
source code in a preview are softer, unless the system asks for more contrast.

### Settings of the visitors

The browser of a visitor remembers what they choose: the view and its size, the
order of the list, the language, the color scheme, whether the sidebar, the
folder tree, and the info panel are open, the full screen mode of the previews,
and the sound of videos. Each choice is forgotten 30 days after its last change,
then the default of the configuration counts again. The settings are in the local
storage of the browser, under the name `_vitrine`, and are never sent to the
server. The PDF viewer also remembers there where the last 20 documents were left.
If the browser blocks the storage, a choice lasts until the page is left.

### Google Analytics

There are two ways to count, and they can be used together:

| | Script in the page | Server |
| --- | --- | --- |
| Switched on with | `google-tag-id.enabled` | `VITRINE_GA_API_SECRET` |
| Counts | visitors, sessions, page views | opened folders, downloads |
| Events | `page_view` and those of Google | `vitrine_folder`, `vitrine_download` |
| Blocked by browsers | by some, and by ad blockers | no |
| Cookies | yes | no |

Both need the measurement ID of the data stream in `google-tag-id.id`. For the
server, create an API secret in Google Analytics (Admin, Data streams, your
stream, Measurement Protocol API secrets):

```sh
docker run -d -p 8080:8080 \
  -v /srv/share:/share:ro \
  -v /srv/vitrine-config:/config:ro -e VITRINE_CONFIG=/config \
  -v vitrine-cache:/cache \
  -e VITRINE_GA_API_SECRET=<your secret> \
  ghcr.io/vndroid/vitrine
```

Keep the secret out of `options.json`, because the page can read the options. It
is never sent to visitors or written to the log. vitrine does not know whether it
is right: Google answers wrong ones in the same way. Look at the realtime report
after opening a folder.

The events of the server are only counts. They have the address and the name of
the folder or the file, but no IP address, no browser, and no cookie, and all of
them come from one made-up user. So visitors and sessions in the reports are only
right for the script. The country of the visitor is sent if a
[trusted proxy](#behind-a-reverse-proxy) tells it in the header `CF-IPCountry`, as
Cloudflare does, or `X-Forwarded-Country`. An event is sent when

- a folder is opened in the page. Automatic refreshes, search results, programs,
  and text browsers do not count.
- a file is downloaded or opened in a tab, by a browser or a program like `curl`,
  or a package of files is downloaded. Previews, crawlers, and the later parts of
  a download do not count.

The number of downloads is a lower limit: vitrine does not see those that a CDN
answers, or that a browser takes from its cache, like a picture or a text that it
has just shown as a preview.

The parameters are `page_location`, `page_title`, `file_name`, and
`file_extension`. Long names are cut off: Google Analytics takes 100 bytes, which
is 33 Chinese characters.

vitrine sends the events every 10 seconds to `www.google-analytics.com`, so the
container needs access to the internet. Events that can't be sent are dropped, and
the reason is in the log. Names of files and folders go to Google: mention that in
your privacy policy.

#### Script through vitrine

With `proxy`, browsers load the script from `/-/ga/` of your site and send the
visits there, and vitrine passes them on to the
[tag gateway](https://developers.google.com/tag-platform/tag-manager/gateway/setup-guide)
of Google (`<ID>.fps.goog`):

```json
{"google-tag-id": {"enabled": true, "id": "G-XXXXXXXXXX", "proxy": true}}
```

- Browsers that only block the hosts of Google count again. Ad blockers with the
  list EasyPrivacy, like uBlock Origin, know these requests on every site and
  still block most of them.
- Google gets the IP address of the visitor, as without `proxy`, and the country
  and region from the headers `CF-IPCountry` and `CF-Region-Code` of Cloudflare, or
  `X-Forwarded-Country` and `X-Forwarded-Region`. Set `-trusted-proxy`, or Google
  sees all visitors at the address of your proxy. Cookies, like the session of the
  admin, are not passed on.
- A few requests still go from the browser to Google: a check whether the gateway
  works, and data for advertising features. The visits are counted without them,
  too. According to Google, browsers in the European Economic Area send the visits
  to its regional servers directly.
- The script has about 160 KB, which your server receives and sends for each
  visitor every 15 minutes at most.

### Window widths

The layout changes at the `md` and `lg` breakpoints of
[Bootstrap 5.3](https://getbootstrap.com/docs/5.3/layout/breakpoints/):

| Window width | Bootstrap | Layout |
| --- | --- | --- |
| Below 768 px | below `md` | File list only; the breadcrumb shows just the current folder, and previews have no arrows at the sides (swipe, or use the buttons) |
| 768 px to 991 px | `md` | Folder tree and file list |
| 992 px and wider | `lg` and up | Folder tree, file list and info panel |

The folder tree and the info panel can also be switched off in the sidebar.

The columns of the details view depend on the width of the file list, not of the
window, so no Bootstrap breakpoint applies to them: the date is hidden when the
list is narrower than 480 px, and the size too when it is narrower than 320 px.

## Security

- **Reserved paths:** The `/-/` URL prefix is reserved for vitrine (such as
  `/-/admin`, located under `-base-path` if configured). `-` is also a reserved
  name at the root of the shared directory: any top-level entry named `-` is
  always hidden and cannot be viewed or downloaded, regardless of `view.hidden`.
  Entries named `-` inside subdirectories behave normally.
- **Managed & hidden entries:** Only entries inside managed folders under the
  shared root are listed and served. Entries matching `view.hidden` (dotfiles
  and `_vitrine*` files by default) are neither listed nor served.
- **Symlink confinement:** Symbolic links are followed only when their targets
  reside inside the shared root, unless `-follow-symlinks` is enabled. Hidden
  rules apply both to the path under the root and (for internal targets) to the
  resolved target. Symlinks pointing to the cache or config directory are never
  served.
- **Content isolation:** Shared HTML, SVG, and XML files are served with
  `Content-Security-Policy: sandbox`, also in the preview, and PHP files are served as plain text.
  MIME types are never inferred as active document types from file contents:
  files without a recognized extension (such as `.md` or extensionless files)
  whose content resembles HTML or XML are served as `text/plain`.
- **TOCTOU protection:** Files are opened once after access checks and verified
  to be the exact file that was checked—including during long-running archive
  downloads. If a file or directory is swapped for a symlink between the check
  and the read, it will not be followed. Backslashes in archive entry names are
  sanitized.
- **Verified thumbnail sources:** Thumbnails are also generated from the
  verified file descriptor directly on Linux and macOS, rather than reopening by
  path (on other platforms, they are opened by path and discarded if the source
  file changed in the meantime).
- **Thumbnail access control:** Cached thumbnails are only served while their
  source file remains servable. If a source file is deleted, hidden, or moved
  into an unlisted folder, its thumbnail is no longer served. After a server
  restart, thumbnails become servable again once requested by a directory
  listing.
- **Markdown sanitization:** Markdown files are sanitized with DOMPurify. They
  lose scripts, `<style>` elements, and `style`, `id`, and `name` attributes, as
  well as forms, input fields, and buttons, so that a file can't ask for a
  password.
- **Content from other servers:** A `README.md` below a list loads nothing from
  other servers. For this and all other Markdown and HTML files,
  [`external.allowedHosts`](#content-from-other-servers) limits the hosts. A
  `Content-Security-Policy` enforces it, also for redirects.
- **Package metadata:** Only the start of an `.rpm`, `.deb`, `.apk`, or
  `.pkg.tar.zst` file is parsed, with limits on everything that is read,
  unpacked, and returned. An `.ipk` file of OpenWrt has its metadata at the end,
  so all of it is read, up to 16 MiB. The details of larger ones are not shown.
  Nothing in a package is executed, and its values are shown as plain text.
  Package signatures are **not** verified.
- **Archive contents:** Only the headers of ZIP, 7z, and RAR archives are read,
  no file in them is unpacked. The size of the headers, the memory they need
  when unpacked, and the time to read them are limited, and the names are shown
  as plain text.
- **Checksums:** Only for files that can be downloaded, everything else gets the
  same answer as a missing file. At most two files are read at the same time, one
  per client, and reading stops a few seconds after the visitor has left. Results
  are kept in memory.
- **Protected internal directories:** The cache and config directories are never
  served, even if placed inside the shared root.
- **Version header:** Every HTTP response includes
  `X-Powered-By: vitrine/<version>`. Because this exposes the running version
  publicly, see
  [Hiding the X-Powered-By header](#hiding-the-x-powered-by-header) if you want
  to strip it at your reverse proxy.

### Behind a reverse proxy

vitrine only trusts `X-Real-IP`, `X-Forwarded-For`, and `X-Forwarded-Proto`
headers sent from addresses listed in `-trusted-proxy`. Set this to the proxy's
connecting address so login rate limiting and download limits track actual
clients, and session cookies receive the `Secure` attribute behind TLS:

```sh
vitrine -root /srv/share -listen 127.0.0.1:8080 -trusted-proxy 127.0.0.1
```

The country of a visitor is taken from the same proxies, if they send
`CF-IPCountry`, as Cloudflare does, or `X-Forwarded-Country`. To see what
arrives, start vitrine with `-access-log` and open a page: `client` has to be
your own address, and `country` is only there if the proxy tells it.

```
msg=request client=203.0.113.7 country=DE method=GET path=/ status=200 ...
```

#### nginx

```nginx
location / {
    proxy_pass http://127.0.0.1:8080;
    proxy_http_version 1.1;
    proxy_set_header Host $host;
    proxy_set_header X-Real-IP $remote_addr;
    proxy_set_header X-Forwarded-Proto $scheme;
    proxy_max_temp_file_size 0;
}
```

Do not enable response compression for video or other binary responses in nginx;
doing so breaks HTTP Range requests.

To host vitrine under a subpath of an existing domain, start it with
`-base-path /files` and forward the path unchanged:

```nginx
absolute_redirect off;  # Keep the port in nginx's /files -> /files/ redirect

location /files/ {
    proxy_pass http://127.0.0.1:8080;   # No trailing URI: preserves /files/
    # proxy_set_header ... as above
}
```

#### Caddy

```caddy
files.example.com {
    reverse_proxy 127.0.0.1:8080 {
        # Caddy sets X-Forwarded-For and X-Forwarded-Proto automatically,
        # but passes through any client-supplied X-Real-IP; overwrite it here:
        header_up X-Real-IP {client_ip}
    }
}
```

Caddy provisions the TLS certificate and sets `X-Forwarded-Proto`
automatically. Using `encode` is safe here because Caddy only compresses text
responses, leaving media Range requests intact.

To host under a subpath with `-base-path /files`, use `handle` rather than
`handle_path` (which strips the prefix that vitrine expects):

```caddy
example.com {
    redir /files /files/ permanent
    handle /files/* {
        reverse_proxy 127.0.0.1:8080 {
            header_up X-Real-IP {client_ip}
        }
    }
}
```

If Caddy sits behind another proxy or CDN, configure Caddy's `trusted_proxies`
option so `{client_ip}` resolves to the real visitor IP.

#### Hiding the X-Powered-By header

vitrine includes `X-Powered-By: vitrine/<version>` on every response. While
helpful for debugging, it also reveals the exact version in production. Public
deployments can strip it at the reverse proxy:

In nginx, inside the `location` or `server` block containing `proxy_pass`:

```nginx
proxy_hide_header X-Powered-By;
```

In Caddy, inside `reverse_proxy` (`header_down` modifies upstream responses):

```caddy
files.example.com {
    reverse_proxy 127.0.0.1:8080 {
        header_up X-Real-IP {client_ip}
        header_down -X-Powered-By
    }
}
```

Verify that the header is gone with
`curl -sI https://files.example.com/ | grep -i powered`, which should produce no
output. If you use a CDN, strip the header there as well if the CDN passes it
through or injects its own (in Cloudflare, enable the "Remove X-Powered-By
headers" managed transform under Rules).

#### CDN and caching

Frontend asset URLs include the running vitrine version as a query parameter
(e.g., `/_vitrine/public/js/scripts.js?v=0.4.7`), as do stylesheets and
favicons. After an upgrade, those URLs change automatically, causing browsers
and CDNs that cache by full URL to fetch fresh assets without a manual purge.
The PDF.js viewer has the version in its path instead
(`/_vitrine/public/pdfjs-0.4.7/`). Assets are still served with
`Cache-Control: no-cache` and an `ETag`, so revalidating caches continue to
receive `304 Not Modified`.

Icons have a hash of all icons as their parameter instead. They never change
under the same address, so browsers and CDNs may keep them for a year
(`immutable`) and do not ask again with every page.

Make sure your CDN includes the query string in its cache key (Cloudflare does
this by default under "Cache Level: Standard"; setting "Ignore Query String"
defeats versioned URLs). Note that thumbnails (`/_vitrine/thumbs/`, cached for 5
minutes), files in `ext/`, and the shared files themselves are not versioned.

## Translations

The interface is available in 35 languages. Each one has its own file,
[`web/conf/l10n/<code>.json`](web/conf/l10n). English (`en.json`) is the
reference: a text missing from another file is shown in English. The page has
the English texts built in, from
[`frontend/src/js/lib/ext/l10n.js`](frontend/src/js/lib/ext/l10n.js), so change
them in both files.

**Native speakers wanted:** in every language except English and Chinese, the
package details (`pkg...`), the message for files the browser can't open
(`previewUnsupported`), and some other labels are machine translations that no
native speaker has reviewed yet. If you speak one of these languages natively,
your corrections are very welcome, even if it is just a single word:

1. Edit the file of your language. Change only the text on the right, not the
   name on the left. For a new language, copy `en.json` to `<code>.json` (e.g.,
   `de` or `pt-br`) and set `lang` to the language's own name.
2. To see the result, put the file in the `l10n` folder of your config directory
   (see [Configuration](#configuration)) and choose the language in the sidebar.
   `vitrine validate -config <dir>` finds syntax errors.
3. Open a pull request, or
   [open an issue](https://github.com/vndroid/vitrine/issues) with the corrected
   texts if you prefer not to use Git.

## Development

```sh
go test -race ./...
go run ./cmd/vitrine -root .
```

The frontend sources live in [`frontend/`](frontend). CI uses Node.js 26 LTS,
and local builds require Node.js 24.18 or later. Because the build output in
`web/public` is committed to the repository, remember to rebuild it after
modifying frontend files:

```sh
cd frontend
nvm use         # optional: selects Node.js 26 if you use nvm
npm ci
npm run lint && npm test
npm run build   # outputs to ../web/public
```

## License

MIT — see [LICENSE](LICENSE). The bundled frontend and icons originate from h5ai
(MIT); some Material Design icons are licensed under CC BY 4.0.
The bundled PDF.js viewer is licensed under [Apache 2.0](web/public/pdfjs/LICENSE),
highlight.js under [BSD 3-Clause](web/public/js/highlight.js).
