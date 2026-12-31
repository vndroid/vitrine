package server

import (
	"bytes"
	"encoding/json"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/vndroid/vitrine/internal/tree"
)

// listedItem is an entry of a folder for programs. The names are the ones of
// nginx ("autoindex_format json"), which has no href and other times.
type listedItem struct {
	Name  string `json:"name"`
	Type  string `json:"type"` // "directory" or "file"
	Href  string `json:"href"` // escaped, with the base path
	MTime string `json:"mtime,omitempty"`
	Size  *int64 `json:"size,omitempty"`
}

// wantsJSON reports whether the client asks for the entries of a folder
// instead of the page: with "?json", or with an Accept header that prefers it.
func wantsJSON(r *http.Request) bool {
	if r.URL.Query().Has("json") {
		return true
	}
	quality := map[string]float64{}
	for part := range strings.SplitSeq(strings.Join(r.Header.Values("Accept"), ","), ",") {
		name, params, err := mime.ParseMediaType(part)
		if err != nil {
			continue
		}
		quality[name] = 1
		if q, ok := params["q"]; ok {
			quality[name], _ = strconv.ParseFloat(q, 64)
		}
	}
	return quality["application/json"] > quality["text/html"]
}

// serveListing sends the entries of a folder as a JSON array with one line for
// each of them. They are the ones of the page without JavaScript.
func (s *Server) serveListing(w http.ResponseWriter, dir string) {
	_, items, _ := s.tree.Listing(dir, tree.MaxSizeWait)
	var b bytes.Buffer
	b.WriteByte('[')
	for i, it := range items {
		entry := listedItem{Name: it.Name(), Type: "file", Href: it.Href, Size: it.Size}
		if it.IsFolder {
			entry.Type = "directory"
		}
		if !it.ModTime.IsZero() {
			entry.MTime = it.ModTime.UTC().Format(time.RFC3339)
		}
		line, _ := json.Marshal(entry) // can't fail for strings and numbers
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteByte('\n')
		b.Write(line)
	}
	b.WriteString("\n]\n")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Content-Length", strconv.Itoa(b.Len()))
	w.Write(b.Bytes())
}
