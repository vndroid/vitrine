package pkginfo

import (
	"io"
	"strings"

	"github.com/klauspost/compress/gzip"
)

// maxSummary is the length in bytes up to which "pkgdesc" is the summary of a
// package. OpenWrt puts the whole description there, which can be a long text.
const maxSummary = 300

// readAPK reads the file ".PKGINFO" of a package of apk-tools 2: gzip streams
// with the signature, the metadata and the files, which together form one tar.
func readAPK(r io.Reader) (*Info, error) {
	z, err := gzip.NewReader(r)
	if err != nil {
		return nil, err
	}
	b, err := tarFile(z, ".PKGINFO")
	if err != nil {
		return nil, err
	}
	fields := parsePKGINFO(b)
	if len(fields["pkgbase"]) > 0 { // pacman can use gzip too
		return pacmanMeta("gzip", fields), nil
	}
	return apkMeta("apk", "gzip", fields), nil
}

// parsePKGINFO parses "key = value" lines, a key can be there more than once.
func parsePKGINFO(b []byte) map[string][]string {
	fields := map[string][]string{}
	for l := range strings.Lines(string(b)) {
		if k, v, ok := strings.Cut(l, "="); ok && l[0] != '#' {
			k = strings.TrimSpace(k)
			fields[k] = append(fields[k], strings.TrimSpace(v))
		}
	}
	return fields
}

// apkMeta returns the metadata in the fields of ".PKGINFO". Packages of
// apk-tools 3 have the same fields, see readAPK3, those of pacman nearly.
func apkMeta(format, compression string, fields map[string][]string) *Info {
	get := func(key string) string {
		if v := fields[key]; len(v) > 0 {
			return v[0]
		}
		return ""
	}

	info := &Info{
		Format:      format,
		Name:        line(get("pkgname")),
		Version:     line(get("pkgver")),
		Arch:        line(get("arch")),
		License:     line(get("license")),
		URL:         line(get("url")),
		Maintainer:  line(get("maintainer")),
		Source:      line(get("origin")),
		Compression: compression,
		Size:        number(get("size")),
		Built:       number(get("builddate")),
	}
	if info.Maintainer == "" {
		info.Maintainer = line(get("packager"))
	}
	if desc := get("pkgdesc"); len(desc) > maxSummary {
		info.Description = text(desc)
	} else {
		info.Summary = line(desc)
	}
	var depends, conflicts []string
	for _, d := range fields["depend"] {
		if c, ok := strings.CutPrefix(d, "!"); ok {
			conflicts = append(conflicts, c)
		} else {
			depends = append(depends, d)
		}
	}
	info.relate("Depends", depends)
	info.relate("Recommends", fields["recommends"])
	info.relate("Suggests", fields["optdepend"])
	info.relate("Provides", fields["provides"])
	info.relate("Conflicts", conflicts)
	info.relate("Replaces", fields["replaces"])
	info.relate("InstallIf", fields["install_if"])
	return info
}
