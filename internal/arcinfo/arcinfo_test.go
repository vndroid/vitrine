package arcinfo

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/ulikunitz/xz/lzma"
)

const limit = 1000

var mtime = time.Date(2026, 12, 24, 8, 30, 10, 0, time.UTC)

func read(b []byte, limit int) (*List, error) {
	return Read(bytes.NewReader(b), int64(len(b)), limit)
}

func mustRead(t *testing.T, b []byte, limit int) *List {
	t.Helper()
	l, err := read(b, limit)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func wantEntries(t *testing.T, l *List, format string, want ...Entry) {
	t.Helper()
	if l.Format != format || l.Total != len(want) || l.More {
		t.Errorf("list = %s, %d entries, more = %v, want %s with %d", l.Format, l.Total, l.More, format, len(want))
	}
	if !reflect.DeepEqual(l.Entries, want) {
		t.Errorf("entries\n got %+v\nwant %+v", l.Entries, want)
	}
}

func u16(v int) []byte { return binary.LittleEndian.AppendUint16(nil, uint16(v)) }
func u32(v int) []byte { return binary.LittleEndian.AppendUint32(nil, uint32(v)) }
func u64(v int) []byte { return binary.LittleEndian.AppendUint64(nil, uint64(v)) }

func dos(t time.Time) int {
	return (t.Year()-1980)<<25 | int(t.Month())<<21 | t.Day()<<16 | t.Hour()<<11 | t.Minute()<<5 | t.Second()/2
}

func cat(parts ...any) []byte {
	var b []byte
	for _, p := range parts {
		switch p := p.(type) {
		case int:
			b = append(b, byte(p))
		case string:
			b = append(b, p...)
		case []byte:
			b = append(b, p...)
		default:
			panic(p)
		}
	}
	return b
}

// zip

func zipFile(t testing.TB, headers ...*zip.FileHeader) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, h := range headers {
		f, err := w.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasSuffix(h.Name, "/") {
			io.WriteString(f, "hello")
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func manyFiles(n int) []*zip.FileHeader {
	h := make([]*zip.FileHeader, n)
	for i := range h {
		h[i] = &zip.FileHeader{Name: fmt.Sprintf("dir/%06d", i)}
	}
	return h
}

func TestZip(t *testing.T) {
	b := zipFile(t,
		&zip.FileHeader{Name: "資料夾/", Modified: mtime},
		&zip.FileHeader{Name: "資料夾/a<b>.txt", Modified: mtime, Method: zip.Deflate},
		&zip.FileHeader{Name: "old.txt", ModifiedDate: uint16(dos(mtime) >> 16), ModifiedTime: uint16(dos(mtime) & 0xffff)},
		&zip.FileHeader{Name: "no time"},
		&zip.FileHeader{Name: "secret", Flags: 1},
		&zip.FileHeader{Name: "\xd7\xca\xc1\xcf.txt", NonUTF8: true},
		&zip.FileHeader{Name: "a\u202egpj\x1b.exe"},
		&zip.FileHeader{Name: `win\dir\x.txt`},
	)
	want := []Entry{
		{Name: "資料夾/", Time: mtime.Unix(), Dir: true},
		{Name: "資料夾/a<b>.txt", Size: 5, Time: mtime.Unix()},
		{Name: "old.txt", Size: 5, Time: mtime.Unix(), Local: true},
		{Name: "no time", Size: 5, Local: true},
		{Name: "secret", Size: 5, Local: true, Enc: true},
		{Raw: []byte("\xd7\xca\xc1\xcf.txt"), Size: 5, Local: true},
		{Name: "agpj.exe", Size: 5, Local: true},
		{Name: "win/dir/x.txt", Size: 5, Local: true},
	}
	l := mustRead(t, b, limit)
	wantEntries(t, l, "zip", want...)
	// a program that unpacks it, and a comment
	b = cat("PK\x03\x04", strings.Repeat("MZ", 500), b)
	b[len(b)-2] = 4
	wantEntries(t, mustRead(t, append(b, "note"...), limit), "zip", want...)

	wantEntries(t, mustRead(t, zipFile(t), limit), "zip") // empty
}

func TestZipExtra(t *testing.T) {
	name := "old.txt"
	unicode := func(sum uint32) []byte { return cat(u16(0x7075), u16(5+7), 1, u32(int(sum)), "新.txt") }
	b := zipFile(t,
		&zip.FileHeader{Name: name, Extra: unicode(crc32.ChecksumIEEE([]byte(name)))},
		&zip.FileHeader{Name: name, Extra: unicode(1)}, // belongs to another name
		&zip.FileHeader{Name: name, Extra: cat(u16(0x7075), u16(500))},
	)
	l := mustRead(t, b, limit)
	if l.Total != 3 || l.Entries[0].Name != "新.txt" || l.Entries[1].Name != name || l.Entries[2].Name != name {
		t.Errorf("entries = %+v", l.Entries)
	}
}

func TestZip64(t *testing.T) {
	entry := func(size int, extra []byte) []byte {
		return cat("PK\x01\x02", 45, 3, 45, 0, u16(0), u16(0), u32(dos(mtime)), u32(0), u32(-1), u32(size),
			u16(3), u16(len(extra)), u16(0), u16(0), u16(0), u32(0), u32(0), "big", extra)
	}
	dir := entry(-1, cat(u16(1), u16(16), u64(5<<40), u64(4<<40)))
	b := cat("PK\x03\x04", dir)
	at := len(b)
	b = cat(b, "PK\x06\x06", u64(44), u16(45), u16(45), u32(0), u32(0), u64(1), u64(1), u64(len(dir)), u64(4),
		"PK\x06\x07", u32(0), u64(at), u32(1),
		"PK\x05\x06", u16(0), u16(0), u16(-1), u16(-1), u32(-1), u32(-1), u16(0))
	wantEntries(t, mustRead(t, b, limit), "zip", Entry{Name: "big", Size: 5 << 40, Time: mtime.Unix(), Local: true})

	// the number of files is wrong, or the record is somewhere else
	for off, v := range map[int]int{at + 32: 1 << 40, at + 40: 1 << 50, at + 56 + 8: 1 << 60} {
		bad := bytes.Clone(b)
		copy(bad[off:], u64(v))
		if l, err := read(bad, limit); !errors.Is(err, ErrFormat) {
			t.Errorf("%d at %d = %+v, %v", v, off, l, err)
		}
	}
}

func TestZipNumbers(t *testing.T) {
	b := zipFile(t, manyFiles(limit+1)...)
	if l := mustRead(t, b, limit); l.Total != limit+1 || l.More || l.Entries != nil {
		t.Errorf("above the limit = %+v", l)
	}
	if l := mustRead(t, b, limit+1); l.Total != limit+1 || len(l.Entries) != limit+1 {
		t.Errorf("at the limit = %d of %d", len(l.Entries), l.Total)
	}
	// 65,600 files of a program that does not know zip64
	b = zipFile(t, manyFiles(65600)...)
	i := bytes.LastIndex(b, []byte("PK\x06\x06"))
	size, off := le.Uint64(b[i+40:]), le.Uint64(b[i+48:])
	b = cat(b[:i], "PK\x05\x06", u32(0), u16(65600), u16(65600), u32(int(size)), u32(int(off)), u16(0))
	if l := mustRead(t, b, limit); l.Total != 65535 || !l.More || l.Entries != nil {
		t.Errorf("without zip64 = %d, %v", l.Total, l.More)
	}
	// a list of 5 MB with few files
	long := make([]*zip.FileHeader, 100)
	for i := range long {
		long[i] = &zip.FileHeader{Name: strings.Repeat("é", 25000)}
	}
	if l := mustRead(t, zipFile(t, long...), limit); l.Total != 0 || !l.More || l.Format != "zip" {
		t.Errorf("large list = %d, %v", l.Total, l.More)
	}
	l := mustRead(t, zipFile(t, long[:2]...), limit)
	if want := strings.Repeat("é", maxName/2) + "…"; l.Entries[1].Name != want {
		t.Errorf("a long name has %d bytes, want %d", len(l.Entries[1].Name), len(want))
	}
}

// 7z

func num7(v int) []byte { return cat(0xff, u64(v)) }

// file7 is a 7z file with a header, and data in front of it.
func file7(header, data []byte) []byte {
	start := cat(u64(len(data)), u64(len(header)), u32(int(crc32.ChecksumIEEE(header))))
	return cat("7z\xbc\xaf\x27\x1c", 0, 4, u32(int(crc32.ChecksumIEEE(start))), start, data, header)
}

func names7(names ...string) []byte {
	b := []byte{0}
	for _, n := range names {
		for _, c := range utf16.Encode([]rune(n)) {
			b = append(b, u16(int(c))...)
		}
		b = append(b, 0, 0)
	}
	return cat(k7Names, num7(len(b)), b)
}

func packed7(method string, props string, plain int, data []byte) []byte {
	coder := cat(len(method), method)
	if props != "" {
		coder = cat(len(method)|0x20, method, len(props), props)
	}
	return file7(cat(k7EncodedHeader, k7PackInfo, num7(0), num7(1), k7Size, num7(len(data)), k7End,
		k7UnpackInfo, k7Folder, num7(1), 0, 1, coder, k7UnpackSize, num7(plain), k7End, k7End), data)
}

func TestSevenZip(t *testing.T) {
	b, err := os.ReadFile("testdata/names.7z") // made by libarchive, with a packed header
	if err != nil {
		t.Fatal(err)
	}
	const at = 1798131988
	wantEntries(t, mustRead(t, b, limit), "7z",
		Entry{Name: "./a<b>.html", Size: 2, Time: at},
		Entry{Name: "./資料夾/說明 文件.txt", Size: 3, Time: at},
		Entry{Name: "./資料夾", Time: at, Dir: true},
		Entry{Name: ".", Time: at, Dir: true})
	if l := mustRead(t, b, 3); l.Total != 4 || l.More || l.Entries != nil {
		t.Errorf("above the limit = %+v", l)
	}
	wantEntries(t, mustRead(t, file7(nil, nil), limit), "7z")
}

// two folders of files: one with two files in it, one with a password
func header7() []byte {
	return cat(k7Header, k7Archive, k7Names, num7(2), "xx", k7End, k7MainStreams,
		k7PackInfo, num7(0), num7(3), k7Size, num7(7), num7(8), num7(9), k7Digest, 0, 0b0100_0000, u32(1), k7End,
		k7UnpackInfo, k7Folder, num7(2), 0,
		1, len(method7LZMA2)|0x20, method7LZMA2, 1, 24,
		// two coders, the second one gets its data from the first
		2, len(method7AES)|0x20, method7AES, 1, 0, len(method7LZMA)|0x20, method7LZMA, 5, "12345", 1, 0,
		k7UnpackSize, num7(30), num7(50), num7(40), k7Digest, 1, u32(1), u32(2), k7End,
		k7SubStreams, k7NumUnpackStream, num7(2), num7(1), k7Size, num7(10), k7Digest, 1, u32(1), u32(2), k7End,
		k7End,
		k7Files, num7(5), 0x19, num7(3), "\x00\x00\x00", k7EmptyStream, num7(1), 0b0101_0000, k7EmptyFile, num7(1), 0b0100_0000,
		names7("a.txt", "dir", "b.txt", "empty.txt", "c.txt"),
		k7ModTime, num7(3+8), 0, 0b1000_0000, 0, u64((int(mtime.Unix())+11644473600)*1e7), k7End, k7End)
}

func TestSevenZipHeader(t *testing.T) {
	want := []Entry{
		{Name: "a.txt", Size: 10, Time: mtime.Unix(), Enc: true},
		{Name: "dir", Dir: true},
		{Name: "b.txt", Size: 20, Enc: true},
		{Name: "empty.txt"},
		{Name: "c.txt", Size: 40, Enc: true},
	}
	h := header7()
	wantEntries(t, mustRead(t, file7(h, nil), limit), "7z", want...)

	// the same header, packed
	wantEntries(t, mustRead(t, packed7(method7Copy, "", len(h), h), limit), "7z", want...)
	var buf bytes.Buffer
	w, err := lzma.NewWriter2(&buf)
	if err != nil {
		t.Fatal(err)
	}
	w.Write(h)
	w.Close()
	wantEntries(t, mustRead(t, packed7(method7LZMA2, "\x18", len(h), buf.Bytes()), limit), "7z", want...)

	if _, err := read(packed7(method7AES, "\x00", len(h), h), limit); !errors.Is(err, ErrEncrypted) {
		t.Errorf("encrypted names = %v", err)
	}
	if _, err := read(packed7("\x03\x04\x01", "", len(h), h), limit); !errors.Is(err, ErrFormat) {
		t.Errorf("unknown method = %v", err)
	}
	if l := mustRead(t, packed7(method7Copy, "", maxPlain+1, h), limit); !l.More || l.Total != 0 {
		t.Errorf("large header = %+v", l)
	}
}

// Small files that ask for a lot of memory or time.
func TestSevenZipHostile(t *testing.T) {
	pad := make([]byte, 3<<20)
	folders := func(n int, folder ...any) []byte {
		return cat(k7Header, k7MainStreams, k7UnpackInfo, k7Folder, num7(n), 0, bytes.Repeat(cat(folder...), n),
			k7UnpackSize, bytes.Repeat([]byte{5}, n), k7End)
	}
	for name, h := range map[string][]byte{
		"folder without coders":  cat(folders(1, 0), k7End, k7Files, num7(0), k7End),
		"coder without a stream": cat(folders(1, 1, 0x11, 0, num7(1), num7(0)), k7End, k7Files, num7(0), k7End),
		"many coders":            folders(1, num7(1<<40)),
		"many packed streams":    cat(k7Header, k7MainStreams, k7PackInfo, 0, num7(24<<20), k7Size, pad),
		"many files in folders": cat(folders(400, 1, 1, 0), k7SubStreams, k7NumUnpackStream,
			bytes.Repeat(num7(3<<20), 400), k7Digest, 0, pad),
		"many parts": cat(folders(1, 1, 1, 0), bytes.Repeat(cat(k7SubStreams, k7NumUnpackStream, num7(1<<20), k7End), 100_000)),
		"many properties": cat(k7Header, k7Files, num7(limit), k7EmptyStream, num7(125), pad[:125],
			bytes.Repeat([]byte{k7EmptyFile, 0}, 1<<20), pad[:1<<20]),
		"many files": cat(k7Header, k7Files, num7(1<<62), pad),
	} {
		if len(h) > maxHeader {
			t.Fatalf("%s: a header of %d bytes is not read at all", name, len(h))
		}
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		start := time.Now()
		l, err := read(file7(h, nil), limit)
		runtime.ReadMemStats(&after)
		if err == nil && !(l.More && l.Total == 0) {
			t.Errorf("%s: %+v", name, l)
		}
		if mem := (after.TotalAlloc - before.TotalAlloc) >> 20; mem > 100 {
			t.Errorf("%s: %d MiB allocated", name, mem)
		}
		if d := time.Since(start); d > time.Second {
			t.Errorf("%s: took %v", name, d)
		}
	}
}

// rar

func vint(v int) (b []byte) {
	for ; v > 127; v >>= 7 {
		b = append(b, byte(v)|0x80)
	}
	return append(b, byte(v))
}

func block5(kind, flags int, body, extra, data []byte) []byte {
	h := cat(vint(kind))
	if extra != nil {
		flags |= 1
	}
	if data != nil {
		flags |= 2
	}
	h = cat(h, vint(flags))
	if extra != nil {
		h = cat(h, vint(len(extra)))
	}
	if data != nil {
		h = cat(h, vint(len(data)))
	}
	h = cat(h, body, extra)
	h = cat(vint(len(h)), h)
	return cat(u32(int(crc32.ChecksumIEEE(h))), h, data)
}

const rar5Start = "Rar!\x1a\x07\x01\x00"

func rar5File(name string, flags int, size int, extra []byte) []byte {
	b := cat(vint(flags), vint(size), vint(0o644))
	if flags&2 != 0 {
		b = cat(b, u32(int(mtime.Unix())))
	}
	if flags&4 != 0 {
		b = cat(b, u32(1))
	}
	return block5(2, 0, cat(b, vint(0), vint(1), vint(len(name)), name), extra, make([]byte, min(size, 5000)))
}

func TestRar5(t *testing.T) {
	end := block5(5, 0, vint(0), nil, nil)
	record := func(b ...any) []byte { r := cat(b...); return cat(vint(len(r)), r) }
	windows := (int(mtime.Unix()) + 11644473600) * 1e7
	files := cat(
		rar5File("資料夾", 1|2, 0, nil),
		rar5File("資料夾/a<b>.txt", 2|4, 6000, nil),
		rar5File("secret", 4, 300, cat(record(1, "x"), record(3, 1|2, u32(int(mtime.Unix()))))),
		block5(3, 0, cat("CMT"), nil, make([]byte, 9000)),
		rar5File("windows", 8, 5, record(3, 2, u64(windows))),
		rar5File("no time", 0, 5, record(3, 1|4, u32(77))),
	)
	want := []Entry{
		{Name: "資料夾", Time: mtime.Unix(), Dir: true},
		{Name: "資料夾/a<b>.txt", Size: 6000, Time: mtime.Unix()},
		{Name: "secret", Size: 300, Time: mtime.Unix(), Enc: true},
		{Name: "windows", Size: -1, Time: mtime.Unix()},
		{Name: "no time", Size: 5},
	}
	b := cat(rar5Start, block5(1, 0, vint(0), nil, nil), files, end)
	wantEntries(t, mustRead(t, b, limit), "rar5", want...)
	wantEntries(t, mustRead(t, cat(b, "something else"), limit), "rar5", want...)
	if l := mustRead(t, b, 4); l.Total != 4 || !l.More || l.Entries != nil {
		t.Errorf("above the limit = %+v", l)
	}

	l := mustRead(t, cat(rar5Start, block5(1, 0, cat(vint(1|2), vint(3)), nil, nil), files), limit)
	if !l.Volume {
		t.Error("a volume is not marked")
	}
	wantEntries(t, l, "rar5", want...)

	if _, err := read(cat(rar5Start, block5(4, 0, cat(0, 0, 15, make([]byte, 16)), nil, nil), "secret"), limit); !errors.Is(err, ErrEncrypted) {
		t.Errorf("encrypted names = %v", err)
	}
	// cut off in the third file: the first ones are shown
	i := bytes.Index(b, []byte("secret"))
	if l := mustRead(t, b[:i], limit); l.Total != 2 || !l.More || !reflect.DeepEqual(l.Entries, want[:2]) {
		t.Errorf("cut off = %+v", l)
	}
	for _, bad := range [][]byte{b[:8+3], b[:24], cat(rar5Start, make([]byte, 100)), cat(rar5Start, bytes.Repeat([]byte{0xff}, 100))} {
		if l, err := read(bad, limit); !errors.Is(err, ErrFormat) {
			t.Errorf("%x = %+v, %v", bad[:8], l, err)
		}
	}
}

const rar4Start = "Rar!\x1a\x07\x00"

func block4(kind, flags int, body ...any) []byte {
	b := cat(body...)
	h := cat(kind, u16(flags), u16(7+len(b)), b)
	return cat(u16(int(crc32.ChecksumIEEE(h))), h)
}

func rar4File(flags, size int, name string) []byte {
	return cat(block4(0x74, 0x8000|flags, u32(size), u32(size), 2, u32(1), u32(dos(mtime)), 20, 0x30, u16(len(name)), u32(0o644), name), make([]byte, size))
}

func TestRar4(t *testing.T) {
	b := cat(rar4Start, block4(0x73, 0, "123456"),
		rar4File(0xe0, 0, "dir"),
		rar4File(0, 6000, `dir\a.txt`),
		rar4File(4, 30, "secret"),
		// "日本.txt": the high byte 0, two characters of 2 bytes, then 4 of the plain name
		rar4File(0x200, 5, "??.txt\x00\x00\xac\xe5\x65\x2c\x67\x02"),
		// "жук": the high byte 4, 3 characters with it
		rar4File(0x200, 5, "???\x00\x04\x54\x36\x43\x3a"),
		rar4File(0, 5, "\xd7\xca\xc1\xcf"),
		block4(0x7a, 0, "other"),
		block4(0x7b, 0x4000))
	at := mtime.Unix()
	want := []Entry{
		{Name: "dir", Time: at, Local: true, Dir: true},
		{Name: "dir/a.txt", Size: 6000, Time: at, Local: true},
		{Name: "secret", Size: 30, Time: at, Local: true, Enc: true},
		{Name: "日本.txt", Size: 5, Time: at, Local: true},
		{Name: "жук", Size: 5, Time: at, Local: true},
		{Raw: []byte("\xd7\xca\xc1\xcf"), Size: 5, Time: at, Local: true},
	}
	wantEntries(t, mustRead(t, b, limit), "rar", want...)

	// more than 4 GiB, the content is cut off
	big := cat(rar4Start, block4(0x73, 1, "123456"), rar4File(0, 1, "x"),
		block4(0x74, 0x8100, u32(1), u32(2), 2, u32(1), u32(0), 20, 0x30, u16(3), u32(0o644), u32(2), u32(3), "big"))
	l := mustRead(t, big, limit)
	if l.Total != 1 || !l.More || !l.Volume {
		t.Errorf("cut off = %+v", l)
	}
	if _, err := read(cat(rar4Start, block4(0x73, 0x80, "123456"), "secret"), limit); !errors.Is(err, ErrEncrypted) {
		t.Errorf("encrypted names = %v", err)
	}
}

// Blocks without files don't go on forever.
func TestRarHostile(t *testing.T) {
	b := cat(rar5Start, bytes.Repeat(block5(9, 0, nil, nil, nil), 1<<20))
	if l := mustRead(t, b, limit); l.Total != 0 || !l.More {
		t.Errorf("list = %+v", l)
	}
}

type countingReader struct {
	*bytes.Reader
	reads int
}

func (r *countingReader) ReadAt(b []byte, off int64) (int, error) {
	r.reads++
	return r.Reader.ReadAt(b, off)
}

// Every read is a system call, on some disks one of 10 ms.
func TestReads(t *testing.T) {
	small := []byte(rar5Start)
	for i := range 900 {
		small = append(small, rar5File(fmt.Sprintf("file-%03d", i), 2, 10, nil)...)
	}
	z := zipFile(t, manyFiles(900)...)
	for name, x := range map[string]struct {
		b    []byte
		most int
	}{"zip": {z, 4}, "rar": {small, 30}} {
		r := &countingReader{Reader: bytes.NewReader(x.b)}
		if l, err := Read(r, int64(len(x.b)), limit); err != nil || l.Total != 900 {
			t.Fatalf("%s: %+v, %v", name, l, err)
		}
		if r.reads > x.most {
			t.Errorf("%s: %d reads, want at most %d", name, r.reads, x.most)
		}
	}
}

func TestNoArchive(t *testing.T) {
	for _, s := range []string{
		"", "P", "hello", "BZh9", rar4Start[:6], "PK\x03\x04", "PK\x05\x06", "PK\x03\x04" + strings.Repeat("x", 100),
		"7z\xbc\xaf\x27\x1c", "7z\xbc\xaf\x27\x1c" + strings.Repeat("\x00", 100),
	} {
		if l, err := read([]byte(s), limit); !errors.Is(err, ErrFormat) {
			t.Errorf("%q = %+v, %v", s, l, err)
		}
	}
}

func FuzzRead(f *testing.F) {
	b, _ := os.ReadFile("testdata/names.7z")
	f.Add(b)
	f.Add(file7(header7(), nil))
	f.Add(zipFile(f, &zip.FileHeader{Name: "a/b", Modified: mtime}))
	f.Add(cat(rar5Start, block5(1, 0, vint(0), nil, nil), rar5File("a", 2|4, 6, nil)))
	f.Add(cat(rar4Start, block4(0x73, 0, "123456"), rar4File(0x200, 5, "??.txt\x00\x00\xac\xe5\x65\x2c\x67\x02")))
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) >= 32 && string(b[:2]) == "7z" { // let changes of the header through
			off, n := le.Uint64(b[12:]), le.Uint64(b[20:])
			if rest := uint64(len(b) - 32); off <= rest && n <= rest-off {
				copy(b[28:], u32(int(crc32.ChecksumIEEE(b[32+off:][:n]))))
			}
			copy(b[8:], u32(int(crc32.ChecksumIEEE(b[12:32]))))
		}
		l, err := read(b, 10)
		if err != nil {
			if !errors.Is(err, ErrFormat) && !errors.Is(err, ErrEncrypted) {
				t.Errorf("error = %v", err)
			}
			return
		}
		if len(l.Entries) > 10 || l.Total < 0 || len(l.Entries) > l.Total {
			t.Errorf("%d entries of %d", len(l.Entries), l.Total)
		}
	})
}
