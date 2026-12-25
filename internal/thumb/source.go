package thumb

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
)

// SameSource reports whether a file is still the same version of itself.
func SameSource(a, b os.FileInfo) bool {
	return os.SameFile(a, b) && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime()) && sameChangeTime(a, b)
}

// sourceID is the cache key of a source version. It includes the resolved
// path and the file identity as well as the size and time, so replacing a
// file invalidates its previous thumbnail. The device number is left out:
// it can change on a reboot or remount (NFS, FUSE, ...), which would throw
// the whole cache away. The versioned prefix prevents reuse of thumbnails
// generated before source validation, for images also of the ones generated
// before their colors were converted (v4: also CMYK and HDR).
func sourceID(category, path string, info os.FileInfo) string {
	version := "checked-source-v2"
	if category == "img" {
		version = "checked-source-v4"
	}
	h := sha256.New224()
	fmt.Fprintf(h, "%s\x00%s\x00%d\x00%d\x00%s", version, path, info.Size(), info.ModTime().UnixNano(), fileIdentity(info))
	return hex.EncodeToString(h.Sum(nil))
}
