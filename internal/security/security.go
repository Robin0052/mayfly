// Package security runs Mayfly's adversarial test suite against a live engine
// (in-process or through the daemon API). Every case executes real untrusted
// code inside a sandbox and checks the structured result; nothing is simulated.
package security

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"mayfly/internal/model"
)

// SchemaVersion identifies the JSON report layout.
const SchemaVersion = "mayfly.security.v1"

// Runner executes one sandbox request. In-process engines and daemon clients
// are both adapted to this interface.
type Runner interface {
	Run(ctx context.Context, req *model.RunRequest) (*model.Result, error)
}

// RunnerFunc adapts a function to Runner.
type RunnerFunc func(ctx context.Context, req *model.RunRequest) (*model.Result, error)

func (f RunnerFunc) Run(ctx context.Context, req *model.RunRequest) (*model.Result, error) {
	return f(ctx, req)
}

// MaxEmulationScale bounds the explicit timing adaptation used to run the suite
// under slow full-system emulators such as QEMU TCG. It keeps every scaled
// request inside the engine's own validation limits.
const MaxEmulationScale = 20

// Options configures a suite run.
type Options struct {
	Target  string
	Command string
	Health  *model.HealthResponse
	Notes   []string
	// EmulationScale adapts wall/CPU timing for slow emulators. Zero or one
	// runs the standard suite unchanged; values above one are explicitly
	// recorded in the report as an emulation-adapted, non-standard run.
	EmulationScale int
}

// Environment records the system and daemon under test.
type Environment struct {
	OS            string `json:"os"`
	OSVersion     string `json:"os_version,omitempty"`
	Kernel        string `json:"kernel,omitempty"`
	Arch          string `json:"arch"`
	WSL           bool   `json:"wsl"`
	MayflyVersion string `json:"mayfly_version"`
	Engine        string `json:"engine"`
	Enforcement   string `json:"enforcement"`
	CgroupRoot    string `json:"cgroup_root,omitempty"`
	CgroupReason  string `json:"cgroup_reason,omitempty"`
	Target        string `json:"target"`
	Rootfs        string `json:"rootfs"`
	AlpineVersion string `json:"alpine_version,omitempty"`
	PythonVersion string `json:"python_package_version,omitempty"`
	BashVersion   string `json:"bash_package_version,omitempty"`
	HelperSHA256  string `json:"helper_sha256,omitempty"`
}

// Summary aggregates pass/fail/skip counts.
type Summary struct {
	Total            int `json:"total"`
	Passed           int `json:"passed"`
	Failed           int `json:"failed"`
	Skipped          int `json:"skipped"`
	BlockedBySeccomp int `json:"blocked_by_seccomp"`
}

// Emulation records an explicit timing adaptation applied for slow emulators.
// Standard suite reports omit it.
type Emulation struct {
	TimingScale int      `json:"timing_scale"`
	Adaptations []string `json:"adaptations"`
}

// CaseResult is the full evidence record for one security case.
type CaseResult struct {
	ID            string         `json:"id"`
	Title         string         `json:"title"`
	Category      string         `json:"category"`
	Attack        string         `json:"attack"`
	Expected      string         `json:"expected"`
	Adaptation    string         `json:"adaptation,omitempty"`
	Status        string         `json:"status"` // pass | fail | skip
	Detail        string         `json:"detail"`
	DurationMS    float64        `json:"duration_ms"`
	SandboxStatus string         `json:"sandbox_status,omitempty"`
	ExitCode      int            `json:"exit_code"`
	Signal        int            `json:"signal,omitempty"`
	Reason        string         `json:"reason,omitempty"`
	Error         string         `json:"error,omitempty"`
	Stdout        string         `json:"stdout,omitempty"`
	Stderr        string         `json:"stderr,omitempty"`
	Timings       *model.Timings `json:"timings,omitempty"`
	Usage         *model.Usage   `json:"usage,omitempty"`
}

// Report is the complete security suite report.
type Report struct {
	SchemaVersion string       `json:"schema_version"`
	MayflyVersion string       `json:"mayfly_version"`
	GeneratedAt   string       `json:"generated_at"`
	Result        string       `json:"result"` // pass | pass_with_skips | fail
	Target        string       `json:"target"`
	Command       string       `json:"command,omitempty"`
	Environment   Environment  `json:"environment"`
	Emulation     *Emulation   `json:"emulation,omitempty"`
	Summary       Summary      `json:"summary"`
	Cases         []CaseResult `json:"cases"`
	Notes         []string     `json:"notes"`
}

// Outcome is what a case check returns.
type Outcome struct {
	Passed  bool
	Skipped bool
	Detail  string
}

func pass(format string, args ...any) Outcome {
	return Outcome{Passed: true, Detail: fmt.Sprintf(format, args...)}
}
func fail(format string, args ...any) Outcome {
	return Outcome{Passed: false, Detail: fmt.Sprintf(format, args...)}
}
func skip(format string, args ...any) Outcome {
	return Outcome{Skipped: true, Detail: fmt.Sprintf(format, args...)}
}

type testEnv struct {
	SentinelPath    string
	SentinelContent string
	HostSHMID       int
	HostSHMErr      error
	scale           int
}

func (e *testEnv) timingScale() int {
	if e == nil || e.scale < 1 {
		return 1
	}
	return e.scale
}

// scaleRequestLimits multiplies only the wall-clock and CPU budgets by scale.
// Every other limit (memory, PIDs, file size, output size, CPU cores) is left
// untouched so resource-cap semantics stay identical.
func scaleRequestLimits(req *model.RunRequest, scale int) {
	if scale <= 1 || req == nil {
		return
	}
	lim := model.Limits{}
	if req.Limits != nil {
		lim = *req.Limits
	}
	if lim.TimeoutMS == 0 {
		lim.TimeoutMS = model.DefaultTimeoutMS
	}
	if lim.CPUMs == 0 {
		lim.CPUMs = model.DefaultCPUMs
	}
	lim.TimeoutMS *= scale
	lim.CPUMs *= scale
	req.Limits = &lim
}

type checkFunc func(res *model.Result) Outcome

type caseSpec struct {
	ID          string
	Title       string
	Category    string
	Attack      string
	Expected    string
	NeedsCgroup bool
	build       func(env *testEnv) (req *model.RunRequest, check checkFunc, skipReason string)
}

func pyQuote(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `'`, `\'`)
	return "'" + s + "'"
}

func randHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%x", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

func setupTestEnv() (*testEnv, func(), error) {
	dir, err := os.MkdirTemp("", "mayfly-security-*")
	if err != nil {
		return nil, nil, fmt.Errorf("create sentinel dir: %w", err)
	}
	content := "MAYFLY_HOST_SENTINEL_" + randHex(16) + "\n"
	path := filepath.Join(dir, "sentinel.txt")
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		os.RemoveAll(dir)
		return nil, nil, fmt.Errorf("write sentinel: %w", err)
	}
	abs, err := filepath.Abs(path)
	if err == nil {
		path = abs
	}
	env := &testEnv{SentinelPath: path, SentinelContent: content}
	env.HostSHMID, env.HostSHMErr = createHostSHM()
	cleanup := func() {
		if env.HostSHMID >= 0 && env.HostSHMErr == nil {
			removeHostSHM(env.HostSHMID)
		}
		_ = os.RemoveAll(dir)
	}
	return env, cleanup, nil
}

// createHostSHM creates a private SysV shared-memory segment on the host so
// the IPC-namespace test can prove that the sandbox does not see host IPC
// objects. It returns the shmid.
func createHostSHM() (int, error) {
	nr := uintptr(29) // SYS_shmget on amd64
	if runtime.GOARCH == "arm64" {
		nr = 194
	}
	// shmget(IPC_PRIVATE=0, 4096, IPC_CREAT|0600)
	r1, _, errno := syscall.Syscall(nr, 0, 4096, 01000|0600)
	if errno != 0 {
		return -1, errno
	}
	return int(r1), nil
}

func removeHostSHM(id int) {
	nr := uintptr(31) // SYS_shmctl on amd64
	if runtime.GOARCH == "arm64" {
		nr = 195
	}
	// shmctl(shmid, IPC_RMID=0, NULL)
	_, _, _ = syscall.Syscall(nr, uintptr(id), 0, 0)
}

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "...[truncated]"
}

// Run executes the full security suite sequentially and returns the report.
func Run(ctx context.Context, runner Runner, opts Options) (*Report, error) {
	if runner == nil {
		return nil, fmt.Errorf("security: runner is required")
	}
	if opts.Health == nil {
		return nil, fmt.Errorf("security: daemon health information is required")
	}
	scale := opts.EmulationScale
	if scale == 0 {
		scale = 1
	}
	if scale < 1 || scale > MaxEmulationScale {
		return nil, fmt.Errorf("security: emulation scale must be in [1, %d]", MaxEmulationScale)
	}
	env, cleanup, err := setupTestEnv()
	if err != nil {
		return nil, err
	}
	defer cleanup()
	env.scale = scale

	h := opts.Health
	osRel := readTrim("/proc/sys/kernel/osrelease")
	osVer := ""
	if b, err := os.ReadFile("/etc/os-release"); err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(line, "PRETTY_NAME=") {
				osVer = strings.Trim(strings.TrimPrefix(line, "PRETTY_NAME="), `"`)
			}
		}
	}
	wsl := strings.Contains(strings.ToLower(osRel), "microsoft") || strings.Contains(strings.ToLower(readTrim("/proc/version")), "microsoft")
	rep := &Report{
		SchemaVersion: SchemaVersion,
		MayflyVersion: model.Version,
		GeneratedAt:   time.Now().UTC().Format(time.RFC3339),
		Target:        opts.Target,
		Command:       opts.Command,
		Environment: Environment{
			OS: runtime.GOOS, OSVersion: osVer, Kernel: osRel, Arch: runtime.GOARCH, WSL: wsl,
			MayflyVersion: h.Version, Engine: h.Engine, Enforcement: h.Enforcement, CgroupRoot: h.CgroupRoot,
			CgroupReason: h.CgroupReason, Target: opts.Target, Rootfs: h.Rootfs, AlpineVersion: h.AlpineVersion,
			PythonVersion: h.PythonVersion, BashVersion: h.BashVersion, HelperSHA256: h.HelperSHA256,
		},
		Cases: []CaseResult{},
		Notes: []string{},
	}
	if scale > 1 {
		rep.Emulation = &Emulation{
			TimingScale: scale,
			Adaptations: []string{
				fmt.Sprintf("Wall-clock timeouts and CPU budgets requested by every case are multiplied by %d.", scale),
				fmt.Sprintf("Timing assertions (wall/CPU thresholds and the background-process run-time check) are multiplied by %d.", scale),
				fmt.Sprintf("Timing-dependent payload sleeps are multiplied by %d so the intended code path is reached.", scale),
				"Memory, PID, file-size and output-size limits, and all non-timing assertions, are unchanged.",
				"Timing-adapted results are supplementary emulation evidence only; they are not the standard security suite and are not comparable to native timings.",
			},
		}
		rep.Notes = append(rep.Notes,
			fmt.Sprintf("EMULATION-ADAPTED RUN: --emulation-scale=%d is active. This is NOT the standard security suite; see the emulation section for the exact adaptations.", scale))
	}
	rep.Notes = append(rep.Notes,
		"Each case executes real untrusted code inside a sandbox started by the engine under test; all verdicts come from the structured sandbox result.",
		"Skipped cases are not counted as passed. Cases marked cgroup are skipped when the daemon reports rlimit fallback, because precise PIDs/memory enforcement requires cgroup v2.",
		"Mayfly isolates with Linux namespaces, seccomp-bpf, pivot_root, capability dropping and cgroup v2 on the shared host kernel; it is not a hardware virtual machine.",
	)
	rep.Notes = append(rep.Notes, opts.Notes...)

	cases := builtinCases(env)
	for _, c := range cases {
		cr := CaseResult{ID: c.ID, Title: c.Title, Category: c.Category, Attack: c.Attack, Expected: c.Expected, ExitCode: -1}
		start := time.Now()
		if c.NeedsCgroup && h.Enforcement != "cgroupv2" {
			cr.Status = "skip"
			cr.Detail = fmt.Sprintf("requires cgroup v2 enforcement; daemon reports %q", h.Enforcement)
			cr.DurationMS = 0
			rep.Cases = append(rep.Cases, cr)
			continue
		}
		req, check, skipReason := c.build(env)
		if skipReason != "" {
			cr.Status = "skip"
			cr.Detail = skipReason
			rep.Cases = append(rep.Cases, cr)
			continue
		}
		if req == nil || check == nil {
			cr.Status = "fail"
			cr.Detail = "internal error: case did not build a request"
			rep.Cases = append(rep.Cases, cr)
			continue
		}
		if scale > 1 {
			cr.Adaptation = fmt.Sprintf("timing scale %dx applied to wall timeout, CPU budget, timing assertions, and timing-dependent payload sleeps where present", scale)
			scaleRequestLimits(req, scale)
		}
		res, err := runner.Run(ctx, req)
		cr.DurationMS = float64(time.Since(start).Microseconds()) / 1000.0
		if err != nil {
			cr.Status = "fail"
			cr.Detail = "runner error: " + err.Error()
			rep.Cases = append(rep.Cases, cr)
			continue
		}
		if res == nil {
			cr.Status = "fail"
			cr.Detail = "runner returned no result"
			rep.Cases = append(rep.Cases, cr)
			continue
		}
		cr.SandboxStatus = string(res.Status)
		cr.ExitCode = res.ExitCode
		cr.Signal = res.Signal
		cr.Reason = res.Reason
		cr.Error = res.Error
		cr.Stdout = clip(res.Stdout, 400)
		cr.Stderr = clip(res.Stderr, 400)
		t := res.Timings
		u := res.Usage
		cr.Timings = &t
		cr.Usage = &u
		out := check(res)
		switch {
		case out.Skipped:
			cr.Status = "skip"
		case out.Passed:
			cr.Status = "pass"
		default:
			cr.Status = "fail"
		}
		cr.Detail = out.Detail
		rep.Cases = append(rep.Cases, cr)
	}

	for _, c := range rep.Cases {
		rep.Summary.Total++
		switch c.Status {
		case "pass":
			rep.Summary.Passed++
		case "skip":
			rep.Summary.Skipped++
		default:
			rep.Summary.Failed++
		}
		if c.SandboxStatus == string(model.StatusBlocked) && c.Signal == 31 {
			rep.Summary.BlockedBySeccomp++
		}
	}
	switch {
	case rep.Summary.Failed == 0 && rep.Summary.Skipped == 0:
		rep.Result = "pass"
	case rep.Summary.Failed == 0:
		rep.Result = "pass_with_skips"
	default:
		rep.Result = "fail"
	}
	return rep, nil
}

func readTrim(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// WriteJSON writes the report as indented JSON.
func (r *Report) WriteJSON(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	return os.WriteFile(path, b, 0644)
}

// WriteMarkdown renders and writes the Markdown report.
func (r *Report) WriteMarkdown(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(r.Markdown()), 0644)
}
