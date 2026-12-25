// Package rootfs builds the minimal Alpine Linux root filesystem that every
// sandbox pivots into. It uses only Go's standard library: the Alpine
// minirootfs tarball and the packages needed for bash and python3 are
// downloaded, checksum-verified (minirootfs), resolved from APKINDEX and
// unpacked without requiring root or apk-tools on the host.
package rootfs

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"sort"
	"strings"
)

type apkPackage struct {
	Name     string
	Version  string
	Arch     string
	Depends  string
	Provides string
	Size     int64
}

func parseIndexFields(block string) map[string]string {
	fields := map[string]string{}
	for _, line := range strings.Split(block, "\n") {
		if len(line) < 2 || line[1] != ':' {
			continue
		}
		key := line[:1]
		val := strings.TrimSpace(line[2:])
		switch key {
		case "D", "p":
			// Some indexes repeat multi-valued fields.
			if fields[key] != "" {
				fields[key] += " " + val
			} else {
				fields[key] = val
			}
		case "P", "V", "A", "S":
			fields[key] = val
		}
	}
	return fields
}

func parsePackages(data []byte) []*apkPackage {
	var out []*apkPackage
	for _, block := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n\n") {
		f := parseIndexFields(block)
		if f["P"] == "" || f["V"] == "" {
			continue
		}
		p := &apkPackage{Name: f["P"], Version: f["V"], Arch: f["A"], Depends: f["D"], Provides: f["p"]}
		fmt.Sscanf(f["S"], "%d", &p.Size)
		out = append(out, p)
	}
	return out
}

// constraintName strips an APK version constraint: "libssl3>=3.3.0" -> "libssl3".
func constraintName(tok string) string {
	if i := strings.IndexAny(tok, "<>=~"); i >= 0 {
		tok = tok[:i]
	}
	return strings.TrimSpace(tok)
}

type indexSet struct {
	byName    map[string]*apkPackage
	providers map[string][]string
}

func newIndexSet(data []byte) (*indexSet, error) {
	pkgs := parsePackages(data)
	if len(pkgs) == 0 {
		return nil, fmt.Errorf("APKINDEX contains no packages")
	}
	set := &indexSet{byName: map[string]*apkPackage{}, providers: map[string][]string{}}
	for _, p := range pkgs {
		set.byName[p.Name] = p
		for _, tok := range strings.Fields(p.Provides) {
			key := constraintName(tok)
			if key == "" {
				continue
			}
			set.providers[key] = append(set.providers[key], p.Name)
		}
	}
	for k := range set.providers {
		sort.Strings(set.providers[k])
	}
	return set, nil
}

// resolve walks Depends transitively. "available" is seeded with everything
// already present in the Alpine minirootfs (names and provides), so we only
// download what is genuinely missing. Version floors are assumed satisfied
// for base packages; the pinned minirootfs ships current 3.25 packages.
func (s *indexSet) resolve(roots []string, available map[string]bool) ([]*apkPackage, error) {
	selected := map[string]*apkPackage{}
	queue := append([]string(nil), roots...)
	steps := 0
	for len(queue) > 0 {
		if steps++; steps > 5000 {
			return nil, fmt.Errorf("dependency resolution did not converge")
		}
		dep := queue[0]
		queue = queue[1:]
		for _, tok := range strings.Fields(dep) {
			if strings.HasPrefix(tok, "!") {
				continue
			}
			key := constraintName(tok)
			if key == "" || available[key] {
				continue
			}
			var p *apkPackage
			if cand, ok := s.byName[key]; ok {
				p = cand
			} else if names := s.providers[key]; len(names) > 0 {
				// Prefer an already-selected provider, else the first
				// deterministic non-documentation package.
				for _, n := range names {
					if _, ok := selected[n]; ok {
						p = selected[n]
						break
					}
				}
				if p == nil {
					for _, n := range names {
						if strings.HasSuffix(n, "-doc") || strings.HasSuffix(n, "-dev") {
							continue
						}
						p = s.byName[n]
						break
					}
				}
				if p == nil {
					p = s.byName[names[0]]
				}
			}
			if p == nil {
				return nil, fmt.Errorf("unresolved APK dependency %q", tok)
			}
			if _, ok := selected[p.Name]; ok {
				available[key] = true
				continue
			}
			selected[p.Name] = p
			available[p.Name] = true
			for _, prov := range strings.Fields(p.Provides) {
				if k := constraintName(prov); k != "" {
					available[k] = true
				}
			}
			queue = append(queue, p.Depends)
		}
	}
	out := make([]*apkPackage, 0, len(selected))
	for _, p := range selected {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// readGzipTarFile returns one named regular file from a .tar.gz stream.
func readGzipTarFile(data []byte, want string) ([]byte, error) {
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("gzip: %w", err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("tar: %w", err)
		}
		if h.Name == want || strings.TrimPrefix(h.Name, "./") == want {
			return io.ReadAll(io.LimitReader(tr, 64<<20))
		}
	}
	return nil, fmt.Errorf("%s not found in archive", want)
}
