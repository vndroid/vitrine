package pkginfo

import (
	"compress/gzip"
	"io"
	"strings"
)

// readAPK reads the file ".PKGINFO" of an Alpine package: gzip streams with
// the signature, the metadata and the files, which together form one tar.
func readAPK(r io.Reader) (*Info, error) {
	z, err := gzip.NewReader(r)
	if err != nil {
		return nil, err
	}
	b, err := tarFile(z, ".PKGINFO")
	if err != nil {
		return nil, err
	}
	// "key = value" lines, a key can be there more than once
	fields := map[string][]string{}
	for l := range strings.Lines(string(b)) {
		if k, v, ok := strings.Cut(l, "="); ok && l[0] != '#' {
			k = strings.TrimSpace(k)
			fields[k] = append(fields[k], strings.TrimSpace(v))
		}
	}
	get := func(key string) string {
		if v := fields[key]; len(v) > 0 {
			return line(v[0])
		}
		return ""
	}

	info := &Info{
		Format:      "apk",
		Name:        get("pkgname"),
		Version:     get("pkgver"),
		Arch:        get("arch"),
		Summary:     get("pkgdesc"),
		License:     get("license"),
		URL:         get("url"),
		Maintainer:  get("maintainer"),
		Source:      get("origin"),
		Compression: "gzip",
		Size:        number(get("size")),
		Built:       number(get("builddate")),
	}
	if info.Maintainer == "" {
		info.Maintainer = get("packager")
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
	info.relate("Provides", fields["provides"])
	info.relate("Conflicts", conflicts)
	info.relate("Replaces", fields["replaces"])
	info.relate("InstallIf", fields["install_if"])
	return info, nil
}
