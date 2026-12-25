package rootfs

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"mayfly/internal/model"
)

const (
	DefaultMirror        = "https://dl-cdn.alpinelinux.org/alpine"
	DefaultAlpineVersion = "3.25.1"
	DefaultAlpineBranch  = "v3.25"
)

type archSpec struct {
	AlpineArch string
	MiniFile   string
	MiniSHA256 string
}

// Pinned Alpine 3.25.1 minirootfs artifacts (released 2026-12-15).
var supportedArches = map[string]archSpec{
	"amd64": {
		AlpineArch: "x86_64",
		MiniFile:   "alpine-minirootfs-3.25.1-x86_64.tar.gz",
		MiniSHA256: "b1382140c8e6c1b83d2aa7a1e2f1ea96d049110e9e75f79ea64af63ec0fa5a53",
	},
	"arm64": {
		AlpineArch: "aarch64",
		MiniFile:   "alpine-minirootfs-3.25.1-aarch64.tar.gz",
		MiniSHA256: "ec3045bc27d4fdb0a6f4405f7f8a71058477832225c03f853f062e949d442964",
	},
}

// Metadata is written to <rootfs>/.mayfly-rootfs.json.
type Metadata struct {
	MayflyVersion    string            `json:"mayfly_version"`
	AlpineVersion    string            `json:"alpine_version"`
	AlpineBranch     string            `json:"alpine_branch"`
	Arch             string            `json:"arch"`
	AlpineArch       string            `json:"alpine_arch"`
	Mirror           string            `json:"mirror"`
	MiniRootfsSHA256 string            `json:"minirootfs_sha256"`
	Packages         map[string]string `json:"packages"`
	CreatedAt        string            `json:"created_at"`
}

// CheckResult reports whether a directory is a usable sandbox rootfs.
type CheckResult struct {
	Ready    bool      `json:"ready"`
	Issues   []string  `json:"issues,omitempty"`
	Python   string    `json:"python,omitempty"`
	Bash     string    `json:"bash,omitempty"`
	Metadata *Metadata `json:"metadata,omitempty"`
}

// Options controls rootfs construction.
type Options struct {
	RootfsDir     string
	Mirror        string
	AlpineVersion string
	Arch          string
	Packages      []string
	Force         bool
	Progress      io.Writer
}

func defaultPackages() []string { return []string{"bash", "python3"} }

// Check verifies the layout the sandbox helper relies on.
func Check(dir string) CheckResult {
	res := CheckResult{}
	needDirs := []string{"proc", "dev", "dev/shm", "tmp", "work", "run", ".mayfly-putold"}
	fi, err := os.Stat(dir)
	if err != nil || !fi.IsDir() {
		res.Issues = append(res.Issues, "rootfs directory does not exist")
		return res
	}
	for _, d := range needDirs {
		fi, err := os.Stat(filepath.Join(dir, filepath.FromSlash(d)))
		if err != nil || !fi.IsDir() {
			res.Issues = append(res.Issues, "missing directory /"+d)
		}
	}
	checkBin := func(rel, label string, out *string) {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		fi, err := os.Stat(p)
		if err != nil {
			res.Issues = append(res.Issues, "missing "+rel)
			return
		}
		if fi.IsDir() || fi.Mode().Perm()&0111 == 0 {
			res.Issues = append(res.Issues, rel+" is not executable")
			return
		}
		*out = rel
	}
	checkBin("usr/bin/python3", "python", &res.Python)
	checkBin("bin/bash", "bash", &res.Bash)
	if m, err := LoadMetadata(dir); err == nil {
		res.Metadata = m
	}
	res.Ready = len(res.Issues) == 0
	return res
}

// LoadMetadata reads the rootfs marker written by Setup.
func LoadMetadata(dir string) (*Metadata, error) {
	b, err := os.ReadFile(filepath.Join(dir, ".mayfly-rootfs.json"))
	if err != nil {
		return nil, err
	}
	var m Metadata
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

func progressf(w io.Writer, format string, args ...any) {
	if w != nil {
		fmt.Fprintf(w, format+"\n", args...)
	}
}

func branchForVersion(version string) (string, error) {
	v := strings.TrimPrefix(version, "v")
	parts := strings.Split(v, ".")
	if len(parts) < 2 {
		return "", fmt.Errorf("invalid Alpine version %q", version)
	}
	minor := parts[1]
	if i := strings.IndexAny(minor, "-_"); i >= 0 {
		minor = minor[:i]
	}
	return "v" + parts[0] + "." + minor, nil
}

// Setup downloads and unpacks the pinned rootfs. It is idempotent: an already
// valid rootfs is returned untouched unless Force is set.
func Setup(ctx context.Context, opts Options) (*Metadata, error) {
	if opts.RootfsDir == "" {
		return nil, fmt.Errorf("rootfs directory is required")
	}
	target, err := filepath.Abs(opts.RootfsDir)
	if err != nil {
		return nil, err
	}
	if opts.Mirror == "" {
		opts.Mirror = DefaultMirror
	}
	opts.Mirror = strings.TrimRight(opts.Mirror, "/")
	if opts.AlpineVersion == "" {
		opts.AlpineVersion = DefaultAlpineVersion
	}
	if opts.Arch == "" {
		opts.Arch = runtime.GOARCH
	}
	if len(opts.Packages) == 0 {
		opts.Packages = defaultPackages()
	}

	existing := Check(target)
	if existing.Ready && !opts.Force {
		meta := existing.Metadata
		if meta == nil {
			meta = &Metadata{MayflyVersion: model.Version, AlpineVersion: opts.AlpineVersion, Arch: opts.Arch, Mirror: opts.Mirror}
		}
		progressf(opts.Progress, "rootfs already ready at %s (use --force to rebuild)", target)
		return meta, nil
	}
	if _, err := os.Lstat(target); err == nil && !existing.Ready && !opts.Force {
		return nil, fmt.Errorf("%s exists but is not a complete rootfs (%s); rerun with --force to rebuild", target, strings.Join(existing.Issues, "; "))
	}

	spec, ok := supportedArches[opts.Arch]
	if !ok {
		return nil, fmt.Errorf("unsupported architecture %q (supported: amd64, arm64)", opts.Arch)
	}
	if opts.AlpineVersion != DefaultAlpineVersion {
		return nil, fmt.Errorf("no pinned checksum for Alpine %s; this build supports %s", opts.AlpineVersion, DefaultAlpineVersion)
	}
	branch, err := branchForVersion(opts.AlpineVersion)
	if err != nil {
		return nil, err
	}

	parent := filepath.Dir(target)
	if err := os.MkdirAll(parent, 0755); err != nil {
		return nil, fmt.Errorf("create %s: %w", parent, err)
	}
	tmp, err := os.MkdirTemp(parent, ".mayfly-rootfs-*")
	if err != nil {
		return nil, err
	}
	committed := false
	defer func() {
		if !committed {
			_ = os.RemoveAll(tmp)
		}
	}()

	meta, err := build(ctx, tmp, &opts, spec, branch)
	if err != nil {
		return nil, err
	}

	// Swap into place. Keep the old directory until the new one is in place.
	backup := ""
	if _, err := os.Lstat(target); err == nil {
		backup = target + fmt.Sprintf(".old-%d", time.Now().UnixNano())
		if err := os.Rename(target, backup); err != nil {
			return nil, fmt.Errorf("move old rootfs aside: %w", err)
		}
	}
	if err := os.Rename(tmp, target); err != nil {
		if backup != "" {
			_ = os.Rename(backup, target)
		}
		return nil, fmt.Errorf("install rootfs: %w", err)
	}
	committed = true
	if backup != "" {
		_ = os.RemoveAll(backup)
	}
	progressf(opts.Progress, "rootfs ready at %s (%d packages, Alpine %s %s)", target, len(meta.Packages), meta.AlpineVersion, spec.AlpineArch)
	return meta, nil
}

func build(ctx context.Context, dir string, opts *Options, spec archSpec, branch string) (*Metadata, error) {
	client := &http.Client{Timeout: 5 * time.Minute}
	releaseBase := fmt.Sprintf("%s/%s/releases/%s", opts.Mirror, branch, spec.AlpineArch)
	mainBase := fmt.Sprintf("%s/%s/main/%s", opts.Mirror, branch, spec.AlpineArch)

	progressf(opts.Progress, "downloading Alpine %s minirootfs (%s)...", opts.AlpineVersion, spec.AlpineArch)
	baseURL := releaseBase + "/" + spec.MiniFile
	baseData, err := fetch(ctx, client, baseURL, 64<<20)
	if err != nil {
		return nil, fmt.Errorf("download minirootfs: %w", err)
	}
	sum := sha256.Sum256(baseData)
	gotSum := hex.EncodeToString(sum[:])
	if !strings.EqualFold(gotSum, spec.MiniSHA256) {
		return nil, fmt.Errorf("minirootfs checksum mismatch: got %s, want %s", gotSum, spec.MiniSHA256)
	}
	if err := os.Chmod(dir, 0755); err != nil {
		return nil, err
	}
	ex := newExtractor(dir)
	if err := ex.extractTarGz(baseData); err != nil {
		return nil, fmt.Errorf("extract minirootfs: %w", err)
	}

	progressf(opts.Progress, "resolving packages (bash, python3...) from APKINDEX...")
	idxData, err := fetch(ctx, client, mainBase+"/APKINDEX.tar.gz", 64<<20)
	if err != nil {
		return nil, fmt.Errorf("download APKINDEX: %w", err)
	}
	idxRaw, err := readGzipTarFile(idxData, "APKINDEX")
	if err != nil {
		return nil, fmt.Errorf("read APKINDEX: %w", err)
	}
	idx, err := newIndexSet(idxRaw)
	if err != nil {
		return nil, err
	}
	available, err := seedAvailable(dir)
	if err != nil {
		return nil, fmt.Errorf("read base installed db: %w", err)
	}
	selected, err := idx.resolve(opts.Packages, available)
	if err != nil {
		return nil, err
	}
	if len(selected) == 0 {
		return nil, fmt.Errorf("package resolution produced no packages")
	}

	progressf(opts.Progress, "downloading %d packages...", len(selected))
	pkgData := make([][]byte, len(selected))
	pkgErr := make([]error, len(selected))
	var wg sync.WaitGroup
	jobs := make(chan int)
	workers := 4
	if len(selected) < workers {
		workers = len(selected)
	}
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				p := selected[i]
				url := fmt.Sprintf("%s/%s-%s.apk", mainBase, p.Name, p.Version)
				data, err := fetch(ctx, client, url, 128<<20)
				if err == nil {
					// Guard against an unexpectedly huge package with a cheap sanity check.
					if len(data) == 0 {
						err = fmt.Errorf("empty package %s", p.Name)
					}
				}
				pkgData[i], pkgErr[i] = data, err
				if err == nil {
					progressf(opts.Progress, "  + %s %s (%.1f MB)", p.Name, p.Version, float64(len(data))/1e6)
				}
			}
		}()
	}
	for i := range selected {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	totalBytes := 0
	for i, p := range selected {
		if pkgErr[i] != nil {
			return nil, fmt.Errorf("download %s: %w", p.Name, pkgErr[i])
		}
		totalBytes += len(pkgData[i])
	}
	progressf(opts.Progress, "unpacking %d packages (%.1f MB compressed)...", len(selected), float64(totalBytes)/1e6)
	for i, p := range selected {
		if err := ex.extractTarGz(pkgData[i]); err != nil {
			return nil, fmt.Errorf("extract %s: %w", p.Name, err)
		}
	}

	if err := prepareDirs(dir); err != nil {
		return nil, err
	}
	chk := Check(dir)
	if !chk.Ready {
		return nil, fmt.Errorf("assembled rootfs failed validation: %s", strings.Join(chk.Issues, "; "))
	}

	meta := &Metadata{
		MayflyVersion:    model.Version,
		AlpineVersion:    opts.AlpineVersion,
		AlpineBranch:     branch,
		Arch:             opts.Arch,
		AlpineArch:       spec.AlpineArch,
		Mirror:           opts.Mirror,
		MiniRootfsSHA256: spec.MiniSHA256,
		Packages:         map[string]string{},
		CreatedAt:        time.Now().UTC().Format(time.RFC3339),
	}
	for _, p := range selected {
		meta.Packages[p.Name] = p.Version
	}
	metaBytes, _ := json.MarshalIndent(meta, "", "  ")
	metaBytes = append(metaBytes, '\n')
	if err := os.WriteFile(filepath.Join(dir, ".mayfly-rootfs.json"), metaBytes, 0644); err != nil {
		return nil, err
	}
	return meta, nil
}

// seedAvailable reads the minirootfs apk database and records the names and
// virtual provides already present, so the resolver only fetches additions.
func seedAvailable(dir string) (map[string]bool, error) {
	available := map[string]bool{}
	db, err := os.ReadFile(filepath.Join(dir, "lib", "apk", "db", "installed"))
	if err != nil {
		return nil, err
	}
	for _, block := range strings.Split(strings.ReplaceAll(string(db), "\r\n", "\n"), "\n\n") {
		f := parseIndexFields(block)
		if f["P"] == "" {
			continue
		}
		available[f["P"]] = true
		for _, tok := range strings.Fields(f["p"]) {
			if k := constraintName(tok); k != "" {
				available[k] = true
			}
		}
	}
	// The base layout always provides a POSIX shell at /bin/sh.
	available["/bin/sh"] = true
	return available, nil
}

func prepareDirs(root string) error {
	dirs := []struct {
		rel  string
		mode os.FileMode
	}{
		{"proc", 0555}, {"dev", 0755}, {"dev/shm", 01777}, {"tmp", 01777},
		{"work", 0755}, {"run", 0755}, {"sys", 0555}, {".mayfly-putold", 0755},
	}
	for _, d := range dirs {
		p := filepath.Join(root, filepath.FromSlash(d.rel))
		if fi, err := os.Lstat(p); err == nil {
			if fi.Mode()&os.ModeSymlink != 0 {
				if err := os.Remove(p); err != nil {
					return err
				}
			} else if !fi.IsDir() {
				if err := os.Remove(p); err != nil {
					return err
				}
			}
		}
		if err := os.MkdirAll(p, d.mode); err != nil {
			return err
		}
		if err := os.Chmod(p, d.mode); err != nil {
			return err
		}
	}
	return os.Chmod(root, 0755)
}

// fetch downloads a URL with bounded size and retries transient failures.
func fetch(ctx context.Context, client *http.Client, url string, maxBytes int64) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt < 4; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(time.Duration(attempt*attempt) * 400 * time.Millisecond):
			}
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", "mayfly/"+model.Version+" (+rootfs-bootstrap)")
		resp, err := client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		if resp.StatusCode != http.StatusOK {
			io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
			resp.Body.Close()
			lastErr = fmt.Errorf("%s: HTTP %d", url, resp.StatusCode)
			if resp.StatusCode >= 400 && resp.StatusCode < 500 && resp.StatusCode != 429 {
				return nil, lastErr
			}
			continue
		}
		if resp.ContentLength > maxBytes {
			resp.Body.Close()
			return nil, fmt.Errorf("%s: response too large (%d bytes)", url, resp.ContentLength)
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
		resp.Body.Close()
		if err != nil {
			lastErr = err
			continue
		}
		if int64(len(data)) > maxBytes {
			return nil, fmt.Errorf("%s: response exceeds %d bytes", url, maxBytes)
		}
		return data, nil
	}
	return nil, lastErr
}

// PackageNames returns sorted package names recorded in metadata.
func (m *Metadata) PackageNames() []string {
	if m == nil {
		return nil
	}
	names := make([]string, 0, len(m.Packages))
	for n := range m.Packages {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}
