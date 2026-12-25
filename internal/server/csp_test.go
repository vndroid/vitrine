package server

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestAllowedHostsPolicies(t *testing.T) {
	const page, document = "frame-ancestors 'self'", "sandbox; frame-ancestors 'self'"
	limitedPage := func(hosts string) string {
		own := "'self' data: blob:" + hosts
		return page + "; img-src " + own + "; media-src " + own
	}
	limitedDocument := func(hosts string) string {
		return document + "; default-src 'self' 'unsafe-inline' data: blob:" + hosts +
			"; script-src 'none'; object-src 'none'; frame-src 'self' data: blob:"
	}
	for _, tc := range []struct{ options, hosts, extra string }{
		{options: ``, hosts: "-"},
		{options: `{"external": null}`, hosts: "-"},
		{options: `{"external": {}}`, hosts: "-"},
		{options: `{"external": {"allowedHosts": null}}`, hosts: "-"},
		{options: `{"external": {"allowedHosts": []}}`},
		{options: `{"external": {"allowedHosts": ["Img.Shields.io", "*.example.com:8443"]}}`, hosts: " img.shields.io *.example.com:8443"},
		// a mistake never allows more
		{options: `{"external": {"allowedHosts": ["*", "a.com; script-src *", 1, null, "ok.com"]}}`, hosts: " ok.com"},
		{options: `{"external": {"allowedHosts": "example.com"}}`},
		{options: `{"external": {"allowedHosts": false}}`},
		{options: `{"external": ["example.com"]}`},
		// analytics tools can count with a picture
		{options: `{"external": {"allowedHosts": ["a.com"]}, "google-tag-id": {"enabled": true}}`, hosts: " a.com",
			extra: " *.google-analytics.com *.googletagmanager.com"},
		{options: `{"external": {"allowedHosts": []}, "piwik-analytics": {"enabled": true, "baseURL": "stats.example.com/piwik"}}`,
			extra: " stats.example.com"},
		{options: `{"external": {"allowedHosts": []}, "piwik-analytics": {"enabled": true, "baseURL": "a.com; script-src */x"}}`},
	} {
		s, _ := newTestServer(t, fixtureOpts{options: tc.options})
		csp := func(target string) string {
			return do(s, "GET", target, "", nil).Header().Get("Content-Security-Policy")
		}
		wantPage, wantDocument := page, document
		if tc.hosts != "-" {
			wantPage, wantDocument = limitedPage(tc.hosts+tc.extra), limitedDocument(tc.hosts)
		}
		if got := csp("/"); got != wantPage {
			t.Errorf("%s: page\n got %s\nwant %s", tc.options, got, wantPage)
		}
		if got := csp("/page.html"); got != wantDocument {
			t.Errorf("%s: document\n got %s\nwant %s", tc.options, got, wantDocument)
		}
		if got := csp("/a.txt"); got != page {
			t.Errorf("%s: text: %s", tc.options, got)
		}

		// the page works with the same list
		rec := do(s, "POST", "/", `{"action":"get","options":true}`, map[string]string{"Content-Type": "application/json"})
		var answer struct {
			Options struct {
				External *struct {
					AllowedHosts []string `json:"allowedHosts"`
				} `json:"external"`
			} `json:"options"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &answer); err != nil {
			t.Fatalf("%s: %v in %s", tc.options, err, rec.Body)
		}
		ext := answer.Options.External
		if tc.hosts == "-" {
			if ext != nil && ext.AllowedHosts != nil {
				t.Errorf("%s: options %v", tc.options, ext.AllowedHosts)
			}
		} else if ext == nil || ext.AllowedHosts == nil || strings.Join(ext.AllowedHosts, " ") != strings.TrimSpace(tc.hosts) {
			t.Errorf("%s: options %+v", tc.options, ext)
		}
	}
}

func TestAllowedHostsAreLimited(t *testing.T) {
	s, _ := newTestServer(t, fixtureOpts{options: `{"external": {"allowedHosts": [` + strings.Repeat(`"a.example.com",`, 80) + `"b.com"]}}`})
	csp := do(s, "GET", "/page.html", "", nil).Header().Get("Content-Security-Policy")
	if n := strings.Count(csp, "a.example.com"); n != 50 || strings.Contains(csp, "b.com") {
		t.Errorf("%d hosts: %s", n, csp)
	}
}
