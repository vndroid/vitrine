package thumb

import (
	"bytes"
	"encoding/binary"
	"io"
	"math"
	"strings"
	"time"
	"unicode"
)

// Photo is what the camera wrote about a photo. The place is left out on
// purpose, not even its tags are read.
type Photo struct {
	Camera        string  `json:"camera,omitempty"`
	Lens          string  `json:"lens,omitempty"`
	Taken         string  `json:"taken,omitempty"`    // time of the camera, without a zone
	Exposure      float64 `json:"exposure,omitempty"` // seconds
	Aperture      float64 `json:"aperture,omitempty"`
	ISO           int64   `json:"iso,omitempty"`
	FocalLength   float64 `json:"focalLength,omitempty"`   // mm
	FocalLength35 int64   `json:"focalLength35,omitempty"` // mm, for the same picture on 35 mm film

	make, model string
}

// ReadPhoto reads the EXIF data of a JPEG, TIFF, PNG, WebP, HEIC, AVIF or RAW
// file with the limits for RAW files. Without any the result is empty.
func ReadPhoto(r io.ReaderAt, size int64) Photo {
	p := &Photo{}
	d := &rawReader{r: r, size: size, seen: map[int64]bool{}, photo: p}
	h := d.read(0, 12)
	switch {
	case h == nil:
	case bytes.HasPrefix(h, []byte("\xff\xd8")):
		d.jpegPhoto()
	case bytes.HasPrefix(h, []byte("\x89PNG\r\n\x1a\n")):
		d.chunks(8, binary.BigEndian, "eXIf")
	case string(h[:4]) == "RIFF" && string(h[8:]) == "WEBP":
		d.chunks(12, binary.LittleEndian, "EXIF")
	case string(h[4:8]) == "ftyp" && string(h[8:]) != "crx ":
		d.heifPhoto()
	case byteOrder(h) != nil:
		d.tiff(0, rawMain)
	default:
		readRawWith(d)
	}
	p.Camera = cameraName(p.make, p.model)
	return *p
}

// jpegPhoto looks for the EXIF data in the segments before the image.
func (d *rawReader) jpegPhoto() {
	for at := int64(2); ; {
		h := d.read(at, 4)
		if h == nil || h[0] != 0xFF {
			return
		}
		switch marker := h[1]; {
		case marker == 0xFF: // padding
			at++
			continue
		case marker == 0xD8 || marker >= 0xD0 && marker <= 0xD7 || marker == 0x01:
			at += 2 // without a length
			continue
		case marker == 0xDA || marker == 0xD9:
			return
		case marker == 0xE1 && string(d.read(at+4, 6)) == "Exif\x00\x00":
			d.tiff(at+10, rawMain)
			return
		}
		at += 2 + int64(binary.BigEndian.Uint16(h[2:]))
	}
}

// chunks looks for the EXIF data in the chunks of a PNG (length, name, data,
// checksum) or a WebP image (name, length, data, padding).
func (d *rawReader) chunks(at int64, bo binary.ByteOrder, name string) {
	for {
		h := d.read(at, 8)
		if h == nil {
			return
		}
		var kind string
		var next int64
		if bo == binary.BigEndian {
			kind, next = string(h[4:]), at+12+int64(bo.Uint32(h))
		} else {
			n := int64(bo.Uint32(h[4:]))
			kind, next = string(h[:4]), at+8+n+n%2
		}
		if kind == name {
			at += 8
			if string(d.read(at, 6)) == "Exif\x00\x00" {
				at += 6
			}
			d.tiff(at, rawMain)
			return
		}
		at = next
	}
}

// heifPhoto looks for the EXIF data of a HEIC or AVIF image, an item of its
// own in the file.
func (d *rawReader) heifPhoto() {
	meta := metaBox(d.r, d.size)
	id, ok := exifItem(child(meta, "iinf"))
	if !ok {
		return
	}
	off, inMeta, ok := itemOffset(child(meta, "iloc"), id)
	if !ok {
		return
	}
	if inMeta { // in the box "idat", seldom
		idat := child(meta, "idat")
		if off > uint64(len(idat)) {
			return
		}
		idat = idat[off:]
		d.r, d.size, off = bytes.NewReader(idat), int64(len(idat)), 0
	}
	if off > uint64(d.size) {
		return
	}
	if h := d.read(int64(off), 4); h != nil { // where the TIFF header starts
		d.tiff(int64(off)+4+int64(binary.BigEndian.Uint32(h)), rawMain)
	}
}

// exifItem returns the number of the item with the EXIF data.
func exifItem(iinf []byte) (uint32, bool) {
	skip := 6 // version, flags, number of items
	if len(iinf) > 0 && iinf[0] > 0 {
		skip = 8
	}
	if len(iinf) < skip {
		return 0, false
	}
	for _, b := range boxes(iinf[skip:]) {
		if b.kind != "infe" || len(b.data) < 12 {
			continue
		}
		switch b.data[0] {
		case 2:
			if string(b.data[8:12]) == "Exif" {
				return uint32(binary.BigEndian.Uint16(b.data[4:])), true
			}
		case 3:
			if len(b.data) >= 14 && string(b.data[10:14]) == "Exif" {
				return binary.BigEndian.Uint32(b.data[4:]), true
			}
		}
	}
	return 0, false
}

// itemOffset returns where the first part of an item is: in the file, or in
// the box "idat".
func itemOffset(iloc []byte, id uint32) (off uint64, inMeta, ok bool) {
	if len(iloc) < 8 {
		return 0, false, false
	}
	version := iloc[0]
	offsetSize, lengthSize := int(iloc[4]>>4), int(iloc[4]&15)
	baseSize, indexSize := int(iloc[5]>>4), int(iloc[5]&15)
	rest, failed := iloc[6:], false
	number := func(size int) uint64 {
		if size > 8 || len(rest) < size {
			failed = true
			return 0
		}
		v := uint64(0)
		for _, b := range rest[:size] {
			v = v<<8 | uint64(b)
		}
		rest = rest[size:]
		return v
	}
	idSize, method := 2, uint64(0)
	if version == 2 {
		idSize = 4
	}
	if version == 0 {
		indexSize = 0
	}
	for range number(idSize) {
		item := number(idSize)
		if version > 0 {
			method = number(2) & 15
		}
		number(2) // in this file
		base := number(baseSize)
		for part := range number(2) {
			number(indexSize)
			off := number(offsetSize)
			number(lengthSize)
			if failed {
				return 0, false, false
			}
			if part == 0 && item == uint64(id) {
				return base + off, method == 1, method <= 1
			}
		}
		if failed {
			return 0, false, false
		}
	}
	return 0, false, false
}

// photoFolder takes over what a folder says about the photo. The first folder
// that has something is the one of the photo, others can be about its preview.
func (d *rawReader) photoFolder(f rawEntries) {
	p := d.photo
	setText := func(to *string, tag uint16) {
		if *to == "" {
			*to = cleanText(f.text(tag, 128))
		}
	}
	setNumber := func(to *float64, tag uint16) {
		if *to == 0 {
			*to = f.rational(tag)
		}
	}
	setText(&p.make, 0x010f)
	setText(&p.model, 0x0110)
	setText(&p.Lens, 0xa434)
	if strings.Trim(p.Lens, "-0 mf/.") == "" { // no lens, or one without a name
		p.Lens = ""
	}
	if p.Taken == "" {
		if t, err := time.Parse("2006:01:02 15:04:05", cleanText(f.text(0x9003, 32))); err == nil && t.Year() > 0 {
			p.Taken = t.Format("2006-01-02T15:04:05")
		}
	}
	setNumber(&p.Exposure, 0x829a)
	setNumber(&p.Aperture, 0x829d)
	setNumber(&p.FocalLength, 0x920a)
	if p.ISO == 0 {
		if list := f.numbers(0x8827); len(list) > 0 {
			p.ISO = list[0]
		}
		if p.ISO == math.MaxUint16 { // too large for this tag
			p.ISO = max(f.number(0x8831), f.number(0x8832), f.number(0x8833), p.ISO)
		}
	}
	if p.FocalLength35 == 0 {
		p.FocalLength35 = f.number(0xa405)
	}
}

// rational returns the value of a fraction, 0 if there is none.
func (f rawEntries) rational(tag uint16) float64 {
	e := f.entries[tag]
	if e == nil || f.bo.Uint16(e[2:]) != 5 || f.bo.Uint32(e[4:]) == 0 {
		return 0
	}
	b := f.d.read(f.base+int64(f.bo.Uint32(e[8:])), 8)
	if b == nil || f.bo.Uint32(b[4:]) == 0 {
		return 0
	}
	return float64(f.bo.Uint32(b)) / float64(f.bo.Uint32(b[4:]))
}

// cleanText returns the text up to its end, on one line.
func cleanText(s string) string {
	s, _, _ = strings.Cut(s, "\x00")
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, strings.ToValidUTF8(s, ""))
	return strings.Join(strings.Fields(s), " ")
}

// cameraName puts the manufacturer in front of the model if it isn't there:
// "Canon" and "Canon EOS 40D", "NIKON CORPORATION" and "NIKON Z 30", but "SONY"
// and "ILCE-7M4".
func cameraName(manufacturer, model string) string {
	words := strings.Fields(manufacturer)
	if model == "" || len(words) == 0 {
		return strings.TrimSpace(manufacturer + model)
	}
	for _, word := range words {
		if len(word) > 1 && len(model) >= len(word) && strings.EqualFold(model[:len(word)], word) {
			return model
		}
	}
	return words[0] + " " + model
}
