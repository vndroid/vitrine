package thumb

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

type iccTag struct {
	name string
	data []byte
}

func iccProfile(space string, tags ...iccTag) []byte {
	head := make([]byte, 128)
	copy(head[12:], "mntr")
	copy(head[16:], space)
	copy(head[20:], "XYZ ")
	copy(head[36:], "acsp")
	table := binary.BigEndian.AppendUint32(nil, uint32(len(tags)))
	var body []byte
	for _, tag := range tags {
		table = append(table, tag.name...)
		table = binary.BigEndian.AppendUint32(table, uint32(128+4+12*len(tags)+len(body)))
		table = binary.BigEndian.AppendUint32(table, uint32(len(tag.data)))
		body = append(body, tag.data...)
	}
	out := append(append(head, table...), body...)
	binary.BigEndian.PutUint32(out, uint32(len(out)))
	return out
}

func iccNumbers(kind string, vals ...float64) []byte {
	out := append([]byte(kind), 0, 0, 0, 0)
	for _, v := range vals {
		out = binary.BigEndian.AppendUint32(out, uint32(int32(math.Round(v*65536))))
	}
	return out
}

// iccPara is a "para" curve of the given function type.
func iccPara(kind uint16, vals ...float64) []byte {
	out := append([]byte("para\x00\x00\x00\x00"), byte(kind>>8), byte(kind), 0, 0)
	return append(out, iccNumbers("", vals...)[4:]...)
}

func iccCurv(vals ...uint16) []byte {
	out := binary.BigEndian.AppendUint32([]byte("curv\x00\x00\x00\x00"), uint32(len(vals)))
	for _, v := range vals {
		out = binary.BigEndian.AppendUint16(out, v)
	}
	return out
}

func rgbProfile(r, g, b [3]float64, curve []byte) []byte {
	return iccProfile("RGB ", iccTag{"rXYZ", iccNumbers("XYZ ", r[:]...)}, iccTag{"gXYZ", iccNumbers("XYZ ", g[:]...)}, iccTag{"bXYZ", iccNumbers("XYZ ", b[:]...)},
		iccTag{"rTRC", curve}, iccTag{"gTRC", curve}, iccTag{"bTRC", curve})
}

var srgbCurve = iccPara(3, 2.4, 1/1.055, 0.055/1.055, 1/12.92, 0.04045)

// the numbers of Apple's profile
func displayP3() []byte {
	return rgbProfile([3]float64{0.51512, 0.24120, -0.00105}, [3]float64{0.29198, 0.69225, 0.04189}, [3]float64{0.15710, 0.06657, 0.78407}, srgbCurve)
}

func closeTo(a, b color.RGBA, tolerance int) bool {
	d := func(x, y uint8) bool { return max(int(x)-int(y), int(y)-int(x)) <= tolerance }
	return d(a.R, b.R) && d(a.G, b.G) && d(a.B, b.B)
}

// The expected values were calculated with the matrices of CSS Color 4.
func TestProfileToSRGB(t *testing.T) {
	gray := func(v uint8) color.RGBA { return color.RGBA{v, v, v, 255} }
	gamma18 := iccCurv(461) // 1.8 * 256
	table := make([]uint16, 1024)
	for i := range table {
		table[i] = uint16(math.Pow(float64(i)/1023, 1.8)*65535 + 0.5)
	}
	for name, c := range map[string]struct {
		profile []byte
		want    map[color.RGBA]color.RGBA
	}{
		"Display P3": {displayP3(), map[color.RGBA]color.RGBA{
			{200, 100, 50, 255}: {215, 93, 31, 255},
			{60, 180, 90, 255}:  {0, 183, 78, 255},
			{40, 60, 200, 255}:  {34, 61, 208, 255},
			gray(128):           gray(128), gray(0): gray(0), gray(255): gray(255),
		}},
		"gray, gamma":      {iccProfile("GRAY", iccTag{"kTRC", gamma18}), map[color.RGBA]color.RGBA{gray(64): gray(81), gray(128): gray(146), gray(255): gray(255)}},
		"gray, table":      {iccProfile("GRAY", iccTag{"kTRC", iccCurv(table...)}), map[color.RGBA]color.RGBA{gray(64): gray(81), gray(128): gray(146), gray(200): gray(210)}},
		"gray, function 0": {iccProfile("GRAY", iccTag{"kTRC", iccPara(0, 1.8)}), map[color.RGBA]color.RGBA{gray(64): gray(81), gray(200): gray(210)}},
		"a wrong white":    {rgbProfile([3]float64{0.4124, 0.2126, 0.0193}, [3]float64{0.3576, 0.7152, 0.1192}, [3]float64{0.1805, 0.0722, 0.9505}, gamma18), map[color.RGBA]color.RGBA{gray(255): gray(255), gray(128): gray(146)}},
	} {
		tr := parseProfile(c.profile)
		if tr == nil {
			t.Errorf("%s: not converted", name)
			continue
		}
		for in, want := range c.want {
			img := image.NewRGBA(image.Rect(0, 0, 1, 1))
			img.SetRGBA(0, 0, in)
			tr.apply(img)
			if got := img.RGBAAt(0, 0); !closeTo(got, want, 1) {
				t.Errorf("%s: %v = %v, want %v", name, in, got, want)
			}
		}
	}
}

func TestProfilesThatChangeNothing(t *testing.T) {
	srgb := rgbProfile([3]float64{0.43607, 0.22249, 0.01392}, [3]float64{0.38515, 0.71687, 0.09708}, [3]float64{0.14307, 0.06061, 0.71410}, srgbCurve)
	good := displayP3()
	lab := bytes.Clone(good)
	copy(lab[20:], "Lab ")
	cmyk := bytes.Clone(good)
	copy(cmyk[16:], "CMYK")
	far := bytes.Clone(good)
	binary.BigEndian.PutUint32(far[136:], math.MaxUint32)
	many := bytes.Clone(good)
	binary.BigEndian.PutUint32(many[128:], math.MaxUint32)
	copy(many[132:], "none")
	for name, data := range map[string][]byte{
		"none": nil, "sRGB": srgb, "Lab": lab, "CMYK": cmyk, "tag outside": far, "endless tags": many,
		"no curve": iccProfile("GRAY"), "empty curve": iccProfile("GRAY", iccTag{"kTRC", nil}),
		"curve longer than the tag": iccProfile("GRAY", iccTag{"kTRC", append(binary.BigEndian.AppendUint32([]byte("curv\x00\x00\x00\x00"), math.MaxUint32), 1, 2)}),
		"unknown function":          iccProfile("GRAY", iccTag{"kTRC", iccPara(9, 1)}),
		"not a number":              iccProfile("GRAY", iccTag{"kTRC", iccPara(4, 0.5, 1, -0.5, 0, 0, 0, 0)}),
	} {
		if parseProfile(data) != nil {
			t.Errorf("%s: colors would change", name)
		}
	}
	for n := range good {
		parseProfile(good[:n]) // must not panic
	}
}

func FuzzParseProfile(f *testing.F) {
	f.Add(displayP3())
	f.Add(iccProfile("GRAY", iccTag{"kTRC", iccCurv(0, 30000, 65535)}))
	f.Fuzz(func(t *testing.T, data []byte) {
		if tr := parseProfile(data); tr != nil {
			tr.apply(image.NewRGBA(image.Rect(0, 0, 2, 2)))
		}
	})
}

func FuzzEmbeddedProfile(f *testing.F) {
	f.Add(pngWithProfile(nil, displayP3()))
	f.Add(webpWithProfile(nil, displayP3()))
	f.Add(jpegWithProfile(nil, displayP3(), 2))
	f.Fuzz(func(t *testing.T, data []byte) {
		embeddedProfile(bytes.NewReader(data), "png")
		embeddedProfile(bytes.NewReader(data), "webp")
		jpegMetadata(bytes.NewReader(data))
	})
}

// uniform returns an image of one color, large enough for a thumbnail.
func uniform(c color.Color) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for i := range 64 * 64 {
		img.Set(i%64, i/64, c)
	}
	return img
}

func pngWithProfile(img, profile []byte) []byte {
	var z bytes.Buffer
	w := zlib.NewWriter(&z)
	w.Write(profile)
	w.Close()
	data := append([]byte("iCCPDisplay P3\x00\x00"), z.Bytes()...)
	chunk := binary.BigEndian.AppendUint32(nil, uint32(len(data)-4))
	chunk = binary.BigEndian.AppendUint32(append(chunk, data...), crc32.ChecksumIEEE(data))
	const start = 8 + 25 // signature and IHDR
	if img == nil {
		img = make([]byte, start)
		copy(img[12:], "IHDR")
		img[11] = 13
	}
	return append(append(bytes.Clone(img[:start]), chunk...), img[start:]...)
}

// jpegWithProfile stores the parts of the profile in reverse order.
func jpegWithProfile(img, profile []byte, parts int) []byte {
	if img == nil {
		img = []byte{0xFF, 0xD8, 0xFF, 0xDA}
	}
	out := bytes.Clone(img[:2])
	size := (len(profile) + parts - 1) / parts
	for n := parts; n > 0; n-- {
		part := profile[(n-1)*size : min(n*size, len(profile))]
		out = append(out, 0xFF, 0xE2)
		out = binary.BigEndian.AppendUint16(out, uint16(2+14+len(part)))
		out = append(out, "ICC_PROFILE\x00"...)
		out = append(append(out, byte(n), byte(parts)), part...)
	}
	return append(out, img[2:]...)
}

// webpWithProfile makes a simple lossy WebP an extended one with a profile.
func webpWithProfile(img, profile []byte) []byte {
	if img == nil {
		img, _ = base64.StdEncoding.DecodeString(tinyWebP)
	}
	frame := img[12:]                              // the VP8 chunk
	dims := binary.LittleEndian.Uint32(frame[14:]) // width and height, 14 bits each
	w, h := dims&0x3FFF-1, dims>>16&0x3FFF-1
	body := []byte("WEBPVP8X\x0a\x00\x00\x00\x20\x00\x00\x00")
	body = append(body, byte(w), byte(w>>8), 0, byte(h), byte(h>>8), 0)
	body = binary.LittleEndian.AppendUint32(append(body, "ICCP"...), uint32(len(profile)))
	body = append(body, profile...)
	if len(profile)%2 == 1 {
		body = append(body, 0)
	}
	body = append(body, frame...)
	return append(binary.LittleEndian.AppendUint32([]byte("RIFF"), uint32(len(body))), body...)
}

// blackWhiteRed is a lossy WebP of three fields of 16x16 pixels (cwebp by
// ImageMagick), blackWhiteRedAlpha the same half transparent.
const (
	blackWhiteRed      = "UklGRlQAAABXRUJQVlA4IEgAAABwAwCdASowABAAPjEWiUMiISEVVAAgAwSxgDsAfgB+AAFGEmAA/v9gSX/6z1P9tIH//16JSql/ew///wsz+Fmfwsz/4TgAAAA="
	blackWhiteRedAlpha = "UklGRngAAABXRUJQVlA4WAoAAAAQAAAALwAADwAAQUxQSAoAAAABB1DAiAhERP8DVlA4IEgAAABwAwCdASowABAAPjEWiUMiISEVVAAgAwSxgDsAfgB+AAFGEmAA/v9gSX/6z1P9tIH//16JSql/ew///wsz+Fmfwsz/4TgAAAA="
)

func renderBytes(t *testing.T, name string, data []byte, width, height int, exif bool) *image.RGBA {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	writeFile(t, path, data)
	img, err := renderPath(path, width, height, exif)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return img
}

// Lossy WebP uses the range of video: black must be black and white white.
func TestLossyWebPRange(t *testing.T) {
	for name, c := range map[string]struct {
		data              string
		black, white, red color.RGBA
	}{
		"opaque": {blackWhiteRed, color.RGBA{0, 0, 0, 255}, color.RGBA{255, 255, 255, 255}, color.RGBA{255, 0, 0, 255}},
		"alpha":  {blackWhiteRedAlpha, color.RGBA{127, 127, 127, 255}, color.RGBA{255, 255, 255, 255}, color.RGBA{255, 127, 127, 255}},
	} {
		data, err := base64.StdEncoding.DecodeString(c.data)
		if err != nil {
			t.Fatal(err)
		}
		img := renderBytes(t, "a.webp", data, 48, 0, false)
		for x, want := range map[int]color.RGBA{8: c.black, 24: c.white, 40: c.red} {
			if got := img.RGBAAt(x, 8); !closeTo(got, want, 4) {
				t.Errorf("%s: field at %d = %v, want %v", name, x, got, want)
			}
		}
	}
}

func TestThumbnailsAreSRGB(t *testing.T) {
	in, want := color.RGBA{200, 100, 50, 255}, color.RGBA{215, 93, 31, 255}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, uniform(in), &jpeg.Options{Quality: 100}); err != nil {
		t.Fatal(err)
	}
	photo, picture := buf.Bytes(), pngBytes(t, uniform(in))
	rotated := jpegWithOrientation(t, uniform(in), 6, binary.BigEndian)
	webp, _ := base64.StdEncoding.DecodeString(blackWhiteRed)
	for _, c := range []struct {
		name string
		data []byte
		want color.RGBA
	}{
		{"plain.jpg", photo, in},
		{"plain.png", picture, in},
		{"profile.jpg", jpegWithProfile(photo, displayP3(), 1), want},
		{"parts.jpg", jpegWithProfile(photo, displayP3(), 3), want},
		{"rotated.jpg", jpegWithProfile(rotated, displayP3(), 1), want},
		{"profile.png", pngWithProfile(picture, displayP3()), want},
		{"broken.png", pngWithProfile(picture, []byte("no profile")), in},
		{"large.png", pngWithProfile(picture, make([]byte, maxProfileBytes+1)), in},
	} {
		if got := renderBytes(t, c.name, c.data, 32, 32, false).RGBAAt(16, 16); !closeTo(got, c.want, 2) {
			t.Errorf("%s = %v, want %v", c.name, got, c.want)
		}
	}
	// gray with a gamma of 1.8: only the profile can make the middle lighter
	gray := iccProfile("GRAY", iccTag{"kTRC", iccCurv(461)})
	if got := renderBytes(t, "gray.png", pngWithProfile(pngBytes(t, uniform(color.Gray{128})), gray), 32, 32, false).RGBAAt(16, 16); !closeTo(got, color.RGBA{146, 146, 146, 255}, 1) {
		t.Errorf("gray.png = %v", got)
	}
	// red of Display P3 is outside of sRGB, white is not
	img := renderBytes(t, "profile.webp", webpWithProfile(webp, displayP3()), 48, 0, false)
	if got := img.RGBAAt(24, 8); !closeTo(got, color.RGBA{255, 255, 255, 255}, 3) {
		t.Errorf("white of profile.webp = %v", got)
	}
	dark := rgbProfile([3]float64{0.51512, 0.24120, -0.00105}, [3]float64{0.29198, 0.69225, 0.04189}, [3]float64{0.15710, 0.06657, 0.78407}, iccPara(4, 1, 0.5, 0, 0, 0, 0, 0))
	if got := renderBytes(t, "dark.webp", webpWithProfile(webp, dark), 48, 0, false).RGBAAt(24, 8); !closeTo(got, color.RGBA{188, 188, 188, 255}, 3) {
		t.Errorf("white of dark.webp = %v, the profile was not used", got)
	}
}

// ImageMagick converts the colors by the profile and keeps nothing else of the
// metadata.
func TestMagickUsesTheProfile(t *testing.T) {
	if _, err := exec.LookPath("magick"); err != nil {
		t.Skip("ImageMagick not installed")
	}
	s, root := service(t, "")
	s.hasCmd = func(c string) bool { _, err := exec.LookPath(c); return err == nil }
	icc := filepath.Join(t.TempDir(), "p3.icc")
	writeFile(t, icc, displayP3())
	for _, c := range []struct {
		name string
		args []string
		want color.RGBA
	}{
		{"a.tiff", []string{"-profile", icc}, color.RGBA{215, 93, 31, 255}},
		{"b.psd", []string{"-profile", icc}, color.RGBA{215, 93, 31, 255}},
		{"c.avif", []string{"-quality", "100", "-profile", icc}, color.RGBA{215, 93, 31, 255}},
		{"d.heic", []string{"-quality", "100", "-profile", icc}, color.RGBA{215, 93, 31, 255}},
		{"e.jxl", []string{"-quality", "100", "-profile", icc}, color.RGBA{215, 93, 31, 255}},
		{"f.tiff", nil, color.RGBA{200, 100, 50, 255}},
		{"g.jxl", []string{"-quality", "100"}, color.RGBA{200, 100, 50, 255}},
		{"h.tiff", []string{"-profile", icc, "-colorspace", "CMYK"}, color.RGBA{200, 100, 50, 255}}, // the profile is not for CMYK
	} {
		p := filepath.Join(root, c.name)
		args := append([]string{"-size", "64x64", "xc:rgb(200,100,50)", "-set", "comment", "a comment"}, c.args...)
		if out, err := exec.Command("magick", append(args, p)...).CombinedOutput(); err != nil {
			t.Logf("ImageMagick can't write %s here: %s", c.name, out)
			continue
		}
		src := openSource(t, p)
		capture, ok := s.captureImage(src, magickImages[s.cfg.FileType(c.name)], false)
		if !ok {
			t.Errorf("%s: conversion failed", c.name)
			continue
		}
		data, err := os.ReadFile(capture)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(data, []byte("a comment")) || bytes.Contains(data, []byte("Exif\x00")) {
			t.Errorf("%s: the conversion keeps metadata", c.name)
		}
		img, err := renderPath(capture, 32, 32, false)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if got := img.RGBAAt(16, 16); !closeTo(got, c.want, 6) {
			t.Errorf("%s = %v, want %v (profile kept: %v)", c.name, got, c.want, bytes.Contains(data, []byte("ICC_PROFILE")))
		}
	}
}

// CMYK images are converted by their profile, also JPEGs, which Go can decode.
func TestCMYK(t *testing.T) {
	const cmyk = "/usr/share/ghostscript/iccprofiles/default_cmyk.icc"
	if _, err := os.Stat(cmyk); err != nil {
		t.Skip("no CMYK profile")
	}
	if _, err := exec.LookPath("magick"); err != nil {
		t.Skip("ImageMagick not installed")
	}
	s, root := service(t, "")
	srgb := filepath.Join(t.TempDir(), "srgb.icc")
	writeFile(t, srgb, srgbProfile())
	for _, name := range []string{"a.jpg", "b.tiff", "c.psd"} {
		p := filepath.Join(root, name)
		if out, err := exec.Command("magick", "-size", "300x300", "xc:rgb(180,110,70)", "-profile", srgb, "-black-point-compensation", "-profile", cmyk, "-quality", "95", p).CombinedOutput(); err != nil {
			t.Fatalf("%s: %s", name, out)
		}
		for _, hasMagick := range []bool{false, true} {
			s.hasCmd = func(string) bool { return hasMagick }
			src := openSource(t, p)
			if name == "a.jpg" && !isCMYK(src.file, src.info.Size()) {
				t.Fatal("a.jpg is not CMYK")
			}
			got, ok := s.thumb(p, src.file, src.info, s.cfg.FileType(name), "img", 240, 240)
			if !hasMagick {
				if ok != (name == "a.jpg") {
					t.Errorf("%s without ImageMagick: %v", name, ok)
				}
				os.Remove(filepath.Join(s.dir, got))
				continue
			}
			if !ok {
				t.Errorf("%s: no thumbnail", name)
				continue
			}
			img, err := renderPath(filepath.Join(s.dir, got), 32, 32, false)
			if err != nil {
				t.Fatal(err)
			}
			if c := img.RGBAAt(16, 16); !closeTo(c, color.RGBA{180, 110, 70, 255}, 8) {
				t.Errorf("%s = %v", name, c)
			}
		}
	}
}
