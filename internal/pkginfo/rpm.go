package pkginfo

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"slices"
)

// Tags of the values in the main header.
const (
	rpmName        = 1000
	rpmVersion     = 1001
	rpmRelease     = 1002
	rpmEpoch       = 1003
	rpmSummary     = 1004
	rpmDescription = 1005
	rpmBuildTime   = 1006
	rpmSize        = 1009
	rpmVendor      = 1011
	rpmLicense     = 1014
	rpmPackager    = 1015
	rpmGroup       = 1016
	rpmURL         = 1020
	rpmArch        = 1022
	rpmSourceRPM   = 1044
	rpmCompressor  = 1125
	rpmLongSize    = 5009 // instead of rpmSize from 4 GiB on
)

// Types of the values.
const (
	rpmInt32       = 4
	rpmInt64       = 5
	rpmString      = 6
	rpmStringArray = 8
	rpmI18NString  = 9
)

// rpmRelations are the tags of the names, flags and versions of relations.
var rpmRelations = []struct {
	name                   string
	names, flags, versions uint32
}{
	{"Requires", 1049, 1048, 1050},
	{"Recommends", 5046, 5048, 5047},
	{"Suggests", 5049, 5051, 5050},
	{"Supplements", 5052, 5054, 5053},
	{"Enhances", 5055, 5057, 5056},
	{"Provides", 1047, 1112, 1113},
	{"Conflicts", 1054, 1053, 1055},
	{"Obsoletes", 1090, 1114, 1115},
}

// Flags of a relation.
const (
	rpmLess    = 1 << 1
	rpmGreater = 1 << 2
	rpmEqual   = 1 << 3
	rpmLib     = 1 << 24 // a feature of rpm itself, not a package
)

const (
	rpmMaxTags  = 0xffff    // entries of a header, the limit of rpm
	rpmMaxData  = 0xfffffff // bytes of its values, the limit of rpm
	rpmMaxValue = 4 << 20   // bytes read for one tag
	rpmMaxCount = 1 << 16   // values read for one tag
)

type rpmEntry struct{ typ, offset, count uint32 }

// rpmHeader is a header of the file. Its values are only read when they are
// asked for: packages with many files have headers of several MiB.
type rpmHeader struct {
	entries map[uint32]rpmEntry
	data    *io.SectionReader
	end     int64
}

// readRPMHeader reads the index of the header at off.
func readRPMHeader(r io.ReaderAt, off int64) (*rpmHeader, error) {
	intro, err := readAt(r, off, 16)
	if err != nil || !bytes.HasPrefix(intro, []byte{0x8e, 0xad, 0xe8, 1}) {
		return nil, ErrFormat
	}
	n, size := binary.BigEndian.Uint32(intro[8:]), binary.BigEndian.Uint32(intro[12:])
	if n > rpmMaxTags || size > rpmMaxData {
		return nil, ErrFormat
	}
	index, err := readAt(r, off+16, int(n)*16)
	if err != nil {
		return nil, ErrFormat
	}
	h := &rpmHeader{entries: make(map[uint32]rpmEntry, n)}
	for e := range slices.Chunk(index, 16) {
		h.entries[binary.BigEndian.Uint32(e)] = rpmEntry{
			typ:    binary.BigEndian.Uint32(e[4:]),
			offset: binary.BigEndian.Uint32(e[8:]),
			count:  binary.BigEndian.Uint32(e[12:]),
		}
	}
	data := off + 16 + int64(len(index))
	h.data = io.NewSectionReader(r, data, int64(size))
	h.end = data + int64(size)
	return h, nil
}

// readRPM reads the main header. It follows a lead of 96 bytes, which only
// matters to old versions of rpm, and the header with the signatures.
func readRPM(r io.ReaderAt) (*Info, error) {
	signature, err := readRPMHeader(r, 96)
	if err != nil {
		return nil, err
	}
	h, err := readRPMHeader(r, (signature.end+7)&^7)
	if err != nil {
		return nil, err
	}

	info := &Info{
		Format:      "rpm",
		Name:        line(h.str(rpmName)),
		Version:     line(h.str(rpmVersion)),
		Arch:        line(h.str(rpmArch)),
		Summary:     line(h.str(rpmSummary)),
		Description: text(h.str(rpmDescription)),
		License:     line(h.str(rpmLicense)),
		URL:         line(h.str(rpmURL)),
		Maintainer:  line(h.str(rpmPackager)),
		Vendor:      line(h.str(rpmVendor)),
		Source:      line(h.str(rpmSourceRPM)),
		Compression: line(h.str(rpmCompressor)),
		Size:        h.num(rpmSize),
		Built:       h.num(rpmBuildTime),
	}
	if release := line(h.str(rpmRelease)); release != "" {
		info.Version += "-" + release
	}
	if epoch := h.num(rpmEpoch); epoch > 0 {
		info.Version = fmt.Sprintf("%d:%s", epoch, info.Version)
	}
	if group := line(h.str(rpmGroup)); group != "Unspecified" {
		info.Section = group
	}
	if size := h.num(rpmLongSize); size > 0 {
		info.Size = size
	}
	if _, ok := h.entries[rpmSourceRPM]; !ok {
		info.Arch = "src" // only source packages don't name their source
	}
	for _, rel := range rpmRelations {
		info.relate(rel.name, h.relation(rel.names, rel.flags, rel.versions))
	}
	return info, nil
}

// relation returns items like "libc.so.6" and "openssl >= 3.0", each once.
func (h *rpmHeader) relation(names, flags, versions uint32) []string {
	flagList, versionList := h.nums(flags), h.strs(versions, rpmMaxCount)
	seen := map[string]bool{}
	var items []string
	for i, item := range h.strs(names, rpmMaxCount) {
		var flag int64
		if i < len(flagList) {
			flag = flagList[i]
		}
		if flag&rpmLib != 0 {
			continue
		}
		if i < len(versionList) && versionList[i] != "" {
			op := ""
			if flag&rpmLess != 0 {
				op += "<"
			}
			if flag&rpmGreater != 0 {
				op += ">"
			}
			if flag&rpmEqual != 0 {
				op += "="
			}
			item += " " + op + " " + versionList[i]
		}
		if !seen[item] {
			seen[item] = true
			items = append(items, item)
		}
	}
	return items
}

// value returns a reader for the values of a tag and their number, which is
// 0 if the header does not have the tag with one of the types.
func (h *rpmHeader) value(tag uint32, types ...uint32) (*bufio.Reader, int) {
	e, ok := h.entries[tag]
	if !ok || !slices.Contains(types, e.typ) {
		return nil, 0
	}
	return bufio.NewReader(io.NewSectionReader(h.data, int64(e.offset), rpmMaxValue)), int(min(e.count, rpmMaxCount))
}

// strs returns the first strings of a tag, up to limit.
func (h *rpmHeader) strs(tag uint32, limit int) []string {
	r, n := h.value(tag, rpmString, rpmStringArray, rpmI18NString)
	var out []string
	for range min(n, limit) {
		s, err := r.ReadString(0)
		if err != nil {
			break
		}
		out = append(out, s[:len(s)-1])
	}
	return out
}

// str returns the string of a tag, the untranslated one if there are more.
func (h *rpmHeader) str(tag uint32) string {
	if s := h.strs(tag, 1); len(s) > 0 {
		return s[0]
	}
	return ""
}

// nums returns the numbers of a tag.
func (h *rpmHeader) nums(tag uint32) []int64 {
	r, n := h.value(tag, rpmInt32, rpmInt64)
	b := make([]byte, 4)
	if h.entries[tag].typ == rpmInt64 {
		b = make([]byte, 8)
	}
	var out []int64
	for range n {
		if _, err := io.ReadFull(r, b); err != nil {
			break
		}
		if len(b) == 4 {
			out = append(out, int64(binary.BigEndian.Uint32(b)))
		} else {
			out = append(out, int64(binary.BigEndian.Uint64(b)))
		}
	}
	return out
}

func (h *rpmHeader) num(tag uint32) int64 {
	if n := h.nums(tag); len(n) > 0 {
		return n[0]
	}
	return 0
}
