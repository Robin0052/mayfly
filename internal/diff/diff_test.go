package diff

import (
	"strings"
	"testing"
)

func TestUnifiedIdentical(t *testing.T) {
	if got := Unified("a\nb\n", "a\nb\n", "a/x", "b/x", 3); got != "" {
		t.Fatalf("expected empty diff, got %q", got)
	}
}

func TestUnifiedBasic(t *testing.T) {
	old := "one\ntwo\nthree\nfour\nfive\nsix\nseven\neight\n"
	nw := "one\ntwo\nTHREE\nfour\nfive\nsix\nseven\neight\nnine\n"
	got := Unified(old, nw, "a/expected", "b/actual", 3)
	for _, want := range []string{
		"--- a/expected\n+++ b/actual\n",
		"@@ -1,8 +1,9 @@",
		"-three\n+THREE\n",
		"+nine\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in diff:\n%s", want, got)
		}
	}
}

func TestUnifiedInsertAndDelete(t *testing.T) {
	got := Unified("a\nb\n", "a\nx\nb\n", "a/f", "b/f", 1)
	if !strings.Contains(got, "@@ -1,2 +1,3 @@") || !strings.Contains(got, "+x\n") {
		t.Fatalf("bad insert diff:\n%s", got)
	}
	got = Unified("a\nb\nc\n", "a\nc\n", "a/f", "b/f", 1)
	if !strings.Contains(got, "-b\n") || !strings.Contains(got, "@@ -1,3 +1,2 @@") {
		t.Fatalf("bad delete diff:\n%s", got)
	}
}

func TestUnifiedNoNewline(t *testing.T) {
	got := Unified("hello", "hello\n", "a/f", "b/f", 3)
	if !strings.Contains(got, "\\ No newline at end of file") {
		t.Fatalf("expected no-newline marker:\n%s", got)
	}
	if !strings.Contains(got, "-hello\n\\ No newline at end of file\n+hello\n") {
		t.Fatalf("unexpected diff:\n%s", got)
	}
}

func TestUnifiedEmptyToContent(t *testing.T) {
	got := Unified("", "x\ny\n", "/dev/null", "b/new.txt", 3)
	if !strings.Contains(got, "@@ -0,0 +1,2 @@") || !strings.Contains(got, "+x\n+y\n") {
		t.Fatalf("unexpected diff:\n%s", got)
	}
}

func TestTruncateUnified(t *testing.T) {
	s := strings.Repeat("+abcdefghij\n", 100)
	got, trunc := TruncateUnified(s, 200)
	if !trunc || len(got) > 300 || !strings.Contains(got, "diff truncated") {
		t.Fatalf("bad truncation len=%d trunc=%v", len(got), trunc)
	}
	if out, trunc := TruncateUnified("short", 200); trunc || out != "short" {
		t.Fatalf("short string was changed")
	}
}
