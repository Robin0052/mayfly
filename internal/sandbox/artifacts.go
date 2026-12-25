package sandbox

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"mayfly/internal/diff"
	"mayfly/internal/model"
)

const (
	maxArtifactFiles   = 256
	maxArtifactInline  = 1 << 20 // larger files are hashed but never diffed inline
	maxFileDiffBytes   = 16 << 10
	maxStreamDiffBytes = 64 << 10
)

func safeWorkPath(workDir, rel string) (string, error) {
	rel = filepath.FromSlash(rel)
	p := filepath.Join(workDir, rel)
	r, err := filepath.Rel(workDir, p)
	if err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) || filepath.IsAbs(r) {
		return "", fmt.Errorf("path %q escapes workdir", rel)
	}
	return p, nil
}

// prepareWorkdir seeds caller-provided files into the host-backed /work
// directory before the sandbox starts.
func prepareWorkdir(workDir string, files map[string]string) error {
	if err := os.MkdirAll(workDir, 0755); err != nil {
		return err
	}
	for name, content := range files {
		p, err := safeWorkPath(workDir, name)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			return err
		}
		if err := os.WriteFile(p, []byte(content), 0644); err != nil {
			return fmt.Errorf("seed %s: %w", name, err)
		}
	}
	return nil
}

// computeArtifactDiffs compares /work before and after execution. It never
// follows symlinks (an untrusted sandbox could point one at a host file) and
// bounds both the number of files inspected and how much content is read.
func computeArtifactDiffs(workDir string, initial map[string]string) []model.FileDiff {
	seen := map[string]fs.DirEntry{}
	_ = filepath.WalkDir(workDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if p == workDir {
			return nil
		}
		if len(seen) >= maxArtifactFiles {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(workDir, p)
		if err != nil {
			return nil
		}
		seen[filepath.ToSlash(rel)] = d
		return nil
	})

	var out []model.FileDiff
	handled := map[string]bool{}
	for rel, d := range seen {
		handled[rel] = true
		initialContent, existed := initial[rel]
		typ := d.Type()
		if !typ.IsRegular() {
			change := "added"
			if existed {
				change = "modified"
			}
			kind := "irregular"
			if typ&os.ModeSymlink != 0 {
				kind = "symlink"
			} else if typ&os.ModeNamedPipe != 0 {
				kind = "fifo"
			} else if typ&os.ModeSocket != 0 {
				kind = "socket"
			}
			out = append(out, model.FileDiff{Path: rel, Change: change, Mode: kind, Binary: true})
			continue
		}
		full, err := safeWorkPath(workDir, rel)
		if err != nil {
			continue
		}
		fi, err := os.Lstat(full)
		if err != nil || !fi.Mode().IsRegular() {
			continue
		}
		var data []byte
		hash := sha256.New()
		f, err := os.Open(full)
		if err != nil {
			continue
		}
		readCap := int64(maxArtifactInline) + 1
		limited := io.LimitReader(f, readCap)
		data, err = io.ReadAll(limited)
		if err == nil {
			if int64(len(data)) <= maxArtifactInline {
				hash.Write(data)
			} else {
				// Hash the remainder without retaining it.
				hash.Reset()
				if _, err = f.Seek(0, io.SeekStart); err == nil {
					_, err = io.Copy(hash, f)
				}
			}
		}
		f.Close()
		if err != nil {
			continue
		}
		sum := hex.EncodeToString(hash.Sum(nil))
		if existed && int64(len(data)) <= maxArtifactInline && string(data) == initialContent {
			continue
		}
		if existed && int64(len(data)) > maxArtifactInline {
			// We cannot compare large files byte-for-byte without buffering;
			// treat any large post-run file as modified/added.
		}
		change := "added"
		if existed {
			change = "modified"
		}
		fd := model.FileDiff{
			Path: rel, Change: change, Size: fi.Size(), Mode: "file", SHA256: sum,
		}
		// Only diff reasonably sized regular files (never following links).
		if int64(len(data)) <= maxArtifactInline {
			text := data
			isBinary := strings.ContainsRune(string(text), 0) || !utf8.Valid(text)
			if isBinary {
				fd.Binary = true
			} else {
				oldName, newName := "a/"+rel, "b/"+rel
				if !existed {
					oldName = "/dev/null"
				}
				u := diff.Unified(initialContent, string(text), oldName, newName, 3)
				u, truncated := diff.TruncateUnified(u, maxFileDiffBytes)
				fd.UnifiedDiff, fd.DiffTruncated = u, truncated
			}
		} else {
			fd.Binary = true // do not inline content for large/binary artifacts
		}
		out = append(out, fd)
	}

	for rel, oldContent := range initial {
		if handled[rel] {
			continue
		}
		u := diff.Unified(oldContent, "", "a/"+rel, "/dev/null", 3)
		u, truncated := diff.TruncateUnified(u, maxFileDiffBytes)
		zero := sha256.Sum256(nil)
		out = append(out, model.FileDiff{
			Path: rel, Change: "deleted", Mode: "file",
			SHA256: hex.EncodeToString(zero[:]), UnifiedDiff: u, DiffTruncated: truncated,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

// computeStreamDiffs produces optional structured stdout/stderr diffs.
func computeStreamDiffs(stdout, stderr string, outTrunc, errTrunc bool, expOut, expErr *string) model.Diffs {
	var d model.Diffs
	if expOut != nil {
		d.Stdout = streamDiff(*expOut, stdout, outTrunc, "expected_stdout", "actual_stdout")
	}
	if expErr != nil {
		d.Stderr = streamDiff(*expErr, stderr, errTrunc, "expected_stderr", "actual_stderr")
	}
	return d
}

func streamDiff(expected, actual string, truncated bool, expName, actName string) model.TextDiff {
	td := model.TextDiff{Provided: true}
	td.Match = !truncated && expected == actual
	if !td.Match {
		u := diff.Unified(expected, actual, "a/"+expName, "b/"+actName, 3)
		if u == "" && truncated {
			u = "(actual output was truncated; expected text matched the captured prefix)\n"
		}
		td.Unified, _ = diff.TruncateUnified(u, maxStreamDiffBytes)
	}
	return td
}
