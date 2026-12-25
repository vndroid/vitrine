package thumb

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
)

// srgbProfile is a small ICC profile of sRGB. ImageMagick converts to it from
// the profile of an image, which also works for the tables of CMYK images.
func srgbProfile() []byte {
	numbers := func(kind string, vals ...float64) []byte {
		out := append([]byte(kind), 0, 0, 0, 0)
		for _, v := range vals {
			out = binary.BigEndian.AppendUint32(out, uint32(int32(math.Round(v*65536))))
		}
		return out
	}
	text := func(s string) []byte {
		out := []byte("mluc\x00\x00\x00\x00\x00\x00\x00\x01\x00\x00\x00\x0cenUS")
		out = binary.BigEndian.AppendUint32(out, uint32(2*len(s)))
		out = binary.BigEndian.AppendUint32(out, 28)
		for _, c := range s {
			out = binary.BigEndian.AppendUint16(out, uint16(c))
		}
		return append(out, make([]byte, -len(out)&3)...)
	}
	curve := append([]byte("para\x00\x00\x00\x00\x00\x03\x00\x00"), numbers("", 2.4, 1/1.055, 0.055/1.055, 1/12.92, 0.04045)[4:]...)
	tags := []struct {
		name string
		data []byte
	}{
		{"desc", text("sRGB")},
		{"cprt", text("No copyright")},
		{"wtpt", numbers("XYZ ", whiteD50[:]...)},
		{"rXYZ", numbers("XYZ ", 0.43607, 0.22249, 0.01392)},
		{"gXYZ", numbers("XYZ ", 0.38515, 0.71687, 0.09708)},
		{"bXYZ", numbers("XYZ ", 0.14307, 0.06061, 0.71410)},
		{"rTRC", curve}, {"gTRC", curve}, {"bTRC", curve},
	}
	out := make([]byte, 128, 1024)
	out[8] = 4 // version
	copy(out[12:], "mntrRGB XYZ ")
	copy(out[24:], []byte{7, 234, 0, 1, 0, 1}) // a date
	copy(out[36:], "acsp")
	copy(out[68:], numbers("", whiteD50[:]...)[4:])
	out = binary.BigEndian.AppendUint32(out, uint32(len(tags)))
	offset := len(out) + 12*len(tags)
	for _, tag := range tags {
		out = append(out, tag.name...)
		out = binary.BigEndian.AppendUint32(out, uint32(offset))
		out = binary.BigEndian.AppendUint32(out, uint32(len(tag.data)))
		offset += len(tag.data)
	}
	for _, tag := range tags {
		out = append(out, tag.data...)
	}
	binary.BigEndian.PutUint32(out, uint32(len(out)))
	return out
}

// srgbFile returns the path of the profile in the cache folder, "" if it
// can't be written.
func (s *Service) srgbFile() string {
	path := filepath.Join(s.dir, "srgb.icc")
	profile := srgbProfile()
	if fileSize(path) == int64(len(profile)) {
		return path
	}
	err := writeAtomic(path, func(f *os.File) error {
		_, err := f.Write(profile)
		return err
	})
	if err != nil {
		return ""
	}
	return path
}
