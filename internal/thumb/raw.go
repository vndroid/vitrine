package thumb

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"image"
	"image/jpeg"
	"io"
	"slices"
	"strings"
)

// RAW photos: the raw data of the sensor is not developed. Cameras store
// JPEG images of a photo in its RAW file, in different sizes, for their own
// screen and for programs like this one. readRaw finds them without reading
// the raw data, by the structure of the file: most formats are TIFF files
// (CR2, NEF, ARW, DNG, ORF, RW2, PEF, SRW), CR3 is made of boxes like a MP4
// video, and RAF has a header of its own.

const rawType = "img-raw"

// Limits for the structure of a RAW file. A real one needs less than 30
// folders and 100 KiB.
const (
	maxRawFolders   = 64
	maxRawEntries   = 1000
	maxRawBoxes     = 500
	maxRawReads     = 1000
	maxRawBytes     = 2 << 20
	maxRawPreviews  = 16
	maxJPEGHeader   = 1 << 20 // up to the size of an image
	maxRawDecodings = 3
)

// rawPreview is a JPEG image in a RAW file.
type rawPreview struct {
	off, size     int64
	width, height int
}

// rawInfo is what vitrine reads from a RAW file.
type rawInfo struct {
	previews    []rawPreview
	orientation int  // 1-8, of the photo: most previews don't have their own
	adobeRGB    bool // the camera was set to Adobe RGB, the previews have no profile
}

// readRaw returns the previews of a RAW file, none if it is not one.
func readRaw(r io.ReaderAt, size int64) rawInfo {
	d := &rawReader{r: r, size: size, seen: map[int64]bool{}}
	readRawWith(d)
	if d.info.orientation == 0 {
		d.info.orientation = 1
	}
	return d.info
}

func readRawWith(d *rawReader) {
	h := d.read(0, 92)
	switch {
	case h == nil:
	case bytes.HasPrefix(h, []byte("FUJIFILMCCD-RAW ")):
		off := int64(binary.BigEndian.Uint32(h[84:]))
		d.addPreview(off, int64(binary.BigEndian.Uint32(h[88:])))
		d.jpegExif(off)
	case string(h[4:8]) == "ftyp":
		d.boxes(0, d.size, 0)
	default:
		d.tiff(0, rawMain)
	}
}

// choose returns the previews in the order in which to try them: first the
// smallest one that is large enough for the image to make, then the others
// from the largest one on. Small previews of some cameras have black bars,
// they are only used if there is nothing better.
func (info rawInfo) choose(width, height int) []rawPreview {
	list := slices.Clone(info.previews)
	area := func(p rawPreview) int { return p.width * p.height }
	list = slices.DeleteFunc(list, func(p rawPreview) bool {
		return p.width > maxSourceDimension || p.height > maxSourceDimension || area(p) > maxSourcePixels
	})
	slices.SortStableFunc(list, func(a, b rawPreview) int { return cmp.Compare(area(b), area(a)) })
	for i := len(list) - 1; i > 0; i-- {
		p, largest := list[i], list[0]
		long, short := max(p.width, p.height), min(p.width, p.height)
		enough := long >= width // a sample, by its longer side
		if height != 0 {
			enough = short >= max(width, height)
		}
		ratio := float64(p.width*largest.height) / float64(p.height*largest.width)
		if enough && ratio > 0.98 && ratio < 1.02 {
			list = slices.Insert(slices.Delete(list, i, i+1), 0, p)
			break
		}
	}
	return list[:min(len(list), maxRawDecodings)]
}

// renderRaw is render for the previews of a RAW file.
func renderRaw(r io.ReaderAt, size int64, width, height int) (*image.RGBA, error) {
	info := readRaw(r, size)
	for _, p := range info.choose(width, height) {
		img, err := renderSource(io.NewSectionReader(r, p.off, p.size), p.size, width, height, false, &info)
		if err == nil {
			return img, nil
		}
	}
	return nil, errSource
}

// orientationOf returns the orientation of a preview: its own one or the one
// of the photo. Sensors are wider than high, so a high preview was turned by
// the camera already.
func (info *rawInfo) orientationOf(own int, preview image.Config) int {
	o := own
	if o == 1 {
		o = info.orientation
	}
	if swapsAxes(o) && preview.Height > preview.Width {
		return 1
	}
	return o
}

// rawReader walks through the structure of a RAW file.
type rawReader struct {
	r     io.ReaderAt
	size  int64
	info  rawInfo
	photo *Photo         // if set, only this is read
	make  string         // of the camera, in lower case
	seen  map[int64]bool // folders
	boxed int            // boxes
	reads int
	bytes int64
}

// read returns n bytes at off, nil if the file doesn't have them or if it
// used up its limits.
func (d *rawReader) read(off, n int64) []byte {
	if off < 0 || n <= 0 || off > d.size || n > d.size-off {
		return nil
	}
	d.reads++
	d.bytes += n
	if d.reads > maxRawReads || d.bytes > maxRawBytes {
		return nil
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(io.NewSectionReader(d.r, off, n), b); err != nil {
		return nil
	}
	return b
}

// addPreview notes a JPEG that Go can decode. Raw data is often stored as a
// lossless JPEG, which it can't.
func (d *rawReader) addPreview(off, size int64) {
	if d.photo != nil || off <= 0 || size <= 0 || size > maxSourceBytes || off > d.size || size > d.size-off ||
		len(d.info.previews) >= maxRawPreviews ||
		slices.ContainsFunc(d.info.previews, func(p rawPreview) bool { return p.off == off }) {
		return
	}
	if b := d.read(off, 2); b == nil || b[0] != 0xFF || b[1] != 0xD8 {
		return
	}
	cfg, err := jpeg.DecodeConfig(io.NewSectionReader(d.r, off, min(size, maxJPEGHeader)))
	if err == nil && cfg.Width > 0 && cfg.Height > 0 {
		d.info.previews = append(d.info.previews, rawPreview{off, size, cfg.Width, cfg.Height})
	}
}

// jpegExif reads the EXIF data of a JPEG that starts with it.
func (d *rawReader) jpegExif(off int64) {
	if b := d.read(off, 12); b != nil && b[2] == 0xFF && b[3] == 0xE1 && string(b[6:12]) == "Exif\x00\x00" {
		d.tiff(off+12, rawMain)
	}
}

// rawFolder tells what the tags of a folder mean.
type rawFolder int

const (
	rawMain rawFolder = iota // an image, or the EXIF data
	rawInterop
	rawCanon // the notes of a manufacturer
	rawNikon
	rawOlympus
	rawOlympusCamera
	rawPentax
	rawSamsung
)

func byteOrder(b []byte) binary.ByteOrder {
	switch string(b[:2]) {
	case "II":
		return binary.LittleEndian
	case "MM":
		return binary.BigEndian
	}
	return nil
}

// tiff reads the folders of the TIFF structure at base.
func (d *rawReader) tiff(base int64, kind rawFolder) {
	h := d.read(base, 8)
	if h == nil {
		return
	}
	bo := byteOrder(h)
	if bo == nil {
		return
	}
	for off := int64(bo.Uint32(h[4:])); off > 0; {
		off = d.folder(bo, base, off, kind)
	}
}

// folder reads the folder at base+off; the offsets in it count from base.
// It returns the offset of the next folder, 0 if there is none.
func (d *rawReader) folder(bo binary.ByteOrder, base, off int64, kind rawFolder) int64 {
	at := base + off
	if off <= 0 || d.seen[at] || len(d.seen) >= maxRawFolders {
		return 0
	}
	d.seen[at] = true
	h := d.read(at, 2)
	if h == nil {
		return 0
	}
	n := int64(bo.Uint16(h))
	if n > maxRawEntries {
		return 0
	}
	b := d.read(at+2, n*12)
	if b == nil {
		return 0
	}
	entries := make(map[uint16][]byte, n)
	for i := range n {
		e := b[i*12 : i*12+12]
		if tag := bo.Uint16(e); entries[tag] == nil {
			entries[tag] = e
		}
	}
	f := rawEntries{d, bo, base, entries}

	switch kind {
	case rawMain:
		d.mainFolder(f)
	case rawInterop:
		if e := entries[0x0001]; e != nil && string(e[8:11]) == "R03" {
			d.info.adobeRGB = true
		}
	case rawCanon:
		d.setAdobe(f.number(0x00b4) == 2)
	case rawNikon:
		d.setAdobe(f.number(0x001e) == 2)
		d.folder(bo, base, f.number(0x0011), rawMain)
	case rawOlympus:
		if e := entries[0x2020]; e != nil {
			d.folder(bo, base, int64(bo.Uint32(e[8:])), rawOlympusCamera)
		}
		f.preview(0x0088, 0x0089)
	case rawOlympusCamera:
		d.setAdobe(f.number(0x0507) == 1)
		f.preview(0x0101, 0x0102)
	case rawPentax:
		d.setAdobe(f.number(0x0037) == 1)
		f.preview(0x0004, 0x0003)
	case rawSamsung:
		d.folder(bo, base, f.number(0x0035), rawMain)
	}
	if kind != rawMain {
		return 0
	}
	if next := d.read(at+2+n*12, 4); next != nil {
		return int64(bo.Uint32(next))
	}
	return 0
}

func (d *rawReader) setAdobe(is bool) {
	d.info.adobeRGB = d.info.adobeRGB || is
}

func (d *rawReader) mainFolder(f rawEntries) {
	if o := f.number(0x0112); o >= 1 && o <= 8 && d.info.orientation == 0 {
		d.info.orientation = int(o)
	}
	if d.make == "" {
		d.make = strings.ToLower(f.text(0x010f, 32))
	}
	if d.photo != nil {
		d.photoFolder(f)
	}
	f.preview(0x0201, 0x0202)
	switch f.number(0x0106) {
	case 32803, 34892: // raw data
	default:
		// 6 and 7 are JPEG; an image in several parts is raw data as well
		if c := f.number(0x0103); c == 6 || c == 7 {
			f.preview(0x0111, 0x0117)
		}
	}
	if e := f.entries[0x002e]; e != nil && strings.HasPrefix(d.make, "panasonic") {
		off := f.base + int64(f.bo.Uint32(e[8:]))
		d.addPreview(off, int64(f.bo.Uint32(e[4:])))
		d.jpegExif(off)
	}
	// the color space: Adobe RGB is 2 in some files, others name it in the
	// interoperability folder or in the notes of the manufacturer
	d.setAdobe(f.number(0xa001) == 2 || f.number(0xc71a) == 3)
	for _, off := range f.numbers(0x014a) {
		d.folder(f.bo, f.base, off, rawMain)
	}
	d.folder(f.bo, f.base, f.number(0x8769), rawMain)
	d.folder(f.bo, f.base, f.number(0xa005), rawInterop)
	if e := f.entries[0x927c]; e != nil && d.photo == nil {
		d.notes(f.bo, f.base, int64(f.bo.Uint32(e[8:])))
	}
}

// notes reads the notes of the manufacturer at base+off. Their folder starts
// after a header, and has a byte order and a base of its own or not.
func (d *rawReader) notes(bo binary.ByteOrder, base, off int64) {
	at := base + off
	h := d.read(at, 18)
	if h == nil {
		return
	}
	has := func(prefix string) bool { return bytes.HasPrefix(h, []byte(prefix)) }
	own := func(order []byte, first int64, kind rawFolder) {
		if bo := byteOrder(order); bo != nil {
			d.folder(bo, at, first, kind)
		}
	}
	switch {
	case has("Nikon\x00\x02"):
		d.tiff(at+10, rawNikon)
	case has("OLYMPUS\x00"):
		own(h[8:], 12, rawOlympus)
	case has("OM SYSTEM\x00"):
		own(h[12:], 16, rawOlympus)
	case has("OLYMP\x00"):
		d.folder(bo, base, off+8, rawOlympus)
	case has("AOC\x00"):
		d.folder(bo, base, off+6, rawPentax)
	case has("PENTAX \x00"):
		own(h[8:], 10, rawPentax)
	case strings.HasPrefix(d.make, "nikon"):
		d.folder(bo, base, off, rawNikon)
	case strings.HasPrefix(d.make, "samsung"):
		d.folder(bo, base, off, rawSamsung)
	case strings.HasPrefix(d.make, "canon"):
		d.folder(bo, base, off, rawCanon)
	}
}

// rawEntries are the entries of a folder by their tag.
type rawEntries struct {
	d       *rawReader
	bo      binary.ByteOrder
	base    int64
	entries map[uint16][]byte
}

// numbers returns the numbers of an entry, at most 32.
func (f rawEntries) numbers(tag uint16) []int64 {
	e := f.entries[tag]
	if e == nil {
		return nil
	}
	size := int64(4)
	switch f.bo.Uint16(e[2:]) {
	case 1, 7:
		size = 1
	case 3:
		size = 2
	case 4, 13:
	default:
		return nil
	}
	n := int64(f.bo.Uint32(e[4:]))
	if n > 32 {
		return nil
	}
	b := e[8:12]
	if n*size > 4 {
		if b = f.d.read(f.base+int64(f.bo.Uint32(b)), n*size); b == nil {
			return nil
		}
	}
	list := make([]int64, n)
	for i := range list {
		switch size {
		case 1:
			list[i] = int64(b[i])
		case 2:
			list[i] = int64(f.bo.Uint16(b[2*i:]))
		default:
			list[i] = int64(f.bo.Uint32(b[4*i:]))
		}
	}
	return list
}

// number returns the number of an entry, 0 if there is not exactly one.
func (f rawEntries) number(tag uint16) int64 {
	if list := f.numbers(tag); len(list) == 1 {
		return list[0]
	}
	return 0
}

// text returns the start of a text.
func (f rawEntries) text(tag uint16, limit int64) string {
	e := f.entries[tag]
	if e == nil || f.bo.Uint16(e[2:]) != 2 {
		return ""
	}
	n := int64(f.bo.Uint32(e[4:]))
	b := e[8:12]
	if n > 4 {
		b = f.d.read(f.base+int64(f.bo.Uint32(b)), min(n, limit))
	}
	return string(b)
}

// preview adds the image with the offset and the size in two entries.
func (f rawEntries) preview(offset, size uint16) {
	if off := f.number(offset); off > 0 {
		f.d.addPreview(f.base+off, f.number(size))
	}
}

// Canon keeps its boxes in these uuid boxes of a CR3 file.
const (
	canonMetadata = "\x85\xc0\xb6\x87\x82\x0f\x11\xe0\x81\x11\xf4\xce\x46\x2b\x6a\x48"
	canonPreview  = "\xea\xf4\x2b\x5e\x1c\x98\x4b\x88\xb9\xfb\xb7\xdc\x40\x6e\x4d\x16"
)

// boxes reads the boxes of a CR3 file from off to end.
func (d *rawReader) boxes(off, end int64, depth int) {
	var sample int64 // size of the first sample of a track
	for off < end && depth < 8 {
		if d.boxed++; d.boxed > maxRawBoxes {
			return
		}
		h := d.read(off, 8)
		if h == nil {
			return
		}
		size, start := int64(binary.BigEndian.Uint32(h)), off+8
		if size == 1 {
			b := d.read(start, 8)
			if b == nil {
				return
			}
			size, start = int64(binary.BigEndian.Uint64(b)), start+8
		}
		if size < start-off || size > end-off {
			return
		}
		next := off + size
		switch string(h[4:]) {
		case "moov", "trak", "mdia", "minf", "stbl":
			d.boxes(start, next, depth+1)
		case "uuid":
			switch string(d.read(start, 16)) {
			case canonMetadata:
				d.boxes(start+16, next, depth+1)
			case canonPreview:
				d.boxes(start+24, next, depth+1)
			}
		case "CMT1", "CMT2": // the photo, the EXIF data
			d.tiff(start, rawMain)
		case "CMT3":
			d.tiff(start, rawCanon)
		case "PRVW":
			if b := d.read(off, 24); b != nil {
				d.addPreview(off+24, int64(binary.BigEndian.Uint32(b[20:])))
			}
		case "THMB":
			if b := d.read(off, 24); b != nil {
				d.addPreview(off+24, int64(binary.BigEndian.Uint32(b[16:])))
			}
		case "stsz":
			if b := d.read(start, 12); b != nil {
				sample = int64(binary.BigEndian.Uint32(b[4:]))
				if sample == 0 {
					if b = d.read(start+12, 4); b != nil {
						sample = int64(binary.BigEndian.Uint32(b))
					}
				}
			}
		case "co64": // comes after stsz
			if b := d.read(start, 16); b != nil {
				d.addPreview(int64(binary.BigEndian.Uint64(b[8:])), sample)
			}
		}
		off = next
	}
}
