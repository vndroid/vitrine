package pkginfo

import (
	"archive/tar"
	"bufio"
	"bytes"
	"io"
	"path"
	"regexp"
	"strings"

	"github.com/klauspost/compress/gzip"
)

// maxIPK is the size of an ipk up to which it is read. Of the 9461 packages of
// OpenWrt 24.10 for x86_64, 27 are larger.
const maxIPK = 16 << 20

// ipkText is the first paragraph of a description, up to an empty line or a
// list.
var ipkText = regexp.MustCompile(`\n[ \t]*(\n|[-*•] )`)

// isIPK tells an ipk from a package of apk-tools 2, which is a tar with gzip
// too, by the first file in it.
func isIPK(r io.ReaderAt) bool {
	z, err := gzip.NewReader(io.NewSectionReader(r, 0, 4<<10))
	if err != nil {
		return false
	}
	h, err := tar.NewReader(z).Next()
	return err == nil && path.Clean(h.Name) == "debian-binary"
}

// readIPK reads a package of OpenWrt up to 24.10. It has the parts of a deb,
// but in a tar with gzip and with the metadata behind the files, so all of it
// has to be unpacked. That is cheap, because the files in it are packed
// already. Other ones, like those of Yocto, are made like a deb: see readDeb.
func readIPK(r io.ReaderAt, size int64) (*Info, error) {
	z, err := gzip.NewReader(bufio.NewReaderSize(io.NewSectionReader(r, 0, min(size, maxIPK)), 256<<10))
	if err != nil {
		return nil, err
	}
	t := tar.NewReader(io.LimitReader(z, 2*maxIPK))
	var control map[string]string
	compression, packed := "", int64(-1)
	for range debMembers {
		h, err := t.Next()
		if err != nil {
			break // the end of the file
		}
		name := path.Clean(h.Name)
		if ext, ok := strings.CutPrefix(name, "data.tar"); ok {
			compression, packed = debCompressions[ext], h.Size
		} else if ext, ok := strings.CutPrefix(name, "control.tar"); ok && control == nil {
			b := make([]byte, min(h.Size, maxPacked))
			if _, err := io.ReadFull(t, b); err != nil {
				return nil, err
			}
			if b, err = unpackFile(io.NewSectionReader(bytes.NewReader(b), 0, int64(len(b))), ext, "control"); err != nil {
				return nil, err
			}
			control = parseControl(string(b))
		}
		if control != nil && packed >= 0 {
			break
		}
	}
	if control == nil {
		return nil, ErrFormat
	}

	info := &Info{
		Format:      "ipk",
		Name:        line(control["package"]),
		Version:     line(control["version"]),
		Arch:        line(control["architecture"]),
		License:     line(control["license"]),
		URL:         line(control["url"]),
		Maintainer:  line(control["maintainer"]),
		Section:     line(control["section"]),
		Priority:    line(control["priority"]),
		Source:      line(control["sourcename"]),
		Compression: compression,
		Size:        number(control["installed-size"]), // bytes
		// the last change of its source, there is no other date
		Built: number(control["sourcedateepoch"]),
	}
	if info.URL == "" {
		info.URL = line(control["homepage"])
	}
	if info.Source == "" {
		info.Source = line(control["source"])
	}
	if info.Size == packed {
		info.Size = 0 // up to OpenWrt 23.05 it is the size of data.tar.gz
	}
	// the description is a text without a summary
	summary, description := control["description"], ""
	if at := ipkText.FindStringIndex(summary); at != nil {
		summary, description = summary[:at[0]], summary[at[0]:]
	}
	if len(summary) > maxSummary {
		summary, description = "", control["description"]
	}
	info.Summary, info.Description = line(summary), text(description)
	for _, rel := range debRelations {
		info.relate(rel.name, strings.Split(control[rel.field], ","))
	}
	return info, nil
}
