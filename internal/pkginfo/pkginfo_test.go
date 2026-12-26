package pkginfo

import (
	"archive/tar"
	"bytes"
	"compress/flate"
	"compress/gzip"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"math/rand/v2"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/klauspost/compress/zstd"
	"github.com/ulikunitz/xz"
)

// tarball returns a tar with the names and contents. The parts of an Alpine
// package have no end mark, except for the last one.
func tarball(end bool, files ...string) []byte {
	var b bytes.Buffer
	w := tar.NewWriter(&b)
	for i := 0; i < len(files); i += 2 {
		w.WriteHeader(&tar.Header{Name: files[i], Mode: 0o644, Size: int64(len(files[i+1])), Typeflag: tar.TypeReg})
		io.WriteString(w, files[i+1])
	}
	if w.Flush(); end {
		w.Close()
	}
	return b.Bytes()
}

// pack compresses data by file extension, window is the dictionary of xz
// and the window of zstd.
func pack(ext string, data []byte, window int) []byte {
	var b bytes.Buffer
	switch ext {
	case ".gz":
		w := gzip.NewWriter(&b)
		w.Write(data)
		w.Close()
	case ".xz":
		w, _ := xz.WriterConfig{DictCap: window}.NewWriter(&b)
		w.Write(data)
		w.Close()
	case ".zst":
		w, _ := zstd.NewWriter(&b, zstd.WithEncoderConcurrency(1), zstd.WithWindowSize(window))
		w.Write(data[:1])
		w.Flush() // the size is not known yet, so the frame has a window
		w.Write(data[1:])
		w.Close()
	default:
		b.Write(data)
	}
	return b.Bytes()
}

// arFile returns an ar archive with the names and contents.
func arFile(members ...string) []byte {
	var b bytes.Buffer
	b.WriteString("!<arch>\n")
	for i := 0; i < len(members); i += 2 {
		fmt.Fprintf(&b, "%-16s%-12d%-6d%-6d%-8s%-10d`\n", members[i], 0, 0, 0, "100644", len(members[i+1]))
		b.WriteString(members[i+1])
		if len(members[i+1])%2 == 1 {
			b.WriteByte('\n')
		}
	}
	return b.Bytes()
}

func debFile(ext string, controlTar []byte) []byte {
	return arFile("debian-binary", "2.0\n", "control.tar"+ext, string(controlTar), "data.tar"+ext, "files")
}

func apkFile(info string) []byte {
	return bytes.Join([][]byte{
		pack(".gz", tarball(false, ".SIGN.RSA.test.rsa.pub", "signature"), 0),
		pack(".gz", tarball(false, ".PKGINFO", info, ".post-install", "#!/bin/sh\n"), 0),
		pack(".gz", tarball(true, "usr/bin/x", "x"), 0),
	}, nil)
}

// ipkFile returns a package like those of OpenWrt.
func ipkFile(control string) []byte {
	return pack(".gz", tarball(true, "./debian-binary", "2.0\n", "./data.tar.gz", ipkData,
		"./control.tar.gz", string(pack(".gz", tarball(true, "./control", control, "./postinst", "#!/bin/sh\n"), 0))), 0)
}

// pacmanFile returns a package like those of makepkg.
func pacmanFile(ext, info string) []byte {
	return pack(ext, tarball(true, ".BUILDINFO", "format = 2\npkgname = other\n", ".INSTALL", "post_install() { :; }\n",
		".MTREE", "\x1f\x8blist", ".PKGINFO", info, "usr/", "", "usr/bin/x", "x"), 1<<20)
}

type tagged struct {
	tag   uint32
	value any
}

func rpmFile(tags ...tagged) []byte {
	header := func(tags []tagged) []byte {
		var index, data bytes.Buffer
		for _, t := range tags {
			var typ, count, align int
			var value []byte
			switch v := t.value.(type) {
			case string:
				typ, count, align, value = rpmString, 1, 1, []byte(v+"\x00")
			case []string:
				typ, count, align, value = rpmStringArray, len(v), 1, []byte(strings.Join(v, "\x00")+"\x00")
			case []uint32:
				typ, count, align = rpmInt32, len(v), 4
				value, _ = binary.Append(nil, binary.BigEndian, v)
			case uint64:
				typ, count, align = rpmInt64, 1, 8
				value, _ = binary.Append(nil, binary.BigEndian, v)
			}
			for data.Len()%align != 0 {
				data.WriteByte(0)
			}
			binary.Write(&index, binary.BigEndian, []uint32{t.tag, uint32(typ), uint32(data.Len()), uint32(count)})
			data.Write(value)
		}
		b := []byte{0x8e, 0xad, 0xe8, 1, 0, 0, 0, 0}
		b = binary.BigEndian.AppendUint32(b, uint32(len(tags)))
		b = binary.BigEndian.AppendUint32(b, uint32(data.Len()))
		return append(append(b, index.Bytes()...), data.Bytes()...)
	}
	b := append([]byte{0xed, 0xab, 0xee, 0xdb, 3}, make([]byte, 91)...)
	b = append(b, header([]tagged{{269, "abc"}})...) // the signature
	for len(b)%8 != 0 {
		b = append(b, 0)
	}
	return append(append(b, header(tags)...), "files"...)
}

const debControl = `Package: hello
Source: hello-src (2.12)
Version: 1:2.12.3-1
Architecture: amd64
Maintainer: Jörg Müller <jm@example.org>
Installed-Size: 284
Pre-Depends: dpkg (>= 1.17)
Depends: libc6 (>= 2.38),
 default-mta | mail-transport-agent,
Conflicts: hello-traditional
Section: devel
Priority: optional
Homepage: https://www.gnu.org/software/hello/
Description: example package
 The first line.
 .
   indented
 The last line.

Package: ignored
`

const (
	ipkData    = "the files"
	ipkControl = `Package: hello
Version: 2.12.3-r1
Depends: libc, kernel (=6.6.86~abc-r1)
Conflicts: hello-traditional
Source: feeds/packages/utils/hello
SourceName: hello-src
License: GPL-3.0-or-later
LicenseFiles: COPYING
Section: utils
SourceDateEpoch: 1765432100
URL: https://www.gnu.org/software/hello/
Maintainer: Jörg Müller <jm@example.org>
Architecture: x86_64
Installed-Size: 290816
Description:  An example
 package.
 
 The first line.
 The last line.
`
)

const pacmanInfo = `# Generated by makepkg 7.1.0
# using fakeroot version 1.37.2
pkgname = hello
pkgbase = hello-src
xdata = pkgtype=split
pkgver = 1:2.12.3-1
pkgdesc = example = package
url = https://www.gnu.org/software/hello/
builddate = 1765432100
packager = Jörg Müller <jm@example.org>
size = 290816
arch = x86_64
license = GPL-3.0-or-later
license = MIT
replaces = hello-old
group = base-devel
group = tools
conflict = hello-git
provides = libhello.so=1-64
backup = etc/hello.conf
depend = glibc
depend = sh>=5
optdepend = perl: for the scripts
makedepend = help2man
checkdepend = dejagnu
`

const apkInfo = `# Generated by abuild
pkgname = hello
pkgver = 2.12.3-r1
pkgdesc = example = package
url = https://www.gnu.org/software/hello/
builddate = 1765432100
packager = Buildozer <alpine-devel@lists.alpinelinux.org>
size = 290816
arch = x86_64
origin = hello-src
license = GPL-3.0-or-later
depend = so:libc.musl-x86_64.so.1
depend = !hello-traditional
provides = cmd:hello=2.12.3-r1
install_if = docs hello=2.12.3-r1
`

var rpmTags = []tagged{
	{rpmName, "hello"}, {rpmVersion, "2.12.3"}, {rpmRelease, "1.el10"}, {rpmEpoch, []uint32{1}},
	{rpmSummary, []string{"example package", "Beispielpaket"}}, {rpmDescription, "The first line.\n\nThe last line."},
	{rpmBuildTime, []uint32{1765432100}}, {rpmSize, []uint32{290816}}, {rpmVendor, "Example"},
	{rpmLicense, "GPL-3.0-or-later"}, {rpmPackager, "Jörg Müller"}, {rpmGroup, "Unspecified"},
	{rpmURL, "https://www.gnu.org/software/hello/"}, {rpmArch, "x86_64"},
	{rpmSourceRPM, "hello-2.12.3-1.el10.src.rpm"}, {rpmCompressor, "zstd"},
	{1049, []string{"rpmlib(X)", "libc.so.6", "libc.so.6", "openssl", "bash", "(a if b)"}},
	{1048, []uint32{rpmLib | rpmLess | rpmEqual, 0, 0, rpmGreater | rpmEqual, rpmLess, 0}},
	{1050, []string{"4.0-1", "", "", "3.0", "6", ""}},
}

// samples are packages that are read without an error.
func samples() map[string][]byte {
	control := tarball(true, "./md5sums", "x", "./control", debControl)
	s := map[string][]byte{"rpm": rpmFile(rpmTags...), "apk": apkFile(apkInfo), "ipk": ipkFile(ipkControl)}
	for _, ext := range []string{"", ".gz", ".xz", ".zst"} {
		s["deb"+ext] = debFile(ext, pack(ext, control, 1<<20))
		if ext != "" {
			s["pacman"+ext] = pacmanFile(ext, pacmanInfo)
		}
	}
	s["apk3"] = adbFile(adbMeta)
	for _, start := range []string{deflated, zstdNamed} {
		s["apk3 "+start[:4]] = packADB(start, s["apk3"], 1<<20)
	}
	return s
}

func read(b []byte) (*Info, error) { return Read(bytes.NewReader(b), int64(len(b))) }

func check(t *testing.T, b []byte, want *Info) {
	t.Helper()
	got, err := read(b)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		g, _ := json.MarshalIndent(got, "", "  ")
		w, _ := json.MarshalIndent(want, "", "  ")
		t.Errorf("got %s\nwant %s", g, w)
	}
}

func TestDeb(t *testing.T) {
	for ext, compression := range map[string]string{"": "", ".gz": "gzip", ".xz": "xz", ".zst": "zstd"} {
		t.Run("control.tar"+ext, func(t *testing.T) {
			check(t, samples()["deb"+ext], &Info{
				Format: "deb", Name: "hello", Version: "1:2.12.3-1", Arch: "amd64", Summary: "example package",
				Description: "The first line.\n\n  indented\nThe last line.",
				URL:         "https://www.gnu.org/software/hello/", Maintainer: "Jörg Müller <jm@example.org>",
				Section: "devel", Priority: "optional", Source: "hello-src (2.12)",
				Compression: compression, Size: 284 * 1024,
				Relations: []Relation{
					{"PreDepends", []string{"dpkg (>= 1.17)"}, 1},
					{"Depends", []string{"libc6 (>= 2.38)", "default-mta | mail-transport-agent"}, 2},
					{"Conflicts", []string{"hello-traditional"}, 1},
				},
			})
		})
	}
}

func TestRPM(t *testing.T) {
	want := Info{
		Format: "rpm", Name: "hello", Version: "1:2.12.3-1.el10", Arch: "x86_64", Summary: "example package",
		Description: "The first line.\n\nThe last line.", License: "GPL-3.0-or-later",
		URL: "https://www.gnu.org/software/hello/", Maintainer: "Jörg Müller", Vendor: "Example",
		Source: "hello-2.12.3-1.el10.src.rpm", Compression: "zstd", Size: 290816, Built: 1765432100,
		Relations: []Relation{{"Requires", []string{"libc.so.6", "openssl >= 3.0", "bash < 6", "(a if b)"}, 4}},
	}
	check(t, rpmFile(rpmTags...), &want)

	check(t, rpmFile(tagged{rpmName, "big"}, tagged{rpmVersion, "1"}, tagged{rpmSourceRPM, "big.src.rpm"},
		tagged{rpmArch, "noarch"}, tagged{rpmSize, []uint32{1}}, tagged{rpmLongSize, uint64(5 << 30)}),
		&Info{Format: "rpm", Name: "big", Version: "1", Arch: "noarch", Source: "big.src.rpm", Size: 5 << 30})

	// a source package names no source, its architecture is that of the build
	check(t, rpmFile(tagged{rpmName, "hello"}, tagged{rpmVersion, "1"}, tagged{rpmRelease, "2"}, tagged{rpmArch, "x86_64"}),
		&Info{Format: "rpm", Name: "hello", Version: "1-2", Arch: "src"})
}

func TestAPK(t *testing.T) {
	want := Info{
		Format: "apk", Name: "hello", Version: "2.12.3-r1", Arch: "x86_64", Summary: "example = package",
		License: "GPL-3.0-or-later", URL: "https://www.gnu.org/software/hello/",
		Maintainer: "Buildozer <alpine-devel@lists.alpinelinux.org>", Source: "hello-src",
		Compression: "gzip", Size: 290816, Built: 1765432100,
		Relations: []Relation{
			{"Depends", []string{"so:libc.musl-x86_64.so.1"}, 1},
			{"Provides", []string{"cmd:hello=2.12.3-r1"}, 1},
			{"Conflicts", []string{"hello-traditional"}, 1},
			{"InstallIf", []string{"docs hello=2.12.3-r1"}, 1},
		},
	}
	check(t, apkFile(apkInfo), &want)

	want.Maintainer = "Jörg Müller"
	check(t, apkFile(apkInfo+"maintainer = Jörg Müller\n"), &want)
}

func TestIPK(t *testing.T) {
	want := Info{
		Format: "ipk", Name: "hello", Version: "2.12.3-r1", Arch: "x86_64", Summary: "An example package.",
		Description: "The first line.\nThe last line.", License: "GPL-3.0-or-later",
		URL: "https://www.gnu.org/software/hello/", Maintainer: "Jörg Müller <jm@example.org>",
		Section: "utils", Source: "hello-src", Compression: "gzip", Size: 290816, Built: 1765432100,
		Relations: []Relation{
			{"Depends", []string{"libc", "kernel (=6.6.86~abc-r1)"}, 2},
			{"Conflicts", []string{"hello-traditional"}, 1},
		},
	}
	check(t, ipkFile(ipkControl), &want)

	// up to 23.05 the size is that of data.tar.gz
	want.Size = 0
	check(t, ipkFile(strings.Replace(ipkControl, "290816", fmt.Sprint(len(ipkData)), 1)), &want)

	// other tools have the metadata before the files, or other fields
	control := pack(".gz", tarball(true, "control", "Package: x\nSource: src\nHomepage: https://example.org/\n"), 0)
	check(t, pack(".gz", tarball(true, "debian-binary", "2.0\n", "control.tar.gz", string(control), "data.tar.zst", ""), 0),
		&Info{Format: "ipk", Name: "x", URL: "https://example.org/", Source: "src", Compression: "zstd"})
}

func TestPacman(t *testing.T) {
	for ext, compression := range map[string]string{".zst": "zstd", ".xz": "xz", ".gz": "gzip"} {
		t.Run(ext, func(t *testing.T) {
			check(t, pacmanFile(ext, pacmanInfo), &Info{
				Format: "pacman", Name: "hello", Version: "1:2.12.3-1", Arch: "x86_64", Summary: "example = package",
				License: "GPL-3.0-or-later, MIT", URL: "https://www.gnu.org/software/hello/",
				Maintainer: "Jörg Müller <jm@example.org>", Section: "base-devel, tools", Source: "hello-src",
				Compression: compression, Size: 290816, Built: 1765432100,
				Relations: []Relation{
					{"Depends", []string{"glibc", "sh>=5"}, 2},
					{"Suggests", []string{"perl: for the scripts"}, 1},
					{"Provides", []string{"libhello.so=1-64"}, 1},
					{"Conflicts", []string{"hello-git"}, 1},
					{"Replaces", []string{"hello-old"}, 1},
				},
			})
		})
	}
	// an archive with other files in it, and one that has them first
	for _, ext := range []string{".zst", ".xz"} {
		if _, err := read(pack(ext, tarball(true, "usr/.PKGINFO", pacmanInfo), 1<<20)); err != ErrFormat {
			t.Errorf("tar%s without metadata: %v", ext, err)
		}
	}
	check(t, pack(".zst", tarball(true, "a", "b", ".PKGINFO", "pkgname = x\n"), 1<<20),
		&Info{Format: "pacman", Name: "x", Compression: "zstd"})
}

// The list of the files comes first and can't be packed any further.
func TestPacmanWithManyFiles(t *testing.T) {
	list := make([]byte, 6<<20) // 118,000 files
	rand.NewChaCha8([32]byte{}).Read(list)
	for _, ext := range []string{".zst", ".xz"} {
		t.Run(ext, func(t *testing.T) {
			t.Parallel()
			file := pack(ext, tarball(true, ".BUILDINFO", "format = 2\n", ".MTREE", string(list), ".PKGINFO", pacmanInfo, "x", "x"), 1<<20)
			if info, err := read(file); err != nil || info.Name != "hello" {
				t.Errorf("%+v, %v", info, err)
			}
		})
	}
}

func TestIPKDescription(t *testing.T) {
	long := strings.Repeat("many words, ", 30) + "the"
	for in, want := range map[string][2]string{
		"One line":                        {"One line", ""},
		"\n One text\n of two lines":      {"One text of two lines", ""},
		"Tools:\n - chacl\n - getfacl":    {"Tools:", "- chacl\n- getfacl"},
		"Tools:\n  * a - b\n  * c":        {"Tools:", "* a - b\n * c"},
		"A text with\n -x as an option":   {"A text with -x as an option", ""},
		"First.\n \n Second,\n \n third.": {"First.", "Second,\n\nthird."},
		long + "\n end.\n \n Second":      {"", long + "\nend.\n\nSecond"},
	} {
		info, err := read(ipkFile("Package: x\nDescription: " + in + "\n"))
		if err != nil || info.Summary != want[0] || info.Description != want[1] {
			t.Errorf("%q: %+v, %v", in, info, err)
		}
	}
}

func TestNoPackage(t *testing.T) {
	tests := []struct {
		name string
		file []byte
		want error
	}{
		{"empty", nil, ErrFormat},
		{"text", []byte("some text, no package"), ErrFormat},
		{"Android app", []byte("PK\x03\x04 a zip file"), ErrAndroid},
		{"static library", arFile("/", "symbols", "x.o/", "object"), ErrFormat},
		{"ar with a wrong size", bytes.Replace(debFile("", tarball(true, "control", debControl)), []byte("100644  4 "), []byte("100644  99"), 1), ErrFormat},
		{"unknown compression", debFile(".lz4", []byte("x")), ErrFormat},
		{"no control file", debFile("", tarball(true, "md5sums", "x")), ErrFormat},
		{"control file too far back", debFile("", tarball(true, "md5sums", strings.Repeat("a", maxPacked), "control", debControl)), ErrFormat},
		{"control without a name", debFile("", tarball(true, "control", "Version: 1\n")), ErrFormat},
		{"other tar.gz", pack(".gz", tarball(true, "README", "x"), 0), ErrFormat},
		{"ipk without metadata", pack(".gz", tarball(true, "debian-binary", "2.0\n", "data.tar.gz", "x"), 0), ErrFormat},
		{"ipk with a broken control.tar", pack(".gz", tarball(true, "debian-binary", "2.0\n", "control.tar.gz", "x"), 0), ErrFormat},
		{"ipk without a name", ipkFile("Version: 1\n"), ErrFormat},
		{"rpm without a header", append([]byte{0xed, 0xab, 0xee, 0xdb}, make([]byte, 200)...), ErrFormat},
		{"rpm without a name", rpmFile(tagged{rpmVersion, "1"}), ErrFormat},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if info, err := read(tt.file); !errors.Is(err, tt.want) {
				t.Errorf("Read = %+v, %v, want %v", info, err, tt.want)
			}
		})
	}
}

// A file that ends early is refused or read as far as it goes.
func TestTruncated(t *testing.T) {
	for name, b := range samples() {
		for n := range b {
			if info, err := read(b[:n]); err == nil && info.Name != "hello" {
				t.Fatalf("%s: %d of %d bytes: %+v", name, n, len(b), info)
			}
		}
	}
}

// Damaged values are left out, the rest of the header is still read.
func TestRPMDamagedValues(t *testing.T) {
	b := rpmFile(tagged{rpmName, "hello"}, tagged{rpmSourceRPM, "x.src.rpm"}, tagged{rpmSummary, "summary"},
		tagged{rpmSize, []uint32{1}}, tagged{1049, []string{"a", "b"}}, tagged{rpmArch, "x86_64"})
	entry := func(tag uint32) []byte {
		i := bytes.LastIndex(b, binary.BigEndian.AppendUint32(nil, tag))
		return b[i : i+16]
	}
	binary.BigEndian.PutUint32(entry(rpmSummary)[8:], 1<<31) // offset after the end
	binary.BigEndian.PutUint32(entry(rpmSize)[12:], 1<<32-1) // more numbers than there are
	binary.BigEndian.PutUint32(entry(1049)[12:], 1<<32-1)    // more strings than there are
	binary.BigEndian.PutUint32(entry(rpmArch)[4:], rpmInt32) // not a string
	info, err := read(b)
	if err != nil {
		t.Fatal(err)
	}
	if info.Name != "hello" || info.Summary != "" || info.Size != 1 || info.Arch != "" ||
		len(info.Relations) != 1 || info.Relations[0].Items[0] != "a" {
		t.Errorf("got %+v", info)
	}
}

// smallBlocks packs each byte in a block (xz) or frame (zstd) of its own.
func smallBlocks(ext string, data []byte) []byte {
	if ext == ".zst" {
		var b []byte
		for _, c := range data {
			b = append(b, 0x28, 0xb5, 0x2f, 0xfd, 0, 14<<3, 1|1<<3, 0, 0, c)
		}
		return b
	}
	sum := func(b ...byte) []byte { return binary.LittleEndian.AppendUint32(b, crc32.ChecksumIEEE(b)) }
	b := append([]byte("\xfd7zXZ\x00"), sum(0, 0)...) // no checksums
	head := sum(2, 0, 0x21, 1, 28, 0, 0, 0)           // LZMA2, a dictionary of 64 MiB
	for _, c := range data {
		b = append(append(b, head...), 1, 0, 0, c, 0, 0, 0, 0) // a chunk of one byte, the end, padding
	}
	return b
}

// smallChunks packs one block of xz with a chunk and new properties for each
// byte.
func smallChunks(data []byte) []byte {
	b := smallBlocks(".xz", nil)
	b = append(b, 2, 0, 0x21, 1, 28, 0, 0, 0)
	b = binary.LittleEndian.AppendUint32(b, crc32.ChecksumIEEE(b[len(b)-8:]))
	for range data {
		b = append(b, 0xe0, 0, 0, 0, 5, 0x5d, 0, 0, 0, 0, 0, 0)
	}
	return b
}

// The number of blocks in packages is far below the limit, and all that the
// decoder can read is counted like it does.
func TestXZParts(t *testing.T) {
	data := bytes.Repeat([]byte("some text\n"), 100_000)
	for _, c := range []struct {
		block int64
		check byte
		want  bool
	}{{0, xz.CRC64, true}, {1 << 20, xz.CRC32, true}, {1 << 13, xz.SHA256, true}, {1 << 13, xz.None, true}, {1 << 11, xz.CRC64, false}} {
		var b bytes.Buffer
		w, err := xz.WriterConfig{BlockSize: c.block, CheckSum: c.check, NoCheckSum: c.check == xz.None}.NewWriter(&b)
		if err != nil {
			t.Fatal(err)
		}
		w.Write(data)
		w.Close()
		r, err := newXZReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
		if (err == nil) != c.want {
			t.Errorf("blocks of %d, check %d: %v", c.block, c.check, err)
		}
		if err != nil {
			continue
		}
		if got, err := io.ReadAll(r); err != nil || !bytes.Equal(got, data) {
			t.Errorf("blocks of %d: %d bytes, %v", c.block, len(got), err)
		}
	}
}

// readCounter counts the reads: each one is a system call for a file.
type readCounter struct {
	io.ReaderAt
	n int
}

func (c *readCounter) ReadAt(p []byte, off int64) (int, error) {
	c.n++
	return c.ReaderAt.ReadAt(p, off)
}

// largeTables are 8 blocks of deflate without content, in which the tables of
// the Huffman codes are as large and their descriptions as short as possible.
const largeTables = `
7OADoC3asizKLtu2bdu2bdu2bdu2bdu2bRuxbO1z3/9z9FYZ2MEHQFu0ZVmUXbZt27Zt27Zt27Zt27Zt2zZi2drnvv/n6K0ysIMP
gLZoy7Iou2zbtm3btm3btm3btm3btm3EsrXPff/P0VtlYAcfAG3RlmVRdtm2bdu2bdu2bdu2bdu2bduIZWuf+/6fo7fKwA4+ANqi
Lcui7LJt27Zt27Zt27Zt27Zt27YRy9Y+9/0/R2+VgR18ALRFW5ZF2WXbtm3btm3btm3btm3btm0jlq197vt/jt4qAzv4AGiLtiyL
ssu2bdu2bdu2bdu2bdu2bdtGLFv73Pf/HL1VBnbwAdAWbVkWZZdt27Zt27Zt27Zt27Zt27aNWLb2ue//OXqrDA==`

// Crafted packages must not use up memory or time. The allocations and the
// reads stand for both: a slow loop over a value of 1 MiB showed as many GiB,
// and small blocks as thousands of reads.
func TestHostilePackagesAreCheap(t *testing.T) {
	control := func(extra string) []byte {
		return debFile(".gz", pack(".gz", tarball(true, "control", "Package: x\n"+extra), 0))
	}
	small := tarball(true, "control", debControl)
	names := []tagged{{rpmName, "x"}, {rpmSourceRPM, "x"}}
	for _, rel := range rpmRelations {
		names = append(names, tagged{rel.names, []string{strings.Repeat("\x00", 4<<20)}}, tagged{rel.versions, []string{""}})
	}
	rpm := rpmFile(names...)
	for _, rel := range rpmRelations { // claim as many names as there are bytes
		i := bytes.LastIndex(rpm[:4096], binary.BigEndian.AppendUint32(nil, rel.names))
		binary.BigEndian.PutUint32(rpm[i+12:], 4<<20)
	}
	// items of an apk3 can share their texts, and there can be any number
	w := make(adbWriter, 8)
	text := strings.Repeat("a", 1<<16)
	list := w.value(slices.Repeat([]any{w.value([]any{text, text, adbLess})}, 3<<20))
	endless := w.add(adbObject, 4, []byte{255, 255, 255, 255, 0, 0, 0, 0})
	shared := map[int]any{}
	for i := 1; i < len(adbFields); i++ {
		shared[i] = list
	}
	shared[0x01], shared[0x10] = "x", endless
	apk3 := w.file(shared)
	tables, _ := base64.StdEncoding.DecodeString(largeTables)
	tables = bytes.Repeat(tables, adbPacked/len(tables))
	tarHeader := func(name string, size int64) []byte {
		var b bytes.Buffer
		w := tar.NewWriter(&b)
		w.WriteHeader(&tar.Header{Name: "debian-binary", Typeflag: tar.TypeReg})
		w.WriteHeader(&tar.Header{Name: name, Size: size, Typeflag: tar.TypeReg})
		return b.Bytes()
	}
	ipkStart := func(blocks []byte) []byte { // blocks in the place of the files
		var b bytes.Buffer
		w := gzip.NewWriter(&b)
		w.Write(tarHeader("data.tar.gz", 1<<30))
		w.Flush()
		return append(b.Bytes(), blocks...)
	}
	var zeros []byte
	{
		var b bytes.Buffer
		w, _ := flate.NewWriter(&b, flate.BestSpeed)
		w.Write(make([]byte, 64<<20))
		w.Flush()
		zeros = bytes.Repeat(b.Bytes(), 16)
	}
	tests := []struct {
		name  string
		file  []byte
		limit uint64 // MiB
		err   error
	}{
		{"description of many lines", control("Description: x\n" + strings.Repeat(" \n", 1<<19)), 64, nil},
		{"many dependencies", control("Depends: " + strings.Repeat("a,", 1<<19) + "\n"), 32, nil},
		{"many names", rpm, 64, nil},
		{"xz with a large dictionary", debFile(".xz", pack(".xz", small, 64<<20)), 4, nil},
		{"zstd with a large window", debFile(".zst", pack(".zst", small, 128<<20)), 24, nil},
		{"xz in blocks of one byte", debFile(".xz", smallBlocks(".xz", small)), 1, ErrFormat},
		{"xz in chunks of one byte", debFile(".xz", smallChunks(small)), 1, ErrFormat},
		{"zstd in frames of one byte", debFile(".zst", smallBlocks(".zst", small)), 24, nil},
		{"empty gzip streams", bytes.Repeat(pack(".gz", nil, 0), 1<<20), 4, ErrFormat},
		{"gzip blocks with large tables", append([]byte("\x1f\x8b\x08\x00\x00\x00\x00\x00\x00\x03"), tables...), 1, ErrFormat},
		{"ipk blocks with large tables", ipkStart(tables), 1, ErrFormat},
		{"ipk of empty blocks", ipkStart(bytes.Repeat([]byte{0, 0, 0, 255, 255}, maxIPK/5)), 1, ErrFormat},
		{"ipk that unpacks to 1 GiB", ipkStart(zeros), 1, ErrFormat},
		{"ipk that claims a control.tar of 1 GiB", pack(".gz", tarHeader("control.tar.gz", 1<<30), 0), 6, ErrFormat},
		{"ipk of many files", pack(".gz", tarball(true, append([]string{"debian-binary", ""}, slices.Repeat([]string{"x", ""}, 60000)...)...), 0), 1, ErrFormat},
		{"pacman with a large window", pack(".zst", tarball(true, ".PKGINFO", pacmanInfo), 128<<20), 24, nil},
		{"pacman in frames of one byte", bytes.Repeat(smallBlocks(".zst", []byte{0}), pacmanPacked/10), 24, ErrFormat},
		{"pacman in blocks of one byte", smallBlocks(".xz", small), 1, ErrFormat},
		{"pacman in chunks of one byte", smallChunks(small), 1, ErrFormat},
		{"pacman that unpacks to 64 MiB", pack(".zst", tarball(true, ".MTREE", string(make([]byte, 64<<20))), 8<<20), 24, ErrFormat},
		{"pacman of many files", pack(".zst", tarball(true, slices.Repeat([]string{"x", ""}, 30000)...), 1<<20), 24, ErrFormat},
		{"apk3 with many long names", apk3, 24, nil},
		{"apk3 that claims a block of 16 MiB", adbHeader(maxMeta - 12), 17, ErrFormat},
		{"apk3 that claims a block of 1 GiB", adbHeader(1<<30 - 5), 1, ErrFormat},
		{"apk3 with a large window", packADB(zstdNamed, adbFile(adbMeta), 128<<20), 24, nil},
		{"apk3 in frames of one byte", append([]byte(zstdNamed), smallBlocks(".zst", adbFile(adbMeta))...), 24, nil},
		{"apk3 of blocks with large tables", append([]byte(deflated), tables...), 1, ErrFormat},
		{"apk3 of empty blocks", append([]byte(deflated), bytes.Repeat([]byte{0, 0, 0, 255, 255}, 4<<20)...), 1, ErrFormat},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var before, after runtime.MemStats
			file := &readCounter{ReaderAt: bytes.NewReader(tt.file)}
			runtime.ReadMemStats(&before)
			_, err := Read(file, int64(len(tt.file)))
			runtime.ReadMemStats(&after)
			if err != tt.err {
				t.Errorf("err = %v, want %v", err, tt.err)
			}
			if used, limit := (after.TotalAlloc-before.TotalAlloc)>>20, tt.limit*allocFactor; used > limit {
				t.Errorf("allocated %d MiB, want at most %d", used, limit)
			}
			if file.n > 2000 {
				t.Errorf("%d reads", file.n)
			}
		})
	}
}

// The control file can follow a lot of other data, which may refer back as
// far as the window reaches: also if that was made smaller for the decoder.
func TestControlAtTheEnd(t *testing.T) {
	random := make([]byte, 64<<10)
	rand.NewChaCha8([32]byte{}).Read(random)
	control := tarball(true, "md5sums", string(random)+strings.Repeat("a", 9<<20)+string(random), "control", debControl)
	for _, ext := range []string{".gz", ".xz", ".zst"} {
		t.Run(ext, func(t *testing.T) {
			t.Parallel()
			file := debFile(ext, pack(ext, control, 64<<20))
			if far := len(file) < 2*len(random); far != (ext != ".gz") { // gzip has 32 KiB
				t.Errorf("%d bytes, refers back: %v", len(file), far)
			}
			if info, err := read(file); err != nil || info.Name != "hello" {
				t.Errorf("%+v, %v", info, err)
			}
		})
	}
}

func TestNumber(t *testing.T) {
	for in, want := range map[string]int64{
		"284": 284, "0": 0, "": 0, "-1": 0, "1.5": 0, "1 MB": 0, "1125899906842624": 1 << 50,
		"1125899906842625": 0, "99999999999999999999": 0,
	} {
		if got := number(in); got != want {
			t.Errorf("number(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestLongLists(t *testing.T) {
	var depends []string
	for i := range 1234 {
		depends = append(depends, fmt.Sprintf("lib%d", i))
	}
	info, err := read(debFile("", tarball(true, "control", "Package: x\nDepends: "+strings.Join(depends, ", ")+"\n")))
	if err != nil {
		t.Fatal(err)
	}
	if r := info.Relations[0]; r.Total != 1234 || len(r.Items) != maxItems || r.Items[maxItems-1] != "lib499" {
		t.Errorf("%d of %d items, the last one %s", len(r.Items), r.Total, r.Items[len(r.Items)-1])
	}
}

func TestClean(t *testing.T) {
	tests := []struct {
		in    string
		limit int
		want  string
	}{
		{" plain text ", 100, "plain text"},
		{"two\nlines\tand a tab", 100, "two\nlines\tand a tab"},
		{"bell\a, escape\x1b[31m, null\x00, delete\x7f, return\r", 100, "bell, escape[31m, null, delete, return"},
		{"\u202Emoc.live\u202C, next line\u0085", 100, "moc.live, next line"},
		{"caf\xe9", 100, "caf\uFFFD"},
		{"1234567é", 9, "1234567é"},
		{"12345678é", 9, "12345678…"}, // 10 bytes, the cut would be in the é
		{"\x80\x80\x80", 2, "…"},      // no start of a character at all
	}
	for _, tt := range tests {
		if got := clean(tt.in, tt.limit); got != tt.want {
			t.Errorf("clean(%q, %d) = %q, want %q", tt.in, tt.limit, got, tt.want)
		}
	}
	if got := line(" several   words\n on lines "); got != "several words on lines" {
		t.Errorf("line = %q", got)
	}
}

func FuzzRead(f *testing.F) {
	for _, b := range samples() {
		f.Add(b)
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		info, err := read(b)
		if err != nil {
			return
		}
		out, err := json.Marshal(info)
		if err != nil {
			t.Fatal(err)
		}
		if info.Name == "" || info.Size < 0 || info.Built < 0 || !utf8.Valid(out) || len(out) > 32<<20 {
			t.Errorf("got %s", out)
		}
		for _, rel := range info.Relations {
			if len(rel.Items) == 0 || len(rel.Items) > maxItems || rel.Total < len(rel.Items) {
				t.Errorf("%s: %d items of %d", rel.Name, len(rel.Items), rel.Total)
			}
		}
	})
}
