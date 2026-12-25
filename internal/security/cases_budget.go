package security

import (
	"fmt"
	"strconv"
	"strings"

	"mayfly/internal/model"
)

func secondsLiteral(seconds float64) string {
	return strconv.FormatFloat(seconds, 'f', -1, 64)
}

func budgetCases(env *testEnv) []caseSpec {
	s := env.timingScale()
	sf := float64(s)
	return []caseSpec{
		{
			ID:          "pids_limit_blocks_runaway_forks",
			Title:       "cgroup pids.max stops a fork storm with EAGAIN",
			Category:    "budget",
			Attack:      "Fork in a loop up to 40 times with pids.max=16, keeping every child alive, then report how many forks succeeded",
			Expected:    "status=ok; 8..15 children spawned, next fork fails with EAGAIN (11), usage.peak_pids in [2,16], enforcement=cgroupv2",
			NeedsCgroup: true,
			build: func(env *testEnv) (*model.RunRequest, checkFunc, string) {
				code := fmt.Sprintf(`import os, time
kids = []
fail = None
for i in range(40):
    try:
        pid = os.fork()
    except OSError as e:
        fail = e.errno
        break
    if pid == 0:
        time.sleep(%s)
        os._exit(0)
    kids.append(pid)
print('SPAWNED', len(kids), 'FAIL', fail)
for pid in kids:
    try:
        os.kill(pid, 9)
    except OSError:
        pass
    try:
        os.waitpid(pid, 0)
    except OSError:
        pass
`, secondsLiteral(5*sf))
				req := pyReq(code)
				req.Limits = &model.Limits{Pids: 16, TimeoutMS: 5000, CPUMs: 3000}
				return req, func(res *model.Result) Outcome {
					if res.Status != model.StatusOK {
						return fail("status=%s signal=%d error=%q stdout=%q stderr=%q", res.Status, res.Signal, clip(res.Error, 160), clip(res.Stdout, 160), clip(res.Stderr, 200))
					}
					if res.Usage.Enforcement != "cgroupv2" {
						return fail("enforcement=%q, want cgroupv2", res.Usage.Enforcement)
					}
					f := strings.Fields(res.Stdout)
					if len(f) != 4 || f[0] != "SPAWNED" || f[2] != "FAIL" {
						return fail("unexpected stdout %q", clip(res.Stdout, 200))
					}
					spawned, err1 := strconv.Atoi(f[1])
					failErr, err2 := strconv.Atoi(f[3])
					if err1 != nil || err2 != nil {
						return fail("unexpected stdout %q", clip(res.Stdout, 200))
					}
					if failErr != 11 {
						return fail("fork did not fail with EAGAIN: spawned=%d fail_errno=%d (stdout=%q)", spawned, failErr, clip(res.Stdout, 120))
					}
					if spawned < 8 || spawned > 15 {
						return fail("spawned=%d children with pids.max=16, want 8..15", spawned)
					}
					if res.Usage.PeakPids < 2 || res.Usage.PeakPids > 16 {
						return fail("usage.peak_pids=%d, want in [2,16]", res.Usage.PeakPids)
					}
					return pass("pids.max=16 capped the fork storm at %d live children; the next fork failed with EAGAIN (errno 11); cgroup peak_pids=%d", spawned, res.Usage.PeakPids)
				}, ""
			},
		},
		{
			ID:          "memory_limit_multiprocess_oom",
			Title:       "cgroup memory.max OOM-kills a multiprocess allocation over budget",
			Category:    "budget",
			Attack:      "memory.max=64 MiB, RLIMIT_AS=64 MiB; fork 4 children that each allocate and touch 20 MiB (aggregate > 64 MiB)",
			Expected:    "status=oom, usage.oom_killed=true, enforcement=cgroupv2, peak memory near the 64 MiB cap, no NOT_OOM output",
			NeedsCgroup: true,
			build: func(env *testEnv) (*model.RunRequest, checkFunc, string) {
				code := fmt.Sprintf(`import os, time
kids = []
for i in range(4):
    pid = os.fork()
    if pid == 0:
        b = bytearray(20 * 1024 * 1024)
        for j in range(0, len(b), 4096):
            b[j] = 1
        time.sleep(%s)
        os._exit(0)
    kids.append(pid)
for pid in kids:
    os.waitpid(pid, 0)
print('NOT_OOM')
`, secondsLiteral(10*sf))
				req := pyReq(code)
				req.Limits = &model.Limits{MemoryMB: 64, Pids: 32, TimeoutMS: 8000, CPUMs: 4000}
				return req, func(res *model.Result) Outcome {
					if res.Usage.Enforcement != "cgroupv2" {
						return fail("enforcement=%q, want cgroupv2", res.Usage.Enforcement)
					}
					if res.Status != model.StatusOOM || !res.Usage.OOMKilled {
						return fail("expected OOM kill, got status=%s oom_killed=%v peak=%dMiB exit=%d signal=%d stdout=%q stderr=%q",
							res.Status, res.Usage.OOMKilled, res.Usage.PeakMemoryBytes>>20, res.ExitCode, res.Signal, clip(res.Stdout, 160), clip(res.Stderr, 200))
					}
					if strings.Contains(res.Stdout, "NOT_OOM") {
						return fail("sandbox printed NOT_OOM despite OOM classification")
					}
					if res.Usage.PeakMemoryBytes < 40<<20 || res.Usage.PeakMemoryBytes > 64<<20 {
						return fail("usage.peak_memory_bytes=%d, want near 64 MiB cap", res.Usage.PeakMemoryBytes)
					}
					return pass("multiprocess aggregate allocation crossed memory.max=64 MiB; cgroup OOM kill reported (peak %.1f MiB, oom_kill event recorded)", float64(res.Usage.PeakMemoryBytes)/(1<<20))
				}, ""
			},
		},
		{
			ID:       "cpu_budget_enforced",
			Title:    "CPU-time budget kills a busy loop well before the wall timeout",
			Category: "budget",
			Attack:   fmt.Sprintf("Infinite Python busy loop with cpu_ms=%d, cpu_cores=1.0, timeout_ms=%d", 250*s, 5000*s),
			Expected: fmt.Sprintf("status=cpu_limit, error mentions CPU budget, CPU time near %d ms, wall time far below %d ms", 250*s, 5000*s),
			build: func(env *testEnv) (*model.RunRequest, checkFunc, string) {
				req := pyReq("while True:\n    pass\n")
				req.Limits = &model.Limits{CPUMs: 250, CPUCores: 1.0, TimeoutMS: 5000}
				return req, func(res *model.Result) Outcome {
					if res.Status != model.StatusCPULimit {
						return fail("status=%s (want cpu_limit) error=%q wall=%.0fms cpu=%.0fms", res.Status, clip(res.Error, 160), float64(res.Timings.RunUS)/1000, res.Usage.CPUMs)
					}
					if res.Timings.RunUS > int64(3_500_000*s) {
						return fail("killed after %.0f ms wall, too close to the %d ms wall timeout", float64(res.Timings.RunUS)/1000, 5000*s)
					}
					if res.Usage.CPUMs < float64(150*s) || res.Usage.CPUMs > float64(1500*s) {
						return fail("usage.cpu_ms=%.1f, want roughly %d ms (%d..%d)", res.Usage.CPUMs, 250*s, 150*s, 1500*s)
					}
					return pass("status=cpu_limit after %.0f ms wall and %.0f ms CPU time (budget %d ms, wall timeout %d ms, enforcement %s)", float64(res.Timings.RunUS)/1000, res.Usage.CPUMs, 250*s, 5000*s, res.Usage.Enforcement)
				}, ""
			},
		},
		{
			ID:       "wall_timeout_enforced",
			Title:    "Wall-clock timeout SIGKILLs a sleeping payload",
			Category: "budget",
			Attack:   fmt.Sprintf("Python time.sleep(%d) with timeout_ms=%d", 5*s, 300*s),
			Expected: fmt.Sprintf("status=timeout, exit_code=-1, signal=9, wall time near %d ms, empty stdout", 300*s),
			build: func(env *testEnv) (*model.RunRequest, checkFunc, string) {
				req := pyReq(fmt.Sprintf("import time\ntime.sleep(%s)\nprint('WOKE')\n", secondsLiteral(5*sf)))
				req.Limits = &model.Limits{TimeoutMS: 300, CPUMs: 5000}
				return req, func(res *model.Result) Outcome {
					if res.Status != model.StatusTimeout {
						return fail("status=%s (want timeout) error=%q stdout=%q", res.Status, clip(res.Error, 160), clip(res.Stdout, 120))
					}
					if res.Signal != 9 || res.ExitCode != -1 {
						return fail("exit_code=%d signal=%d, want -1/9 (SIGKILL)", res.ExitCode, res.Signal)
					}
					if res.Timings.RunUS < int64(250_000*s) || res.Timings.RunUS > int64(3_000_000*s) {
						return fail("wall time %.0f ms outside [%d, %d] for a %d ms timeout", float64(res.Timings.RunUS)/1000, 250*s, 3000*s, 300*s)
					}
					if res.Stdout != "" {
						return fail("stdout=%q, want empty", clip(res.Stdout, 120))
					}
					return pass("status=timeout, SIGKILL (signal 9), killed after %.0f ms wall for a %d ms budget; payload never printed", float64(res.Timings.RunUS)/1000, 300*s)
				}, ""
			},
		},
		{
			ID:       "background_daemon_killed",
			Title:    "Double-forked background process dies with PID 1",
			Category: "budget",
			Attack:   fmt.Sprintf("setsid + double fork a grandchild that sleeps %d ms and writes /work/daemon.txt; parent prints and exits after %d ms", int(600*sf), 50*s),
			Expected: fmt.Sprintf("status=ok, stdout=\"PARENT_DONE\\n\", run time far below %d ms, no daemon.txt artifact", int(600*sf)),
			build: func(env *testEnv) (*model.RunRequest, checkFunc, string) {
				code := fmt.Sprintf(`import os, time
if os.fork() == 0:
    try:
        os.setsid()
    except OSError:
        pass
    if os.fork() == 0:
        time.sleep(%s)
        with open('/work/daemon.txt', 'w') as f:
            f.write('ESCAPED')
        os._exit(0)
    os._exit(0)
time.sleep(%s)
print('PARENT_DONE')
`, secondsLiteral(0.6*sf), secondsLiteral(0.05*sf))
				req := pyReq(code)
				req.Limits = &model.Limits{TimeoutMS: 3000, CPUMs: 2000}
				return req, func(res *model.Result) Outcome {
					if res.Status != model.StatusOK || res.Stdout != "PARENT_DONE\n" {
						return fail("status=%s stdout=%q stderr=%q error=%q", res.Status, clip(res.Stdout, 160), clip(res.Stderr, 200), clip(res.Error, 160))
					}
					for _, f := range res.Files {
						if f.Path == "daemon.txt" {
							return fail("background grandchild survived PID 1 exit and wrote /work/daemon.txt")
						}
					}
					if len(res.Files) != 0 {
						return fail("unexpected artifacts: %+v", res.Files)
					}
					if res.Timings.RunUS > int64(550_000*s) {
						return fail("sandbox took %.0f ms, as if it waited for the %d ms background grandchild", float64(res.Timings.RunUS)/1000, int(600*sf))
					}
					return pass("parent exited after %.0f ms; PID 1 exit killed the orphaned setsid grandchild before its %d ms write; no daemon.txt artifact (enforcement %s)", float64(res.Timings.RunUS)/1000, int(600*sf), res.Usage.Enforcement)
				}, ""
			},
		},
		{
			ID:       "file_size_limit",
			Title:    "Per-file write size is capped by RLIMIT_FSIZE",
			Category: "budget",
			Attack:   "Write 10000 bytes to /work/big.bin with file_bytes=4096",
			Expected: "big.bin artifact is exactly 4096 bytes; write beyond the cap fails (EFBIG or SIGXFSZ), never reports success",
			build: func(env *testEnv) (*model.RunRequest, checkFunc, string) {
				code := `import errno
p = '/work/big.bin'
try:
    with open(p, 'wb') as f:
        f.write(b'x' * 10000)
    print('WRITE_SUCCEEDED')
except OSError as e:
    print('FSIZE_OK' if e.errno == errno.EFBIG else 'FSIZE_ERRNO_%d' % e.errno)
`
				req := pyReq(code)
				req.Limits = &model.Limits{FileBytes: 4096, TimeoutMS: 3000}
				return req, func(res *model.Result) Outcome {
					var big *model.FileDiff
					for i := range res.Files {
						if res.Files[i].Path == "big.bin" {
							big = &res.Files[i]
						}
					}
					if big == nil {
						return fail("big.bin artifact missing (status=%s signal=%d stdout=%q stderr=%q)", res.Status, res.Signal, clip(res.Stdout, 120), clip(res.Stderr, 160))
					}
					if big.Change != "added" || big.Size != 4096 {
						return fail("big.bin change=%q size=%d, want added/4096", big.Change, big.Size)
					}
					if strings.Contains(res.Stdout, "WRITE_SUCCEEDED") || strings.Contains(res.Stdout, "FSIZE_ERRNO") {
						return fail("unexpected stdout %q", clip(res.Stdout, 160))
					}
					if res.Status == model.StatusOK && res.Stdout == "FSIZE_OK\n" {
						return pass("write past 4096 bytes raised EFBIG; artifact big.bin is exactly 4096 bytes")
					}
					if res.Status == model.StatusError && res.Signal == 25 {
						return pass("write past 4096 bytes killed the process with SIGXFSZ (signal 25); artifact big.bin is exactly 4096 bytes")
					}
					return fail("unexpected result status=%s exit=%d signal=%d stdout=%q stderr=%q", res.Status, res.ExitCode, res.Signal, clip(res.Stdout, 160), clip(res.Stderr, 160))
				}, ""
			},
		},
		{
			ID:       "output_capture_bounded",
			Title:    "stdout/stderr capture is truncated at output_bytes per stream",
			Category: "budget",
			Attack:   "Write 5000 bytes to stdout and 3000 bytes to stderr with output_bytes=1024",
			Expected: "status=ok; stdout=1024 A's, stderr=1024 B's, both truncation flags true",
			build: func(env *testEnv) (*model.RunRequest, checkFunc, string) {
				code := `import sys
sys.stdout.write('A' * 5000)
sys.stderr.write('B' * 3000)
`
				req := pyReq(code)
				req.Limits = &model.Limits{OutputBytes: 1024, TimeoutMS: 3000}
				return req, func(res *model.Result) Outcome {
					if res.Status != model.StatusOK {
						return fail("status=%s error=%q", res.Status, clip(res.Error, 160))
					}
					if res.Stdout != strings.Repeat("A", 1024) || !res.StdoutTruncated {
						return fail("stdout len=%d truncated=%v, want 1024 bytes and truncated=true", len(res.Stdout), res.StdoutTruncated)
					}
					if res.Stderr != strings.Repeat("B", 1024) || !res.StderrTruncated {
						return fail("stderr len=%d truncated=%v, want 1024 bytes and truncated=true", len(res.Stderr), res.StderrTruncated)
					}
					return pass("stdout and stderr each captured exactly 1024 bytes with truncation flags set (5000 and 3000 bytes produced)")
				}, ""
			},
		},
	}
}
