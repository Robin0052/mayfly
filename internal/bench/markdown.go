package bench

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

func ms(v float64) string { return fmt.Sprintf("%.2f", v) }

func humanBytes(b uint64) string {
	const gib = 1 << 30
	const mib = 1 << 20
	if b >= gib {
		return fmt.Sprintf("%.2f GiB", float64(b)/gib)
	}
	return fmt.Sprintf("%.1f MiB", float64(b)/mib)
}

func targetMark(v, target float64) string {
	if v <= target {
		return "PASS"
	}
	return "FAIL"
}

func bucketLabel(i int, bounds []float64) string {
	if i == 0 {
		return fmt.Sprintf("[0, %g)", bounds[0])
	}
	if i < len(bounds) {
		return fmt.Sprintf("[%g, %g)", bounds[i-1], bounds[i])
	}
	return fmt.Sprintf(">= %g", bounds[len(bounds)-1])
}

// Markdown renders the report as a self-contained human-readable document.
func (r *Report) Markdown() string {
	var b strings.Builder
	w := func(format string, args ...any) { fmt.Fprintf(&b, format, args...) }

	verdict := "FAIL"
	if r.Result == "pass" {
		verdict = "PASS"
	}
	w("# Mayfly benchmark report\n\n")
	w("**Result: %s** — cold-start target: p99 ≤ %.0f ms\n\n", verdict, r.TargetMS)
	w("| Field | Value |\n|---|---|\n")
	w("| Generated (UTC) | %s |\n", r.GeneratedAt)
	w("| Mayfly | %s (`%s`) |\n", r.MayflyVersion, r.Environment.Engine)
	w("| Target | `%s` |\n", mdCell(r.Environment.Target))
	if r.Config.Command != "" {
		w("| Command | `%s` |\n", mdCell(r.Config.Command))
	}
	w("| Report schema | `%s` |\n\n", r.SchemaVersion)

	// Environment.
	e := r.Environment
	w("## Environment\n\n| Item | Value |\n|---|---|\n")
	w("| Host | %s (%s/%s) |\n", mdCell(e.Hostname), mdCell(e.OS), mdCell(e.Arch))
	w("| OS | %s |\n", mdCell(e.OSVersion))
	w("| Kernel | `%s` |\n", mdCell(e.Kernel))
	w("| Virtualization | %s |\n", mdCell(e.Virtualization))
	cpu := mdCell(e.CPUModel)
	w("| CPU | %s (%d logical CPUs) |\n", cpu, e.CPUs)
	w("| Memory | %s |\n", humanBytes(e.MemoryTotalBytes))
	w("| Daemon | Mayfly %s, engine `%s`, max concurrency %d |\n", e.MayflyVersion, e.Engine, e.MaxConcurrency)
	cg := fmt.Sprintf("`%s`", e.Enforcement)
	if e.Enforcement == "cgroupv2" {
		cg += fmt.Sprintf(" (root `%s`)", e.CgroupRoot)
	} else if e.CgroupReason != "" {
		cg += fmt.Sprintf(" — %s", e.CgroupReason)
	}
	w("| Enforcement | %s |\n", cg)
	rootfs := fmt.Sprintf("`%s`", e.Rootfs)
	if e.AlpineVersion != "" {
		rootfs += fmt.Sprintf(" (Alpine %s, python3 %s, bash %s)", e.AlpineVersion, e.PythonVersion, e.BashVersion)
	}
	w("| Rootfs | %s |\n", rootfs)
	if e.HelperSHA256 != "" {
		w("| Helper SHA-256 | `%s` |\n", e.HelperSHA256)
	}
	w("| Benchmark toolchain | Go %s |\n\n", e.GoVersion)

	// Cold start.
	c := r.ColdStart
	w("## Cold start (isolated, sequential)\n\n")
	w("`ColdStartUS` is measured inside the daemon from dispatch (after queue acquisition) until the helper has finished namespace, mount and seccomp setup, the cgroup is armed, and the parent is about to release the payload (`G`). It excludes HTTP transport, queue wait and payload execution. Each sample was checked for `status=ok`, exit code 0, exact stdout, matching expected-stdout diff and complete isolation metadata.\n\n")
	w("| Series | n | mean | p50 | p95 | p99 | max | p99 ≤ %.0f ms |\n|---|---:|---:|---:|---:|---:|---:|---|\n", r.TargetMS)
	coldRow := func(label string, s Series, check bool) {
		mark := "—"
		if check {
			mark = targetMark(s.P99MS, r.TargetMS)
		}
		w("| %s | %d | %s | %s | %s | %s | %s | %s |\n", label, s.Count, ms(s.MeanMS), ms(s.P50MS), ms(s.P95MS), ms(s.P99MS), ms(s.MaxMS), mark)
	}
	coldRow(fmt.Sprintf("Bash cold start (payload ready; %d/%d ok)", c.BashSucceeded, (r.Config.ColdSamples+1)/2), c.Bash, true)
	coldRow(fmt.Sprintf("Python cold start (payload ready; %d/%d ok)", c.PythonSucceeded, r.Config.ColdSamples/2), c.Python, true)
	coldRow("**Combined cold start**", c.Combined, true)
	coldRow("Combined server total (dispatch → cleanup)", c.ServerTotal, false)
	coldRow("Combined client RTT (full HTTP round trip)", c.ClientRTT, false)
	w("\nAll samples in milliseconds. Cold-start target met: **%v** (with %d/%d successful samples).\n\n", c.MeetsTarget, c.BashSucceeded+c.PythonSucceeded, r.Config.ColdSamples)

	w("### Cold-start histogram (ms)\n\n")
	w("Exact bucket counts over the same raw samples; bucket `[lo, hi)` includes `lo` and excludes `hi`.\n\n")
	w("| Bucket (ms) | Bash | Python | Combined |\n|---|---:|---:|---:|\n")
	bounds := c.Combined.Histo.BoundsMS
	for i := 0; i < len(bounds)+1; i++ {
		var bv, pv, cv int64
		if i < len(c.Bash.Histo.Counts) {
			bv = c.Bash.Histo.Counts[i]
		}
		if i < len(c.Python.Histo.Counts) {
			pv = c.Python.Histo.Counts[i]
		}
		if i < len(c.Combined.Histo.Counts) {
			cv = c.Combined.Histo.Counts[i]
		}
		w("| %s | %d | %d | %d |\n", bucketLabel(i, bounds), bv, pv, cv)
	}
	w("\n")

	// Live concurrent load.
	l := r.Load
	w("## Live concurrent load\n\n")
	w("| Metric | Value |\n|---|---|\n")
	w("| Requests | %d (%d Bash, %d Python, mode `%s`) |\n", l.Requests, l.BashRequests, l.PythonRequests, l.Mode)
	w("| Concurrency | %d requested, %d workers |\n", l.Concurrency, l.Workers)
	w("| Per-request load budget | wall-clock timeout %d ms (other limits are engine defaults) |\n", l.LoadTimeoutMS)
	w("| Validation | %d/%d passed (status, exit code, stdout, stderr, stdout/stderr unified diffs, `/work` artifact diff, isolation metadata) |\n", l.Succeeded, l.Requests)
	w("| Wall time | %.3f s |\n", l.WallSeconds)
	w("| Throughput | %.1f successful evaluations / s |\n\n", l.ThroughputRPS)

	w("Every load request read a seeded `/work/data.txt`, printed a language-tagged line to stdout and a warning line to stderr (both checked against expected-output unified diffs) and wrote `/work/result.txt` (checked as an added artifact with SHA-256 and unified diff). All %d requests were released simultaneously through a barrier.\n\n", l.Requests)
	w("### Latency under load (ms)\n\n")
	w("| Series | n | mean | p50 | p90 | p95 | p99 | max |\n|---|---:|---:|---:|---:|---:|---:|---:|\n")
	loadRow := func(label string, s Series) {
		w("| %s | %d | %s | %s | %s | %s | %s | %s |\n", label, s.Count, ms(s.MeanMS), ms(s.P50MS), ms(s.P90MS), ms(s.P95MS), ms(s.P99MS), ms(s.MaxMS))
	}
	loadRow("Queue wait (server admission, semaphore)", l.QueueWait)
	loadRow("Cold start (dispatch → payload ready, server)", l.ColdStart)
	loadRow("Exec hand-off (G → EXEC marker, server)", l.Exec)
	loadRow("Payload lifetime (dispatch → exit, server)", l.Run)
	loadRow("Server total (queue + run + cleanup)", l.ServerTotal)
	loadRow("Client RTT (HTTP + queue + run + cleanup)", l.ClientRTT)
	w("\nServer total and client RTT include queue wait; cold start does not.\n\n")

	if l.Failed > 0 {
		w("### Load failures (first %d of %d)\n\n", len(l.Failures), l.Failed)
		for _, f := range l.Failures {
			w("- request %d (%s, status `%s`): %s\n", f.Index, f.Language, f.Status, mdCell(f.Error))
		}
		w("\n")
	}

	// Warmup.
	wm := r.Warmup
	w("## Warmup\n\n")
	w("%d untimed warmup requests before measurement: %d succeeded, %d failed.\n\n", wm.Count, wm.Succeeded, wm.Failed)

	// Failures.
	if len(r.Failures) > 0 {
		w("## Failures\n\n")
		for _, f := range r.Failures {
			w("- %s\n", mdCell(f))
		}
		w("\n")
	}

	// Notes.
	w("## Notes and honest caveats\n\n")
	for _, n := range r.Notes {
		w("- %s\n", n)
	}
	return b.String()
}
