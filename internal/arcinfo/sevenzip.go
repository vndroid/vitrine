package arcinfo

import (
	"bytes"
	"hash/crc32"
	"io"
	"math/bits"
	"unicode/utf16"

	"github.com/ulikunitz/xz/lzma"
)

// A 7z file has one header with the data of all files at its end, mostly
// packed with LZMA (7zFormat.txt of the LZMA SDK). These are the properties
// in it.
const (
	k7End             = 0x00
	k7Header          = 0x01
	k7Archive         = 0x02
	k7MoreStreams     = 0x03
	k7MainStreams     = 0x04
	k7Files           = 0x05
	k7PackInfo        = 0x06
	k7UnpackInfo      = 0x07
	k7SubStreams      = 0x08
	k7Size            = 0x09
	k7Digest          = 0x0a
	k7Folder          = 0x0b
	k7UnpackSize      = 0x0c
	k7NumUnpackStream = 0x0d
	k7EmptyStream     = 0x0e
	k7EmptyFile       = 0x0f
	k7Names           = 0x11
	k7ModTime         = 0x14
	k7EncodedHeader   = 0x17
)

// methods to pack
const (
	method7Copy  = "\x00"
	method7LZMA2 = "\x21"
	method7LZMA  = "\x03\x01\x01"
	method7AES   = "\x06\xf1\x07\x01"
)

// reader7 reads the values of a header. After an error they are all 0 and
// there is nothing left.
type reader7 struct {
	b   []byte
	err error
}

func (d *reader7) fail(err error) {
	if d.err == nil {
		d.b, d.err = nil, err
	}
}

func (d *reader7) bytes(n uint64) []byte {
	if n > uint64(len(d.b)) {
		d.fail(ErrFormat)
		return nil
	}
	b := d.b[:n]
	d.b = d.b[n:]
	return b
}

func (d *reader7) byte() byte {
	if b := d.bytes(1); b != nil {
		return b[0]
	}
	return 0
}

func (d *reader7) expect(id byte) {
	if d.byte() != id {
		d.fail(ErrFormat)
	}
}

// num reads a number of up to 8 bytes: the leading ones of the first byte
// tell how many follow, its other bits are the highest of the number.
func (d *reader7) num() uint64 {
	first := d.byte()
	n := bits.LeadingZeros8(^first)
	var v uint64
	for i, c := range d.bytes(uint64(n)) {
		v |= uint64(c) << (8 * i)
	}
	if n < 7 {
		v |= uint64(first&(0x7f>>n)) << (8 * n)
	}
	return v
}

// once refuses a part that was there before. Some take much longer to handle
// than the few bytes they have, so a file could keep the server busy.
func (d *reader7) once(seen *uint32, id byte) {
	if *seen&(1<<id) != 0 {
		d.fail(ErrFormat)
	}
	*seen |= 1 << id
}

// count reads the number of things that follow, each has at least a byte.
func (d *reader7) count() int {
	n := d.num()
	switch {
	case n > uint64(len(d.b)):
		d.fail(ErrFormat)
		return 0
	case n > maxItems:
		d.fail(errTooLarge)
		return 0
	}
	return int(n)
}

// bools reads n bits. With all a byte in front of them says that all are set
// and none follow. n has to be checked before.
func (d *reader7) bools(n int, all bool) []bool {
	v := make([]bool, n)
	if all && d.byte() != 0 {
		for i := range v {
			v[i] = true
		}
		return v
	}
	if b := d.bytes(uint64(n+7) / 8); b != nil {
		for i := range v {
			v[i] = b[i/8]&(0x80>>(i%8)) != 0
		}
	}
	return v
}

// digests skips the checksums of n things and tells which have one.
func (d *reader7) digests(n int) []bool {
	v := d.bools(n, true)
	for _, ok := range v {
		if ok {
			d.bytes(4)
		}
	}
	return v
}

// folder7 is a group of files that are packed together.
type folder7 struct {
	size uint64 // of its files, unpacked
	outs uint8  // streams that come out of its coders
	main uint8  // the one with the files
	crc  bool
}

type streams7 struct {
	packs     int
	packPos   uint64
	packSize  uint64 // of the first one
	folders   []folder7
	coders    int    // in all folders
	method    string // of the last coder
	props     []byte
	encrypted bool
	sizes     []uint64 // of all files that have content
}

func (d *reader7) streams() *streams7 {
	s := &streams7{}
	var seen uint32
	for d.err == nil {
		id := d.byte()
		d.once(&seen, id&31)
		switch id {
		case k7End:
			if seen&(1<<k7SubStreams) == 0 { // one file in each folder
				for _, f := range s.folders {
					s.sizes = append(s.sizes, f.size)
				}
			}
			return s
		case k7PackInfo:
			d.packInfo(s)
		case k7UnpackInfo:
			d.unpackInfo(s)
		case k7SubStreams:
			d.subStreams(s)
		default:
			d.fail(ErrFormat)
		}
	}
	return s
}

func (d *reader7) packInfo(s *streams7) {
	s.packPos = d.num()
	s.packs = d.count()
	for d.err == nil {
		switch d.byte() {
		case k7End:
			return
		case k7Size:
			for i := 0; i < s.packs && d.err == nil; i++ {
				if n := d.num(); i == 0 {
					s.packSize = n
				}
			}
		case k7Digest:
			d.digests(s.packs)
		default:
			d.fail(ErrFormat)
		}
	}
}

func (d *reader7) unpackInfo(s *streams7) {
	d.expect(k7Folder)
	n := d.count()
	d.expect(0) // the folders are here and not in a stream of their own
	s.folders = make([]folder7, n)
	for i := 0; i < n && d.err == nil; i++ {
		d.folder(s, &s.folders[i])
	}
	d.expect(k7UnpackSize)
	for i := 0; i < n && d.err == nil; i++ {
		f := &s.folders[i]
		for j := range f.outs {
			if size := d.num(); j == f.main {
				f.size = size
			}
		}
	}
	id := d.byte()
	if id == k7Digest {
		for i, ok := range d.digests(n) {
			s.folders[i].crc = ok
		}
		id = d.byte()
	}
	if id != k7End {
		d.fail(ErrFormat)
	}
}

// folder reads the coders of a folder and how they are connected.
func (d *reader7) folder(s *streams7, f *folder7) {
	const most = 32
	n := d.num()
	if n == 0 || n > most {
		d.fail(ErrFormat)
		return
	}
	s.coders += int(n)
	var ins, outs uint64
	for range n {
		flags := d.byte()
		s.method = string(d.bytes(uint64(flags & 15)))
		s.encrypted = s.encrypted || s.method == method7AES
		in, out := uint64(1), uint64(1)
		if flags&0x10 != 0 {
			in, out = d.num(), d.num()
		}
		s.props = nil
		if flags&0x20 != 0 {
			s.props = d.bytes(d.num())
		}
		if in > most || out > most {
			d.fail(ErrFormat)
			return
		}
		ins += in
		outs += out
	}
	if outs == 0 || outs > most || ins < outs-1 {
		d.fail(ErrFormat)
		return
	}
	var bound uint64 // streams that go into another coder
	for range outs - 1 {
		d.num()
		bound |= 1 << (d.num() & 63)
	}
	if packed := ins - (outs - 1); packed > 1 {
		for range packed {
			d.num()
		}
	}
	f.outs, f.main = uint8(outs), uint8(bits.TrailingZeros64(^bound))
	if f.main >= f.outs {
		d.fail(ErrFormat)
	}
}

// subStreams reads how the folders are divided into files.
func (d *reader7) subStreams(s *streams7) {
	files := make([]uint32, len(s.folders))
	for i := range files {
		files[i] = 1
	}
	id := d.byte()
	if id == k7NumUnpackStream {
		var sum uint64
		for i := range files {
			n := d.num()
			if sum += n; n > maxItems || sum > maxItems {
				d.fail(errTooLarge)
				return
			}
			files[i] = uint32(n)
		}
		id = d.byte()
	}
	noSum := 0 // files whose checksum is not that of the folder
	for i, f := range s.folders {
		n := files[i]
		if n == 0 {
			continue
		}
		if n != 1 || !f.crc {
			noSum += int(n)
		}
		rest := f.size
		for range n - 1 {
			var size uint64
			if id == k7Size {
				size = d.num()
			}
			s.sizes = append(s.sizes, size)
			rest -= size
		}
		s.sizes = append(s.sizes, rest) // the last one has no number
	}
	if id == k7Size {
		id = d.byte()
	}
	for id != k7End && d.err == nil {
		if id == k7Digest {
			d.digests(noSum)
		} else {
			d.bytes(d.num())
		}
		id = d.byte()
	}
}

// unpack7 returns a header that is packed.
func unpack7(r io.ReaderAt, size int64, s *streams7) ([]byte, error) {
	switch {
	case s.encrypted:
		return nil, ErrEncrypted
	case len(s.folders) != 1 || s.coders != 1 || s.folders[0].outs != 1 || s.packs != 1:
		return nil, ErrFormat
	case s.packPos > uint64(size-32) || s.packSize > uint64(size-32)-s.packPos:
		return nil, ErrFormat
	case s.folders[0].size > maxPlain || s.packSize > maxHeader:
		return nil, errTooLarge
	}
	packed, err := readAt(r, 32+int64(s.packPos), int(s.packSize))
	if err != nil {
		return nil, ErrFormat
	}
	n := int(s.folders[0].size)
	dict := max(n, lzma.MinDictCap) // not the one of the file, which can be 4 GiB
	var z io.Reader
	switch s.method {
	case method7Copy:
		z = bytes.NewReader(packed)
	case method7LZMA2:
		z, err = lzma.Reader2Config{DictCap: dict}.NewReader2(bytes.NewReader(packed))
	case method7LZMA:
		if len(s.props) != 5 {
			return nil, ErrFormat
		}
		// the package reads .lzma files, which have a header in front
		var h [13]byte
		h[0] = s.props[0]
		le.PutUint32(h[1:], uint32(dict))
		le.PutUint64(h[5:], uint64(n))
		z, err = lzma.ReaderConfig{DictCap: dict}.NewReader(io.MultiReader(bytes.NewReader(h[:]), bytes.NewReader(packed)))
	default:
		return nil, ErrFormat
	}
	if err != nil {
		return nil, ErrFormat
	}
	plain := make([]byte, n)
	if _, err := io.ReadFull(z, plain); err != nil {
		return nil, ErrFormat
	}
	return plain, nil
}

// read7z reads the header, start has the first 32 bytes of the file.
func (l *List) read7z(r io.ReaderAt, size int64, limit int, start []byte) error {
	off, n := le.Uint64(start[12:]), le.Uint64(start[20:])
	switch {
	case crc32.ChecksumIEEE(start[12:]) != le.Uint32(start[8:]):
		return ErrFormat // was not finished
	case n == 0:
		return nil
	case off > uint64(size-32) || n > uint64(size-32)-off:
		return ErrFormat // cut off
	case n > maxHeader:
		return errTooLarge
	}
	b, err := readAt(r, 32+int64(off), int(n))
	if err != nil || crc32.ChecksumIEEE(b) != le.Uint32(start[28:]) {
		return ErrFormat
	}
	d := &reader7{b: b}
	for range 4 { // a packed header can have another one in it
		switch d.byte() {
		case k7Header:
			return l.header7(d, limit)
		case k7EncodedHeader:
			s := d.streams()
			if d.err != nil {
				return d.err
			}
			if b, err = unpack7(r, size, s); err != nil {
				return err
			}
			d = &reader7{b: b}
		default:
			return ErrFormat
		}
	}
	return ErrFormat
}

func (l *List) header7(d *reader7, limit int) error {
	id := d.byte()
	if id == k7Archive {
		for d.byte() != k7End {
			d.bytes(d.num())
		}
		id = d.byte()
	}
	if id == k7MoreStreams {
		d.streams()
		id = d.byte()
	}
	s := &streams7{}
	if id == k7MainStreams {
		s = d.streams()
		id = d.byte()
	}
	if id == k7End && d.err == nil {
		return nil
	}
	if id != k7Files {
		d.fail(ErrFormat)
	}
	l.Total = d.count()
	if d.err != nil {
		return d.err
	}
	if l.Total <= limit {
		l.files7(d, s)
	}
	return d.err
}

func (l *List) files7(d *reader7, s *streams7) {
	files := make([]Entry, l.Total)
	noContent, isFile := make([]bool, l.Total), []bool(nil)
	var seen uint32
	for d.err == nil {
		id := d.byte()
		if id == k7End {
			break
		}
		p := &reader7{b: d.bytes(d.num())}
		switch id {
		case k7EmptyStream, k7EmptyFile, k7Names, k7ModTime:
			d.once(&seen, id)
		}
		switch id {
		case k7EmptyStream:
			noContent = p.bools(l.Total, false)
		case k7EmptyFile: // which of these are files, the others are folders
			n := 0
			for _, x := range noContent {
				if x {
					n++
				}
			}
			isFile = p.bools(n, false)
		case k7Names:
			p.expect(0)
			for i := range files {
				files[i].Name = p.name()
			}
		case k7ModTime:
			known := p.bools(l.Total, true)
			p.expect(0)
			for i, ok := range known {
				if !ok {
					continue
				}
				if b := p.bytes(8); b != nil {
					files[i].Time = fileTime(le.Uint64(b))
				}
			}
		}
		if p.err != nil {
			d.fail(p.err)
		}
	}
	if d.err != nil {
		return
	}
	content, empty := 0, 0
	for i, e := range files {
		if noContent[i] {
			e.Dir = empty >= len(isFile) || !isFile[empty]
			empty++
		} else {
			e.Enc = s.encrypted
			e.Size = -1
			if content < len(s.sizes) {
				e.Size = int64(s.sizes[content] &^ (1 << 63))
			}
			content++
		}
		l.add(e)
	}
}

// name reads UTF-16 up to a zero. Only its start is decoded if it is too long.
func (d *reader7) name() string {
	var u []uint16
	for {
		b := d.bytes(2)
		if b == nil || b[0]|b[1] == 0 {
			return string(utf16.Decode(u))
		}
		if len(u) <= maxName {
			u = append(u, le.Uint16(b))
		}
	}
}
