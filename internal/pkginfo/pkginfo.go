// Package pkginfo reads the metadata of rpm, deb, apk (Alpine, OpenWrt), ipk
// (OpenWrt, Yocto) and pacman (Arch Linux, MSYS2) packages, such as the name, the
// version and the dependencies.
// Only the start of a file is read, except for an ipk, nothing in it is executed
// and signatures are not verified.
// Packages are not trusted: whatever is read, unpacked or returned is
// limited, so a crafted file can't use up time or memory. The flate and gzip
// readers are not those of the standard library, which make new tables for
// every block: a file of 4 MiB can have more than 100000 blocks.
package pkginfo

import (
	"bytes"
	"errors"
	"io"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	maxPacked = 4 << 20  // bytes that are unpacked, crafted ones are slow
	maxMeta   = 16 << 20 // bytes that come out of it
	maxText   = 16 << 10 // bytes of a description
	maxLine   = 1 << 10  // bytes of any other value
	maxItems  = 500      // items of a relation
	maxTime   = 1 << 36  // Unix seconds, about the year 4000
)

var (
	// ErrFormat is returned for a file that is no package or a broken one.
	ErrFormat = errors.New("not a readable package")
	// ErrAndroid is returned for an Android app, which is named .apk too.
	ErrAndroid = errors.New("an Android app, not a Linux package")
	// ErrVersion is returned for an apk of a version that is not known yet.
	ErrVersion = errors.New("this version of the apk format is not supported")
)

// Relation is a list of packages, like the dependencies.
type Relation struct {
	Name  string   `json:"name"`
	Items []string `json:"items"`
	Total int      `json:"total"` // more than Items if there are many
}

// Info is the metadata of a package. Values a package does not have are
// empty.
type Info struct {
	Format      string     `json:"format"` // rpm, deb, apk, apk3, ipk or pacman
	Name        string     `json:"name"`
	Version     string     `json:"version"`
	Arch        string     `json:"arch"`
	Summary     string     `json:"summary,omitempty"`
	Description string     `json:"description,omitempty"`
	License     string     `json:"license,omitempty"`
	URL         string     `json:"url,omitempty"`
	Maintainer  string     `json:"maintainer,omitempty"`
	Vendor      string     `json:"vendor,omitempty"`
	Section     string     `json:"section,omitempty"`
	Priority    string     `json:"priority,omitempty"`
	Source      string     `json:"source,omitempty"`
	Compression string     `json:"compression,omitempty"`   // of the files in it
	Size        int64      `json:"installedSize,omitempty"` // bytes
	Built       int64      `json:"built,omitempty"`         // Unix seconds
	Relations   []Relation `json:"relations,omitempty"`
}

// Read returns the metadata of the package in r. The format is found by the
// content, not by a file name.
func Read(r io.ReaderAt, size int64) (*Info, error) {
	magic, err := readAt(r, 0, 8)
	if err != nil {
		return nil, ErrFormat
	}
	var info *Info
	switch {
	case bytes.HasPrefix(magic, []byte{0xed, 0xab, 0xee, 0xdb}):
		info, err = readRPM(r)
	case string(magic) == "!<arch>\n":
		info, err = readDeb(r, size)
	case bytes.HasPrefix(magic, []byte{0x1f, 0x8b}) && isIPK(r):
		info, err = readIPK(r, size)
	case bytes.HasPrefix(magic, []byte{0x1f, 0x8b}):
		info, err = readAPK(io.NewSectionReader(r, 0, min(size, maxPacked)))
	case bytes.HasPrefix(magic, []byte("ADB")):
		info, err = readAPK3(r)
	case bytes.HasPrefix(magic, []byte{0x28, 0xb5, 0x2f, 0xfd}):
		info, err = readPacman(r, size, ".zst")
	case bytes.HasPrefix(magic, []byte("\xfd7zXZ\x00")):
		info, err = readPacman(r, size, ".xz")
	case bytes.HasPrefix(magic, []byte("PK\x03\x04")):
		return nil, ErrAndroid
	default:
		return nil, ErrFormat
	}
	if errors.Is(err, ErrVersion) {
		return nil, err
	}
	if err != nil || info.Name == "" {
		return nil, ErrFormat
	}
	info.Size = max(info.Size, 0)
	if info.Built < 0 || info.Built > maxTime {
		info.Built = 0
	}
	return info, nil
}

// readAt reads n bytes at off.
func readAt(r io.ReaderAt, off int64, n int) ([]byte, error) {
	b := make([]byte, n)
	_, err := io.ReadFull(io.NewSectionReader(r, off, int64(n)), b)
	return b, err
}

// text cleans a value of several lines: valid UTF-8 of a limited length,
// without control characters and those that change the direction of the text
// (they can make an address look like another one).
func text(s string) string { return clean(s, maxText) }

// line cleans a value of one line.
func line(s string) string { return strings.Join(strings.Fields(clean(s, maxLine)), " ") }

func clean(s string, limit int) string {
	if len(s) > limit {
		for limit > 0 && !utf8.RuneStart(s[limit]) {
			limit-- // don't cut a character in two
		}
		s = s[:limit] + "…"
	}
	// bytes that are no UTF-8 become U+FFFD
	s = strings.Map(func(r rune) rune {
		if r != '\n' && r != '\t' && unicode.In(r, unicode.Cc, unicode.Bidi_Control) {
			return -1
		}
		return r
	}, s)
	return strings.Trim(s, "\n\t ")
}

// number parses a size or a time, one that makes no sense is 0.
func number(s string) int64 {
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n < 0 || n > 1<<50 {
		return 0
	}
	return n
}

// relate adds a relation if it has items.
func (i *Info) relate(name string, items []string) {
	rel := Relation{Name: name}
	for _, item := range items {
		if strings.TrimSpace(item) == "" {
			continue
		}
		if rel.Total++; rel.Total <= maxItems {
			rel.Items = append(rel.Items, line(item))
		}
	}
	if rel.Total > 0 {
		i.Relations = append(i.Relations, rel)
	}
}
