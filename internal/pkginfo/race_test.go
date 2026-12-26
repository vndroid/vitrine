//go:build race

package pkginfo

// With the race detector, a sync.Pool drops a quarter of what is put back, at
// random. The standard library has one for the buffer that skips a file of a
// tar, so a package of many files allocates several times as much.
const allocFactor = 4
