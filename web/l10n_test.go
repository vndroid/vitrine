package web

import (
	"encoding/json"
	"io/fs"
	"strings"
	"testing"

	"github.com/vndroid/vitrine/internal/jsonc"
)

func translations(t *testing.T, name string) map[string]string {
	t.Helper()
	data, err := fs.ReadFile(Conf(), "l10n/"+name)
	if err != nil {
		t.Fatal(err)
	}
	texts := map[string]string{}
	if err := json.Unmarshal(jsonc.Strip(data), &texts); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return texts
}

// A text with a mistyped name would never be shown. Missing texts are fine,
// they are shown in English.
func TestTranslations(t *testing.T) {
	en := translations(t, "en.json")
	entries, err := fs.ReadDir(Conf(), "l10n")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		texts := translations(t, e.Name())
		if texts["lang"] == "" {
			t.Errorf("%s: the name of the language (\"lang\") is missing", e.Name())
		}
		for key, text := range texts {
			if _, ok := en[key]; !ok {
				t.Errorf("%s: %q is not in en.json", e.Name(), key)
			}
			if strings.TrimSpace(text) == "" {
				t.Errorf("%s: %q is empty", e.Name(), key)
			}
		}
	}
}
