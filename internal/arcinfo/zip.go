package arcinfo

import (
	"bytes"
	"hash/crc32"
	"io"
	"strings"
)

// readZip reads the central directory, a list of all files at the end of the
// file (APPNOTE.TXT of PKWARE, section 4.3). archive/zip of the standard
// library is no choice here: it loads a directory of any size.
func (l *List) readZip(r io.ReaderAt, size int64, limit int) error {
	// the record at the end is followed by a comment of up to 65,535 bytes
	tail := min(size, 22+65535)
	b, err := readAt(r, size-tail, int(tail))
	if err != nil {
		return ErrFormat
	}
	i := bytes.LastIndex(b, []byte("PK\x05\x06"))
	if i < 0 || len(b)-i < 22 {
		return ErrFormat
	}
	end := size - tail + int64(i) // of the directory
	b = b[i:]
	count, length := uint64(le.Uint16(b[10:])), uint64(le.Uint32(b[12:]))
	is64 := false
	if end >= 20+56 {
		// a zip64 file has a larger record in front of this one
		if loc, err := readAt(r, end-20, 20); err == nil && string(loc[:4]) == "PK\x06\x07" {
			at := le.Uint64(loc[8:])
			if at > uint64(end-20-56) {
				return ErrFormat
			}
			b, err := readAt(r, int64(at), 56)
			if err != nil || string(b[:4]) != "PK\x06\x06" {
				return ErrFormat
			}
			count, length, end, is64 = le.Uint64(b[32:]), le.Uint64(b[40:]), int64(at), true
		}
	}
	if length > uint64(end) || count > length/46 {
		return ErrFormat
	}
	l.Total = int(count)
	if l.Total > limit {
		return nil
	}
	if length > maxHeader {
		return errTooLarge
	}
	// not from the offset in the record: it is wrong if there is something in
	// front of the archive, like a program that unpacks it
	dir, err := readAt(r, end-int64(length), int(length))
	if err != nil {
		return ErrFormat
	}
	for range l.Total {
		if dir, err = l.addZip(dir); err != nil {
			return err
		}
	}
	if !is64 && bytes.HasPrefix(dir, []byte("PK\x01\x02")) {
		// old programs write only the lower 16 bits of the number
		l.Total, l.More, l.Entries = 65535, true, nil
	}
	return nil
}

// addZip adds the first file of the directory and returns the rest.
func (l *List) addZip(dir []byte) ([]byte, error) {
	if len(dir) < 46 || string(dir[:4]) != "PK\x01\x02" {
		return nil, ErrFormat
	}
	h, name := dir[:46], dir[46:]
	n, x, c := int(le.Uint16(h[28:])), int(le.Uint16(h[30:])), int(le.Uint16(h[32:]))
	if len(name) < n+x+c {
		return nil, ErrFormat
	}
	extra, rest := name[n:n+x], name[n+x+c:]
	name = name[:n]

	e := Entry{
		Name:  string(name),
		Size:  int64(le.Uint32(h[24:])),
		Time:  dosTime(uint32(le.Uint16(h[14:]))<<16 | uint32(le.Uint16(h[12:]))),
		Local: true,
		Enc:   h[8]&1 != 0,
	}
	for len(extra) >= 4 {
		id, n := le.Uint16(extra), int(le.Uint16(extra[2:]))
		if extra = extra[4:]; n > len(extra) {
			break
		}
		v := extra[:n]
		extra = extra[n:]
		switch {
		case id == 0x0001 && n >= 8 && le.Uint32(h[24:]) == 0xffffffff: // zip64
			e.Size = int64(le.Uint64(v) &^ (1 << 63))
		case id == 0x5455 && n >= 5 && v[0]&1 != 0: // time in UTC
			e.Time, e.Local = int64(int32(le.Uint32(v[1:]))), false
		case id == 0x7075 && n > 5 && v[0] == 1 && le.Uint32(v[1:]) == crc32.ChecksumIEEE(name): // name in UTF-8
			e.Name = string(v[5:])
		}
	}
	if h[5] == 0 && !strings.Contains(e.Name, "/") {
		e.Name = strings.ReplaceAll(e.Name, `\`, "/") // some programs for Windows
	}
	e.Dir = strings.HasSuffix(e.Name, "/")
	l.add(e)
	return rest, nil
}
