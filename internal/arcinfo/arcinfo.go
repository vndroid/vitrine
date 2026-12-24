// Package arcinfo lists the files in a zip, 7z or rar archive. It reads only
// the headers, no file is unpacked, and every read and allocation has a limit:
// the archives are untrusted.
package arcinfo

import (
	"encoding/binary"
	"errors"
	"io"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	maxHeader    = 4 << 20         // bytes of the list of a zip or 7z file, as stored
	maxPlain     = 16 << 20        // the list of a 7z file, unpacked
	maxItems     = 1 << 20         // files in a 7z file, and groups of them
	maxRarHeader = 64 << 10        // bytes of the header of a file in a rar file
	maxRarTime   = 3 * time.Second // the headers of a rar file are all over it
	maxName      = 4 << 10
)

var (
	// ErrFormat is returned for everything that can't be read.
	ErrFormat = errors.New("not a readable archive")
	// ErrEncrypted is returned if the names need a password.
	ErrEncrypted = errors.New("the list of files is encrypted")

	errTooLarge = errors.New("the list of files is too large")
)

// Entry is a file or folder in an archive.
type Entry struct {
	Name  string `json:"name,omitempty"`  // the path, "/" separates the folders
	Raw   []byte `json:"raw,omitempty"`   // the name if it is not UTF-8, the browser decodes it
	Size  int64  `json:"size"`            // unpacked, -1 if unknown
	Time  int64  `json:"time,omitempty"`  // seconds since 1970, 0 if unknown
	Local bool   `json:"local,omitempty"` // Time is that of a clock in an unknown time zone
	Dir   bool   `json:"dir,omitempty"`
	Enc   bool   `json:"enc,omitempty"` // the content needs a password
}

// List is the content of an archive.
type List struct {
	Format  string  `json:"format"`            // zip, 7z, rar (up to version 4) or rar5
	Total   int     `json:"total"`             // files and folders, 0 with More: unknown
	More    bool    `json:"more,omitempty"`    // there are more than Total
	Volume  bool    `json:"volume,omitempty"`  // a part of a larger archive
	Entries []Entry `json:"entries,omitempty"` // none if there are more than the limit
}

var le = binary.LittleEndian

// Read lists an archive of the given size. One with more than limit entries
// has only their number: zip and 7z files know it, for a rar file it is the
// limit and More.
func Read(r io.ReaderAt, size int64, limit int) (*List, error) {
	b, err := readAt(r, 0, int(min(size, 32)))
	if err != nil {
		return nil, ErrFormat
	}
	l := &List{}
	switch s := string(b); {
	case strings.HasPrefix(s, "PK\x03\x04"), strings.HasPrefix(s, "PK\x05\x06"):
		l.Format = "zip"
		err = l.readZip(r, size, limit)
	case strings.HasPrefix(s, "7z\xbc\xaf\x27\x1c") && len(b) == 32:
		l.Format = "7z"
		err = l.read7z(r, size, limit, b)
	case strings.HasPrefix(s, "Rar!\x1a\x07\x01\x00"):
		l.Format = "rar5"
		err = l.readRar(r, size, limit, 8, (*rar).next5)
	case strings.HasPrefix(s, "Rar!\x1a\x07\x00"):
		l.Format = "rar"
		err = l.readRar(r, size, limit, 7, (*rar).next4)
	default:
		return nil, ErrFormat
	}
	switch {
	case errors.Is(err, errTooLarge):
		return &List{Format: l.Format, More: true}, nil
	case err != nil:
		return nil, err
	}
	return l, nil
}

func (l *List) add(e Entry) {
	switch {
	case !utf8.ValidString(e.Name):
		e.Raw, e.Name = []byte(e.Name[:min(len(e.Name), maxName)]), ""
	case len(e.Name) > maxName:
		n := maxName
		for !utf8.RuneStart(e.Name[n]) {
			n-- // don't cut a character in two
		}
		e.Name = e.Name[:n] + "…"
	}
	// without control characters and those that change the direction of the
	// text (they can make a name look like another one)
	e.Name = strings.Map(func(r rune) rune {
		if unicode.In(r, unicode.Cc, unicode.Bidi_Control) {
			return -1
		}
		return r
	}, e.Name)
	l.Entries = append(l.Entries, e)
}

func readAt(r io.ReaderAt, off int64, n int) ([]byte, error) {
	b := make([]byte, n)
	if m, err := r.ReadAt(b, off); m < n {
		return nil, err
	}
	return b, nil
}

// dosTime converts a time of MS-DOS, which has no time zone.
func dosTime(t uint32) int64 {
	month, day := int(t>>21&15), int(t>>16&31)
	if month == 0 || day == 0 {
		return 0
	}
	return time.Date(int(t>>25)+1980, time.Month(month), day, int(t>>11&31), int(t>>5&63), int(t&31)*2, 0, time.UTC).Unix()
}

// fileTime converts a time of Windows: units of 100 ns since 1601.
func fileTime(t uint64) int64 {
	if t == 0 {
		return 0
	}
	return int64(t/1e7) - 11644473600
}
