package pkginfo

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"io"

	"github.com/ulikunitz/xz"
)

// maxXZParts are the blocks and chunks for which the decoder makes a new
// state of about 40 KB. Packages have one block and a chunk for each 2 MiB.
const maxXZParts = 500

// newXZReader unpacks xz with one stream, as in packages. A file of blocks
// with one byte each would cost gigabytes of allocations, so these are
// counted first, without unpacking anything.
func newXZReader(r io.ReaderAt, size int64) (io.Reader, error) {
	if !hasFewXZParts(bufio.NewReaderSize(io.NewSectionReader(r, 0, size), 64<<10)) {
		return nil, ErrFormat
	}
	return xz.ReaderConfig{DictCap: maxDict, SingleStream: true}.NewReader(bufio.NewReader(io.NewSectionReader(r, 0, size)))
}

// hasFewXZParts walks through the blocks of the first stream. A file that
// ends too early is left to the decoder, it does not get further either.
func hasFewXZParts(r *bufio.Reader) bool {
	var head [12]byte
	if _, err := io.ReadFull(r, head[:]); err != nil || !bytes.HasPrefix(head[:], []byte("\xfd7zXZ\x00")) {
		return false
	}
	checkSize, ok := map[byte]int{0: 0, 1: 4, 4: 8, 10: 32}[head[7]]
	if !ok {
		return false
	}
	parts := 0
	for {
		size, err := r.ReadByte()
		if err != nil || size == 0 { // the index follows the last block
			return true
		}
		if parts++; parts > maxXZParts {
			return false
		}
		if _, err := r.Discard(4*(int(size)+1) - 1); err != nil {
			return true
		}
		length := 0 // of the chunks
		for {
			control, err := r.ReadByte()
			if err != nil {
				return true
			}
			length++
			if control == 0 {
				break
			}
			var sizes [4]byte
			n := 4
			if control < 0x80 {
				if control > 2 {
					return false
				}
				n = 2 // not packed
			}
			if _, err := io.ReadFull(r, sizes[:n]); err != nil {
				return true
			}
			packed := int(binary.BigEndian.Uint16(sizes[n-2:])) + 1
			if control >= 0xc0 { // new properties
				packed++
				if parts++; parts > maxXZParts {
					return false
				}
			}
			if _, err := r.Discard(packed); err != nil {
				return true
			}
			length += n + packed
		}
		if _, err := r.Discard(-length&3 + checkSize); err != nil {
			return true
		}
	}
}
