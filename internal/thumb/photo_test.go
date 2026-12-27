package thumb

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"hash/crc32"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fraction(tag uint16, bo binary.AppendByteOrder, a, b uint32) rawTag {
	return rawTag{tag: tag, typ: 5, data: bo.AppendUint32(bo.AppendUint32(nil, a), b)}
}

// photoTIFF is the EXIF data of a photo, with the place where it was taken.
func photoTIFF(bo binary.AppendByteOrder) []byte {
	f := newRaw(bo, map[string]string{"LittleEndian": "II*\x00", "BigEndian": "MM\x00*"}[bo.String()])
	gps := f.folder(0, ascii(0x0001, "SECRET-PLACE"), fraction(0x0002, bo, 4850, 100))
	exif := f.folder(0,
		fraction(0x829a, bo, 1, 200), fraction(0x829d, bo, 28, 10), short(0x8827, 400),
		ascii(0x9003, "2024:05:01 12:34:56"), fraction(0x920a, bo, 35, 1), short(0xa405, 52),
		ascii(0xa434, "XF35mm\nF1.4 R\x00rest"))
	return f.done(f.folder(0, ascii(0x010f, "FUJIFILM"), ascii(0x0110, "X-T4  "),
		pointer(0x8769, exif), pointer(0x8825, gps)))
}

// heifWith is a HEIC file with EXIF data; its place is written as version,
// in the file or in the box "idat".
func heifWith(tiff []byte, version byte, inMeta bool) []byte {
	be := binary.BigEndian
	item := append([]byte{0, 0, 0, 6}, "Exif\x00\x00"...)
	item = append(item, tiff...)
	// the numbers of the items have 16 bits, or 32 in newer versions
	id, infoVersion := func(b []byte, v uint16) []byte { return be.AppendUint16(b, v) }, byte(2)
	if version == 2 {
		id, infoVersion = func(b []byte, v uint16) []byte { return be.AppendUint32(b, uint32(v)) }, 3
	}
	infe := func(n uint16, kind string) []byte {
		return isoBox("infe", []byte{infoVersion, 0, 0, 0}, id(nil, n), []byte{0, 0}, []byte(kind+"\x00"))
	}
	iinf := isoBox("iinf", []byte{0, 0, 0, 0, 0, 2}, infe(1, "hvc1"), infe(7, "Exif"))
	build := func(off uint32) []byte {
		loc := id([]byte{version, 0, 0, 0, 0x44, 0}, 2)
		for _, e := range []struct {
			id  uint16
			off uint32
		}{{1, 1}, {7, off}} {
			loc = id(loc, e.id)
			if version > 0 {
				method := uint16(0)
				if inMeta && e.id == 7 {
					method = 1
				}
				loc = be.AppendUint16(loc, method)
			}
			loc = append(loc, 0, 0, 0, 1)
			loc = be.AppendUint32(loc, e.off)
			loc = be.AppendUint32(loc, uint32(len(item)))
		}
		parts := [][]byte{{0, 0, 0, 0}, iinf, isoBox("iloc", loc)}
		if inMeta {
			parts = append(parts, isoBox("idat", item))
		}
		file := append(isoBox("ftyp", []byte("heic\x00\x00\x00\x00mif1")), isoBox("meta", parts...)...)
		if !inMeta {
			file = append(file, isoBox("mdat", item)...)
		}
		return file
	}
	if inMeta {
		return build(0)
	}
	return build(uint32(len(build(0)) - len(item)))
}

func photoFiles() map[string][]byte {
	le := photoTIFF(binary.LittleEndian)
	be := photoTIFF(binary.BigEndian)
	exif := append([]byte("Exif\x00\x00"), le...)
	segment := func(marker byte, data []byte) []byte {
		return append(binary.BigEndian.AppendUint16([]byte{0xFF, marker}, uint16(len(data)+2)), data...)
	}
	chunk := func(kind string, data []byte) []byte {
		b := append(append(binary.BigEndian.AppendUint32(nil, uint32(len(data))), kind...), data...)
		return binary.BigEndian.AppendUint32(b, crc32.ChecksumIEEE(b[4:]))
	}
	part := func(kind string, data []byte) []byte {
		b := append(binary.LittleEndian.AppendUint32([]byte(kind), uint32(len(data))), data...)
		return append(b, make([]byte, len(data)%2)...)
	}
	webp := func(data []byte) []byte {
		body := bytes.Join([][]byte{[]byte("WEBP"), part("VP8X", make([]byte, 10)), part("VP8 ", []byte{1, 2, 3}), part("EXIF", data)}, nil)
		return part("RIFF", body)
	}
	return map[string][]byte{
		"le.tif":    le,
		"be.tif":    be,
		"a.jpg":     bytes.Join([][]byte{{0xFF, 0xD8}, segment(0xE0, []byte("JFIF\x00")), {0xFF}, segment(0xE1, []byte("http://ns.adobe.com/xap/1.0/\x00")), segment(0xE1, exif), {0xFF, 0xDA, 0, 2}}, nil),
		"a.png":     bytes.Join([][]byte{[]byte("\x89PNG\r\n\x1a\n"), chunk("IHDR", make([]byte, 13)), chunk("IDAT", []byte{1, 2, 3}), chunk("eXIf", be), chunk("IEND", nil)}, nil),
		"a.webp":    webp(le),
		"b.webp":    webp(exif),
		"v0.heic":   heifWith(be, 0, false),
		"v1.heic":   heifWith(le, 1, false),
		"idat.heic": heifWith(le, 1, true),
		"v2.heic":   heifWith(be, 2, false),
	}
}

func readPhoto(b []byte) Photo { return ReadPhoto(bytes.NewReader(b), int64(len(b))) }

func TestReadPhoto(t *testing.T) {
	want := `{"camera":"FUJIFILM X-T4","lens":"XF35mm F1.4 R","taken":"2024-05-01T12:34:56","exposure":0.005,"aperture":2.8,"iso":400,"focalLength":35,"focalLength35":52}`
	for name, data := range photoFiles() {
		got, err := json.Marshal(readPhoto(data))
		if err != nil || string(got) != want {
			t.Errorf("%s: %s (%v)", name, got, err)
		}
	}
}

// Nothing about the place is ever in the answer.
func TestReadPhotoLeavesOutThePlace(t *testing.T) {
	for name, data := range photoFiles() {
		if !bytes.Contains(data, []byte("SECRET-PLACE")) {
			t.Fatalf("%s has no place", name)
		}
		if got, _ := json.Marshal(readPhoto(data)); strings.Contains(string(got), "SECRET") || strings.Contains(string(got), "48.5") {
			t.Errorf("%s: %s", name, got)
		}
	}
}

func TestReadPhotoOddValues(t *testing.T) {
	bo := binary.LittleEndian
	for _, c := range []struct {
		name string
		tags []rawTag
		want string
	}{
		{"nothing", nil, `{}`},
		{"no fractions", []rawTag{fraction(0x829a, bo, 1, 0), fraction(0x829d, bo, 0, 1)}, `{}`},
		{"wrong types", []rawTag{short(0x829a, 1), long(0x9003, 5), ascii(0x8827, "x")}, `{}`},
		{"no time", []rawTag{ascii(0x9003, "0000:00:00 00:00:00")}, `{}`},
		{"not a time", []rawTag{ascii(0x9003, "    :  :     :  :  ")}, `{}`},
		{"no lens", []rawTag{ascii(0xa434, "0.0 mm f/0.0")}, `{}`},
		{"unknown lens", []rawTag{ascii(0xa434, "----")}, `{}`},
		{"large ISO", []rawTag{short(0x8827, 65535), long(0x8832, 102400)}, `{"iso":102400}`},
		{"only the model", []rawTag{ascii(0x0110, "K-1")}, `{"camera":"K-1"}`},
		{"only the make", []rawTag{ascii(0x010f, "SONY")}, `{"camera":"SONY"}`},
		{"not UTF-8", []rawTag{ascii(0x0110, "K\xff\xfe-1\x07")}, `{"camera":"K-1"}`},
		{"long", []rawTag{ascii(0x0110, strings.Repeat("x", 5000))}, `{"camera":"` + strings.Repeat("x", 128) + `"}`},
	} {
		f := newRaw(bo, "II*\x00")
		got, _ := json.Marshal(readPhoto(f.done(f.folder(0, c.tags...))))
		if string(got) != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

func TestCameraName(t *testing.T) {
	for _, c := range [][3]string{
		{"Canon", "Canon EOS 40D", "Canon EOS 40D"},
		{"NIKON CORPORATION", "NIKON Z 30", "NIKON Z 30"},
		{"SONY", "ILCE-7M4", "SONY ILCE-7M4"},
		{"OLYMPUS IMAGING CORP.", "E-M10", "OLYMPUS E-M10"},
		{"Eastman Kodak Company", "KODAK DC240", "KODAK DC240"},
		{"OM Digital Solutions", "OM-5", "OM-5"},
		{"", "X", "X"}, {"X", "", "X"}, {"", "", ""},
	} {
		if got := cameraName(c[0], c[1]); got != c[2] {
			t.Errorf("%q, %q: %q, want %q", c[0], c[1], got, c[2])
		}
	}
}

// Any end of a file and any size in it is fine.
func TestReadPhotoCutFiles(t *testing.T) {
	for _, data := range photoFiles() {
		for n := range data {
			readPhoto(data[:n])
			for _, v := range []byte{0, 0xFF} {
				changed := bytes.Clone(data)
				changed[n] = v
				readPhoto(changed)
			}
		}
	}
}

func FuzzReadPhoto(f *testing.F) {
	for _, data := range photoFiles() {
		f.Add(data)
	}
	f.Fuzz(func(t *testing.T, data []byte) { readPhoto(data) })
}

// go test -run TestPhotoSamples -v with VITRINE_PHOTOS=<folder> prints what is
// read from real photos.
func TestPhotoSamples(t *testing.T) {
	root := os.Getenv("VITRINE_PHOTOS")
	if root == "" {
		t.Skip("VITRINE_PHOTOS is not set")
	}
	filepath.WalkDir(root, func(path string, e os.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		fi, err := f.Stat()
		if err != nil {
			return err
		}
		if got, _ := json.Marshal(ReadPhoto(f, fi.Size())); string(got) != "{}" {
			t.Log(filepath.Base(path), string(got))
		}
		return nil
	})
}
