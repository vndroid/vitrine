package thumb

import (
	"encoding/binary"
	"image"
	"io"
	"math"
)

// HDR images (AVIF, HEIC) store the brightness with another curve than sRGB:
// PQ or HLG. Shown as sRGB they are pale and gray, so thumbnails of them are
// converted: white of a normal image has 203 nits (ITU-R BT.2408), what is
// brighter is compressed.

const (
	hdrWhite    = 203.0  // nits
	hdrMaxPeak  = 4000.0 // nits, brighter ones are cut off
	hdrKnee     = 0.5    // of white; darker colors stay as they are
	maxMetaSize = 1 << 20
)

// Values of ITU-T H.273
const (
	primariesBT709  = 1
	primariesBT2020 = 9
	primariesP3     = 12
	transferPQ      = 16
	transferHLG     = 18
)

type hdrColors struct {
	linear [256]float64  // the curve; white is 1 for PQ
	isHLG  bool          // linear light of the scene, not of the display
	matrix [3][3]float64 // to linear sRGB
}

// box is a part of a file in the ISO base media file format.
type box struct {
	kind string
	data []byte
}

func boxes(data []byte) []box {
	var out []box
	for len(data) >= 8 {
		size := uint64(binary.BigEndian.Uint32(data))
		if size < 8 || size > uint64(len(data)) {
			break
		}
		out = append(out, box{string(data[4:8]), data[8:size]})
		data = data[size:]
	}
	return out
}

func child(data []byte, kind string) []byte {
	for _, b := range boxes(data) {
		if b.kind == kind {
			return b.data
		}
	}
	return nil
}

// metaBox returns the content of the box "meta", which describes the images
// of the file.
func metaBox(r io.ReaderAt, fileSize int64) []byte {
	var head [16]byte
	for off := int64(0); off <= fileSize-8; {
		n, _ := r.ReadAt(head[:], off)
		if n < 8 {
			return nil
		}
		size, start := int64(binary.BigEndian.Uint32(head[:])), int64(8)
		switch size {
		case 0:
			size = fileSize - off
		case 1:
			if n < 16 {
				return nil
			}
			size, start = int64(binary.BigEndian.Uint64(head[8:])), 16
		}
		if size < start || size > fileSize-off {
			return nil
		}
		if string(head[4:8]) == "meta" {
			if size-start < 4 || size > maxMetaSize {
				return nil
			}
			data := make([]byte, size-start)
			if _, err := r.ReadAt(data, off+start); err != nil && err != io.EOF {
				return nil
			}
			return data[4:] // version and flags
		}
		off += size
	}
	return nil
}

// primaryProperties returns the properties of the image to show. There can
// be others with other colors, like a gain map or an HDR variant.
func primaryProperties(meta []byte) []box {
	pitm, iprp := child(meta, "pitm"), child(meta, "iprp")
	if len(pitm) < 6 {
		return nil
	}
	primary := uint32(binary.BigEndian.Uint16(pitm[4:]))
	if pitm[0] > 0 {
		if len(pitm) < 8 {
			return nil
		}
		primary = binary.BigEndian.Uint32(pitm[4:])
	}
	all := boxes(child(iprp, "ipco"))
	ipma := child(iprp, "ipma")
	if len(ipma) < 8 {
		return nil
	}
	isLongID, isLongIndex := ipma[0] > 0, ipma[3]&1 != 0
	rest := ipma[8:]
	number := func(isLong bool, short, long int) (uint32, bool) {
		size := short
		if isLong {
			size = long
		}
		if len(rest) < size {
			return 0, false
		}
		v := uint32(0)
		for _, b := range rest[:size] {
			v = v<<8 | uint32(b)
		}
		rest = rest[size:]
		return v, true
	}
	for range binary.BigEndian.Uint32(ipma[4:]) {
		id, _ := number(isLongID, 2, 4)
		count, ok := number(false, 1, 1)
		if !ok {
			return nil
		}
		var out []box
		for range count {
			index, ok := number(isLongIndex, 1, 2)
			if !ok {
				return nil
			}
			if isLongIndex { // the first bit: the property is essential
				index &= 0x7fff
			} else {
				index &= 0x7f
			}
			if index > 0 && int(index) <= len(all) {
				out = append(out, all[index-1])
			}
		}
		if id == primary {
			return out
		}
	}
	return nil
}

// readHDR returns how to convert the colors of an AVIF or HEIC image, nil if
// it is no HDR image.
func readHDR(r io.ReaderAt, size int64) *hdrColors {
	for _, p := range primaryProperties(metaBox(r, size)) {
		if p.kind == "colr" && len(p.data) >= 8 && string(p.data[:4]) == "nclx" {
			return newHDR(binary.BigEndian.Uint16(p.data[4:]), binary.BigEndian.Uint16(p.data[6:]))
		}
	}
	return nil
}

func newHDR(primaries, transfer uint16) *hdrColors {
	h := &hdrColors{isHLG: transfer == transferHLG}
	switch primaries {
	case primariesBT709:
		h.matrix = [3][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
	case primariesP3:
		h.matrix = [3][3]float64{{1.22494, -0.22494, 0}, {-0.04206, 1.04206, 0}, {-0.01964, -0.07864, 1.09828}}
	case primariesBT2020:
		h.matrix = [3][3]float64{{1.66049, -0.58764, -0.07285}, {-0.12455, 1.13290, -0.00835}, {-0.01815, -0.10058, 1.11873}}
	default:
		return nil
	}
	for i := range h.linear {
		v := float64(i) / 255
		switch transfer {
		case transferPQ: // SMPTE ST 2084
			p := math.Pow(v, 1/78.84375)
			h.linear[i] = 10000 / hdrWhite * math.Pow(max(p-0.8359375, 0)/(18.8515625-18.6875*p), 1/0.1593017578125)
		case transferHLG: // ARIB STD-B67
			if v <= 0.5 {
				h.linear[i] = v * v / 3
			} else {
				h.linear[i] = (math.Exp((v-0.55991073)/0.17883277) + 0.28466892) / 12
			}
		default:
			return nil
		}
	}
	return h
}

// light returns the linear light of a pixel in sRGB, 1 is white.
func (h *hdrColors) light(p []uint8) (out [3]float64) {
	r, g, b := h.linear[p[0]], h.linear[p[1]], h.linear[p[2]]
	if h.isHLG { // as on a display with 1000 nits
		scale := 1000 / hdrWhite * math.Pow(0.2627*r+0.6780*g+0.0593*b, 0.2)
		r, g, b = r*scale, g*scale, b*scale
	}
	for c, m := range h.matrix {
		out[c] = max(m[0]*r+m[1]*g+m[2]*b, 0)
	}
	return out
}

// apply converts an opaque image in place.
func (h *hdrColors) apply(img *image.RGBA) {
	peak := 1.0
	for i := 0; i+3 < len(img.Pix); i += 4 {
		light := h.light(img.Pix[i:])
		peak = max(peak, light[0], light[1], light[2])
	}
	peak = min(peak, hdrMaxPeak/hdrWhite)

	table := srgbTable()
	for i := 0; i+3 < len(img.Pix); i += 4 {
		// each color on its own: the brightest parts get close to white, with
		// one factor for all a slight tint in them would become visible
		for c, v := range h.light(img.Pix[i:]) {
			if peak > 1 && v > hdrKnee {
				v = compress(v, peak)
			}
			img.Pix[i+c] = table[int(min(v, 1)*srgbSteps+0.5)]
		}
	}
}

// compress maps the light between the knee and the peak to the range between
// the knee and white (Reinhard's curve, without an edge at the knee).
func compress(v, peak float64) float64 {
	x := (min(v, peak) - hdrKnee) / (1 - hdrKnee)
	top := (peak - hdrKnee) / (1 - hdrKnee)
	return hdrKnee + (1-hdrKnee)*x*(1+x/(top*top))/(1+x)
}
