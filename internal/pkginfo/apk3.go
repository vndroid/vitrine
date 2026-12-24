package pkginfo

import (
	"bufio"
	"io"
	"strconv"

	"github.com/klauspost/compress/flate"
)

const (
	adbPacked = 8 << 20 // bytes that are unpacked, enough for 160000 files
	adbItems  = 1 << 20 // bytes of the items of all relations
)

// Compressions of a file.
const (
	adbNone = iota
	adbDeflate
	adbZstd
)

// Types of the values.
const (
	adbInt    = 0x1
	adbInt32  = 0x2
	adbInt64  = 0x3
	adbBlob8  = 0x8
	adbBlob16 = 0x9
	adbBlob32 = 0xa
	adbArray  = 0xd
	adbObject = 0xe
)

// How to compare the version of a dependency.
const (
	adbEqual    = 1 << 0
	adbLess     = 1 << 1
	adbGreater  = 1 << 2
	adbFuzzy    = 1 << 3
	adbConflict = 1 << 4
)

// adbFields are the names in ".PKGINFO" by the slots of the metadata.
var adbFields = [...]string{
	0x01: "pkgname",
	0x02: "pkgver",
	0x04: "pkgdesc",
	0x05: "arch",
	0x06: "license",
	0x07: "origin",
	0x08: "maintainer",
	0x09: "url",
	0x0b: "builddate",
	0x0c: "size",
	0x0f: "depend",
	0x10: "provides",
	0x11: "replaces",
	0x12: "install_if",
	0x13: "recommends",
}

// adb is the first block of a package of apk-tools 3, for example one of
// OpenWrt. It holds everything but the content of the files, as a tree: a
// value has 32 bits, the upper 4 are its type and the others a number or the
// offset in the block where the rest is. Arrays and objects are a list of
// slots with values, the first one is the number of slots. The two types mean
// the same: apk-tools writes the array of the dependencies as an object.
//
// The format is described in apk-v3(5). It is called "adb" there, which has
// nothing to do with Android.
type adb []byte

// readAPK3 reads the metadata of a package of apk-tools 3.
func readAPK3(r io.ReaderAt) (*Info, error) {
	b, compression, err := readADB(r)
	if err != nil {
		return nil, err
	}
	pkg := uint32(b.num(4, 4)) // follows the versions of the format
	meta := b.slot(pkg, 1)
	fields, size := map[string][]string{}, 0
	for i, name := range adbFields {
		if name != "" {
			fields[name] = b.texts(b.slot(meta, i), &size)
		}
	}
	return apkMeta("apk3", compression, fields), nil
}

// readADB returns the first block and the name of the compression.
func readADB(r io.ReaderAt) (adb, string, error) {
	magic, err := readAt(r, 0, 6)
	if err != nil {
		return nil, "", err
	}
	compression, start, limit := byte(adbDeflate), int64(4), int64(adbPacked)
	switch magic[3] {
	case 'd':
	case 'c':
		compression, start = magic[4], 6 // [5] is the level
	case '.':
		compression, start, limit = adbNone, 0, maxMeta
	default:
		return nil, "", ErrVersion
	}

	var in io.Reader = bufio.NewReaderSize(io.NewSectionReader(r, start, limit), 64<<10)
	name := ""
	switch compression {
	case adbNone:
	case adbDeflate:
		in, name = flate.NewReader(in), "deflate"
	case adbZstd:
		z, err := newZstdReader(in)
		if err != nil {
			return nil, "", err
		}
		defer z.Close()
		in, name = z, "zstd"
	default:
		return nil, "", ErrVersion
	}
	b, err := readADBBlock(in)
	return b, name, err
}

// readADBBlock reads the headers of the file and the block, and the block.
func readADBBlock(r io.Reader) (adb, error) {
	// The header of the block is its size, which counts these 4 bytes too. The
	// upper 2 bits are its type, 0 for the metadata.
	head := make(adb, 12)
	if _, err := io.ReadFull(r, head); err != nil {
		return nil, err
	}
	size := head.num(8, 4) - 4
	if string(head[:8]) != "ADB.pckg" || size < 8 || size > uint64(maxMeta-len(head)) {
		return nil, ErrFormat
	}
	b := make(adb, size)
	if _, err := io.ReadFull(r, b); err != nil {
		return nil, err
	}
	if b[0] != 0 { // the oldest version that can read it
		return nil, ErrVersion
	}
	return b, nil
}

// num returns the number of n bytes at off, 0 if it is not in the block.
func (b adb) num(off, n int) uint64 {
	if off+n > len(b) {
		return 0
	}
	var x uint64
	for i := range n {
		x |= uint64(b[off+i]) << (8 * i)
	}
	return x
}

// slots returns the number of slots of an array or object, 0 for others. It
// may be more than there are in a damaged one.
func (b adb) slots(v uint32) int {
	kind, off := adbSplit(v)
	if kind != adbArray && kind != adbObject {
		return 0
	}
	return int(min(b.num(off, 4), maxMeta/4))
}

// slot returns the value in slot i of an array or object, 0 if there is none.
func (b adb) slot(v uint32, i int) uint32 {
	if i >= b.slots(v) {
		return 0
	}
	_, off := adbSplit(v)
	return uint32(b.num(off+4*i, 4))
}

// texts returns the items of a list of dependencies, or another value as the
// only item. Items can share their texts, so a small file may have any number
// of long ones: size counts the bytes of all lists, which end at adbItems.
func (b adb) texts(v uint32, size *int) []string {
	n := b.slots(v)
	if n == 0 {
		return []string{b.text(v)}
	}
	var items []string
	for i := 1; i < n && *size < adbItems; i++ {
		item := b.dependency(b.slot(v, i))
		items = append(items, item)
		*size += len(item) + 16 // of the string itself
	}
	return items
}

// dependency returns an item like "openssl>=3.0" or "!hello": an object with
// the name, the version and how to compare it.
func (b adb) dependency(v uint32) string {
	name, version := b.text(b.slot(v, 1)), b.text(b.slot(v, 2))
	if name == "" {
		return ""
	}
	_, op := adbSplit(b.slot(v, 3))
	if op&adbConflict != 0 {
		name = "!" + name
	}
	if version == "" {
		return name
	}
	if op&adbGreater != 0 {
		name += ">"
	}
	if op&adbLess != 0 {
		name += "<"
	}
	if op&adbFuzzy != 0 {
		name += "~"
	} else if op&adbEqual != 0 || op&^adbConflict == 0 { // the default
		name += "="
	}
	return name + version
}

// text returns a text, only the start of a long one, or a number.
func (b adb) text(v uint32) string {
	kind, off := adbSplit(v)
	switch kind {
	case adbInt:
		return strconv.Itoa(off)
	case adbInt32:
		return strconv.FormatUint(b.num(off, 4), 10)
	case adbInt64:
		return strconv.FormatUint(b.num(off, 8), 10)
	case adbBlob8, adbBlob16, adbBlob32:
		size := 1 << (kind - adbBlob8) // bytes of the length in front of it
		n := b.num(off, size)
		if off += size; off <= len(b) && n <= uint64(len(b)-off) {
			return string(b[off:][:min(n, maxText+1)])
		}
	}
	return ""
}

// adbSplit returns the type of a value and its number or offset.
func adbSplit(v uint32) (kind, value int) { return int(v >> 28), int(v & (1<<28 - 1)) }
