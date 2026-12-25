package thumb

import (
	"bufio"
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"image"
	"io"
	"math"
	"sync"
)

// Color profiles: photos of many cameras and phones are not stored in sRGB
// (Display P3, Adobe RGB, ...), but thumbnails have no profile and are shown
// as sRGB. The usual RGB profiles (three primaries and a curve for each) are
// converted; tables (scanners, printers) are not, such an image keeps its
// numbers. ImageMagick knows them, it converts CMYK and what Go can't decode.

// maxProfileBytes bounds an ICC profile; the ones that are converted have a
// few kilobytes.
const maxProfileBytes = 1 << 20

// embeddedProfile returns the ICC profile of a PNG or WebP image, nil if it
// has none. The one of a JPEG comes with its EXIF data, see jpegMetadata.
func embeddedProfile(r io.Reader, format string) []byte {
	br := bufio.NewReader(r)
	switch format {
	case "png":
		return pngProfile(br)
	case "webp":
		return webpProfile(br)
	}
	return nil
}

// pngProfile reads the iCCP chunk, which precedes the image data.
func pngProfile(r *bufio.Reader) []byte {
	if _, err := r.Discard(8); err != nil { // signature
		return nil
	}
	for {
		var hdr [8]byte
		if _, err := io.ReadFull(r, hdr[:]); err != nil {
			return nil
		}
		size, kind := binary.BigEndian.Uint32(hdr[:]), string(hdr[4:])
		if kind == "IDAT" || kind == "IEND" || size > math.MaxInt32 {
			return nil
		}
		if kind != "iCCP" {
			if _, err := r.Discard(int(size) + 4); err != nil { // and the CRC
				return nil
			}
			continue
		}
		chunk := bufio.NewReader(io.LimitReader(r, int64(size)))
		if _, err := chunk.ReadSlice(0); err != nil { // name
			return nil
		}
		if method, err := chunk.ReadByte(); err != nil || method != 0 {
			return nil
		}
		z, err := zlib.NewReader(chunk)
		if err != nil {
			return nil
		}
		defer z.Close()
		return readProfile(z)
	}
}

// webpProfile reads the ICCP chunk, which precedes the image data.
func webpProfile(r *bufio.Reader) []byte {
	if _, err := r.Discard(12); err != nil { // "RIFF", size, "WEBP"
		return nil
	}
	for {
		var hdr [8]byte
		if _, err := io.ReadFull(r, hdr[:]); err != nil {
			return nil
		}
		size := binary.LittleEndian.Uint32(hdr[4:])
		switch string(hdr[:4]) {
		case "ICCP":
			return readProfile(io.LimitReader(r, int64(size)))
		case "VP8X":
			if _, err := r.Discard(int(size) + int(size&1)); err != nil {
				return nil
			}
		default:
			return nil
		}
	}
}

func readProfile(r io.Reader) []byte {
	data, err := io.ReadAll(io.LimitReader(r, maxProfileBytes+1))
	if err != nil || len(data) > maxProfileBytes {
		return nil
	}
	return data
}

// colorTransform converts 8 bit colors of a profile to sRGB.
type colorTransform struct {
	curves [3][256]float64 // to linear light
	matrix [3][3]float64   // linear RGB of the profile to linear sRGB
}

// whiteD50 is the white point that all profiles refer to.
var whiteD50 = [3]float64{0.9642, 1, 0.8249}

// xyzToSRGB converts D50 XYZ to linear sRGB.
var xyzToSRGB = [3][3]float64{
	{3.1338561, -1.6168667, -0.4906146},
	{-0.9787684, 1.9161415, 0.0334540},
	{0.0719453, -0.2289914, 1.4052427},
}

// parseProfile returns the transform of an ICC profile, nil if there is
// nothing to convert: no profile of the kind described above, a broken one
// or sRGB itself.
func parseProfile(data []byte) *colorTransform {
	if len(data) < 132 || string(data[36:40]) != "acsp" || string(data[20:24]) != "XYZ " {
		return nil
	}
	tag := func(name string) []byte {
		n := min(int(binary.BigEndian.Uint32(data[128:])), 200)
		for i := 0; i < n && 144+12*i <= len(data); i++ {
			e := data[132+12*i:]
			if string(e[:4]) != name {
				continue
			}
			off, size := uint64(binary.BigEndian.Uint32(e[4:])), uint64(binary.BigEndian.Uint32(e[8:]))
			if off+size > uint64(len(data)) {
				return nil
			}
			return data[off : off+size]
		}
		return nil
	}

	t := &colorTransform{}
	switch string(data[16:20]) {
	case "GRAY":
		if !parseCurve(tag("kTRC"), &t.curves[0]) {
			return nil
		}
		t.curves[1], t.curves[2] = t.curves[0], t.curves[0]
		t.matrix = [3][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
	case "RGB ":
		var toXYZ [3][3]float64
		for i, c := range []string{"r", "g", "b"} {
			xyz := tag(c + "XYZ")
			if len(xyz) < 20 || string(xyz[:4]) != "XYZ " || !parseCurve(tag(c+"TRC"), &t.curves[i]) {
				return nil
			}
			for row := range 3 {
				toXYZ[row][i] = fixed(xyz[8+4*row:])
			}
		}
		if !t.setPrimaries(toXYZ) {
			return nil
		}
	default:
		return nil
	}
	if t.isIdentity() {
		return nil
	}
	return t
}

// setPrimaries fills in the matrix. White must stay white, whatever the
// rounding and the white point.
func (t *colorTransform) setPrimaries(toXYZ [3][3]float64) bool {
	for row := range 3 {
		sum := toXYZ[row][0] + toXYZ[row][1] + toXYZ[row][2]
		if sum < 0.5 || sum > 1.5 {
			return false
		}
		for i := range 3 {
			toXYZ[row][i] *= whiteD50[row] / sum
		}
	}
	for row := range 3 {
		for i := range 3 {
			for k := range 3 {
				t.matrix[row][i] += xyzToSRGB[row][k] * toXYZ[k][i]
			}
		}
	}
	return true
}

// adobeRGB returns the transform of Adobe RGB (1998), for images of cameras
// that only name their color space.
var adobeRGB = sync.OnceValue(func() *colorTransform {
	t := &colorTransform{}
	for i := range t.curves {
		for v := range t.curves[i] {
			t.curves[i][v] = math.Pow(float64(v)/255, 563.0/256)
		}
	}
	t.setPrimaries([3][3]float64{
		{0.60974, 0.20528, 0.14919},
		{0.31111, 0.62567, 0.06322},
		{0.01947, 0.06087, 0.74457},
	})
	return t
})

// fixed reads an s15Fixed16 number.
func fixed(b []byte) float64 {
	return float64(int32(binary.BigEndian.Uint32(b))) / 65536
}

// parseCurve fills in a tone curve ("curv" or "para").
func parseCurve(tag []byte, curve *[256]float64) bool {
	if len(tag) < 12 {
		return false
	}
	var fn func(x float64) float64
	switch string(tag[:4]) {
	case "curv":
		n := int(binary.BigEndian.Uint32(tag[8:]))
		points := tag[12:]
		if n < 0 || n > len(points)/2 {
			return false
		}
		at := func(i int) float64 { return float64(binary.BigEndian.Uint16(points[2*i:])) }
		switch n {
		case 0:
			fn = func(x float64) float64 { return x }
		case 1:
			gamma := at(0) / 256
			fn = func(x float64) float64 { return math.Pow(x, gamma) }
		default:
			fn = func(x float64) float64 {
				pos := x * float64(n-1)
				i := min(int(pos), n-2)
				return (at(i) + (at(i+1)-at(i))*(pos-float64(i))) / 65535
			}
		}
	case "para":
		kind := int(binary.BigEndian.Uint16(tag[8:]))
		counts := []int{1, 3, 4, 5, 7}
		if kind >= len(counts) || len(tag) < 12+4*counts[kind] {
			return false
		}
		var v [7]float64 // g a b c d e f
		for i := range counts[kind] {
			v[i] = fixed(tag[12+4*i:])
		}
		g, a, b, c, d, e, f := v[0], v[1], v[2], v[3], v[4], v[5], v[6]
		switch kind {
		case 0:
			a, d = 1, math.Inf(-1)
		case 1: // 0 below -b/a
			c, d = 0, -b/a
		case 2: // c below -b/a
			c, d, e, f = 0, -b/a, c, c
		}
		fn = func(x float64) float64 {
			if x >= d {
				return math.Pow(a*x+b, g) + e
			}
			return c*x + f
		}
	default:
		return false
	}
	for i := range curve {
		v := fn(float64(i) / 255)
		if math.IsNaN(v) {
			return false
		}
		curve[i] = min(max(v, 0), 1)
	}
	return true
}

// srgbSteps is the resolution of the table that encodes linear light.
const srgbSteps = 1 << 14

var srgbTable = sync.OnceValue(func() *[srgbSteps + 1]uint8 {
	table := new([srgbSteps + 1]uint8)
	for i := range table {
		v := float64(i) / srgbSteps
		if v <= 0.0031308 {
			v *= 12.92
		} else {
			v = 1.055*math.Pow(v, 1/2.4) - 0.055
		}
		table[i] = uint8(v*255 + 0.5)
	}
	return table
})

func (t *colorTransform) convert(r, g, b uint8, table *[srgbSteps + 1]uint8) (uint8, uint8, uint8) {
	lr, lg, lb := t.curves[0][r], t.curves[1][g], t.curves[2][b]
	encode := func(m *[3]float64) uint8 {
		v := m[0]*lr + m[1]*lg + m[2]*lb
		return table[int(min(max(v, 0), 1)*srgbSteps+0.5)]
	}
	return encode(&t.matrix[0]), encode(&t.matrix[1]), encode(&t.matrix[2])
}

// isIdentity reports whether the colors stay the same but for rounding.
func (t *colorTransform) isIdentity() bool {
	table := srgbTable()
	differs := func(a, b uint8) bool { return max(a, b)-min(a, b) > 1 }
	for r := 0; r < 256; r += 51 {
		for g := 0; g < 256; g += 51 {
			for b := 0; b < 256; b += 51 {
				x, y, z := t.convert(uint8(r), uint8(g), uint8(b), table)
				if differs(x, uint8(r)) || differs(y, uint8(g)) || differs(z, uint8(b)) {
					return false
				}
			}
		}
	}
	return true
}

// apply converts an opaque image in place.
func (t *colorTransform) apply(img *image.RGBA) {
	table := srgbTable()
	for i := 0; i+3 < len(img.Pix); i += 4 {
		p := img.Pix[i : i+3 : i+3]
		p[0], p[1], p[2] = t.convert(p[0], p[1], p[2], table)
	}
}

// joinProfile puts the parts of a JPEG's profile (APP2 segments) together.
func joinProfile(parts [][]byte) []byte {
	const header = 14 // "ICC_PROFILE\0", number, count
	if len(parts) == 0 {
		return nil
	}
	ordered := make([][]byte, parts[0][header-1])
	if len(ordered) != len(parts) {
		return nil
	}
	for _, p := range parts {
		n := int(p[header-2]) - 1
		if n < 0 || n >= len(ordered) || ordered[n] != nil {
			return nil
		}
		ordered[n] = p[header:]
	}
	return bytes.Join(ordered, nil)
}
