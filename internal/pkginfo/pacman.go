package pkginfo

import (
	"io"
	"strings"
)

// pacmanPacked are the bytes of a package that are unpacked. The list of the
// files comes before the metadata: with 60 to 70 bytes for each of them there is
// room for 120000, the largest packages of Arch Linux have 106000.
const pacmanPacked = 8 << 20

// readPacman reads the file ".PKGINFO" of a package of pacman (Arch Linux,
// MSYS2), a tar in which the metadata comes before the files of the package.
func readPacman(r io.ReaderAt, size int64, ext string) (*Info, error) {
	b, err := unpackFile(io.NewSectionReader(r, 0, min(size, pacmanPacked)), ext, ".PKGINFO")
	if err != nil {
		return nil, err
	}
	return pacmanMeta(debCompressions[ext], parsePKGINFO(b)), nil
}

// pacmanMeta returns the metadata in the fields of ".PKGINFO". Some have other
// names than in a package of Alpine, and there can be several licenses.
func pacmanMeta(compression string, fields map[string][]string) *Info {
	fields["origin"] = fields["pkgbase"]
	fields["license"] = []string{strings.Join(fields["license"], ", ")}
	for _, c := range fields["conflict"] {
		fields["depend"] = append(fields["depend"], "!"+c)
	}
	info := apkMeta("pacman", compression, fields)
	info.Section = line(strings.Join(fields["group"], ", "))
	return info
}
