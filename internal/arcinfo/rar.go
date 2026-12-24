package arcinfo

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"time"
	"unicode/utf16"
)

// A rar file has no list: every file has a header in front of its content, so
// the reader goes from one to the next. The format is described in the
// technote of RAR 5 at rarlab.com and, for older versions, in technote.txt of
// the former releases.

// kinds of blocks, the same for both versions
type rarKind int

const (
	rarOther rarKind = iota
	rarMain
	rarFile
	rarEnd
)

// rarBlock is a header and what follows it.
type rarBlock struct {
	kind   rarKind
	volume bool  // of rarMain
	file   Entry // of rarFile
	next   int64 // offset of the next block
}

type rar struct {
	r    io.ReaderAt
	size int64
	// the last read: small files share one
	off int64
	buf []byte
}

// readRar goes through the blocks, next reads the one at an offset.
func (l *List) readRar(r io.ReaderAt, size int64, limit int, off int64, next func(*rar, int64) (rarBlock, error)) error {
	a, start := &rar{r: r, size: size}, time.Now()
	// other blocks (comments, checksums) are few, a file with a lot of them
	// was made to keep the server busy
	for range 4*limit + 1000 {
		if off == size {
			return nil // volumes of old versions have no block at the end
		}
		b, err := next(a, off)
		if errors.Is(err, ErrEncrypted) {
			return err
		}
		if err != nil || b.next <= off || time.Since(start) > maxRarTime {
			// damaged, cut off or too slow: show what came before
			if l.More = true; l.Total == 0 {
				return ErrFormat
			}
			return nil
		}
		switch b.kind {
		case rarMain:
			l.Volume = b.volume
		case rarEnd:
			return nil
		case rarFile:
			if l.Total == limit {
				l.More, l.Entries = true, nil
				return nil
			}
			l.Total++
			l.add(b.file)
		}
		off = b.next
	}
	return errTooLarge
}

// at returns n bytes at an offset, or nil if the file ends before.
func (a *rar) at(off int64, n int) []byte {
	if n < 0 || off < 0 || off > a.size-int64(n) {
		return nil
	}
	if off < a.off || off+int64(n) > a.off+int64(len(a.buf)) {
		b, err := readAt(a.r, off, int(min(int64(max(n, 4096)), a.size-off)))
		if err != nil {
			return nil
		}
		a.off, a.buf = off, b
	}
	return a.buf[off-a.off:][:n]
}

// fields reads the values of a header, after the end they are 0 and bad is set.
type fields struct {
	b   []byte
	bad bool
}

func (f *fields) bytes(n uint64) []byte {
	if n > uint64(len(f.b)) {
		f.b, f.bad = nil, true
		return nil
	}
	b := f.b[:n]
	f.b = f.b[n:]
	return b
}

// vint reads a number of RAR 5: 7 bits per byte, the lowest first.
func (f *fields) vint() uint64 {
	var v uint64
	for i := range min(len(f.b), 10) {
		v |= uint64(f.b[i]&0x7f) << (7 * i)
		if f.b[i] < 0x80 {
			f.b = f.b[i+1:]
			return v
		}
	}
	f.b, f.bad = nil, true
	return 0
}

func (f *fields) uint32() uint32 {
	if b := f.bytes(4); b != nil {
		return le.Uint32(b)
	}
	return 0
}

func (a *rar) next5(off int64) (rarBlock, error) {
	var b rarBlock
	// checksum (4 bytes) and length of the header, which has up to 3 bytes
	start := a.at(off, int(min(7, a.size-off)))
	if len(start) < 5 {
		return b, ErrFormat
	}
	f := &fields{b: start[4:]}
	n := f.vint()
	at := off + int64(len(start)-len(f.b))
	if f.bad || n > maxRarHeader {
		return b, ErrFormat
	}
	h := a.at(at, int(n))
	if h == nil {
		return b, ErrFormat
	}

	f = &fields{b: h}
	kind, flags := f.vint(), f.vint()
	var extra, data uint64
	if flags&1 != 0 {
		extra = f.vint()
	}
	if flags&2 != 0 {
		data = f.vint()
	}
	if f.bad || extra > uint64(len(f.b)) || data > uint64(a.size) {
		return b, ErrFormat
	}
	b.next = at + int64(n) + int64(data)
	switch kind {
	case 1:
		b.kind, b.volume = rarMain, f.vint()&1 != 0
	case 2:
		split := uint64(len(f.b)) - extra
		b.kind = rarFile
		b.file = file5(&fields{b: f.b[:split]}, &fields{b: f.b[split:]})
		if b.file.Name == "" {
			return b, ErrFormat
		}
	case 4:
		return b, ErrEncrypted
	case 5:
		b.kind = rarEnd
	}
	return b, nil
}

func file5(f, extra *fields) Entry {
	flags := f.vint()
	e := Entry{Dir: flags&1 != 0, Size: int64(f.vint() &^ (1 << 63))}
	if flags&8 != 0 {
		e.Size = -1
	}
	f.vint() // attributes
	if flags&2 != 0 {
		e.Time = int64(f.uint32())
	}
	if flags&4 != 0 {
		f.uint32() // checksum
	}
	f.vint() // compression
	f.vint() // system
	e.Name = string(f.bytes(f.vint()))

	for len(extra.b) > 0 {
		x := &fields{b: extra.bytes(extra.vint())}
		switch x.vint() {
		case 1:
			e.Enc = true
		case 3: // times: flag 1 for those of Unix, 2 for the last change, which comes first
			switch flags := x.vint(); {
			case flags&2 == 0:
			case flags&1 != 0:
				e.Time = int64(x.uint32())
			default:
				low := uint64(x.uint32())
				e.Time = fileTime(uint64(x.uint32())<<32 | low)
			}
		}
	}
	return e
}

func (a *rar) next4(off int64) (rarBlock, error) {
	var b rarBlock
	// checksum (2 bytes), kind, flags and length of the header
	h := a.at(off, 7)
	if h == nil {
		return b, ErrFormat
	}
	kind, flags, n := h[2], le.Uint16(h[3:]), int(le.Uint16(h[5:]))
	if h = a.at(off, n); n < 7 || h == nil {
		return b, ErrFormat
	}
	var data uint64
	if flags&0x8000 != 0 && n >= 11 {
		data = uint64(le.Uint32(h[7:]))
	}
	switch kind {
	case 0x73:
		b.kind, b.volume = rarMain, flags&1 != 0
		if flags&0x80 != 0 {
			return b, ErrEncrypted
		}
	case 0x74:
		if n < 32 {
			return b, ErrFormat
		}
		b.kind = rarFile
		b.file = Entry{
			Size:  int64(le.Uint32(h[11:])),
			Time:  dosTime(le.Uint32(h[20:])),
			Local: true,
			Dir:   flags&0xe0 == 0xe0,
			Enc:   flags&4 != 0,
		}
		name := h[32:]
		if flags&0x100 != 0 { // the upper halves of the sizes
			if len(name) < 8 {
				return b, ErrFormat
			}
			data |= uint64(le.Uint32(name)) << 32
			b.file.Size |= int64(le.Uint32(name[4:])&0x7fffffff) << 32
			name = name[8:]
		}
		length := int(le.Uint16(h[26:]))
		if length > len(name) {
			return b, ErrFormat
		}
		b.file.Name = strings.ReplaceAll(name4(name[:length], flags&0x200 != 0), `\`, "/")
	case 0x7b:
		b.kind = rarEnd
	}
	if data > uint64(a.size) {
		return b, ErrFormat
	}
	b.next = off + int64(n) + int64(data)
	return b, nil
}

// name4 decodes a name of RAR 4. A name with other letters than those of the
// system comes twice: in the encoding of the system and, after a zero byte, as
// packed UTF-16 that refers to the first one.
func name4(b []byte, wide bool) string {
	plain, packed, ok := bytes.Cut(b, []byte{0})
	if !wide || !ok || len(packed) == 0 {
		return string(plain)
	}
	f := &fields{b: packed}
	get := func() uint16 {
		if b := f.bytes(1); b != nil {
			return uint16(b[0])
		}
		return 0
	}
	high := get() << 8 // the upper byte most characters have
	var out []uint16
	for len(f.b) > 0 {
		flags := get()
		for range 4 {
			if len(f.b) == 0 {
				break
			}
			switch flags >> 6 & 3 {
			case 0:
				out = append(out, get())
			case 1:
				out = append(out, get()|high)
			case 2:
				c := get()
				out = append(out, get()<<8|c)
			case 3: // a part of the plain name
				n := get()
				var add uint16
				if n&0x80 != 0 {
					add = get()
				}
				for i := n&0x7f + 2; i > 0 && len(out) < len(plain); i-- {
					c := uint16(plain[len(out)])
					if n&0x80 != 0 {
						c = (c+add)&0xff | high
					}
					out = append(out, c)
				}
			}
			flags <<= 2
		}
	}
	return string(utf16.Decode(out))
}
