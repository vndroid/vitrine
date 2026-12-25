package thumb

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"math"
	"testing"
)

func isoBox(kind string, parts ...[]byte) []byte {
	data := bytes.Join(parts, nil)
	return append(append(binary.BigEndian.AppendUint32(nil, uint32(8+len(data))), kind...), data...)
}

func nclx(primaries, transfer byte) []byte {
	return isoBox("colr", []byte("nclx"), []byte{0, primaries, 0, transfer, 0, 9, 0x80})
}

// heif is a file with two images: 1 has the properties 1 and 2, 2 has 3.
func heif(primary byte, properties ...[]byte) []byte {
	return append(isoBox("ftyp", []byte("avif")), isoBox("meta", make([]byte, 4),
		isoBox("pitm", make([]byte, 4), []byte{0, primary}),
		isoBox("iprp", isoBox("ipco", properties...),
			isoBox("ipma", make([]byte, 4), []byte{0, 0, 0, 2, 0, 1, 2, 0x81, 2, 0, 2, 1, 3})))...)
}

func TestReadHDR(t *testing.T) {
	size := isoBox("ispe", make([]byte, 12))
	pq, hlg, sdr := nclx(primariesBT2020, transferPQ), nclx(primariesP3, transferHLG), nclx(primariesBT709, 13)
	for name, c := range map[string]struct {
		data []byte
		want bool
	}{
		"PQ":                    {heif(1, size, pq, sdr), true},
		"HLG":                   {heif(1, size, hlg, sdr), true},
		"SDR":                   {heif(1, size, sdr, pq), false}, // the other image is a variant
		"the second one":        {heif(2, size, sdr, pq), true},
		"unknown image":         {heif(3, size, pq, pq), false},
		"unknown primaries":     {heif(1, size, nclx(5, transferPQ), pq), false},
		"properties are absent": {heif(1), false},
		"empty":                 {nil, false},
	} {
		if got := readHDR(bytes.NewReader(c.data), int64(len(c.data))) != nil; got != c.want {
			t.Errorf("%s: HDR = %v, want %v", name, got, c.want)
		}
		for i := range c.data { // must not panic
			readHDR(bytes.NewReader(c.data[:i]), int64(i))
			broken := bytes.Clone(c.data)
			broken[i] = 0xff
			readHDR(bytes.NewReader(broken), int64(len(broken)))
		}
	}
}

func TestHDRColors(t *testing.T) {
	gray := func(h *hdrColors, values ...uint8) []uint8 {
		img := image.NewRGBA(image.Rect(0, 0, len(values), 1))
		for i, v := range values {
			img.SetRGBA(i, 0, color.RGBA{v, v, v, 255})
		}
		h.apply(img)
		var out []uint8
		for i := range values {
			c := img.RGBAAt(i, 0)
			if !closeTo(c, color.RGBA{c.G, c.G, c.G, 255}, 1) {
				t.Errorf("gray became %v", c)
			}
			out = append(out, c.G)
		}
		return out
	}
	near := func(a, b uint8) bool { return math.Abs(float64(a)-float64(b)) <= 3 }

	for name, c := range map[string]struct {
		h     *hdrColors
		white uint8 // 203 nits, see BT.2408
	}{"PQ": {newHDR(primariesBT2020, transferPQ), 148}, "HLG": {newHDR(primariesBT2020, transferHLG), 191}} {
		if got := gray(c.h, 0, c.white); got[0] != 0 || !near(got[1], 255) {
			t.Errorf("%s: black and white = %v", name, got)
		}
		// something brighter: white makes room for it, dark colors stay
		dark := c.white * 6 / 10
		alone, got := gray(c.h, dark), gray(c.h, dark, c.white, c.white+30, 255)
		if !near(alone[0], got[0]) || got[1] < 200 || got[1] > 245 || got[2] <= got[1] || got[3] < got[2] || !near(got[3], 255) {
			t.Errorf("%s: %v alone, %v with highlights", name, alone, got)
		}
	}
	// red of BT.709 in BT.2020, linear 0.6274 0.0691 0.0164 at 203 nits
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	img.SetRGBA(0, 0, color.RGBA{136, 82, 53, 255})
	newHDR(primariesBT2020, transferPQ).apply(img)
	if got := img.RGBAAt(0, 0); !closeTo(got, color.RGBA{255, 0, 0, 255}, 25) {
		t.Errorf("red = %v", got)
	}
}

func TestSRGBProfile(t *testing.T) {
	if parseProfile(srgbProfile()) != nil {
		t.Error("the profile of sRGB changes colors, or it is broken")
	}
	if got := srgbProfile(); string(got[16:20]) != "RGB " || int(binary.BigEndian.Uint32(got)) != len(got) {
		t.Error("broken header")
	}
}
