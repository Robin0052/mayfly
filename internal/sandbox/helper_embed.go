package sandbox

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

// The static mayfly-init ELF binaries are built from helper/init.c by
// scripts/build-helper.sh (zig cc) and embedded so the daemon remains a
// single deployable binary.
//
//go:embed embed/mayfly-init-*
var helperFS embed.FS

// HelperName returns the embedded helper file selected for this architecture.
func HelperName() string {
	switch runtime.GOARCH {
	case "amd64":
		return "embed/mayfly-init-amd64"
	case "arm64":
		return "embed/mayfly-init-arm64"
	default:
		return ""
	}
}

// prepareHelper materializes the embedded helper under home/bin, keyed by its
// content hash so upgrades never race with running sandboxes.
func prepareHelper(homeDir string) (path string, sha string, err error) {
	name := HelperName()
	if name == "" {
		return "", "", fmt.Errorf("no embedded mayfly-init for architecture %s", runtime.GOARCH)
	}
	data, err := helperFS.ReadFile(name)
	if err != nil {
		return "", "", fmt.Errorf("embedded helper for %s is missing from this build: %w", runtime.GOARCH, err)
	}
	if len(data) < 1024 {
		return "", "", fmt.Errorf("embedded helper for %s is invalid", runtime.GOARCH)
	}
	sum := sha256.Sum256(data)
	sha = hex.EncodeToString(sum[:])
	dir := filepath.Join(homeDir, "bin")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", "", fmt.Errorf("create helper directory: %w", err)
	}
	path = filepath.Join(dir, "mayfly-init-"+sha[:16])
	if fi, err := os.Stat(path); err == nil && fi.Size() == int64(len(data)) && fi.Mode().Perm()&0111 != 0 {
		return path, sha, nil
	}
	tmp := path + fmt.Sprintf(".tmp-%d", os.Getpid())
	if err := os.WriteFile(tmp, data, 0755); err != nil {
		return "", "", fmt.Errorf("write helper: %w", err)
	}
	if err := os.Chmod(tmp, 0755); err != nil {
		os.Remove(tmp)
		return "", "", fmt.Errorf("chmod helper: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return "", "", fmt.Errorf("install helper: %w", err)
	}
	return path, sha, nil
}
