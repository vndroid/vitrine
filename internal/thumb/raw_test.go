package thumb

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"testing"
	"time"
)

// rawTag is an entry of a folder: numbers (SHORT if short, else LONG) or data.
type rawTag struct {
	tag   uint16
	typ   uint16
	value []uint32
	data  []byte
}

func long(tag uint16, v ...uint32) rawTag   { return rawTag{tag: tag, typ: 4, value: v} }
func short(tag uint16, v uint32) rawTag     { return rawTag{tag: tag, typ: 3, value: []uint32{v}} }
func ascii(tag uint16, s string) rawTag     { return rawTag{tag: tag, typ: 2, data: []byte(s + "\x00")} }
func pointer(tag uint16, off uint32) rawTag { return long(tag, off) }
func undefined(tag uint16, b []byte) rawTag { return rawTag{tag: tag, typ: 7, data: b} }
func note(tag uint16, off, n uint32) rawTag { return rawTag{tag: tag, typ: 7, value: []uint32{off, n}} }

// rawFile builds a file part by part.
type rawFile struct {
	bo   binary.AppendByteOrder
	data []byte
}

func newRaw(bo binary.AppendByteOrder, magic string) *rawFile {
	return &rawFile{bo, append([]byte(magic), 0, 0, 0, 0)}
}

func (f *rawFile) add(b []byte) uint32 {
	off := len(f.data)
	f.data = append(f.data, b...)
	return uint32(off)
}

// folder adds a folder, whose offsets count from base, and returns its offset
// in the file.
func (f *rawFile) folder(base uint32, tags ...rawTag) uint32 {
	var entries []byte
	for _, t := range tags {
		n, value := uint32(len(t.value)), []byte{}
		switch {
		case t.data != nil:
			n, value = uint32(len(t.data)), t.data
			if t.typ == 5 { // fractions
				n /= 8
			}
		case t.typ == 7: // somewhere else
			n, value = t.value[1], f.bo.AppendUint32(nil, t.value[0])
		case t.typ == 3:
			value = f.bo.AppendUint16(nil, uint16(t.value[0]))
		default:
			for _, v := range t.value {
				value = f.bo.AppendUint32(value, v)
			}
		}
		if len(value) > 4 {
			value = f.bo.AppendUint32(nil, f.add(value)-base)
		}
		entries = f.bo.AppendUint16(entries, t.tag)
		entries = f.bo.AppendUint16(entries, t.typ)
		entries = f.bo.AppendUint32(entries, n)
		entries = append(entries, append(value, 0, 0, 0, 0)[:4]...)
	}
	off := f.add(f.bo.AppendUint16(nil, uint16(len(tags))))
	f.add(entries)
	f.add([]byte{0, 0, 0, 0})
	return off
}

// done sets the offset of the first folder.
func (f *rawFile) done(first uint32) []byte {
	copy(f.data[4:], f.bo.AppendUint32(nil, first))
	return f.data
}

func jpegOf(t *testing.T, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func readRawBytes(data []byte) rawInfo {
	return readRaw(bytes.NewReader(data), int64(len(data)))
}

func cr3Box(kind string, parts ...[]byte) []byte {
	body := bytes.Join(parts, nil)
	return append(append(binary.BigEndian.AppendUint32(nil, uint32(len(body)+8)), kind...), body...)
}

func cr3(small, large []byte, orientation uint32) []byte {
	be := binary.BigEndian
	photo := newRaw(binary.LittleEndian, "II*\x00")
	cmt1 := photo.done(photo.folder(0, short(0x0112, orientation)))
	notes := newRaw(binary.LittleEndian, "II*\x00")
	cmt3 := notes.done(notes.folder(0, short(0x00b4, 2)))
	preview := cr3Box("PRVW", make([]byte, 12), be.AppendUint32(nil, uint32(len(small))), small)
	build := func(off uint64) []byte {
		stbl := cr3Box("stbl",
			cr3Box("stsz", make([]byte, 4), be.AppendUint32(nil, 0), be.AppendUint32(nil, 1), be.AppendUint32(nil, uint32(len(large)))),
			cr3Box("co64", make([]byte, 4), be.AppendUint32(nil, 1), be.AppendUint64(nil, off)))
		return bytes.Join([][]byte{
			cr3Box("ftyp", []byte("crx \x00\x00\x00\x01crx isom")),
			cr3Box("moov", cr3Box("uuid", []byte(canonMetadata), cr3Box("CMT1", cmt1), cr3Box("CMT3", cmt3)),
				cr3Box("trak", cr3Box("mdia", cr3Box("minf", stbl)))),
			cr3Box("uuid", []byte(canonPreview), make([]byte, 8), preview),
			cr3Box("mdat", large),
		}, nil)
	}
	return build(uint64(len(build(0)) - len(large)))
}

// One file for each way in which cameras store their images.
func TestReadRaw(t *testing.T) {
	small, large := jpegOf(t, quadrants(320, 212)), jpegOf(t, quadrants(1200, 800))
	size := func(b []byte) uint32 { return uint32(len(b)) }
	le, be := binary.LittleEndian, binary.BigEndian

	files := map[string][]byte{}

	f := newRaw(le, "II*\x00") // CR2
	a, b := f.add(large), f.add(small)
	iop := f.folder(0, ascii(1, "R03"))
	exif := f.folder(0, short(0xa001, 65535), pointer(0xa005, iop))
	files["cr2"] = f.done(f.folder(0, short(0x103, 6), long(0x111, a), short(0x112, 8), long(0x117, size(large)),
		long(0x201, b), long(0x202, size(small)), pointer(0x8769, exif)))

	f = newRaw(be, "MM\x00*") // NEF: in the notes, with a TIFF header of their own
	base := f.add([]byte("Nikon\x00\x02\x10\x00\x00MM\x00*\x00\x00\x00\x00")) + 10
	a = f.add(large)
	prev := f.folder(base, long(0x201, a-base), long(0x202, size(large)))
	notes := f.folder(base, short(0x1e, 2), pointer(0x11, prev-base))
	be.PutUint32(f.data[base+4:], notes-base)
	b = f.add(small)
	sub := f.folder(0, long(0x201, b), long(0x202, size(small)))
	raw := f.folder(0, short(0x103, 1), short(0x106, 32803))
	exif = f.folder(0, note(0x927c, base-10, 100))
	files["nef"] = f.done(f.folder(0, ascii(0x10f, "NIKON CORPORATION"), short(0x112, 8), long(0x14a, sub, raw), pointer(0x8769, exif)))

	for name, head := range map[string]string{"orf": "OLYMPUS\x00II\x03\x00", "om": "OM SYSTEM\x00\x00\x00II\x04\x00"} {
		f = newRaw(le, "IIRO")
		base = f.add([]byte(head))
		f.add(make([]byte, 18)) // the folder, written below
		a, b = f.add(large), f.add(small)
		_ = b
		camera := f.folder(base, long(0x101, a-base), long(0x102, size(large)), short(0x507, 1))
		copy(f.data[base+uint32(len(head)):], (&rawFile{bo: le}).entry(0x2020, 13, camera-base))
		exif = f.folder(0, note(0x927c, base, 100))
		files[name] = f.done(f.folder(0, short(0x112, 8), long(0x201, b), long(0x202, size(small)), pointer(0x8769, exif)))
	}

	f = newRaw(be, "MM\x00*") // PEF
	a, b = f.add(large), f.add(small)
	start := f.add([]byte("AOC\x00MM"))
	f.folder(0, long(3, size(large)), long(4, a), short(0x37, 1))
	exif = f.folder(0, note(0x927c, start, 100))
	files["pef"] = f.done(f.folder(0, short(0x112, 8), long(0x201, b), long(0x202, size(small)), pointer(0x8769, exif)))

	f = newRaw(le, "II*\x00") // SRW: notes without a header
	a, b = f.add(large), f.add(small)
	prev = f.folder(0, long(0x201, a), long(0x202, size(large)))
	start = f.folder(0, pointer(0x35, prev))
	exif = f.folder(0, short(0xa001, 2), note(0x927c, start, 100))
	files["srw"] = f.done(f.folder(0, ascii(0x10f, "SAMSUNG"), short(0x112, 8), long(0x201, b), long(0x202, size(small)), pointer(0x8769, exif)))

	f = newRaw(le, "II*\x00") // DNG: raw data stored as JPEG is no preview
	a, b = f.add(large), f.add(small)
	tiles := f.add(jpegOf(t, quadrants(2000, 1000)))
	sub = f.folder(0, short(0x103, 7), short(0x106, 34892), long(0x111, tiles), long(0x117, 5000))
	prev = f.folder(0, short(0x103, 7), short(0x106, 6), long(0x111, a), long(0x117, size(large)), long(0xc71a, 3))
	files["dng"] = f.done(f.folder(0, short(0x103, 7), short(0x106, 6), long(0x111, b), short(0x112, 8), long(0x117, size(small)), long(0x14a, sub, prev)))

	f = newRaw(le, "IIU\x00") // RW2
	a, b = f.add(large), f.add(small)
	files["rw2"] = f.done(f.folder(0, note(0x2e, a, size(large)), ascii(0x10f, "Panasonic"), short(0x112, 8),
		long(0x201, b), long(0x202, size(small)), short(0xa001, 2)))

	files["cr3"] = cr3(small, large, 8)

	raf := make([]byte, 92) // the orientation is in the EXIF data of the JPEG
	copy(raf, "FUJIFILMCCD-RAW 0201")
	turned := jpegWithOrientation(t, quadrants(1200, 800), 8, le)
	be.PutUint32(raf[84:], 92)
	be.PutUint32(raf[88:], size(turned))
	files["raf"] = append(raf, turned...)

	for name, data := range files {
		info := readRawBytes(data)
		if info.orientation != 8 {
			t.Errorf("%s: orientation = %d", name, info.orientation)
		}
		if !info.adobeRGB && name != "raf" {
			t.Errorf("%s: Adobe RGB not found", name)
		}
		if want := 2; len(info.previews) != want && name != "raf" {
			t.Errorf("%s: previews = %v", name, info.previews)
		}
		if list := info.choose(1920, 0); len(list) == 0 || list[0].width != 1200 {
			t.Errorf("%s: sample from %v", name, list)
		}
		img, err := renderRaw(bytes.NewReader(data), int64(len(data)), 600, 0)
		if err != nil {
			t.Errorf("%s: %v", name, err)
		} else if img.Bounds().Dx() != 400 || img.Bounds().Dy() != 600 {
			t.Errorf("%s: size = %v, want it turned", name, img.Bounds())
		}
		// cut and damaged files must not crash or hang
		for n := 0; n < len(data); n += max(1, len(data)/200) {
			readRawBytes(data[:n])
		}
	}
}

// entry returns a folder with one entry.
func (f *rawFile) entry(tag, typ uint16, value uint32) []byte {
	b := f.bo.AppendUint16(nil, 1)
	b = f.bo.AppendUint16(b, tag)
	b = f.bo.AppendUint16(b, typ)
	b = f.bo.AppendUint32(b, 1)
	return f.bo.AppendUint32(b, value)
}

func TestChooseRawPreview(t *testing.T) {
	list := func(sizes ...[2]int) (info rawInfo) {
		for i, s := range sizes {
			info.previews = append(info.previews, rawPreview{int64(i + 1), 1, s[0], s[1]})
		}
		return info
	}
	for _, tt := range []struct {
		name string
		info rawInfo
		w, h int
		want int
	}{
		{"smallest that is large enough", list([2]int{6000, 4000}, [2]int{640, 424}, [2]int{1620, 1080}), 320, 240, 640},
		{"black bars", list([2]int{3008, 2008}, [2]int{640, 480}), 320, 240, 3008},
		{"too small", list([2]int{160, 120}, [2]int{1620, 1080}), 320, 240, 1620},
		{"sample", list([2]int{5000, 3333}, [2]int{1920, 1280}, [2]int{160, 107}), 1920, 0, 1920},
		{"sample from the largest", list([2]int{160, 120}, [2]int{1280, 960}), 1920, 0, 1280},
		{"too large to decode", list([2]int{8256, 5504}, [2]int{1620, 1080}), 1920, 0, 1620},
		{"only a tiny one", list([2]int{160, 120}), 320, 240, 160},
	} {
		if got := tt.info.choose(tt.w, tt.h); len(got) == 0 || got[0].width != tt.want {
			t.Errorf("%s: %v, want %d", tt.name, got, tt.want)
		}
	}
	if got := (rawInfo{}).choose(320, 240); len(got) != 0 {
		t.Errorf("no previews: %v", got)
	}
}

func TestRawOrientation(t *testing.T) {
	wide, high := image.Config{Width: 1200, Height: 800}, image.Config{Width: 800, Height: 1200}
	for _, tt := range []struct {
		raw, own int
		preview  image.Config
		want     int
	}{
		{1, 1, wide, 1},
		{6, 1, wide, 6},
		{6, 6, wide, 6},
		{1, 8, wide, 8},
		{3, 1, wide, 3},
		{6, 1, high, 1}, // turned by the camera
	} {
		info := rawInfo{orientation: tt.raw}
		if got := info.orientationOf(tt.own, tt.preview); got != tt.want {
			t.Errorf("photo %d, preview %d (%dx%d) = %d, want %d", tt.raw, tt.own, tt.preview.Width, tt.preview.Height, got, tt.want)
		}
	}
}

func TestRawAdobeRGB(t *testing.T) {
	photo := jpegOf(t, solid(300, 200, color.RGBA{144, 200, 90, 255}))
	for _, space := range []uint32{1, 2} {
		f := newRaw(binary.LittleEndian, "II*\x00")
		off := f.add(photo)
		data := f.done(f.folder(0, long(0x201, off), long(0x202, uint32(len(photo))), short(0xa001, space)))
		img, err := renderRaw(bytes.NewReader(data), int64(len(data)), 200, 0)
		if err != nil {
			t.Fatal(err)
		}
		// 144 200 90 in Adobe RGB is out of the range of sRGB for red
		got, plain := img.RGBAAt(50, 50), color.RGBA{144, 200, 90, 255}
		if closeTo(got, plain, 4) != (space == 1) {
			t.Errorf("color space %d: %v", space, got)
		}
		if space == 2 && (got.R >= 144 || got.B >= 90) {
			t.Errorf("Adobe RGB must become more saturated: %v", got)
		}
	}
	white := &image.RGBA{Pix: []byte{255, 255, 255, 255, 128, 128, 128, 255}, Stride: 8, Rect: image.Rect(0, 0, 2, 1)}
	adobeRGB().apply(white)
	if white.Pix[0] != 255 || white.Pix[1] != 255 || white.Pix[2] != 255 || !closeTo(white.RGBAAt(1, 0), color.RGBA{128, 128, 128, 255}, 2) {
		t.Errorf("white and gray must stay: %v", white.Pix)
	}
}

// Files that are made to keep the server busy.
func TestRawLimits(t *testing.T) {
	check := func(name string, data []byte) {
		t.Helper()
		d := &rawReader{r: bytes.NewReader(data), size: int64(len(data)), seen: map[int64]bool{}}
		start := time.Now()
		if len(data) > 8 && string(data[4:8]) == "ftyp" {
			d.boxes(0, d.size, 0)
		} else {
			d.tiff(0, rawMain)
		}
		if d.reads > maxRawReads+1 || len(d.seen) > maxRawFolders || time.Since(start) > 2*time.Second {
			t.Errorf("%s: %d reads, %d folders, %v", name, d.reads, len(d.seen), time.Since(start))
		}
	}
	f := newRaw(binary.LittleEndian, "II*\x00") // a folder that names itself
	at := uint32(len(f.data))
	f.folder(0, pointer(0x8769, at), pointer(0x14a, at))
	check("loop", f.done(at))

	f = newRaw(binary.LittleEndian, "II*\x00") // many folders in many folders
	next := []uint32{}
	for range 2000 {
		next = append(next, f.folder(0, long(0x14a, next[max(0, len(next)-32):]...)))
	}
	check("tree", f.done(next[len(next)-1]))

	check("boxes", append(cr3Box("ftyp", []byte("crx ")), bytes.Repeat(cr3Box("free"), 100000)...))
	deep := cr3Box("free")
	for range 1000 {
		deep = cr3Box("moov", deep)
	}
	check("depth", append(cr3Box("ftyp", []byte("crx ")), deep...))
}

func FuzzReadRaw(f *testing.F) {
	small := []byte{0xFF, 0xD8, 0xFF, 0xD9}
	b := newRaw(binary.LittleEndian, "II*\x00")
	off := b.add(small)
	notes := b.add([]byte("Nikon\x00\x02\x10\x00\x00II*\x00\x08\x00\x00\x00\x01\x00\x11\x00\x04\x00\x01\x00\x00\x00\x08\x00\x00\x00"))
	exif := b.folder(0, note(0x927c, notes, 40))
	f.Add(b.done(b.folder(0, long(0x201, off), long(0x202, 4), pointer(0x8769, exif))))
	f.Add(cr3(small, small, 6))
	f.Add(append([]byte("FUJIFILMCCD-RAW "), make([]byte, 100)...))
	f.Fuzz(func(t *testing.T, data []byte) {
		info := readRawBytes(data)
		if info.orientation < 1 || info.orientation > 8 {
			t.Errorf("orientation %d", info.orientation)
		}
		for _, p := range info.previews {
			if p.off <= 0 || p.size <= 0 || p.off+p.size > int64(len(data)) {
				t.Errorf("preview outside of the file: %v", p)
			}
		}
	})
}
