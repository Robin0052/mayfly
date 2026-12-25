//go:build linux

package sandbox

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"mayfly/internal/model"
	"mayfly/internal/rootfs"
)

// Config configures an Engine. Zero values select sensible defaults.
type Config struct {
	HomeDir        string
	RootfsDir      string
	RunDir         string
	MaxConcurrency int
	CgroupRoot     string // cgroup v2 parent directory; default /sys/fs/cgroup (root)
	DisableCgroup  bool
	Logger         *log.Logger
}

// DefaultHome returns $MAYFLY_HOME or ~/.mayfly.
func DefaultHome() string {
	if v := os.Getenv("MAYFLY_HOME"); v != "" {
		return v
	}
	if h, err := os.UserHomeDir(); err == nil && h != "" {
		return filepath.Join(h, ".mayfly")
	}
	return filepath.Join(os.TempDir(), "mayfly-home")
}

// DefaultRootfs returns $MAYFLY_ROOTFS or <home>/rootfs.
func DefaultRootfs(home string) string {
	if v := os.Getenv("MAYFLY_ROOTFS"); v != "" {
		return v
	}
	return filepath.Join(home, "rootfs")
}

// DefaultRunDir returns $MAYFLY_RUN_DIR or <tmp>/mayfly-<uid>.
func DefaultRunDir() string {
	if v := os.Getenv("MAYFLY_RUN_DIR"); v != "" {
		return v
	}
	return filepath.Join(os.TempDir(), fmt.Sprintf("mayfly-%d", os.Getuid()))
}

// Engine is the single-binary sandbox runtime. It is safe for concurrent use.
type Engine struct {
	cfg        Config
	helperPath string
	helperSHA  string
	cg         *cgroupManager
	sem        chan struct{}
	st         *stats
	iso        model.Isolation
	started    time.Time
}

// NewEngine validates the rootfs, materializes the embedded helper and probes
// cgroup v2. It does not start any sandbox process.
func NewEngine(cfg Config) (*Engine, error) {
	if cfg.HomeDir == "" {
		cfg.HomeDir = DefaultHome()
	}
	if cfg.RootfsDir == "" {
		cfg.RootfsDir = DefaultRootfs(cfg.HomeDir)
	}
	if cfg.RunDir == "" {
		cfg.RunDir = DefaultRunDir()
	}
	if cfg.MaxConcurrency == 0 {
		cfg.MaxConcurrency = 512
	}
	if cfg.MaxConcurrency < 1 || cfg.MaxConcurrency > 4096 {
		return nil, fmt.Errorf("max concurrency must be in [1, 4096]")
	}
	abs := func(p string) string {
		if a, err := filepath.Abs(p); err == nil {
			return a
		}
		return p
	}
	cfg.HomeDir, cfg.RootfsDir, cfg.RunDir = abs(cfg.HomeDir), abs(cfg.RootfsDir), abs(cfg.RunDir)

	chk := rootfs.Check(cfg.RootfsDir)
	if !chk.Ready {
		return nil, fmt.Errorf("rootfs %s is not ready (%s); run 'mayfly setup'", cfg.RootfsDir, strings.Join(chk.Issues, "; "))
	}
	helperPath, helperSHA, err := prepareHelper(cfg.HomeDir)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(cfg.RunDir, 0700); err != nil {
		return nil, fmt.Errorf("create run dir: %w", err)
	}
	if err := os.Chmod(cfg.RunDir, 0700); err != nil {
		return nil, fmt.Errorf("chmod run dir: %w", err)
	}
	// Remove workspace directories left behind by a previous crashed daemon.
	if entries, err := os.ReadDir(cfg.RunDir); err == nil {
		for _, ent := range entries {
			if ent.IsDir() && strings.HasPrefix(ent.Name(), "sb-") {
				_ = os.RemoveAll(filepath.Join(cfg.RunDir, ent.Name()))
			}
		}
	}

	cg := newCgroupManager(cfg.CgroupRoot, cfg.DisableCgroup)
	e := &Engine{
		cfg: cfg, helperPath: helperPath, helperSHA: helperSHA, cg: cg,
		sem: make(chan struct{}, cfg.MaxConcurrency), st: newStats(cfg.MaxConcurrency),
		started: time.Now(),
	}
	e.iso = model.Isolation{
		Engine: "mayfly-ns-seccomp", UserNS: true, MountNS: true, PIDNS: true,
		NetNS: true, IPCNS: true, UTSNS: true, Seccomp: true, NoNewPrivs: true,
		ReadOnlyRoot: true, NetworkBlocked: true, Cgroup: cg.enabled,
	}
	if !cg.enabled {
		e.logf("mayfly: cgroup v2 enforcement unavailable, using rlimit fallback: %s", cg.reason)
	}
	return e, nil
}

func (e *Engine) logf(format string, args ...any) {
	if e.cfg.Logger != nil {
		e.cfg.Logger.Printf(format, args...)
	}
}

// CgroupReason explains why cgroup v2 is active or not.
func (e *Engine) CgroupReason() string { return e.cg.reason }

// Enforcement returns "cgroupv2" or "rlimit".
func (e *Engine) Enforcement() string {
	if e.cg.enabled {
		return "cgroupv2"
	}
	return "rlimit"
}

// Stats returns live counters and latency histograms.
func (e *Engine) Stats() StatsSnapshot { return e.st.snapshot() }

// Health returns the daemon health document.
func (e *Engine) Health() model.HealthResponse {
	chk := rootfs.Check(e.cfg.RootfsDir)
	enforcement := e.Enforcement()
	cgRoot := ""
	if e.cg.enabled {
		cgRoot = e.cg.root
	}
	active := e.st.snapshot()
	h := model.HealthResponse{
		Version: model.Version, Status: "ok", Engine: e.iso.Engine,
		Rootfs: e.cfg.RootfsDir, RootfsReady: chk.Ready, Python: chk.Python, Bash: chk.Bash,
		Enforcement: enforcement, CgroupRoot: cgRoot, MaxConcurrency: e.cfg.MaxConcurrency,
		Active: active.Active, Queued: active.Queued, UptimeSeconds: int64(time.Since(e.started).Seconds()),
		HelperSHA256: e.helperSHA,
	}
	if meta, err := rootfs.LoadMetadata(e.cfg.RootfsDir); err == nil && meta != nil {
		h.AlpineVersion = meta.AlpineVersion
		h.PythonVersion = meta.Packages["python3"]
		h.BashVersion = meta.Packages["bash"]
	}
	if !e.cg.enabled {
		h.CgroupReason = e.cg.reason
	}
	return h
}

// Close removes the empty mayfly cgroup root. Callers must cancel or finish
// in-flight Run calls first.
func (e *Engine) Close() {
	e.cg.closeRoot()
}

// Config returns a copy of the engine configuration (useful to CLIs).
func (e *Engine) Config() Config { return e.cfg }

// Run executes one request under the resource budget. It is safe to call from
// hundreds of goroutines; requests beyond MaxConcurrency wait in FIFO order
// and report their queue time.
func (e *Engine) Run(ctx context.Context, req *model.RunRequest) *model.Result {
	received := time.Now()
	res := &model.Result{Isolation: e.iso, Status: model.StatusInternalError}
	res.Usage.Enforcement = e.Enforcement()
	prep, err := req.ValidateAndNormalize()
	if err != nil {
		res.Error = "invalid request: " + err.Error()
		res.Timings.TotalUS = time.Since(received).Microseconds()
		return res
	}
	res.Language = prep.Language
	res.Limits = prep.Limits

	e.st.queuedIn()
	select {
	case e.sem <- struct{}{}:
		e.st.queuedOut(true)
	case <-ctx.Done():
		e.st.queuedOut(false)
		res.Status = model.StatusCancelled
		res.Error = "request cancelled while queued"
		res.Timings.QueueUS = time.Since(received).Microseconds()
		res.Timings.TotalUS = res.Timings.QueueUS
		e.st.finish(res, time.Since(received))
		return res
	}
	defer func() { <-e.sem }()

	dispatch := time.Now()
	res.Timings.QueueUS = dispatch.Sub(received).Microseconds()
	if ctx.Err() != nil {
		res.Status = model.StatusCancelled
		res.Error = "request cancelled before dispatch"
		res.Timings.TotalUS = res.Timings.QueueUS
		e.st.finish(res, time.Since(received))
		return res
	}
	e.execute(ctx, prep, res, dispatch)
	// TotalUS covers queue wait plus dispatch-to-cleanup time.
	res.Timings.TotalUS += res.Timings.QueueUS
	e.st.finish(res, time.Since(received))
	return res
}

type pipeRead struct {
	b  byte
	ok bool
	at time.Time
}

func newSandboxID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%016x", time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}

func (e *Engine) killSandbox(cg *sandboxCgroup, cmd *exec.Cmd) {
	if cg != nil {
		cg.kill()
	}
	if cmd != nil && cmd.Process != nil {
		_ = syscall.Kill(cmd.Process.Pid, syscall.SIGKILL)
		_ = cmd.Process.Kill()
	}
}

func waitAfterKill(waitCh <-chan error, d time.Duration) (error, time.Time, bool) {
	select {
	case err := <-waitCh:
		return err, time.Now(), true
	case <-time.After(d):
		return nil, time.Now(), false
	}
}

func stopTimer(t *time.Timer) {
	if t == nil {
		return
	}
	if !t.Stop() {
		select {
		case <-t.C:
		default:
		}
	}
}

func (e *Engine) execute(ctx context.Context, prep *model.Prepared, res *model.Result, t0 time.Time) {
	lim := prep.Limits
	id := newSandboxID()
	res.ID = id
	sbDir := filepath.Join(e.cfg.RunDir, "sb-"+id)
	workDir := filepath.Join(sbDir, "work")
	newRoot := filepath.Join(sbDir, "newroot")
	outBuf := newLimitedBuffer(lim.OutputBytes)
	errBuf := newLimitedBuffer(lim.OutputBytes)
	workReady := false
	var cg *sandboxCgroup

	// Single cleanup point: kills any leftover cgroup, computes /work
	// artifacts, removes the ephemeral workspace and finalizes timings.
	defer func() {
		if cg != nil {
			_ = cg.close()
			cg = nil
		}
		tClean := time.Now()
		if workReady {
			res.Files = computeArtifactDiffs(workDir, prep.Files)
		}
		_ = os.RemoveAll(sbDir)
		res.Stdout, res.Stderr = outBuf.String(), errBuf.String()
		res.StdoutTruncated, res.StderrTruncated = outBuf.Truncated(), errBuf.Truncated()
		res.Timings.CleanupUS = time.Since(tClean).Microseconds()
		res.Timings.TotalUS = time.Since(t0).Microseconds()
	}()

	failInternal := func(msg string) {
		res.Status = model.StatusInternalError
		res.Error = msg
	}

	if err := os.MkdirAll(newRoot, 0700); err != nil {
		failInternal("create sandbox mountpoint: " + err.Error())
		return
	}
	if err := prepareWorkdir(workDir, prep.Files); err != nil {
		failInternal("prepare workspace: " + err.Error())
		return
	}
	workReady = true

	if e.cg.enabled {
		c, err := e.cg.create(id, lim)
		if err != nil {
			// Keep the sandbox available, but report the weaker enforcement
			// mode in this result rather than claiming cgroup budgets held.
			e.logf("mayfly: cgroup create failed for %s (using rlimits for this sandbox): %v", id, err)
		} else {
			cg = c
		}
	}
	res.Isolation.Cgroup = cg != nil
	res.Usage.Enforcement = "rlimit"
	if cg != nil {
		res.Usage.Enforcement = "cgroupv2"
	}

	// Helper control pipes: fd 3 (ctlR) and fd 4 (readyW) in the child.
	ctlR, ctlW, err := os.Pipe()
	if err != nil {
		failInternal("create control pipe: " + err.Error())
		return
	}
	readyR, readyW, err := os.Pipe()
	if err != nil {
		ctlR.Close()
		ctlW.Close()
		failInternal("create ready pipe: " + err.Error())
		return
	}
	closeParentPipes := true
	defer func() {
		if closeParentPipes {
			_ = ctlW.Close()
			_ = readyR.Close()
		}
	}()

	nproc := 0
	if cg == nil {
		// RLIMIT_NPROC is only a fallback backstop; with cgroup v2 active,
		// pids.max is the precise per-sandbox limiter.
		nproc = lim.Pids
	}
	cpuSoft := (lim.CPUMs + 999) / 1000
	if cpuSoft < 1 {
		cpuSoft = 1
	}
	cpuHard := cpuSoft + 1
	args := []string{
		"--rootfs", e.cfg.RootfsDir,
		"--newroot", newRoot,
		"--work", workDir,
		"--hostname", "sandbox",
		"--tmp-bytes", strconv.FormatInt(int64(lim.TmpfsMB)<<20, 10),
		"--fsize-bytes", strconv.FormatInt(lim.FileBytes, 10),
		"--as-bytes", strconv.FormatInt(int64(lim.MemoryMB)<<20, 10),
		"--nofile", "256",
		"--nproc", strconv.Itoa(nproc),
		"--cpu-soft", strconv.Itoa(cpuSoft),
		"--cpu-hard", strconv.Itoa(cpuHard),
		"--",
	}
	args = append(args, prep.Argv...)

	cmd := exec.Command(e.helperPath, args...)
	cmd.Env = prep.Env
	if prep.Stdin != "" {
		cmd.Stdin = strings.NewReader(prep.Stdin)
	}
	cmd.Stdout = outBuf
	cmd.Stderr = errBuf
	cmd.ExtraFiles = []*os.File{ctlR, readyW}
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Cloneflags: syscall.CLONE_NEWUSER | syscall.CLONE_NEWNS | syscall.CLONE_NEWPID |
			syscall.CLONE_NEWNET | syscall.CLONE_NEWIPC | syscall.CLONE_NEWUTS,
		UidMappings:                []syscall.SysProcIDMap{{ContainerID: 0, HostID: os.Getuid(), Size: 1}},
		GidMappings:                []syscall.SysProcIDMap{{ContainerID: 0, HostID: os.Getgid(), Size: 1}},
		GidMappingsEnableSetgroups: false,
	}

	tStart := time.Now()
	err = cmd.Start()
	res.Timings.SpawnUS = time.Since(tStart).Microseconds()
	// Parent-side copies of the child's pipe ends are no longer needed.
	_ = ctlR.Close()
	_ = readyW.Close()
	if err != nil {
		_ = ctlW.Close()
		_ = readyR.Close()
		closeParentPipes = false
		failInternal("start sandbox helper: " + err.Error())
		return
	}

	// The helper blocks after writing "R" until it receives "G". This gives
	// the parent a race-free window to arm cgroups and define cold-start time.
	readyCh := make(chan pipeRead, 1)
	go func() {
		var b [1]byte
		n, _ := readyR.Read(b[:])
		if n == 1 {
			readyCh <- pipeRead{b[0], true, time.Now()}
		} else {
			readyCh <- pipeRead{0, false, time.Now()}
		}
	}()
	setupTimer := time.NewTimer(5 * time.Second)
	defer stopTimer(setupTimer)

	select {
	case rr := <-readyCh:
		if !rr.ok || rr.b != 'R' {
			res.Timings.ColdStartUS = time.Since(t0).Microseconds()
			e.killSandbox(cg, cmd)
			_ = cmd.Wait()
			closeParentPipes = false
			_ = ctlW.Close()
			_ = readyR.Close()
			detail := strings.TrimSpace(errBuf.String())
			if detail != "" {
				failInternal("sandbox setup failed: " + detail)
			} else {
				failInternal("sandbox setup failed: helper exited before READY")
			}
			return
		}
	case <-setupTimer.C:
		res.Timings.ColdStartUS = time.Since(t0).Microseconds()
		e.killSandbox(cg, cmd)
		_ = cmd.Wait()
		closeParentPipes = false
		_ = ctlW.Close()
		_ = readyR.Close()
		failInternal("sandbox setup timed out")
		return
	case <-ctx.Done():
		e.killSandbox(cg, cmd)
		_ = cmd.Wait()
		closeParentPipes = false
		_ = ctlW.Close()
		_ = readyR.Close()
		res.Status = model.StatusCancelled
		res.Error = "request cancelled during sandbox setup"
		return
	}

	// Attach to the leaf cgroup before any untrusted code can run.
	if cg != nil {
		if err := cg.addPID(cmd.Process.Pid); err != nil {
			e.logf("mayfly: cgroup attach failed for %s (using rlimits for this sandbox): %v", id, err)
			_ = cg.close()
			cg = nil
			res.Isolation.Cgroup = false
			res.Usage.Enforcement = "rlimit"
		}
	}

	tGo := time.Now()
	res.Timings.ColdStartUS = tGo.Sub(t0).Microseconds()

	waitCh := make(chan error, 1)
	go func() { waitCh <- cmd.Wait() }()

	if _, err := ctlW.Write([]byte{'G'}); err != nil {
		e.killSandbox(cg, cmd)
		waitAfterKill(waitCh, 2*time.Second)
		_ = ctlW.Close()
		_ = readyR.Close()
		closeParentPipes = false
		failInternal("signal sandbox helper: " + err.Error())
		return
	}
	_ = ctlW.Close()

	// xCh captures the helper's EXEC marker (written after seccomp is armed
	// and immediately before execve) with its own timestamp.
	readyCh2 := make(chan pipeRead, 1)
	go func() {
		var b [1]byte
		n, _ := readyR.Read(b[:])
		if n == 1 {
			readyCh2 <- pipeRead{b[0], true, time.Now()}
		} else {
			readyCh2 <- pipeRead{0, false, time.Now()}
		}
	}()
	var xCh <-chan pipeRead = readyCh2

	wallTimer := time.NewTimer(time.Duration(lim.TimeoutMS) * time.Millisecond)
	defer stopTimer(wallTimer)
	pollInterval := time.Duration(lim.CPUMs/20) * time.Millisecond
	if pollInterval < 5*time.Millisecond {
		pollInterval = 5 * time.Millisecond
	}
	if pollInterval > 25*time.Millisecond {
		pollInterval = 25 * time.Millisecond
	}
	cpuTicker := time.NewTicker(pollInterval)
	defer cpuTicker.Stop()

	var (
		stopReason string
		gotExit    bool
		tExit      time.Time
		execAt     time.Time
	)
	for !gotExit {
		select {
		case <-waitCh:
			tExit = time.Now()
			gotExit = true
		case xr := <-xCh:
			if xr.ok && xr.b == 'X' {
				execAt = xr.at
			}
			xCh = nil
		case <-wallTimer.C:
			if stopReason == "" {
				stopReason = "timeout"
			}
			e.killSandbox(cg, cmd)
			_, tExit, gotExit = waitAfterKill(waitCh, 3*time.Second)
		case <-cpuTicker.C:
			if stopReason == "" && e.cpuUsedMS(cg, cmd.Process.Pid) >= float64(lim.CPUMs) {
				stopReason = "cpu_limit"
				e.killSandbox(cg, cmd)
				_, tExit, gotExit = waitAfterKill(waitCh, 3*time.Second)
			}
		case <-ctx.Done():
			if stopReason == "" {
				stopReason = "cancelled"
			}
			e.killSandbox(cg, cmd)
			_, tExit, gotExit = waitAfterKill(waitCh, 3*time.Second)
		}
	}
	stopTimer(wallTimer)
	cpuTicker.Stop()

	if execAt.IsZero() {
		select {
		case xr := <-xCh:
			if xr.ok && xr.b == 'X' {
				execAt = xr.at
			}
		default:
		}
	}
	// Defensive: if waitCh won the race before the X reader was scheduled, give
	// it a moment. The marker is written before exec, so it is already in flight.
	if execAt.IsZero() {
		select {
		case xr := <-readyCh2:
			if xr.ok && xr.b == 'X' {
				execAt = xr.at
			}
		case <-time.After(2 * time.Millisecond):
		}
	}
	if !execAt.IsZero() {
		res.Timings.ExecUS = execAt.Sub(tGo).Microseconds()
	}
	if d := tExit.Sub(tGo).Microseconds(); d > 0 {
		res.Timings.RunUS = d
	}

	// Read cgroup usage before removing the leaf; after Wait, PID 1 has exited
	// and the kernel has already killed every remaining task in the namespace.
	cgActive := cg != nil
	var cgu cgroupUsage
	if cg != nil {
		cgu = cg.usage()
		_ = cg.close()
		cg = nil
	}

	var exitCode = -1
	var sig = 0
	var exitedNormally bool
	if cmd.ProcessState != nil {
		if ws, ok := cmd.ProcessState.Sys().(syscall.WaitStatus); ok {
			if ws.Exited() {
				exitCode = ws.ExitStatus()
				exitedNormally = true
			} else if ws.Signaled() {
				sig = int(ws.Signal())
			}
		}
	}
	res.ExitCode = exitCode
	res.Signal = sig

	if cgActive {
		res.Usage.CPUMs = float64(cgu.CPUUS) / 1000.0
		res.Usage.PeakMemoryBytes = cgu.PeakMemory
		res.Usage.PeakPids = cgu.PeakPids
		res.Usage.OOMKilled = cgu.OOMKilled
		res.Usage.Enforcement = "cgroupv2"
	} else {
		res.Usage.Enforcement = "rlimit"
		if cmd.ProcessState != nil {
			if ru, ok := cmd.ProcessState.SysUsage().(*syscall.Rusage); ok && ru != nil {
				res.Usage.CPUMs = timevalMS(ru.Utime) + timevalMS(ru.Stime)
				res.Usage.PeakMemoryBytes = int64(ru.Maxrss) * 1024
			}
		}
	}

	switch {
	case cmd.ProcessState == nil:
		res.Status = model.StatusInternalError
		if stopReason == "cancelled" {
			res.Status = model.StatusCancelled
			res.Error = "request cancelled"
		} else {
			res.Error = "sandbox process did not exit after SIGKILL"
		}
	case stopReason == "timeout":
		res.Status = model.StatusTimeout
		res.Error = fmt.Sprintf("wall-clock timeout after %d ms", lim.TimeoutMS)
	case stopReason == "cpu_limit":
		res.Status = model.StatusCPULimit
		res.Error = fmt.Sprintf("CPU budget of %d ms exhausted", lim.CPUMs)
	case stopReason == "cancelled":
		res.Status = model.StatusCancelled
		res.Error = "request cancelled"
	case cgu.OOMKilled:
		res.Status = model.StatusOOM
		res.Error = fmt.Sprintf("memory limit of %d MB exceeded", lim.MemoryMB)
	case sig == int(syscall.SIGSYS):
		res.Status = model.StatusBlocked
		res.Reason = "seccomp"
		res.Error = "blocked by seccomp policy (SIGSYS)"
	case exitedNormally && exitCode == 0:
		res.Status = model.StatusOK
	default:
		res.Status = model.StatusError
		if sig != 0 {
			res.Reason = fmt.Sprintf("signal:%d", sig)
		}
	}

	res.Diffs = computeStreamDiffs(outBuf.String(), errBuf.String(), outBuf.Truncated(), errBuf.Truncated(),
		prep.ExpectedStdout, prep.ExpectedStderr)
}

func timevalMS(tv syscall.Timeval) float64 {
	return float64(tv.Sec)*1000 + float64(tv.Usec)/1000
}

// cpuUsedMS reads aggregate CPU time from cgroup v2 when available, or from
// /proc/<pid>/stat in rlimit fallback mode.
func (e *Engine) cpuUsedMS(cg *sandboxCgroup, pid int) float64 {
	if cg != nil {
		return float64(cg.usage().CPUUS) / 1000.0
	}
	return procCPUMS(pid)
}

// procCPUMS sums utime+stime+cutime+cstime from /proc/<pid>/stat. Linux
// USER_HZ is 100 on supported architectures, so one tick is 10 ms.
func procCPUMS(pid int) float64 {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return 0
	}
	s := string(b)
	i := strings.LastIndexByte(s, ')')
	if i < 0 || i+2 >= len(s) {
		return 0
	}
	f := strings.Fields(s[i+2:])
	// f[0] is state (field 3). utime is field 14 -> f[11].
	if len(f) < 15 {
		return 0
	}
	var ticks int64
	for _, idx := range []int{11, 12, 13, 14} {
		v, _ := strconv.ParseInt(f[idx], 10, 64)
		ticks += v
	}
	return float64(ticks) * 10.0
}
