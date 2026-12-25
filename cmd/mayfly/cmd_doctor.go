package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"runtime"
	"strconv"
	"strings"

	"mayfly/internal/model"
	"mayfly/internal/rootfs"
)

type doctorCheck struct {
	Name     string `json:"name"`
	Severity string `json:"severity"` // ok | warn | fail
	Detail   string `json:"detail"`
	Hint     string `json:"hint,omitempty"`
}

type doctorReport struct {
	Version        string             `json:"version"`
	Engine         string             `json:"engine"`
	Arch           string             `json:"arch"`
	Kernel         string             `json:"kernel,omitempty"`
	WSL            bool               `json:"wsl"`
	Home           string             `json:"home"`
	Rootfs         string             `json:"rootfs"`
	RootfsCheck    rootfs.CheckResult `json:"rootfs_check"`
	EngineReady    bool               `json:"engine_ready"`
	HelperSHA256   string             `json:"helper_sha256,omitempty"`
	Enforcement    string             `json:"enforcement,omitempty"`
	CgroupRoot     string             `json:"cgroup_root,omitempty"`
	CgroupReason   string             `json:"cgroup_reason,omitempty"`
	AlpineVersion  string             `json:"alpine_version,omitempty"`
	PythonVersion  string             `json:"python_package_version,omitempty"`
	BashVersion    string             `json:"bash_package_version,omitempty"`
	MaxConcurrency int                `json:"max_concurrency"`
	Checks         []doctorCheck      `json:"checks"`
	OK             bool               `json:"ok"`
}

func cmdDoctor(args []string) int {
	fs := flagSet("doctor", "mayfly doctor [--json] [--strict] [--rootfs DIR] [--run-dir DIR] [--no-cgroup] [--cgroup-root DIR]")
	asJSON := fs.Bool("json", false, "print the report as JSON")
	strict := fs.Bool("strict", false, "exit non-zero on warnings such as rlimit fallback")
	var localCfg localConfig
	addLocalEngineFlags(fs, &localCfg)
	if err := fs.Parse(args); err != nil {
		return exitError
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(os.Stderr, "mayfly doctor: unexpected positional arguments")
		return exitError
	}

	ctx := context.Background()
	rep := doctorReport{
		Version: model.Version, Engine: "mayfly-ns-seccomp", Arch: runtime.GOARCH,
		Home: homeDir(), Rootfs: localCfg.Rootfs,
	}
	rep.Kernel = readFileTrim("/proc/sys/kernel/osrelease")
	rep.WSL = strings.Contains(strings.ToLower(rep.Kernel), "microsoft") ||
		strings.Contains(strings.ToLower(readFileTrim("/proc/version")), "microsoft")
	add := func(name, sev, detail, hint string) {
		rep.Checks = append(rep.Checks, doctorCheck{Name: name, Severity: sev, Detail: detail, Hint: hint})
	}

	chk := rootfs.Check(localCfg.Rootfs)
	rep.RootfsCheck = chk
	if chk.Ready {
		extra := ""
		if m := chk.Metadata; m != nil {
			extra = fmt.Sprintf(" (Alpine %s, python3 %s, bash %s)", m.AlpineVersion, m.Packages["python3"], m.Packages["bash"])
		}
		add("rootfs", "ok", localCfg.Rootfs+" is ready"+extra, "")
	} else {
		add("rootfs", "fail", strings.Join(chk.Issues, "; "), fmt.Sprintf("run: mayfly setup --rootfs %q", localCfg.Rootfs))
	}

	if v := readFileTrim("/proc/sys/user/max_user_namespaces"); v != "" {
		n, err := strconv.Atoi(v)
		if err == nil && n > 0 {
			add("user_namespaces", "ok", fmt.Sprintf("max_user_namespaces=%d (unprivileged user namespaces available)", n), "")
		} else {
			add("user_namespaces", "fail", fmt.Sprintf("max_user_namespaces=%q (user namespaces appear disabled)", v), "enable user namespaces; Mayfly cannot isolate without them")
		}
	} else {
		add("user_namespaces", "warn", "could not read /proc/sys/user/max_user_namespaces", "")
	}

	if chk.Ready {
		localCfg.NoSetup = true // doctor must never modify state
		eng, err := newLocalEngine(ctx, localCfg, log.New(io.Discard, "", 0))
		if err != nil {
			add("engine", "fail", err.Error(), "")
		} else {
			rep.EngineReady = true
			h := eng.Health()
			rep.HelperSHA256 = h.HelperSHA256
			rep.Enforcement = h.Enforcement
			rep.CgroupRoot = h.CgroupRoot
			rep.CgroupReason = h.CgroupReason
			rep.AlpineVersion = h.AlpineVersion
			rep.PythonVersion = h.PythonVersion
			rep.BashVersion = h.BashVersion
			rep.MaxConcurrency = h.MaxConcurrency
			add("helper", "ok", fmt.Sprintf("embedded mayfly-init (%s) materialized at <home>/bin, sha256=%s", runtime.GOARCH, h.HelperSHA256), "")
			want := "doctor-ok"
			res := eng.Run(ctx, &model.RunRequest{Language: "bash", Code: "printf doctor-ok", ExpectedStdout: &want})
			probeOK := res.Status == model.StatusOK && res.Stdout == "doctor-ok" && res.Diffs.Stdout.Match
			switch {
			case h.Enforcement != "cgroupv2":
				add("cgroup", "warn", "rlimit fallback in use: "+h.CgroupReason, "run as root, point --cgroup-root at a delegated cgroup v2 subtree, or accept weaker aggregate enforcement")
			case probeOK && res.Usage.Enforcement != "cgroupv2":
				// The manager could create cgroups, but this process could not
				// move the sandbox into them (typically cgroup v2 delegation
				// containment: the daemon is outside the delegated subtree).
				add("cgroup", "warn", fmt.Sprintf("cgroup v2 manager at %s could not enforce the probe sandbox: it fell back to %s", h.CgroupRoot, res.Usage.Enforcement),
					"run the daemon inside the delegated cgroup v2 subtree (or as root); unprivileged processes cannot move tasks out of a parent cgroup they do not control")
			default:
				add("cgroup", "ok", fmt.Sprintf("cgroup v2 enforcement active at %s (memory.max, pids.max, cpu.max, cpu.stat)", h.CgroupRoot), "")
			}
			if probeOK {
				add("self_test", "ok", fmt.Sprintf("probe sandbox succeeded: cold_start=%.2f ms, enforcement=%s, cgroup=%v, total=%.2f ms",
					float64(res.Timings.ColdStartUS)/1000, res.Usage.Enforcement, res.Isolation.Cgroup, float64(res.Timings.TotalUS)/1000), "")
			} else {
				add("self_test", "fail", fmt.Sprintf("status=%s error=%q stderr=%q", res.Status, clipText(res.Error, 200), clipText(res.Stderr, 200)),
					"the kernel refused namespace/mount/seccomp setup; check dmesg or run as an unprivileged user")
			}
			eng.Close()
		}
	} else {
		add("engine", "fail", "skipped because the rootfs is not ready", "run 'mayfly setup' first")
	}

	ok := true
	warnings := 0
	for _, c := range rep.Checks {
		switch c.Severity {
		case "fail":
			ok = false
		case "warn":
			warnings++
		}
	}
	rep.OK = ok

	if *asJSON {
		if err := printJSON(rep); err != nil {
			fmt.Fprintf(os.Stderr, "mayfly doctor: %v\n", err)
			return exitError
		}
	} else {
		host := "bare metal / unknown"
		if rep.WSL {
			host = "WSL2"
		}
		fmt.Printf("mayfly %s doctor (%s/%s, kernel %s, %s)\n", rep.Version, runtime.GOOS, rep.Arch, rep.Kernel, host)
		for _, c := range rep.Checks {
			fmt.Printf("[%-4s] %-16s %s\n", c.Severity, c.Name, c.Detail)
			if c.Hint != "" && c.Severity != "ok" {
				fmt.Printf("       hint: %s\n", c.Hint)
			}
		}
		switch {
		case !ok:
			fmt.Println("overall: FAILED")
		case warnings > 0:
			fmt.Println("overall: OK with warnings")
		default:
			fmt.Println("overall: OK")
		}
	}
	if !ok {
		return exitError
	}
	if *strict && warnings > 0 {
		return exitError
	}
	return exitOK
}

func readFileTrim(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func clipText(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
