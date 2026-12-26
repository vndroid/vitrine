package pkginfo

import (
	"archive/tar"
	"bufio"
	"bytes"
	"io"
	"path"
	"strconv"
	"strings"

	"github.com/klauspost/compress/gzip"
	"github.com/klauspost/compress/zstd"
)

const (
	debMembers = 8       // members of the ar archive that are looked at
	maxFile    = 1 << 20 // bytes of the control file in the tar
	// maxDict is the dictionary of "xz -9". Only the part that is used is
	// reserved, and that is never more than what is unpacked.
	maxDict = 64 << 20
)

// debRelations are the fields with relations and their names here.
var debRelations = []struct{ field, name string }{
	{"pre-depends", "PreDepends"},
	{"depends", "Depends"},
	{"recommends", "Recommends"},
	{"suggests", "Suggests"},
	{"enhances", "Enhances"},
	{"provides", "Provides"},
	{"conflicts", "Conflicts"},
	{"breaks", "Breaks"},
	{"replaces", "Replaces"},
}

// debCompressions are the names of the compressions by file extension.
var debCompressions = map[string]string{
	".gz": "gzip", ".xz": "xz", ".zst": "zstd", ".bz2": "bzip2", ".lzma": "lzma",
}

// readDeb reads the file "control" in the member control.tar of an ar
// archive. The files of the package follow in the member data.tar.
func readDeb(r io.ReaderAt, size int64) (*Info, error) {
	var control map[string]string
	compression := ""
	off := int64(len("!<arch>\n"))
	for range debMembers {
		h, err := readAt(r, off, 60)
		if err != nil {
			break // the end of the file
		}
		off += 60
		name := strings.TrimSuffix(strings.TrimSpace(string(h[:16])), "/")
		n, err := strconv.ParseInt(strings.TrimSpace(string(h[48:58])), 10, 64)
		if err != nil || n < 0 || n > size-off || string(h[58:]) != "`\n" {
			return nil, ErrFormat
		}
		if ext, ok := strings.CutPrefix(name, "control.tar"); ok && control == nil {
			b, err := unpackFile(io.NewSectionReader(r, off, min(n, maxPacked)), ext, "control")
			if err != nil {
				return nil, err
			}
			control = parseControl(string(b))
		} else if ext, ok := strings.CutPrefix(name, "data.tar"); ok {
			compression = debCompressions[ext]
			break
		}
		off += n + n&1 // members start at even offsets
	}
	if control == nil {
		return nil, ErrFormat
	}

	summary, description, _ := strings.Cut(control["description"], "\n")
	info := &Info{
		Format:      "deb",
		Name:        line(control["package"]),
		Version:     line(control["version"]),
		Arch:        line(control["architecture"]),
		Summary:     line(summary),
		Description: text(description),
		License:     line(control["license"]), // not in Debian, but in Yocto
		URL:         line(control["homepage"]),
		Maintainer:  line(control["maintainer"]),
		Vendor:      line(control["origin"]),
		Section:     line(control["section"]),
		Priority:    line(control["priority"]),
		Source:      line(control["source"]),
		Compression: compression,
		Size:        number(control["installed-size"]) * 1024, // KiB
	}
	for _, rel := range debRelations {
		info.relate(rel.name, strings.Split(control[rel.field], ","))
	}
	return info, nil
}

// unpackFile returns a file in the top folder of a tar with the compression of
// the file extension.
func unpackFile(file *io.SectionReader, ext, name string) ([]byte, error) {
	// xz and zstd read a few bytes at a time
	var r io.Reader = bufio.NewReader(file)
	switch ext {
	case "":
	case ".gz":
		z, err := gzip.NewReader(r)
		if err != nil {
			return nil, err
		}
		r = z
	case ".xz":
		z, err := newXZReader(file, file.Size())
		if err != nil {
			return nil, err
		}
		r = z
	case ".zst":
		z, err := newZstdReader(r)
		if err != nil {
			return nil, err
		}
		defer z.Close()
		r = z
	default:
		return nil, ErrFormat
	}
	return tarFile(r, name)
}

// newZstdReader unpacks zstd. The decoder reserves the window a file asks
// for, up to 128 MiB for "zstd --ultra -22". No more than maxMeta is unpacked,
// so nothing refers back further than that and a smaller window will do.
func newZstdReader(r io.Reader) (*zstd.Decoder, error) {
	const (
		singleSegment = 1 << 5  // in the descriptor: there is no window
		window        = 14 << 3 // 1 << (10 + 14) bytes, maxMeta
	)
	head := make([]byte, 6) // magic number, descriptor, window
	n, _ := io.ReadFull(r, head)
	if bytes.HasPrefix(head, []byte{0x28, 0xb5, 0x2f, 0xfd}) && head[4]&singleSegment == 0 {
		head[5] = min(head[5], window)
	}
	return zstd.NewReader(io.MultiReader(bytes.NewReader(head[:n]), r),
		zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxWindow(maxMeta))
}

// tarFile returns the start of a file in the top folder of a tar.
func tarFile(r io.Reader, name string) ([]byte, error) {
	t := tar.NewReader(io.LimitReader(r, maxMeta))
	for {
		h, err := t.Next()
		if err != nil {
			return nil, err
		}
		if h.Typeflag == tar.TypeReg && path.Clean(h.Name) == name {
			return io.ReadAll(io.LimitReader(t, maxFile))
		}
	}
}

// parseControl parses "Key: value" lines, the keys become lowercase. Lines
// that start with a space continue the value; one with only a dot is empty.
func parseControl(s string) map[string]string {
	values := map[string][]string{}
	key := ""
	for l := range strings.Lines(s) {
		l = strings.TrimRight(l, "\r\n")
		if l == "" {
			break
		}
		if l[0] == ' ' || l[0] == '\t' {
			if l = l[1:]; l == "." {
				l = ""
			}
			values[key] = append(values[key], l)
			continue
		}
		k, v, _ := strings.Cut(l, ":")
		key = strings.ToLower(k)
		values[key] = []string{strings.TrimSpace(v)}
	}
	fields := map[string]string{}
	for k, v := range values {
		fields[k] = strings.Join(v, "\n")
	}
	return fields
}
