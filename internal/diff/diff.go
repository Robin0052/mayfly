// Package diff implements a small, dependency-free line diff that emits
// standard unified diff text for stdout/stderr expectations and /work files.
package diff

import (
	"fmt"
	"strings"
)

type line struct {
	text string
	noNL bool
}

type op struct {
	kind byte // ' ', '-', '+'
	line line
}

func splitLines(s string) []line {
	var out []line
	for len(s) > 0 {
		if i := strings.IndexByte(s, '\n'); i >= 0 {
			out = append(out, line{text: s[:i]})
			s = s[i+1:]
		} else {
			out = append(out, line{text: s, noNL: true})
			break
		}
	}
	return out
}

func sameLine(a, b line) bool { return a.text == b.text && a.noNL == b.noNL }

// ops computes an edit script from old to new. For large inputs it trims the
// common prefix/suffix and emits a block replacement for the middle, keeping
// memory and CPU bounded even for adversarial megabyte outputs.
func ops(oldLines, newLines []line) []op {
	n, m := len(oldLines), len(newLines)
	pre := 0
	for pre < n && pre < m && sameLine(oldLines[pre], newLines[pre]) {
		pre++
	}
	suf := 0
	for suf < n-pre && suf < m-pre && sameLine(oldLines[n-1-suf], newLines[m-1-suf]) {
		suf++
	}
	var out []op
	for i := 0; i < pre; i++ {
		out = append(out, op{' ', oldLines[i]})
	}
	a := oldLines[pre : n-suf]
	b := newLines[pre : m-suf]
	if len(a)*len(b) > 4_000_000 {
		for _, l := range a {
			out = append(out, op{'-', l})
		}
		for _, l := range b {
			out = append(out, op{'+', l})
		}
	} else if len(a) > 0 || len(b) > 0 {
		// Classic LCS table.
		cols := len(b) + 1
		dp := make([]int, (len(a)+1)*cols)
		for i := len(a) - 1; i >= 0; i-- {
			for j := len(b) - 1; j >= 0; j-- {
				if sameLine(a[i], b[j]) {
					dp[i*cols+j] = dp[(i+1)*cols+j+1] + 1
				} else if dp[(i+1)*cols+j] >= dp[i*cols+j+1] {
					dp[i*cols+j] = dp[(i+1)*cols+j]
				} else {
					dp[i*cols+j] = dp[i*cols+j+1]
				}
			}
		}
		i, j := 0, 0
		for i < len(a) && j < len(b) {
			if sameLine(a[i], b[j]) {
				out = append(out, op{' ', a[i]})
				i++
				j++
			} else if dp[(i+1)*cols+j] >= dp[i*cols+j+1] {
				out = append(out, op{'-', a[i]})
				i++
			} else {
				out = append(out, op{'+', b[j]})
				j++
			}
		}
		for ; i < len(a); i++ {
			out = append(out, op{'-', a[i]})
		}
		for ; j < len(b); j++ {
			out = append(out, op{'+', b[j]})
		}
	}
	for i := n - suf; i < n; i++ {
		out = append(out, op{' ', oldLines[i]})
	}
	return out
}

// Unified returns "" when oldText == newText. Otherwise it returns a unified
// diff with the given number of context lines (normally 3).
func Unified(oldText, newText, oldName, newName string, context int) string {
	if oldText == newText {
		return ""
	}
	if context < 0 {
		context = 3
	}
	ops := ops(splitLines(oldText), splitLines(newText))
	var b strings.Builder
	fmt.Fprintf(&b, "--- %s\n+++ %s\n", oldName, newName)

	// Locate change runs and merge context windows.
	type span struct{ start, end int }
	var spans []span
	for i, o := range ops {
		if o.kind == ' ' {
			continue
		}
		s := i - context
		if s < 0 {
			s = 0
		}
		e := i + context + 1
		if e > len(ops) {
			e = len(ops)
		}
		if len(spans) > 0 && s <= spans[len(spans)-1].end {
			if e > spans[len(spans)-1].end {
				spans[len(spans)-1].end = e
			}
		} else {
			spans = append(spans, span{s, e})
		}
	}

	oldBefore, newBefore := 0, 0
	pos := 0
	for _, sp := range spans {
		for ; pos < sp.start; pos++ {
			if ops[pos].kind != '+' {
				oldBefore++
			}
			if ops[pos].kind != '-' {
				newBefore++
			}
		}
		oldCount, newCount := 0, 0
		for i := sp.start; i < sp.end; i++ {
			if ops[i].kind != '+' {
				oldCount++
			}
			if ops[i].kind != '-' {
				newCount++
			}
		}
		oldStart := oldBefore + 1
		if oldCount == 0 {
			oldStart = oldBefore
		}
		newStart := newBefore + 1
		if newCount == 0 {
			newStart = newBefore
		}
		fmt.Fprintf(&b, "@@ -%d,%d +%d,%d @@\n", oldStart, oldCount, newStart, newCount)
		for i := sp.start; i < sp.end; i++ {
			o := ops[i]
			b.WriteByte(o.kind)
			b.WriteString(o.line.text)
			b.WriteByte('\n')
			if o.line.noNL {
				b.WriteString("\\ No newline at end of file\n")
			}
		}
		for pos = sp.start; pos < sp.end; pos++ {
			if ops[pos].kind != '+' {
				oldBefore++
			}
			if ops[pos].kind != '-' {
				newBefore++
			}
		}
	}
	return b.String()
}

// TruncateUnified caps a unified diff at max bytes, appending a clear marker
// so callers can tell the diff is incomplete.
func TruncateUnified(s string, max int) (string, bool) {
	if len(s) <= max {
		return s, false
	}
	if max < 128 {
		max = 128
	}
	cut := s[:max]
	if i := strings.LastIndexByte(cut, '\n'); i > max/2 {
		cut = cut[:i+1]
	}
	return cut + fmt.Sprintf("... [diff truncated: %d of %d bytes shown]\n", len(cut), len(s)), true
}
