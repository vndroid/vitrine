package web

import (
	"encoding/json"
	"encoding/xml"
	"io"
	"io/fs"
	"path"
	"strings"
	"testing"

	"github.com/vndroid/vitrine/internal/jsonc"
)

func readConf(t *testing.T, name string, v any) {
	t.Helper()
	data, err := fs.ReadFile(Conf(), name)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(jsonc.Strip(data), v); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
}

// An icon or a preview of a type that no file has would never be seen.
func TestIconsAndPreviewsHaveATypeOfFile(t *testing.T) {
	types := map[string][]string{}
	readConf(t, "types.json", &types)
	icons, err := fs.Glob(Public(), "images/themes/comity/*.svg")
	if err != nil || len(icons) < 50 {
		t.Fatalf("%d icons, %v", len(icons), err)
	}
	for _, icon := range icons {
		if name := strings.TrimSuffix(path.Base(icon), ".svg"); len(types[name]) == 0 {
			t.Errorf("%s: no files of this type", icon)
		}
		f, err := Public().Open(icon)
		if err != nil {
			t.Fatal(err)
		}
		for d := xml.NewDecoder(f); err == nil; {
			_, err = d.Token()
		}
		f.Close()
		if err != io.EOF {
			t.Errorf("%s: %v", icon, err)
		}
	}
	var options struct {
		Text struct {
			Styles map[string]int `json:"styles"`
		} `json:"preview-txt"`
	}
	readConf(t, "options.json", &options)
	if len(options.Text.Styles) < 50 {
		t.Errorf("%d styles", len(options.Text.Styles))
	}
	for name := range options.Text.Styles {
		if len(types[name]) == 0 {
			t.Errorf("preview-txt.styles: no files of the type %s", name)
		}
	}
}

// Each pattern belongs to one type, so the order matters only for the few
// names that match two of them.
func TestPatternsAreUnique(t *testing.T) {
	types := map[string][]string{}
	readConf(t, "types.json", &types)
	seen := map[string]string{}
	for name, patterns := range types {
		for _, p := range patterns {
			if other, ok := seen[p]; ok {
				t.Errorf("%q is in %s and %s", p, other, name)
			}
			seen[p] = name
		}
	}
}
