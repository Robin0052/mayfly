package sandbox

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mayfly/internal/model"
)

func findFile(files []model.FileDiff, path string) *model.FileDiff {
	for i := range files {
		if files[i].Path == path {
			return &files[i]
		}
	}
	return nil
}

func TestComputeArtifactDiffs(t *testing.T) {
	dir := t.TempDir()
	initial := map[string]string{"keep.txt": "unchanged\n", "edit.txt": "old line\n", "gone.txt": "bye\n"}
	if err := prepareWorkdir(dir, initial); err != nil {
		t.Fatal(err)
	}
	// Post-run state: keep untouched, edit, delete, add text and binary files, nested dir.
	if err := os.WriteFile(filepath.Join(dir, "edit.txt"), []byte("new line\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "gone.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "added.txt"), []byte("hello\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "blob.bin"), []byte{0, 1, 2, 0xff}, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "nested"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "nested", "deep.txt"), []byte("deep\n"), 0644); err != nil {
		t.Fatal(err)
	}

	files := computeArtifactDiffs(dir, initial)
	if findFile(files, "keep.txt") != nil {
		t.Errorf("unchanged keep.txt should not be reported")
	}
	added := findFile(files, "added.txt")
	if added == nil || added.Change != "added" || added.Mode != "file" || added.Size != 6 || added.SHA256 == "" {
		t.Errorf("added.txt = %+v", added)
	}
	if added != nil {
		if added.Binary {
			t.Errorf("added.txt should be text")
		}
		if !strings.Contains(added.UnifiedDiff, "+hello") {
			t.Errorf("added.txt unified diff missing added line: %q", added.UnifiedDiff)
		}
	}
	edited := findFile(files, "edit.txt")
	if edited == nil || edited.Change != "modified" || !strings.Contains(edited.UnifiedDiff, "-old line") || !strings.Contains(edited.UnifiedDiff, "+new line") {
		t.Errorf("edit.txt = %+v", edited)
	}
	gone := findFile(files, "gone.txt")
	if gone == nil || gone.Change != "deleted" || gone.Size != 0 || !strings.Contains(gone.UnifiedDiff, "-bye") {
		t.Errorf("gone.txt = %+v", gone)
	}
	blob := findFile(files, "blob.bin")
	if blob == nil || blob.Change != "added" || !blob.Binary || blob.UnifiedDiff != "" || blob.Size != 4 {
		t.Errorf("blob.bin = %+v", blob)
	}
	if deep := findFile(files, "nested/deep.txt"); deep == nil || deep.Change != "added" {
		t.Errorf("nested/deep.txt = %+v", deep)
	}
}

func TestComputeArtifactDiffsDoesNotFollowSymlinks(t *testing.T) {
	outside := t.TempDir()
	secretPath := filepath.Join(outside, "secret.txt")
	secret := "TOP_SECRET_HOST_CONTENT"
	if err := os.WriteFile(secretPath, []byte(secret), 0600); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	link := filepath.Join(dir, "leak.txt")
	if err := os.Symlink(secretPath, link); err != nil {
		t.Skipf("symlink creation unavailable in this environment: %v", err)
	}
	files := computeArtifactDiffs(dir, map[string]string{})
	fd := findFile(files, "leak.txt")
	if fd == nil {
		t.Fatalf("symlink not reported: %+v", files)
	}
	if fd.Mode != "symlink" || !fd.Binary || fd.Change != "added" || fd.UnifiedDiff != "" || fd.SHA256 != "" {
		t.Errorf("symlink artifact = %+v", fd)
	}
	blob := fd.Path + fd.Mode + fd.UnifiedDiff + fd.SHA256
	if strings.Contains(blob, secret) || strings.Contains(blob, "TOP_SECRET") {
		t.Errorf("symlink target content leaked into artifact record")
	}
	if b, err := os.ReadFile(secretPath); err != nil || string(b) != secret {
		t.Errorf("host file behind the symlink was affected: %q %v", b, err)
	}
}

func TestStreamDiff(t *testing.T) {
	exp := "hello\nworld\n"
	d := computeStreamDiffs("hello\nworld\n", "", false, false, &exp, nil)
	if !d.Stdout.Provided || !d.Stdout.Match || d.Stdout.Unified != "" {
		t.Errorf("matching stdout diff = %+v", d.Stdout)
	}
	d = computeStreamDiffs("hello\nthere\n", "", false, false, &exp, nil)
	if !d.Stdout.Provided || d.Stdout.Match || !strings.Contains(d.Stdout.Unified, "-world") || !strings.Contains(d.Stdout.Unified, "+there") {
		t.Errorf("mismatching stdout diff = %+v", d.Stdout)
	}
	// Truncated stdout must never be reported as a match, even if the prefix agrees.
	d = computeStreamDiffs("hello\nworld\n", "", true, false, &exp, nil)
	if d.Stdout.Match {
		t.Errorf("truncated stdout reported as match: %+v", d.Stdout)
	}
	if d.Stderr.Provided {
		t.Errorf("stderr diff should not be provided when not requested")
	}
}
