package pkginfo

import (
	"bytes"
	"compress/flate"
	"encoding/binary"
	"math/rand/v2"
	"os"
	"slices"
	"strings"
	"testing"
)

// adbWriter builds the first block of a package of apk-tools 3.
type adbWriter []byte

// add appends data at a multiple of align and returns the value for it.
func (w *adbWriter) add(kind uint32, align int, data []byte) uint32 {
	for len(*w)%align != 0 {
		*w = append(*w, 0)
	}
	off := uint32(len(*w))
	*w = append(*w, data...)
	return kind<<28 | off
}

// value adds a text, a number or an object, which is a list of values. An
// uint32 is a value that is there already or a wrong one.
func (w *adbWriter) value(v any) uint32 {
	le := binary.LittleEndian
	switch v := v.(type) {
	case uint32:
		return v
	case int:
		return w.value(uint64(v))
	case uint64:
		switch {
		case v < 1<<28:
			return adbInt<<28 | uint32(v)
		case v < 1<<32:
			return w.add(adbInt32, 4, le.AppendUint32(nil, uint32(v)))
		}
		return w.add(adbInt64, 4, le.AppendUint64(nil, v))
	case string:
		switch n := len(v); {
		case n == 0:
			return 0
		case n < 1<<8:
			return w.add(adbBlob8, 1, append([]byte{byte(n)}, v...))
		case n < 1<<16:
			return w.add(adbBlob16, 2, append(le.AppendUint16(nil, uint16(n)), v...))
		}
		return w.add(adbBlob32, 4, append(le.AppendUint32(nil, uint32(len(v))), v...))
	case []any:
		slots := le.AppendUint32(nil, uint32(len(v)+1))
		for _, item := range v {
			slots = le.AppendUint32(slots, w.value(item))
		}
		return w.add(adbObject, 4, slots)
	}
	return 0 // not set
}

// file returns the file with the values of the metadata by slot.
func (w *adbWriter) file(meta map[int]any) []byte {
	slots := make([]any, 0x15)
	for i, v := range meta {
		slots[i-1] = v
	}
	if len(*w) == 0 {
		*w = make(adbWriter, 8)
	}
	root := w.value([]any{slots, []any{"the files"}})
	binary.LittleEndian.PutUint32((*w)[4:], root)
	b := adbHeader(len(*w))
	b = append(b, *w...)
	for len(b)%8 != 0 {
		b = append(b, 0)
	}
	return append(b, "\x10\x00\x00\x80\x03\x00\x00\x00\x01\x00\x00\x00file"...) // type 2, 16 bytes
}

// adbHeader returns the headers of a file and a first block of n bytes.
func adbHeader(n int) []byte {
	return binary.LittleEndian.AppendUint32([]byte("ADB.pckg"), uint32(n+4))
}

func adbFile(meta map[int]any) []byte { return new(adbWriter).file(meta) }

// The ways to compress a file by how it starts. The last byte is the level.
const (
	deflated     = "ADBd"
	noneNamed    = "ADBc\x00\x01"
	deflateNamed = "ADBc\x01\x09"
	zstdNamed    = "ADBc\x02\x13"
)

func packADB(start string, b []byte, window int) []byte {
	switch start {
	case deflated, deflateNamed:
		var z bytes.Buffer
		w, _ := flate.NewWriter(&z, 9)
		w.Write(b)
		w.Close()
		b = z.Bytes()
	case zstdNamed:
		b = pack(".zst", b, window)
	}
	return append([]byte(start), b...)
}

// adbMeta are the values of apkInfo.
var adbMeta = map[int]any{
	0x01: "hello", 0x02: "2.12.3-r1", 0x03: "unique id", 0x04: "example package", 0x05: "aarch64_cortex-a53",
	0x06: "GPL-3.0-or-later", 0x07: "hello-src", 0x08: "Jörg Müller", 0x09: "https://www.gnu.org/software/hello/",
	0x0a: "commit", 0x0b: 1765432100, 0x0c: uint64(5 << 30), 0x0e: 100,
	0x0f: []any{
		[]any{"so:libc.musl-x86_64.so.1"}, []any{"zlib", "1.3.1-r2"}, []any{"hello-traditional", nil, adbConflict | adbEqual},
		[]any{"old", "2.0", adbConflict | adbLess}, []any{"older", "1", adbConflict | adbEqual}, []any{"bar", "2", adbLess},
		[]any{"baz", "1", adbGreater}, []any{"qux", "3", adbLess | adbEqual}, []any{"openssl", "3.0", adbGreater | adbEqual},
		[]any{"quux", "1.2", adbFuzzy | adbEqual}, []any{"corge", "1.3", adbGreater | adbEqual | adbFuzzy},
		[]any{"grault", "4", adbLess | adbEqual | adbFuzzy}, []any{"garply", "Q1abc=", adbLess | adbGreater},
	},
	0x10: []any{[]any{"cmd:hello", "2.12.3-r1"}},
	0x11: []any{[]any{"hello-old", "2", adbLess}},
	0x12: []any{[]any{"docs"}, []any{"hello", "2.12.3-r1"}},
	0x13: []any{[]any{"hello-lang"}},
	0x15: []any{"a tag"},
}

func TestAPK3(t *testing.T) {
	want := Info{
		Format: "apk3", Name: "hello", Version: "2.12.3-r1", Arch: "aarch64_cortex-a53", Summary: "example package",
		License: "GPL-3.0-or-later", URL: "https://www.gnu.org/software/hello/", Maintainer: "Jörg Müller",
		Source: "hello-src", Size: 5 << 30, Built: 1765432100,
		Relations: []Relation{
			{"Depends", []string{"so:libc.musl-x86_64.so.1", "zlib=1.3.1-r2", "bar<2", "baz>1", "qux<=3", "openssl>=3.0",
				"quux~1.2", "corge>~1.3", "grault<~4", "garply><Q1abc="}, 10},
			{"Recommends", []string{"hello-lang"}, 1},
			{"Provides", []string{"cmd:hello=2.12.3-r1"}, 1},
			{"Conflicts", []string{"hello-traditional", "old<2.0", "older=1"}, 3},
			{"Replaces", []string{"hello-old<2"}, 1},
			{"InstallIf", []string{"docs", "hello=2.12.3-r1"}, 2},
		},
	}
	file := adbFile(adbMeta)
	check(t, file, &want)
	for start, compression := range map[string]string{
		deflated: "deflate", noneNamed: "", deflateNamed: "deflate", zstdNamed: "zstd",
	} {
		want.Compression = compression
		check(t, packADB(start, file, 1<<20), &want)
	}
}

// The file is made by "apk mkpkg" of apk-tools 3.0.9, the values are those of
// "apk adbdump".
func TestAPK3File(t *testing.T) {
	b, err := os.ReadFile("testdata/hello-2.12.3-r1.apk")
	if err != nil {
		t.Fatal(err)
	}
	check(t, b, &Info{
		Format: "apk3", Name: "hello", Version: "2.12.3-r1", Arch: "x86_64",
		Summary: `example package: äöü 中文 "quoted"`, License: "GPL-3.0-or-later",
		URL: "https://www.gnu.org/software/hello/", Maintainer: "Jörg Müller <jm@example.org>",
		Source: "hello-src", Compression: "deflate", Size: 21, Built: 1765432100,
		Relations: []Relation{
			{"Depends", []string{"/bin/sh", "bar<2", "baz>1", "corge>~1.3", "grault<~4", "openssl>=3.0", "quux~1.2",
				"qux<=3", "so:libc.musl-x86_64.so.1", "zlib=1.3.1-r2"}, 10},
			{"Recommends", []string{"hello-doc>=2", "hello-lang"}, 2},
			{"Provides", []string{"cmd:hello=2.12.3-r1", "greeter"}, 2},
			{"Conflicts", []string{"hello-traditional", "old<2.0"}, 2},
			{"Replaces", []string{"hello-old<2"}, 1},
			{"InstallIf", []string{"docs", "hello=2.12.3-r1"}, 2},
		},
	})
}

// A short text is shown as the summary, a long one as the description. The
// lengths need 1, 2 and 4 bytes.
func TestAPK3Description(t *testing.T) {
	for _, n := range []int{1, 255, 256, maxSummary, maxSummary + 1, maxText, maxText + 1, 1<<16 - 1, 1 << 16} {
		desc := strings.Repeat("a", n)
		info, err := read(adbFile(map[int]any{0x01: "x", 0x04: desc}))
		if err != nil {
			t.Fatal(err)
		}
		summary, description := desc, ""
		if n > maxSummary {
			summary, description = "", desc
		}
		if n > maxText {
			description = desc[:maxText] + "…"
		}
		if info.Summary != summary || info.Description != description {
			t.Errorf("%d bytes: summary of %d and description of %d bytes", n, len(info.Summary), len(info.Description))
		}
	}
}

// Wrong values are left out, the others are still read.
func TestAPK3DamagedValues(t *testing.T) {
	const outside = 1<<28 - 1
	w := make(adbWriter, 8)
	self := uint32(adbObject<<28 | len(w))
	w = append(w, 2, 0, 0, 0, byte(self), byte(self>>8), byte(self>>16), byte(self>>24)) // holds itself
	end := w.add(adbBlob8, 1, []byte("\xffmore than there is"))
	b := w.file(map[int]any{
		0x01: "hello",
		0x02: uint32(adbBlob8<<28 | outside),
		0x04: uint32(adbBlob32<<28 | outside),
		0x05: self,
		0x06: uint32(0xf<<28 | 1), // the type of an error
		0x07: uint32(1),           // true
		0x08: end | 0x9<<28,       // a length that is far too large
		0x0b: uint32(adbInt32<<28 | outside),
		0x0c: uint32(adbInt64<<28 | outside),
		0x0f: []any{self, uint32(adbObject<<28 | outside), []any{nil, "1"}, []any{"libc"}, "text", 5},
		0x10: uint32(adbArray<<28 | outside),
		0x11: self,
	})
	check(t, b, &Info{Format: "apk3", Name: "hello", Relations: []Relation{{"Depends", []string{"libc"}, 1}}})
}

func TestNoAPK3(t *testing.T) {
	file := adbFile(adbMeta)
	replace := func(old, new string) []byte { return bytes.Replace(file, []byte(old), []byte(new), 1) }
	newer := bytes.Clone(file)
	newer[len(adbHeader(0))] = 1
	tests := []struct {
		name string
		file []byte
		want error
	}{
		{"newer version", newer, ErrVersion},
		{"newer kind of file", []byte("ADBz compressed"), ErrVersion},
		{"newer compression", []byte("ADBc\x03\x00 compressed"), ErrVersion},
		{"broken compression", []byte("ADBd compressed"), ErrFormat},
		{"index of a repository", replace("ADB.pckg", "ADB.indx"), ErrFormat},
		{"compressed twice", packADB(deflated, packADB(deflated, file, 0), 0), ErrFormat},
		{"no block", []byte("ADB.pckg"), ErrFormat},
		{"empty block", append(adbHeader(0), file[12:]...), ErrFormat},
		{"smaller than its header", append(adbHeader(-4), file[12:]...), ErrFormat},
		{"block of another type", append([]byte("ADB.pckg\x00\x01\x00\x40"), file[12:]...), ErrFormat},
		{"no metadata", append(adbHeader(8), make([]byte, 100)...), ErrFormat},
		{"no name", adbFile(map[int]any{0x02: "1"}), ErrFormat},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if info, err := read(tt.file); err != tt.want {
				t.Errorf("Read = %+v, %v, want %v", info, err, tt.want)
			}
		})
	}
}

// The metadata comes after the list of files, which can be long and refer
// back as far as the window reaches.
func TestAPK3ManyFiles(t *testing.T) {
	random := make([]byte, 64<<10)
	rand.NewChaCha8([32]byte{}).Read(random)
	w := slices.Concat(make(adbWriter, 8), random, make([]byte, 9<<20), random)
	file := w.file(adbMeta)
	for name, b := range map[string][]byte{
		"none": file, "deflate": packADB(deflated, file, 0), "zstd": packADB(zstdNamed, file, 64<<20),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if far := len(b) < 2*len(random); far != (name == "zstd") {
				t.Errorf("%d bytes, refers back: %v", len(b), far)
			}
			if info, err := read(b); err != nil || info.Name != "hello" {
				t.Errorf("%+v, %v", info, err)
			}
		})
	}
}
