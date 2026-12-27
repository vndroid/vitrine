package main

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vndroid/vitrine/internal/config"
	"github.com/vndroid/vitrine/web"
)

func TestNewReporter(t *testing.T) {
	load := func(options string) *config.Config {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "options.json"), []byte(options), 0o600); err != nil {
			t.Fatal(err)
		}
		cfg, err := config.Load(dir, web.Conf())
		if err != nil {
			t.Fatal(err)
		}
		return cfg
	}
	const name = "VITRINE_GA_API_SECRET"
	for _, c := range []struct {
		secret, options, log string
		on                   bool
	}{
		{"", `{"google-tag-id": {"enabled": true, "id": "G-ABC123XYZ9"}}`, "", false},
		{" ", `{}`, "", false},
		{"s3cret", `{"google-tag-id": {"id": "G-ABC123XYZ9"}}`, "id=G-ABC123XYZ9", true},
		{"s3cret", `{}`, "needs the measurement ID", true}, // the option can still come
	} {
		t.Setenv(name, c.secret)
		var log bytes.Buffer
		r := newReporter(load(c.options), slog.New(slog.NewTextHandler(&log, nil)))
		if (r != nil) != c.on || !strings.Contains(log.String(), c.log) || c.log == "" && log.Len() > 0 || strings.Contains(log.String(), "s3cret") {
			t.Errorf("%+v: %v, log %q", c, r != nil, log.String())
		}
		if _, ok := os.LookupEnv(name); ok {
			t.Error("the programs for thumbnails would get the secret")
		}
		runReporter(r)()
	}
}
