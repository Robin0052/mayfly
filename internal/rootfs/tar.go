package rootfs

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const (
	maxTarEntries = 300000
	maxTarBytes   = int64(1 << 30)
)

// extractor unpacks Alpine tarballs into a directory while treating absolute
// symlinks (e.g. usr/bin/sh -> /bin/busybox) as root-relative. A naive
// filepath.Join(root, name) would follow such links to the host's /bin, so
// every parent component is resolved inside root first.
type extractor struct {
	root    string
	entries int
	bytes   int64
}

func newExtractor(root string) *extractor { return &extractor{root: root} }

// resolveDir resolves a slash-separated directory path inside root,
// following symlinks as if chrooted at root, creating missing directories.
func (e *extractor) resolveDir(rel string) (string, error) {
	rel = strings.Trim(path.Clean("/"+rel), "/")
	var queue []string
	if rel != "" {
		queue = strings.Split(rel, "/")
	}
	var resolved []string
	links := 0
	steps := 0
	for len(queue) > 0 {
		if steps++; steps > 10000 {
			return "", fmt.Errorf("too many path components resolving %q", rel)
		}
		comp := queue[0]
		queue = queue[1:]
		if comp == "" || comp == "." {
			continue
		}
		if comp == ".." {
			if len(resolved) == 0 {
				return "", fmt.Errorf("path escapes root")
			}
			resolved = resolved[:len(resolved)-1]
			continue
		}
		next := append(append([]string(nil), resolved...), comp)
		relNext := strings.Join(next, "/")
		host := filepath.Join(e.root, filepath.FromSlash(relNext))
		fi, err := os.Lstat(host)
		if os.IsNotExist(err) {
			if err := os.Mkdir(host, 0755); err != nil {
				return "", err
			}
			_ = os.Chmod(host, 0755)
			resolved = next
			continue
		}
		if err != nil {
			return "", err
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			if links++; links > 40 {
				return "", fmt.Errorf("too many symlinks resolving %q", rel)
			}
			target, err := os.Readlink(host)
			if err != nil {
				return "", err
			}
			target = filepath.ToSlash(target)
			var rest []string
			if strings.HasPrefix(target, "/") {
				resolved = nil
				target = strings.TrimPrefix(target, "/")
			}
			for _, c := range strings.Split(target, "/") {
				if c != "" && c != "." {
					rest = append(rest, c)
				}
			}
			// ".." inside a symlink target applies after restart.
			queue = append(rest, queue...)
			continue
		}
		if !fi.IsDir() {
			return "", fmt.Errorf("%q is not a directory", relNext)
		}
		resolved = next
	}
	return filepath.Join(e.root, filepath.FromSlash(strings.Join(resolved, "/"))), nil
}

func cleanTarName(name string) (string, bool) {
	name = strings.ReplaceAll(name, "\\", "/")
	name = strings.TrimPrefix(name, "./")
	name = strings.TrimSuffix(name, "/")
	if name == "" || name == "." {
		return "", false
	}
	clean := path.Clean(name)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || strings.HasPrefix(clean, "/") {
		return "", false
	}
	return clean, true
}

func (e *extractor) target(clean string, allowFollowFinal bool) (string, error) {
	dir, base := path.Split(clean)
	parent, err := e.resolveDir(strings.TrimSuffix(dir, "/"))
	if err != nil {
		return "", err
	}
	if base == "" || base == "." || base == ".." {
		return "", fmt.Errorf("invalid entry name %q", clean)
	}
	return filepath.Join(parent, base), nil
}

func (e *extractor) removeExisting(target string, wantDir bool) error {
	fi, err := os.Lstat(target)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if fi.IsDir() {
		if wantDir {
			return nil
		}
		return fmt.Errorf("cannot replace directory %s", target)
	}
	return os.Remove(target)
}

func (e *extractor) extractTarGz(data []byte) error {
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("gzip: %w", err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("tar: %w", err)
		}
		if e.entries++; e.entries > maxTarEntries {
			return fmt.Errorf("archive has too many entries")
		}
		clean, ok := cleanTarName(h.Name)
		if !ok {
			if h.Typeflag == tar.TypeDir {
				continue
			}
			return fmt.Errorf("unsafe archive path %q", h.Name)
		}
		// APK control/signature members live in the first tar segment and all
		// begin with a dot at the archive root.
		if strings.HasPrefix(path.Base(clean), ".") && !strings.Contains(clean, "/") {
			continue
		}
		if strings.Contains(h.Name, ".SIGN.") || clean == ".PKGINFO" || strings.HasPrefix(clean, ".pre-") ||
			strings.HasPrefix(clean, ".post-") || clean == ".trigger" {
			continue
		}
		mode := os.FileMode(h.Mode) & os.ModePerm
		if mode == 0 {
			mode = 0644
		}
		switch h.Typeflag {
		case tar.TypeDir:
			target, err := e.target(clean, false)
			if err != nil {
				return err
			}
			if err := e.removeExisting(target, true); err != nil {
				return err
			}
			fi, err := os.Lstat(target)
			if os.IsNotExist(err) {
				if err := os.Mkdir(target, mode|0700); err != nil {
					return err
				}
			} else if err != nil {
				return err
			} else if fi.Mode()&os.ModeSymlink != 0 {
				// A directory entry replaces a symlink with a real directory.
				if err := os.Remove(target); err != nil {
					return err
				}
				if err := os.Mkdir(target, mode|0700); err != nil {
					return err
				}
			}
			_ = os.Chmod(target, mode|0700)

		case tar.TypeReg, tar.TypeRegA:
			if h.Size < 0 || e.bytes+h.Size > maxTarBytes {
				return fmt.Errorf("archive exceeds extraction size limit")
			}
			target, err := e.target(clean, false)
			if err != nil {
				return err
			}
			if err := e.removeExisting(target, false); err != nil {
				return err
			}
			f, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
			if err != nil {
				return err
			}
			n, err := io.Copy(f, io.LimitReader(tr, h.Size))
			cerr := f.Close()
			if err != nil {
				return err
			}
			if n != h.Size {
				return fmt.Errorf("short read extracting %s", clean)
			}
			if cerr != nil {
				return cerr
			}
			e.bytes += n
			_ = os.Chmod(target, mode)

		case tar.TypeSymlink:
			target, err := e.target(clean, false)
			if err != nil {
				return err
			}
			if err := e.removeExisting(target, false); err != nil {
				return err
			}
			if err := os.Symlink(h.Linkname, target); err != nil {
				return err
			}

		case tar.TypeLink:
			linkClean, ok := cleanTarName(h.Linkname)
			if !ok {
				return fmt.Errorf("unsafe hardlink target %q", h.Linkname)
			}
			src, err := e.target(linkClean, false)
			if err != nil {
				return err
			}
			target, err := e.target(clean, false)
			if err != nil {
				return err
			}
			if err := e.removeExisting(target, false); err != nil {
				return err
			}
			if err := os.Link(src, target); err != nil {
				return err
			}

		case tar.TypeXHeader, tar.TypeXGlobalHeader, tar.TypeGNULongName, tar.TypeGNULongLink:
			// Handled transparently by archive/tar.
		default:
			// Device nodes, fifos and unknown types are never needed in the
			// userland rootfs and are deliberately not created.
		}
	}
	return nil
}
