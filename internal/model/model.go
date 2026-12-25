// Package model contains the wire types shared by the CLI, the daemon and the
// sandbox engine. Keeping them in one dependency-free package makes the HTTP
// API and the Go API identical.
package model

import (
	"fmt"
	"path"
	"sort"
	"strings"
)

// Version is the release version reported by the binary and stored in reports.
const Version = "0.1.0"

// Status is the normalized disposition of a sandbox execution.
type Status string

const (
	StatusOK            Status = "ok"             // exited with code 0
	StatusError         Status = "error"          // non-zero exit or non-policy signal
	StatusTimeout       Status = "timeout"        // wall-clock budget exhausted
	StatusCPULimit      Status = "cpu_limit"      // CPU-time budget exhausted
	StatusOOM           Status = "oom"            // memory limit hit
	StatusBlocked       Status = "blocked"        // killed by seccomp (SIGSYS)
	StatusCancelled     Status = "cancelled"      // caller went away or daemon stopped
	StatusInternalError Status = "internal_error" // sandbox setup failed
)

// Default and maximum budget values. Zero values in a request mean "use the
// default". Out-of-range values are rejected, never silently clamped.
const (
	DefaultTimeoutMS   = 5000
	MaxTimeoutMS       = 300000
	DefaultCPUMs       = 2000
	MaxCPUMs           = 120000
	DefaultCPUCores    = 1.0
	MaxCPUCores        = 8.0
	DefaultMemoryMB    = 128
	MinMemoryMB        = 16
	MaxMemoryMB        = 2048
	DefaultPids        = 32
	MaxPids            = 512
	DefaultOutputBytes = 1 << 20
	MaxOutputBytes     = 16 << 20
	DefaultFileBytes   = 16 << 20
	MaxFileBytes       = 64 << 20
	DefaultTmpfsMB     = 32
	MaxTmpfsMB         = 512
	MaxStdinBytes      = 4 << 20
	MaxFiles           = 64
	MaxInitialFileSize = 1 << 20
	MaxInitialFiles    = 4 << 20
	MaxEnvBytes        = 64 << 10
	MaxArgvBytes       = 64 << 10
)

// Limits is the complete per-sandbox resource budget.
type Limits struct {
	// TimeoutMS bounds wall-clock time from exec hand-off to process exit.
	TimeoutMS int `json:"timeout_ms"`
	// CPUMs bounds total CPU time consumed by every process in the sandbox.
	CPUMs int `json:"cpu_ms"`
	// CPUCores maps to cgroup v2 cpu.max (quota per 100ms period).
	CPUCores float64 `json:"cpu_cores"`
	// MemoryMB bounds RSS via cgroup v2 memory.max and address space via RLIMIT_AS.
	MemoryMB int `json:"memory_mb"`
	// Pids bounds tasks (threads + processes), not just processes.
	Pids int `json:"pids"`
	// OutputBytes is the per-stream stdout/stderr capture cap.
	OutputBytes int `json:"output_bytes"`
	// FileBytes is RLIMIT_FSIZE for a single file write.
	FileBytes int64 `json:"file_bytes"`
	// TmpfsMB sizes the /tmp tmpfs (and /dev/shm at one quarter).
	TmpfsMB int `json:"tmpfs_mb"`
}

// RunRequest is the input to POST /v1/run and to the library API.
type RunRequest struct {
	// Language is "python" or "bash" when Code is used. Aliases and shebang
	// detection are supported. Ignored when Command is set.
	Language string `json:"language,omitempty"`
	// Code is the snippet to evaluate with Language.
	Code string `json:"code,omitempty"`
	// Command runs an explicit argv inside the root filesystem instead of Code.
	Command []string `json:"command,omitempty"`
	// Stdin is fed to the process on fd 0.
	Stdin string `json:"stdin,omitempty"`
	// Env adds variables to a small, clean default environment. Host env never leaks.
	Env map[string]string `json:"env,omitempty"`
	// Files are seeded into the writable /work directory before execution.
	Files map[string]string `json:"files,omitempty"`
	// ExpectedStdout/ExpectedStderr, when non-nil, request unified diffs
	// (expected -> actual) and a boolean match in the result.
	ExpectedStdout *string `json:"expected_stdout,omitempty"`
	ExpectedStderr *string `json:"expected_stderr,omitempty"`
	// Limits overrides any budget; omitted fields use their defaults.
	Limits *Limits `json:"limits,omitempty"`
}

// Prepared is a validated, normalized request ready for execution.
type Prepared struct {
	Argv           []string
	Language       string
	Stdin          string
	Env            []string
	Files          map[string]string
	ExpectedStdout *string
	ExpectedStderr *string
	Limits         Limits
}

// ValidateAndNormalize applies defaults and validates every field. It does not
// touch the filesystem or the network.
func (r *RunRequest) ValidateAndNormalize() (*Prepared, error) {
	if r == nil {
		return nil, fmt.Errorf("empty request")
	}
	if len(r.Command) > 0 && r.Code != "" {
		return nil, fmt.Errorf("code and command are mutually exclusive")
	}
	if len(r.Command) == 0 && r.Code == "" {
		return nil, fmt.Errorf("either code or command is required")
	}
	p := &Prepared{ExpectedStdout: r.ExpectedStdout, ExpectedStderr: r.ExpectedStderr}

	// Budgets.
	lim := Limits{
		TimeoutMS: DefaultTimeoutMS, CPUMs: DefaultCPUMs, CPUCores: DefaultCPUCores,
		MemoryMB: DefaultMemoryMB, Pids: DefaultPids, OutputBytes: DefaultOutputBytes,
		FileBytes: DefaultFileBytes, TmpfsMB: DefaultTmpfsMB,
	}
	if r.Limits != nil {
		in := r.Limits
		if in.TimeoutMS != 0 {
			lim.TimeoutMS = in.TimeoutMS
		}
		if in.CPUMs != 0 {
			lim.CPUMs = in.CPUMs
		}
		if in.CPUCores != 0 {
			lim.CPUCores = in.CPUCores
		}
		if in.MemoryMB != 0 {
			lim.MemoryMB = in.MemoryMB
		}
		if in.Pids != 0 {
			lim.Pids = in.Pids
		}
		if in.OutputBytes != 0 {
			lim.OutputBytes = in.OutputBytes
		}
		if in.FileBytes != 0 {
			lim.FileBytes = in.FileBytes
		}
		if in.TmpfsMB != 0 {
			lim.TmpfsMB = in.TmpfsMB
		}
	}
	switch {
	case lim.TimeoutMS < 1 || lim.TimeoutMS > MaxTimeoutMS:
		return nil, fmt.Errorf("timeout_ms must be in [1, %d]", MaxTimeoutMS)
	case lim.CPUMs < 10 || lim.CPUMs > MaxCPUMs:
		return nil, fmt.Errorf("cpu_ms must be in [10, %d]", MaxCPUMs)
	case lim.CPUCores <= 0 || lim.CPUCores > MaxCPUCores:
		return nil, fmt.Errorf("cpu_cores must be in (0, %.1f]", MaxCPUCores)
	case lim.MemoryMB < MinMemoryMB || lim.MemoryMB > MaxMemoryMB:
		return nil, fmt.Errorf("memory_mb must be in [%d, %d]", MinMemoryMB, MaxMemoryMB)
	case lim.Pids < 1 || lim.Pids > MaxPids:
		return nil, fmt.Errorf("pids must be in [1, %d]", MaxPids)
	case lim.OutputBytes < 64 || lim.OutputBytes > MaxOutputBytes:
		return nil, fmt.Errorf("output_bytes must be in [64, %d]", MaxOutputBytes)
	case lim.FileBytes < 1<<10 || lim.FileBytes > MaxFileBytes:
		return nil, fmt.Errorf("file_bytes must be in [1024, %d]", MaxFileBytes)
	case lim.TmpfsMB < 1 || lim.TmpfsMB > MaxTmpfsMB:
		return nil, fmt.Errorf("tmpfs_mb must be in [1, %d]", MaxTmpfsMB)
	}
	p.Limits = lim

	// Payload / argv.
	if len(r.Stdin) > MaxStdinBytes {
		return nil, fmt.Errorf("stdin exceeds %d bytes", MaxStdinBytes)
	}
	p.Stdin = r.Stdin
	if len(r.Command) > 0 {
		if len(r.Command) > 64 {
			return nil, fmt.Errorf("command has too many arguments")
		}
		argvBytes := 0
		for i, a := range r.Command {
			if i == 0 && a == "" {
				return nil, fmt.Errorf("command[0] must not be empty")
			}
			if strings.ContainsRune(a, 0) {
				return nil, fmt.Errorf("command contains NUL byte")
			}
			argvBytes += len(a) + 1
		}
		if argvBytes > MaxArgvBytes {
			return nil, fmt.Errorf("command exceeds %d bytes", MaxArgvBytes)
		}
		p.Argv = append([]string(nil), r.Command...)
		p.Language = "command"
	} else {
		if strings.ContainsRune(r.Code, 0) {
			return nil, fmt.Errorf("code contains NUL byte")
		}
		lang := normalizeLanguage(r.Language, r.Code)
		if lang == "" {
			return nil, fmt.Errorf("unsupported language %q (use python or bash)", r.Language)
		}
		p.Language = lang
		switch lang {
		case "python":
			// -I: isolated (no user site, ignores PYTHON* env); -S: no site import;
			// -B: never write bytecode. Cuts startup and removes env influence.
			p.Argv = []string{"/usr/bin/python3", "-I", "-S", "-B", "-c", r.Code}
		case "bash":
			p.Argv = []string{"/bin/bash", "--noprofile", "--norc", "-c", r.Code}
		}
	}

	// Environment: clean defaults plus allowlisted caller additions.
	env := map[string]string{
		"PATH":       "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
		"HOME":       "/tmp",
		"TMPDIR":     "/tmp",
		"LANG":       "C.UTF-8",
		"LC_ALL":     "C.UTF-8",
		"TERM":       "dumb",
		"MAYFLY":     "1",
		"MAYFLY_CWD": "/work",
	}
	envBytes := 0
	for k, v := range env {
		envBytes += len(k) + len(v) + 2
	}
	for k, v := range r.Env {
		if !validEnvKey(k) {
			return nil, fmt.Errorf("invalid env key %q", k)
		}
		if strings.ContainsRune(v, 0) || strings.ContainsRune(k, 0) {
			return nil, fmt.Errorf("env %q contains NUL byte", k)
		}
		// These would let a caller weaken interpreter isolation or inject host
		// libraries; they are dropped rather than trusted.
		switch k {
		case "LD_PRELOAD", "LD_LIBRARY_PATH", "LD_AUDIT", "BASH_ENV", "ENV", "PYTHONPATH",
			"PYTHONHOME", "PYTHONSTARTUP", "PYTHONINSPECT", "GCONV_PATH", "LOCPATH", "HOSTALIASES":
			continue
		}
		env[k] = v
		envBytes += len(k) + len(v) + 2
	}
	if envBytes > MaxEnvBytes {
		return nil, fmt.Errorf("environment exceeds %d bytes", MaxEnvBytes)
	}
	keys := make([]string, 0, len(env))
	for k := range env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		p.Env = append(p.Env, k+"="+env[k])
	}

	// Initial workspace files.
	if len(r.Files) > MaxFiles {
		return nil, fmt.Errorf("too many files (max %d)", MaxFiles)
	}
	p.Files = make(map[string]string, len(r.Files))
	total := 0
	for name, content := range r.Files {
		if strings.ContainsRune(name, 0) {
			return nil, fmt.Errorf("file name contains NUL byte")
		}
		if strings.ContainsRune(name, '\\') {
			return nil, fmt.Errorf("file name %q must use forward slashes", name)
		}
		if strings.HasPrefix(name, "/") {
			return nil, fmt.Errorf("file name %q must be relative to /work", name)
		}
		clean := path.Clean(name)
		if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
			return nil, fmt.Errorf("file name %q escapes /work", name)
		}
		if len(clean) > 1024 {
			return nil, fmt.Errorf("file name too long")
		}
		if _, dup := p.Files[clean]; dup {
			return nil, fmt.Errorf("duplicate file name %q", clean)
		}
		if len(content) > MaxInitialFileSize {
			return nil, fmt.Errorf("file %q exceeds %d bytes", clean, MaxInitialFileSize)
		}
		total += len(content)
		if total > MaxInitialFiles {
			return nil, fmt.Errorf("initial files exceed %d bytes total", MaxInitialFiles)
		}
		p.Files[clean] = content
	}

	if r.ExpectedStdout != nil && len(*r.ExpectedStdout) > MaxStdinBytes {
		return nil, fmt.Errorf("expected_stdout is too large")
	}
	if r.ExpectedStderr != nil && len(*r.ExpectedStderr) > MaxStdinBytes {
		return nil, fmt.Errorf("expected_stderr is too large")
	}
	return p, nil
}

func normalizeLanguage(lang, code string) string {
	l := strings.ToLower(strings.TrimSpace(lang))
	switch l {
	case "py", "python", "python3", "python3.14":
		return "python"
	case "sh", "bash", "shell", "bash5":
		return "bash"
	case "":
		if strings.HasPrefix(code, "#!") {
			first := code
			if i := strings.IndexByte(first, '\n'); i >= 0 {
				first = first[:i]
			}
			first = strings.ToLower(first)
			if strings.Contains(first, "python") {
				return "python"
			}
			if strings.Contains(first, "bash") || strings.Contains(first, "/sh") {
				return "bash"
			}
		}
		return "bash"
	}
	return ""
}

func validEnvKey(k string) bool {
	if k == "" || len(k) > 128 {
		return false
	}
	for i := 0; i < len(k); i++ {
		c := k[i]
		if c == '=' {
			return false
		}
		if i == 0 {
			if !(c == '_' || (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')) {
				return false
			}
		} else if !(c == '_' || (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9')) {
			return false
		}
	}
	return true
}

// TextDiff is a structured stdout/stderr comparison.
type TextDiff struct {
	Provided bool   `json:"provided"`
	Match    bool   `json:"match"`
	Unified  string `json:"unified,omitempty"`
}

// Diffs bundles the optional stream comparisons.
type Diffs struct {
	Stdout TextDiff `json:"stdout"`
	Stderr TextDiff `json:"stderr"`
}

// FileDiff describes one added, modified or deleted file under /work.
type FileDiff struct {
	Path          string `json:"path"`
	Change        string `json:"change"` // added | modified | deleted
	Binary        bool   `json:"binary,omitempty"`
	Size          int64  `json:"size"`
	Mode          string `json:"mode,omitempty"`
	SHA256        string `json:"sha256,omitempty"`
	UnifiedDiff   string `json:"unified_diff,omitempty"`
	DiffTruncated bool   `json:"diff_truncated,omitempty"`
}

// Timings and Usage are always populated, even for failed sandboxes.
type Timings struct {
	QueueUS     int64 `json:"queue_us"`
	SpawnUS     int64 `json:"spawn_us"`
	ColdStartUS int64 `json:"cold_start_us"`
	ExecUS      int64 `json:"exec_us"`
	RunUS       int64 `json:"run_us"`
	CleanupUS   int64 `json:"cleanup_us"`
	TotalUS     int64 `json:"total_us"`
}

type Usage struct {
	CPUMs           float64 `json:"cpu_ms"`
	PeakMemoryBytes int64   `json:"peak_memory_bytes"`
	PeakPids        int     `json:"peak_pids"`
	OOMKilled       bool    `json:"oom_killed"`
	Enforcement     string  `json:"enforcement"` // cgroupv2 | rlimit
}

type Isolation struct {
	Engine         string `json:"engine"`
	UserNS         bool   `json:"user_ns"`
	MountNS        bool   `json:"mount_ns"`
	PIDNS          bool   `json:"pid_ns"`
	NetNS          bool   `json:"net_ns"`
	IPCNS          bool   `json:"ipc_ns"`
	UTSNS          bool   `json:"uts_ns"`
	Seccomp        bool   `json:"seccomp"`
	NoNewPrivs     bool   `json:"no_new_privs"`
	ReadOnlyRoot   bool   `json:"read_only_root"`
	NetworkBlocked bool   `json:"network_blocked"`
	Cgroup         bool   `json:"cgroup"`
}

// Result is the structured response from POST /v1/run.
type Result struct {
	ID              string     `json:"id"`
	Status          Status     `json:"status"`
	ExitCode        int        `json:"exit_code"`
	Signal          int        `json:"signal,omitempty"`
	Reason          string     `json:"reason,omitempty"`
	Stdout          string     `json:"stdout"`
	Stderr          string     `json:"stderr"`
	StdoutTruncated bool       `json:"stdout_truncated"`
	StderrTruncated bool       `json:"stderr_truncated"`
	Diffs           Diffs      `json:"diffs"`
	Files           []FileDiff `json:"files,omitempty"`
	Timings         Timings    `json:"timings"`
	Usage           Usage      `json:"usage"`
	Isolation       Isolation  `json:"isolation"`
	Limits          Limits     `json:"limits"`
	Language        string     `json:"language,omitempty"`
	Error           string     `json:"error,omitempty"`
}

// HealthResponse is returned by GET /v1/health.
type HealthResponse struct {
	Version        string `json:"version"`
	Status         string `json:"status"`
	Engine         string `json:"engine"`
	Rootfs         string `json:"rootfs"`
	RootfsReady    bool   `json:"rootfs_ready"`
	Python         string `json:"python,omitempty"`
	Bash           string `json:"bash,omitempty"`
	AlpineVersion  string `json:"alpine_version,omitempty"`
	PythonVersion  string `json:"python_version,omitempty"`
	BashVersion    string `json:"bash_version,omitempty"`
	Enforcement    string `json:"enforcement"` // cgroupv2 | rlimit
	CgroupRoot     string `json:"cgroup_root,omitempty"`
	CgroupReason   string `json:"cgroup_reason,omitempty"`
	MaxConcurrency int    `json:"max_concurrency"`
	Active         int64  `json:"active"`
	Queued         int64  `json:"queued"`
	UptimeSeconds  int64  `json:"uptime_seconds"`
	HelperSHA256   string `json:"helper_sha256,omitempty"`
}
