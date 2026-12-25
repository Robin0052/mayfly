package security

import (
	"fmt"
	"strings"
)

func mdCell(s string) string {
	s = strings.ReplaceAll(s, "|", "\\|")
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	if s == "" {
		return "—"
	}
	return s
}

func clipCell(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) > n {
		s = s[:n] + "…"
	}
	return mdCell(s)
}

// Markdown renders the security report as a human-readable document.
func (r *Report) Markdown() string {
	var b strings.Builder
	w := func(format string, args ...any) { fmt.Fprintf(&b, format, args...) }

	verdict := strings.ToUpper(strings.ReplaceAll(r.Result, "_", " "))
	e := r.Environment
	w("# Mayfly security test report\n\n")
	w("**Result: %s** — %d passed, %d failed, %d skipped (of %d cases)\n\n", verdict, r.Summary.Passed, r.Summary.Failed, r.Summary.Skipped, r.Summary.Total)
	w("| Field | Value |\n|---|---|\n")
	w("| Generated (UTC) | %s |\n", r.GeneratedAt)
	w("| Mayfly | %s (`%s`) |\n", r.MayflyVersion, e.Engine)
	w("| Target | `%s` |\n", mdCell(r.Target))
	if r.Command != "" {
		w("| Command | `%s` |\n", mdCell(r.Command))
	}
	w("| Host | %s/%s, kernel `%s`, OS %s%s |\n", e.OS, e.Arch, mdCell(e.Kernel), mdCell(e.OSVersion), wslSuffix(e.WSL))
	enf := fmt.Sprintf("`%s`", e.Enforcement)
	if e.Enforcement == "cgroupv2" {
		enf += fmt.Sprintf(" (root `%s`)", e.CgroupRoot)
	} else if e.CgroupReason != "" {
		enf += " — " + e.CgroupReason
	}
	w("| Enforcement | %s |\n", enf)
	rootfs := fmt.Sprintf("`%s`", e.Rootfs)
	if e.AlpineVersion != "" {
		rootfs += fmt.Sprintf(" (Alpine %s, python3 %s, bash %s)", e.AlpineVersion, e.PythonVersion, e.BashVersion)
	}
	w("| Rootfs | %s |\n", rootfs)
	if e.HelperSHA256 != "" {
		w("| Helper SHA-256 | `%s` |\n", e.HelperSHA256)
	}
	if r.Emulation != nil {
		w("| Emulation adaptation | **timing scale %dx — EMULATION-ADAPTED, NOT THE STANDARD SUITE** |\n", r.Emulation.TimingScale)
	}
	w("\n")

	if r.Emulation != nil {
		w("## Emulation timing adaptation (not the standard suite)\n\n")
		w("**This report was produced with `--emulation-scale=%d`. It is not a standard security-suite report and is not a proof artifact.** The sandbox engine, helper, case list, resource caps other than time, and non-timing assertions are unchanged, but timing was adapted for slow emulation:\n\n", r.Emulation.TimingScale)
		for _, a := range r.Emulation.Adaptations {
			w("- %s\n", a)
		}
		w("\n")
	}

	w("## Summary\n\n")
	w("| Total | Passed | Failed | Skipped | Killed by seccomp (SIGSYS) |\n|---:|---:|---:|---:|---:|\n")
	w("| %d | %d | %d | %d | %d |\n\n", r.Summary.Total, r.Summary.Passed, r.Summary.Failed, r.Summary.Skipped, r.Summary.BlockedBySeccomp)

	w("## Cases\n\n")
	w("| # | Case | Category | Status | Sandbox result | Evidence |\n|---:|---|---|---|---|---|\n")
	for i, c := range r.Cases {
		sb := "—"
		if c.SandboxStatus != "" {
			sb = c.SandboxStatus
			if c.Signal != 0 {
				sb += fmt.Sprintf(" signal %d", c.Signal)
			}
			if c.Reason != "" {
				sb += " (" + c.Reason + ")"
			}
		}
		status := strings.ToUpper(c.Status)
		w("| %d | **%s**<br>%s | %s | **%s** | %s | %s |\n",
			i+1, mdCell(c.ID), mdCell(c.Title), mdCell(c.Category), status, mdCell(sb), clipCell(c.Detail, 260))
	}
	w("\n")

	if r.Summary.Failed > 0 {
		w("## Failed cases\n\n")
		for _, c := range r.Cases {
			if c.Status != "fail" {
				continue
			}
			w("### %s — %s\n\n", c.ID, c.Title)
			w("- **Attack:** %s\n- **Expected:** %s\n- **Observed:** %s\n- **Sandbox status:** `%s` (exit_code=%d, signal=%d, reason=`%s`)\n",
				c.Attack, c.Expected, mdCell(c.Detail), c.SandboxStatus, c.ExitCode, c.Signal, mdCell(c.Reason))
			if c.Error != "" {
				w("- **Sandbox error:** %s\n", mdCell(c.Error))
			}
			if c.Stdout != "" {
				w("- **stdout:** `%s`\n", strings.ReplaceAll(strings.ReplaceAll(clip(c.Stdout, 300), "\n", "\\n"), "`", "'"))
			}
			if c.Stderr != "" {
				w("- **stderr:** `%s`\n", strings.ReplaceAll(strings.ReplaceAll(clip(c.Stderr, 300), "\n", "\\n"), "`", "'"))
			}
			w("\n")
		}
	}

	if r.Summary.Skipped > 0 {
		w("## Skipped cases\n\n")
		for _, c := range r.Cases {
			if c.Status == "skip" {
				w("- **%s** — %s: %s\n", c.ID, c.Title, mdCell(c.Detail))
			}
		}
		w("\n")
	}

	w("## Case catalog\n\n")
	w("| Case | Category | Attack | Expected |\n|---|---|---|---|\n")
	for _, c := range r.Cases {
		w("| `%s` | %s | %s | %s |\n", mdCell(c.ID), mdCell(c.Category), mdCell(c.Attack), mdCell(c.Expected))
	}
	w("\n")

	w("## Notes and threat-model caveats\n\n")
	for _, n := range r.Notes {
		w("- %s\n", n)
	}
	return b.String()
}

func wslSuffix(wsl bool) string {
	if wsl {
		return " (WSL2)"
	}
	return ""
}
