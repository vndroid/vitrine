package server

import (
	"html"
	"html/template"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/vndroid/vitrine/internal/tree"
)

const homepage = "https://github.com/vndroid/vitrine"

// The markup matches the h5fs page template: the bundled frontend relies on
// its ids and classes.
var pageTmpl = template.Must(template.New("page").Funcs(template.FuncMap{"join": strings.Join}).Parse(`<!DOCTYPE html>
<html class="no-js" lang="en" data-color-scheme="{{index .ColorSchemes 0}}"><head><meta charset="utf-8"><meta http-equiv="x-ua-compatible" content="ie=edge"><title>{{.Title}}</title><meta name="description" content="{{.Title}}"><meta name="viewport" content="width=device-width, initial-scale=1"><meta name="color-scheme" content="{{if eq (index .ColorSchemes 0) "auto"}}light dark{{else}}{{index .ColorSchemes 0}}{{end}}"><link rel="icon" sizes="32x32" href="{{.PublicHref}}images/favicon/favicon.ico?v={{.AssetVersion}}"><link rel="icon" type="image/svg+xml" href="{{.PublicHref}}images/favicon/favicon.svg?v={{.AssetVersion}}"><link rel="apple-touch-icon" href="{{.PublicHref}}images/favicon/favicon-180.png?v={{.AssetVersion}}"><link rel="stylesheet" href="{{.PublicHref}}css/styles.css?v={{.AssetVersion}}">{{if not .Fallback}}<script src="{{.PublicHref}}js/scripts.js?v={{.AssetVersion}}" data-module="{{.Module}}" data-color-schemes="{{join .ColorSchemes " "}}"></script>{{end}}
{{.HeadTags}}</head><body class="{{.Module}}" id="root"><div id="fallback-hints">{{if not .Fallback}}<span class="noJsMsg">Works best with JavaScript enabled!</span><span class="noBrowserMsg">Works best in <a href="http://browsehappy.com">modern browsers</a>!</span>{{end}}<span class="backlink"><a href="{{.Homepage}}" title="vitrine {{.Version}}">powered by vitrine</a></span></div>
{{- if eq .Module "info"}}<div id="content" role="main"><h1 id="header"><a href="{{.Homepage}}">vitrine</a></h1></div>
{{- else}}<div id="fallback">{{.FallbackHTML}}</div>{{end}}</body></html>
`))

var fallbackTmpl = template.Must(template.New("fallback").Parse(
	`<table><tr><th class="fb-i"></th><th class="fb-n"><span>Name</span></th><th class="fb-d"><span>Last modified</span></th><th class="fb-s"><span>Size</span></th></tr>
{{- if .HasParent}}<tr><td class="fb-i"><img src="{{.Images}}folder-parent.png?v={{.AssetVersion}}" alt="folder-parent"/></td><td class="fb-n"><a href="..">Parent Directory</a></td><td class="fb-d"></td><td class="fb-s"></td></tr>{{end}}
{{- range .Rows}}<tr><td class="fb-i"><img src="{{$.Images}}{{.Type}}.png?v={{$.AssetVersion}}" alt="{{.Type}}"/></td><td class="fb-n"><a href="{{.Href}}">{{.Name}}</a></td><td class="fb-d">{{.Date}}</td><td class="fb-s">{{.Size}}</td></tr>{{end}}</table>`))

type pageData struct {
	Title        string
	Module       string
	PublicHref   string
	AssetVersion string
	ColorSchemes []string // the first one is the default
	Version      string
	Homepage     string
	Fallback     bool
	HeadTags     template.HTML
	FallbackHTML template.HTML
}

type fallbackRow struct {
	Type, Href, Name, Date, Size string
}

// scriptSizeWait is how long a page with JavaScript waits for the sizes of
// folders. The script asks for them again, and shows meanwhile that it loads.
const scriptSizeWait = time.Second

var textBrowserRe = regexp.MustCompile(`(?i)curl|links|lynx|w3m`)

func (s *Server) isFallbackMode(r *http.Request) bool {
	return s.cfg.Bool("view.fallbackMode", false) || textBrowserRe.MatchString(r.UserAgent())
}

func (s *Server) renderPage(w http.ResponseWriter, r *http.Request, module, dir string) {
	data := pageData{
		Module:       module,
		PublicHref:   s.publicHref(),
		AssetVersion: s.assetVersion(),
		ColorSchemes: s.colorSchemes(),
		Version:      s.version,
		Homepage:     homepage,
	}
	if module == "info" {
		data.Title = "vitrine info page - " + s.version
	} else {
		data.Title = "index - powered by vitrine " + s.version
		data.Fallback = s.isFallbackMode(r)
		sizeWait := scriptSizeWait
		if data.Fallback {
			sizeWait = tree.MaxSizeWait
		}
		data.FallbackHTML = s.fallbackHTML(dir, sizeWait)
	}
	data.HeadTags = s.headTags(data.Fallback)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Content-Security-Policy", s.pageCSP())
	if r.Method == http.MethodHead {
		return
	}
	if err := pageTmpl.Execute(w, data); err != nil {
		s.log.Error("render page", "err", err)
	}
}

// colorSchemes returns the usable values of "view.colorSchemes", at least one.
func (s *Server) colorSchemes() []string {
	schemes := slices.DeleteFunc(s.cfg.Strings("view.colorSchemes"), func(name string) bool {
		return name != "auto" && name != "light" && name != "dark"
	})
	if len(schemes) == 0 {
		return []string{"auto"}
	}
	return schemes
}

// fallbackHTML renders the plain listing shown without JavaScript and to
// text browsers.
func (s *Server) fallbackHTML(dir string, sizeWait time.Duration) template.HTML {
	_, items, hasParent := s.tree.Listing(dir, sizeWait)
	rows := make([]fallbackRow, 0, len(items))
	for _, it := range items {
		row := fallbackRow{Type: "file", Href: it.Href, Name: it.Name()}
		if it.IsFolder {
			row.Type = "folder"
		}
		if !it.ModTime.IsZero() {
			row.Date = it.ModTime.Format("2006-01-02 15:04")
		}
		if it.Size != nil {
			row.Size = strconv.FormatInt(*it.Size/1000, 10) + " KB"
		}
		rows = append(rows, row)
	}
	var b strings.Builder
	err := fallbackTmpl.Execute(&b, struct {
		Images       string
		AssetVersion string
		HasParent    bool
		Rows         []fallbackRow
	}{s.publicHref() + "images/fallback/", s.assetVersion(), hasParent, rows})
	if err != nil {
		s.log.Error("render fallback", "err", err)
	}
	return template.HTML(b.String())
}

// headTags renders "resources.styles", "resources.scripts" and the font
// options. Relative resources point into the "ext" folder.
//
// A browser shows nothing until all stylesheets are loaded, for up to a minute
// if a server does not answer. The page must not depend on other servers, like
// the one for the fonts: their stylesheets come with a media type that does not
// apply, and the script (stylesheets.js) changes it when they are there. The
// fallback mode has no script, so it has to do without them.
func (s *Server) headTags(fallback bool) template.HTML {
	var b strings.Builder
	for _, href := range s.cfg.Strings("resources.styles") {
		isOther := otherServerRe.MatchString(href)
		if isOther && fallback {
			continue
		}
		b.WriteString(`<link rel="stylesheet" href="` + html.EscapeString(s.extHref(href)) + `" class="x-head"`)
		if isOther {
			b.WriteString(` media="print" data-media="all"`)
		}
		b.WriteString(`>`)
	}
	for _, href := range s.cfg.Strings("resources.scripts") {
		b.WriteString(`<script src="` + html.EscapeString(s.extHref(href)) + `" class="x-head"></script>`)
	}
	b.WriteString(`<style class="x-head">`)
	if fonts := s.cfg.Strings("view.fonts"); len(fonts) > 0 {
		b.WriteString(`#root,input,select{font-family:` + withCJKFonts(fonts, "sans-serif", "--fonts-cjk") + `!important}`)
	}
	if fonts := s.cfg.Strings("view.fontsMono"); len(fonts) > 0 {
		b.WriteString(`pre,code{font-family:` + withCJKFonts(fonts, "monospace", "--fonts-cjk-mono") + `!important}`)
	}
	b.WriteString(`</style>`)
	return template.HTML(b.String())
}

var (
	absHrefRe     = regexp.MustCompile(`(?i)^(https?://|/)`)
	otherServerRe = regexp.MustCompile(`(?i)^(https?:)?//`)
)

func (s *Server) extHref(href string) string {
	if absHrefRe.MatchString(href) {
		return href
	}
	return s.publicHref() + "ext/" + href
}

// Keywords stand for a font of the system. In quotes they would be the name of
// a font that does not exist, and the browser would take its standard font,
// which has serifs.
var fontKeywordRe = regexp.MustCompile(`(?i)^(serif|sans-serif|monospace|cursive|fantasy|system-ui|ui-(serif|sans-serif|monospace|rounded))$`)

var genericFontRe = regexp.MustCompile(`(?i)^(serif|sans-serif|monospace|cursive|fantasy)$`)

// withCJKFonts returns the fonts for CSS, with the ones for Chinese, Japanese,
// and Korean of the style sheet (fonts.less) in front of the generic font, which
// is a bad one for them in some browsers. A list that ends with another generic
// font, like serif, stays as it is. The ones of Windows come in front of
// system-ui, which has Chinese characters of its own there.
func withCJKFonts(fonts []string, generic, variable string) string {
	idx := slices.IndexFunc(fonts, genericFontRe.MatchString)
	if idx >= 0 && !strings.EqualFold(fonts[idx], generic) {
		return fontList(fonts)
	}
	if idx < 0 {
		idx = len(fonts)
	}
	var list []string
	for i, font := range fonts {
		if i == idx {
			list = append(list, "var("+variable+","+generic+")")
		} else if i < idx && strings.EqualFold(font, "system-ui") {
			list = append(list, "var(--fonts-windows,system-ui)")
		}
		list = append(list, fontList([]string{font}))
	}
	if idx == len(fonts) {
		list = append(list, "var("+variable+","+generic+")")
	}
	return strings.Join(list, ",")
}

// fontList quotes font names for CSS, dropping characters that could end
// the string or the style element.
func fontList(fonts []string) string {
	quoted := make([]string, 0, len(fonts))
	for _, f := range fonts {
		if fontKeywordRe.MatchString(f) {
			quoted = append(quoted, f)
			continue
		}
		f = strings.Map(func(r rune) rune {
			if r == '"' || r == '\\' || r == '<' || r == '>' || r < ' ' {
				return -1
			}
			return r
		}, f)
		quoted = append(quoted, `"`+f+`"`)
	}
	return strings.Join(quoted, ",")
}
