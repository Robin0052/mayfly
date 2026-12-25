// Package bench implements Mayfly's reproducible performance benchmark. It
// drives a live daemon over its real HTTP API (Unix socket or TCP) and emits a
// JSON report plus a human-readable Markdown rendering.
//
// Two distinct things are measured and never conflated:
//
//   - Cold start: Engine Timings.ColdStartUS, i.e. dispatch (after queueing)
//     until the helper has finished namespace/mount/seccomp setup, the cgroup
//     is armed, and the parent is about to release the payload (the "G" byte).
//   - End-to-end latency: what a client observes for a complete request,
//     including transport, queueing, execution and artifact diffing. Under
//     load it is reported separately as client RTT and server total time.
package bench

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"mayfly/internal/model"
	"mayfly/internal/server"
)

// SchemaVersion identifies the JSON report layout.
const SchemaVersion = "mayfly.bench.v1"

// Default configuration. The load phase runs 500 live code evaluations with
// 500-way concurrency, split evenly between Bash and Python by default.
const (
	DefaultRequests    = 500
	DefaultConcurrency = 500
	DefaultWarmup      = 10
	DefaultColdSamples = 200
	DefaultMode        = "mixed"
	DefaultTargetMS    = 50.0
	// Load-phase evaluations get a generous wall-clock budget so that 500-way
	// oversubscription on a small host does not turn CPU starvation into
	// policy timeouts. The budget is recorded in the report.
	DefaultLoadTimeoutMS = 60000
)

const (
	bashColdCode   = `printf 'cold-bash\n'`
	pythonColdCode = `print("cold-python")`
	bashWarmCode   = `printf 'warm-bash\n'`
	pythonWarmCode = `print('warm-python')`
	bashLoadCode   = "v=$(cat data.txt)\nprintf 'bash:%s\\n' \"$v\"\nprintf 'warn:%s\\n' \"$v\" >&2\nprintf '%s\\n' \"$v\" > result.txt\n"
	pythonLoadCode = "import sys\nv = open('data.txt').read().strip()\nprint('python:' + v)\nprint('warn:' + v, file=sys.stderr)\nopen('result.txt', 'w').write(v + '\\n')\n"
)

var artifactSHA = func() string {
	sum := sha256.Sum256([]byte("mayfly\n"))
	return hex.EncodeToString(sum[:])
}()

// Options configures a benchmark run.
type Options struct {
	Requests      int
	Concurrency   int
	Warmup        int
	ColdSamples   int
	Mode          string // mixed | bash | python
	TargetMS      float64
	LoadTimeoutMS int
	Command       string
	Notes         []string
}

// Config is the normalized configuration recorded in the report.
type Config struct {
	Requests      int     `json:"requests"`
	Concurrency   int     `json:"concurrency"`
	Warmup        int     `json:"warmup"`
	ColdSamples   int     `json:"cold_samples"`
	Mode          string  `json:"mode"`
	TargetMS      float64 `json:"target_ms"`
	LoadTimeoutMS int     `json:"load_timeout_ms"`
	Command       string  `json:"command,omitempty"`
}

// Environment describes the machine and daemon under test.
type Environment struct {
	Hostname         string `json:"hostname"`
	OS               string `json:"os"`
	OSVersion        string `json:"os_version,omitempty"`
	Kernel           string `json:"kernel,omitempty"`
	Arch             string `json:"arch"`
	CPUModel         string `json:"cpu_model,omitempty"`
	CPUs             int    `json:"cpus"`
	MemoryTotalBytes uint64 `json:"memory_total_bytes,omitempty"`
	WSL              bool   `json:"wsl"`
	Virtualization   string `json:"virtualization"`
	GoVersion        string `json:"go_version"`
	MayflyVersion    string `json:"mayfly_version"`
	Engine           string `json:"engine"`
	Enforcement      string `json:"enforcement"`
	CgroupRoot       string `json:"cgroup_root,omitempty"`
	CgroupReason     string `json:"cgroup_reason,omitempty"`
	Target           string `json:"target"`
	Rootfs           string `json:"rootfs"`
	AlpineVersion    string `json:"alpine_version,omitempty"`
	PythonVersion    string `json:"python_package_version,omitempty"`
	BashVersion      string `json:"bash_package_version,omitempty"`
	HelperSHA256     string `json:"helper_sha256,omitempty"`
	MaxConcurrency   int    `json:"max_concurrency"`
}

// ColdStartReport contains isolated, sequential cold-start measurements.
type ColdStartReport struct {
	TargetMS        float64 `json:"target_ms"`
	MeetsTarget     bool    `json:"meets_target"`
	AllSucceeded    bool    `json:"all_succeeded"`
	Bash            Series  `json:"bash"`
	Python          Series  `json:"python"`
	Combined        Series  `json:"combined"`
	ServerTotal     Series  `json:"combined_server_total"`
	ClientRTT       Series  `json:"combined_client_rtt"`
	BashSucceeded   int     `json:"bash_succeeded"`
	PythonSucceeded int     `json:"python_succeeded"`
}

// WarmupReport summarizes untimed warmup requests.
type WarmupReport struct {
	Count     int      `json:"count"`
	Succeeded int      `json:"succeeded"`
	Failed    int      `json:"failed"`
	Failures  []string `json:"failures,omitempty"`
}

// LoadFailure captures one failed request from the concurrent load phase.
type LoadFailure struct {
	Index    int    `json:"index"`
	Language string `json:"language"`
	Status   string `json:"status"`
	Error    string `json:"error"`
}

// LoadSample is the raw per-request record for the load phase.
type LoadSample struct {
	Index       int     `json:"index"`
	Language    string  `json:"language"`
	OK          bool    `json:"ok"`
	Status      string  `json:"status"`
	ExitCode    int     `json:"exit_code"`
	Enforcement string  `json:"enforcement,omitempty"`
	ClientMS    float64 `json:"client_ms"`
	QueueUS     int64   `json:"queue_us"`
	SpawnUS     int64   `json:"spawn_us"`
	ColdStartUS int64   `json:"cold_start_us"`
	ExecUS      int64   `json:"exec_us"`
	RunUS       int64   `json:"run_us"`
	CleanupUS   int64   `json:"cleanup_us"`
	TotalUS     int64   `json:"total_us"`
	Error       string  `json:"error,omitempty"`
}

// LoadReport contains the concurrent load measurements.
type LoadReport struct {
	Mode           string        `json:"mode"`
	Requests       int           `json:"requests"`
	LoadTimeoutMS  int           `json:"load_timeout_ms"`
	Concurrency    int           `json:"concurrency"`
	Workers        int           `json:"workers"`
	BashRequests   int           `json:"bash_requests"`
	PythonRequests int           `json:"python_requests"`
	Succeeded      int           `json:"succeeded"`
	Failed         int           `json:"failed"`
	AllSucceeded   bool          `json:"all_succeeded"`
	WallSeconds    float64       `json:"wall_seconds"`
	ThroughputRPS  float64       `json:"throughput_rps"`
	ClientRTT      Series        `json:"client_rtt"`
	QueueWait      Series        `json:"queue_wait"`
	ColdStart      Series        `json:"cold_start"`
	Exec           Series        `json:"exec"`
	Run            Series        `json:"run"`
	ServerTotal    Series        `json:"server_total"`
	Failures       []LoadFailure `json:"failures"`
	Samples        []LoadSample  `json:"samples"`
}

// Report is the complete benchmark result stored as JSON and rendered as
// Markdown.
type Report struct {
	SchemaVersion string          `json:"schema_version"`
	MayflyVersion string          `json:"mayfly_version"`
	GeneratedAt   string          `json:"generated_at"`
	Result        string          `json:"result"` // pass | fail
	TargetMS      float64         `json:"target_ms"`
	Config        Config          `json:"config"`
	Environment   Environment     `json:"environment"`
	ColdStart     ColdStartReport `json:"cold_start"`
	Warmup        WarmupReport    `json:"warmup"`
	Load          LoadReport      `json:"load"`
	DaemonStats   map[string]any  `json:"daemon_stats_after,omitempty"`
	Failures      []string        `json:"failures"`
	Notes         []string        `json:"notes"`
}

// NormalizeOptions applies defaults and validates option ranges.
func NormalizeOptions(o Options) (Options, error) {
	if o.Requests == 0 {
		o.Requests = DefaultRequests
	}
	if o.Concurrency == 0 {
		o.Concurrency = DefaultConcurrency
	}
	if o.ColdSamples == 0 {
		o.ColdSamples = DefaultColdSamples
	}
	if o.Mode == "" {
		o.Mode = DefaultMode
	}
	if o.TargetMS == 0 {
		o.TargetMS = DefaultTargetMS
	}
	if o.LoadTimeoutMS == 0 {
		o.LoadTimeoutMS = DefaultLoadTimeoutMS
	}
	switch o.Mode {
	case "mixed", "bash", "python":
	default:
		return o, fmt.Errorf("invalid mode %q (use mixed, bash or python)", o.Mode)
	}
	if o.Requests < 1 || o.Requests > 100000 {
		return o, fmt.Errorf("requests must be in [1, 100000]")
	}
	if o.Concurrency < 1 || o.Concurrency > 4096 {
		return o, fmt.Errorf("concurrency must be in [1, 4096]")
	}
	if o.Warmup < 0 || o.Warmup > 1000 {
		return o, fmt.Errorf("warmup must be in [0, 1000]")
	}
	if o.ColdSamples < 2 || o.ColdSamples > 100000 {
		return o, fmt.Errorf("cold-samples must be in [2, 100000]")
	}
	if o.TargetMS <= 0 || o.TargetMS > 60000 {
		return o, fmt.Errorf("target-ms must be in (0, 60000]")
	}
	if o.LoadTimeoutMS < 1 || o.LoadTimeoutMS > model.MaxTimeoutMS {
		return o, fmt.Errorf("load-timeout-ms must be in [1, %d]", model.MaxTimeoutMS)
	}
	return o, nil
}

func langFor(i int, mode string) string {
	switch mode {
	case "bash":
		return "bash"
	case "python":
		return "python"
	default:
		if i%2 == 0 {
			return "bash"
		}
		return "python"
	}
}

func coldRequest(lang, wantOut string) *model.RunRequest {
	code := bashColdCode
	if lang == "python" {
		code = pythonColdCode
	}
	if wantOut == "warm" {
		if lang == "python" {
			code = pythonWarmCode
		} else {
			code = bashWarmCode
		}
	}
	exp := "cold-" + lang + "\n"
	if wantOut == "warm" {
		exp = "warm-" + lang + "\n"
	}
	return &model.RunRequest{Language: lang, Code: code, ExpectedStdout: &exp}
}

func loadRequest(lang string, timeoutMS int) (*model.RunRequest, string) {
	if lang == "python" {
		expOut := "python:mayfly\n"
		expErr := "warn:mayfly\n"
		return &model.RunRequest{
			Language:       "python",
			Code:           pythonLoadCode,
			Files:          map[string]string{"data.txt": "mayfly\n"},
			ExpectedStdout: &expOut,
			ExpectedStderr: &expErr,
			Limits:         &model.Limits{TimeoutMS: timeoutMS},
		}, expOut
	}
	expOut := "bash:mayfly\n"
	expErr := "warn:mayfly\n"
	return &model.RunRequest{
		Language:       "bash",
		Code:           bashLoadCode,
		Files:          map[string]string{"data.txt": "mayfly\n"},
		ExpectedStdout: &expOut,
		ExpectedStderr: &expErr,
		Limits:         &model.Limits{TimeoutMS: timeoutMS},
	}, expOut
}

func validateIsolation(res *model.Result, wantCgroup bool) []string {
	var errs []string
	iso := res.Isolation
	if iso.Engine != "mayfly-ns-seccomp" {
		errs = append(errs, fmt.Sprintf("unexpected engine %q", iso.Engine))
	}
	for name, ok := range map[string]bool{
		"user_ns": iso.UserNS, "mount_ns": iso.MountNS, "pid_ns": iso.PIDNS, "net_ns": iso.NetNS,
		"ipc_ns": iso.IPCNS, "uts_ns": iso.UTSNS, "seccomp": iso.Seccomp, "no_new_privs": iso.NoNewPrivs,
		"read_only_root": iso.ReadOnlyRoot, "network_blocked": iso.NetworkBlocked,
	} {
		if !ok {
			errs = append(errs, "isolation flag "+name+" is false")
		}
	}
	wantMode := "rlimit"
	if wantCgroup {
		wantMode = "cgroupv2"
		if !iso.Cgroup {
			errs = append(errs, "isolation cgroup flag is false")
		}
	}
	if res.Usage.Enforcement != wantMode {
		errs = append(errs, fmt.Sprintf("enforcement=%q, want %q", res.Usage.Enforcement, wantMode))
	}
	return errs
}

func validateColdResult(res *model.Result, lang, wantOut string, wantCgroup bool) []string {
	errs := validateIsolation(res, wantCgroup)
	if res.Status != model.StatusOK {
		errs = append(errs, fmt.Sprintf("status=%s error=%q", res.Status, res.Error))
	}
	if res.ExitCode != 0 {
		errs = append(errs, fmt.Sprintf("exit_code=%d", res.ExitCode))
	}
	if res.Language != lang {
		errs = append(errs, fmt.Sprintf("language=%q, want %q", res.Language, lang))
	}
	if res.Stdout != wantOut {
		errs = append(errs, fmt.Sprintf("stdout=%q, want %q", truncate(res.Stdout, 120), wantOut))
	}
	if res.Stderr != "" {
		errs = append(errs, fmt.Sprintf("stderr=%q, want empty", truncate(res.Stderr, 120)))
	}
	if !res.Diffs.Stdout.Provided || !res.Diffs.Stdout.Match {
		errs = append(errs, "expected_stdout diff not provided or not matching")
	}
	if res.Timings.ColdStartUS <= 0 {
		errs = append(errs, "cold_start_us is not positive")
	}
	return errs
}

func validateLoadResult(res *model.Result, lang, wantOut string, wantCgroup bool) []string {
	errs := validateIsolation(res, wantCgroup)
	if res.Status != model.StatusOK {
		errs = append(errs, fmt.Sprintf("status=%s error=%q", res.Status, res.Error))
	}
	if res.ExitCode != 0 {
		errs = append(errs, fmt.Sprintf("exit_code=%d", res.ExitCode))
	}
	if res.Language != lang {
		errs = append(errs, fmt.Sprintf("language=%q, want %q", res.Language, lang))
	}
	if res.Stdout != wantOut {
		errs = append(errs, fmt.Sprintf("stdout=%q, want %q", truncate(res.Stdout, 120), wantOut))
	}
	if res.Stderr != "warn:mayfly\n" {
		errs = append(errs, fmt.Sprintf("stderr=%q, want %q", truncate(res.Stderr, 120), "warn:mayfly\n"))
	}
	if !res.Diffs.Stdout.Provided || !res.Diffs.Stdout.Match {
		errs = append(errs, "stdout diff not provided or mismatch")
	}
	if !res.Diffs.Stderr.Provided || !res.Diffs.Stderr.Match {
		errs = append(errs, "stderr diff not provided or mismatch")
	}
	found := false
	for _, f := range res.Files {
		if f.Path != "result.txt" {
			continue
		}
		found = true
		if f.Change != "added" {
			errs = append(errs, fmt.Sprintf("artifact change=%q, want added", f.Change))
		}
		if f.Mode != "file" || f.Binary {
			errs = append(errs, fmt.Sprintf("artifact mode=%q binary=%v", f.Mode, f.Binary))
		}
		if f.SHA256 != artifactSHA {
			errs = append(errs, "artifact sha256 mismatch")
		}
		if f.UnifiedDiff == "" {
			errs = append(errs, "artifact unified_diff is empty")
		}
	}
	if !found {
		errs = append(errs, "artifact result.txt missing from files")
	}
	if len(res.Files) != 1 {
		errs = append(errs, fmt.Sprintf("unexpected artifact count %d (want 1)", len(res.Files)))
	}
	if res.Timings.ColdStartUS <= 0 {
		errs = append(errs, "cold_start_us is not positive")
	}
	return errs
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

func formatErrs(errs []string) string { return strings.Join(errs, "; ") }

// Run executes warmup, isolated cold-start sampling and the concurrent load
// phase against a live daemon, then assembles the report.
func Run(ctx context.Context, client *server.Client, target string, opts Options) (*Report, error) {
	opts, err := NormalizeOptions(opts)
	if err != nil {
		return nil, err
	}
	health, err := client.Health(ctx)
	if err != nil {
		return nil, fmt.Errorf("daemon health check failed: %w", err)
	}
	if !health.RootfsReady {
		return nil, fmt.Errorf("daemon reports rootfs is not ready at %s", health.Rootfs)
	}
	wantCgroup := health.Enforcement == "cgroupv2"

	env := collectEnvironment(target, health, health.Engine)
	report := &Report{
		SchemaVersion: SchemaVersion,
		MayflyVersion: model.Version,
		GeneratedAt:   time.Now().UTC().Format(time.RFC3339),
		TargetMS:      opts.TargetMS,
		Config: Config{
			Requests: opts.Requests, Concurrency: opts.Concurrency, Warmup: opts.Warmup,
			ColdSamples: opts.ColdSamples, Mode: opts.Mode, TargetMS: opts.TargetMS,
			LoadTimeoutMS: opts.LoadTimeoutMS, Command: opts.Command,
		},
		Environment: env,
		Failures:    []string{},
	}
	addFailure := func(format string, args ...any) {
		report.Failures = append(report.Failures, fmt.Sprintf(format, args...))
	}

	// Phase 1: warmup (untimed; excluded from reported series).
	report.Warmup = runWarmup(ctx, client, opts.Warmup, wantCgroup, &report.Failures)

	// Phase 2: isolated, sequential cold-start sampling.
	var bashUS, pyUS, bashTotalUS, pyTotalUS []int64
	var clientRTTUS []int64
	cold := &report.ColdStart
	cold.TargetMS = opts.TargetMS
	for i := 0; i < opts.ColdSamples; i++ {
		lang := "bash"
		if i%2 == 1 {
			lang = "python"
		}
		req := coldRequest(lang, "cold")
		res, rtt, err := client.Run(ctx, req)
		if err != nil {
			addFailure("cold sample %d (%s): %v", i, lang, err)
			continue
		}
		want := "cold-" + lang + "\n"
		if errs := validateColdResult(res, lang, want, wantCgroup); len(errs) > 0 {
			addFailure("cold sample %d (%s): %s", i, lang, formatErrs(errs))
			continue
		}
		us := res.Timings.ColdStartUS
		clientRTTUS = append(clientRTTUS, rtt.Microseconds())
		if lang == "bash" {
			cold.BashSucceeded++
			bashUS = append(bashUS, us)
			bashTotalUS = append(bashTotalUS, res.Timings.TotalUS-res.Timings.QueueUS)
		} else {
			cold.PythonSucceeded++
			pyUS = append(pyUS, us)
			pyTotalUS = append(pyTotalUS, res.Timings.TotalUS-res.Timings.QueueUS)
		}
	}
	cold.Bash = NewSeriesFromUS(bashUS)
	cold.Python = NewSeriesFromUS(pyUS)
	cold.Combined = NewSeriesFromUS(append(append([]int64(nil), bashUS...), pyUS...))
	cold.ServerTotal = NewSeriesFromUS(append(append([]int64(nil), bashTotalUS...), pyTotalUS...))
	cold.ClientRTT = NewSeriesFromUS(clientRTTUS)
	cold.AllSucceeded = cold.BashSucceeded+cold.PythonSucceeded == opts.ColdSamples
	cold.MeetsTarget = cold.AllSucceeded && cold.Combined.P99MS <= opts.TargetMS &&
		cold.Bash.P99MS <= opts.TargetMS && cold.Python.P99MS <= opts.TargetMS
	if !cold.MeetsTarget {
		addFailure("cold-start target not met: p99 bash=%.3fms python=%.3fms combined=%.3fms target=%.3fms (succeeded %d/%d)",
			cold.Bash.P99MS, cold.Python.P99MS, cold.Combined.P99MS, opts.TargetMS, cold.BashSucceeded+cold.PythonSucceeded, opts.ColdSamples)
	}

	// Phase 3: live concurrent load.
	load, loadFailures := runLoad(ctx, client, opts, wantCgroup)
	report.Load = load
	report.Failures = append(report.Failures, loadFailures...)
	if !load.AllSucceeded {
		addFailure("load phase: %d of %d requests failed validation", load.Failed, load.Requests)
	}

	if stats, err := client.Stats(ctx); err == nil {
		report.DaemonStats = stats
	}

	report.Notes = []string{
		"ColdStartUS is measured inside the running daemon: from dispatch after queue acquisition until the helper reports READY and the cgroup is armed, immediately before the payload is released. It excludes HTTP transport, queue wait and payload execution.",
		fmt.Sprintf("The load phase sent %d live code evaluations with %d-way offered concurrency; each request was given an explicit wall-clock budget of %d ms (recorded as config.load_timeout_ms), and every result was validated for status, exit code, exact stdout/stderr, matching expected-output diffs, the /work artifact diff and isolation metadata.", opts.Requests, opts.Concurrency, opts.LoadTimeoutMS),
		"Concurrent load numbers are server-side timings plus client-observed round trips; queue wait and HTTP/scheduling overhead are included in client RTT and server total, and excluded from cold start.",
		"Percentiles are exact nearest-rank values over the raw samples in this report; histograms are exact bucket counts over the same samples.",
	}
	if env.WSL {
		report.Notes = append(report.Notes, "The reported host is a WSL2 Linux VM sharing the Windows kernel; it is not bare-metal Linux. The cgroup/enforcement mode actually in use is recorded under environment.enforcement.")
	}
	report.Notes = append(report.Notes, opts.Notes...)

	switch {
	case len(report.Failures) == 0 && cold.MeetsTarget && load.AllSucceeded:
		report.Result = "pass"
	default:
		report.Result = "fail"
	}
	return report, nil
}

func runWarmup(ctx context.Context, client *server.Client, count int, wantCgroup bool, failures *[]string) WarmupReport {
	w := WarmupReport{Count: count}
	for i := 0; i < count; i++ {
		lang := "bash"
		if i%2 == 1 {
			lang = "python"
		}
		res, _, err := client.Run(ctx, coldRequest(lang, "warm"))
		if err != nil {
			w.Failed++
			msg := fmt.Sprintf("warmup %d (%s): %v", i, lang, err)
			w.Failures = append(w.Failures, msg)
			*failures = append(*failures, msg)
			continue
		}
		if errs := validateColdResult(res, lang, "warm-"+lang+"\n", wantCgroup); len(errs) > 0 {
			w.Failed++
			msg := fmt.Sprintf("warmup %d (%s): %s", i, lang, formatErrs(errs))
			w.Failures = append(w.Failures, msg)
			*failures = append(*failures, msg)
			continue
		}
		w.Succeeded++
	}
	return w
}

func runLoad(ctx context.Context, client *server.Client, opts Options, wantCgroup bool) (LoadReport, []string) {
	workers := opts.Concurrency
	if workers > opts.Requests {
		workers = opts.Requests
	}
	rep := LoadReport{
		Mode: opts.Mode, Requests: opts.Requests, LoadTimeoutMS: opts.LoadTimeoutMS,
		Concurrency: opts.Concurrency, Workers: workers,
		Failures: []LoadFailure{}, Samples: make([]LoadSample, opts.Requests),
	}
	for i := 0; i < opts.Requests; i++ {
		if langFor(i, opts.Mode) == "bash" {
			rep.BashRequests++
		} else {
			rep.PythonRequests++
		}
	}

	type job struct {
		idx  int
		lang string
	}
	jobs := make(chan job)
	ready := make(chan struct{}, workers)
	start := make(chan struct{})
	var wg sync.WaitGroup
	var okCount int64

	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ready <- struct{}{}
			<-start
			for j := range jobs {
				req, wantOut := loadRequest(j.lang, opts.LoadTimeoutMS)
				t0 := time.Now()
				res, rtt, err := client.Run(ctx, req)
				sample := LoadSample{
					Index: j.idx, Language: j.lang, Status: string(model.StatusInternalError),
					ClientMS: RoundMS(float64(rtt.Microseconds()) / 1000.0),
				}
				if err != nil {
					sample.Error = err.Error()
					if res != nil {
						sample.Status = string(res.Status)
					}
					rep.Samples[j.idx] = sample
					continue
				}
				sample.Status = string(res.Status)
				sample.ExitCode = res.ExitCode
				sample.Enforcement = res.Usage.Enforcement
				sample.QueueUS = res.Timings.QueueUS
				sample.SpawnUS = res.Timings.SpawnUS
				sample.ColdStartUS = res.Timings.ColdStartUS
				sample.ExecUS = res.Timings.ExecUS
				sample.RunUS = res.Timings.RunUS
				sample.CleanupUS = res.Timings.CleanupUS
				sample.TotalUS = res.Timings.TotalUS
				// rtt is the HTTP round trip; t0-based wall is a sanity backstop.
				if rtt <= 0 {
					rtt = time.Since(t0)
					sample.ClientMS = RoundMS(float64(rtt.Microseconds()) / 1000.0)
				}
				errs := validateLoadResult(res, j.lang, wantOut, wantCgroup)
				if len(errs) == 0 {
					sample.OK = true
					atomic.AddInt64(&okCount, 1)
				} else {
					sample.Error = formatErrs(errs)
				}
				rep.Samples[j.idx] = sample
			}
		}()
	}
	for i := 0; i < workers; i++ {
		<-ready
	}
	go func() {
		for i := 0; i < opts.Requests; i++ {
			jobs <- job{idx: i, lang: langFor(i, opts.Mode)}
		}
		close(jobs)
	}()
	startTime := time.Now()
	close(start)
	wg.Wait()
	wall := time.Since(startTime)

	rep.Succeeded = int(okCount)
	rep.Failed = opts.Requests - rep.Succeeded
	rep.AllSucceeded = rep.Failed == 0
	for _, s := range rep.Samples {
		if !s.OK {
			rep.Failures = append(rep.Failures, LoadFailure{
				Index: s.Index, Language: s.Language, Status: s.Status, Error: s.Error,
			})
		}
	}
	rep.WallSeconds = math.Round(float64(wall.Microseconds())/1000.0) / 1000.0
	if wall > 0 {
		rep.ThroughputRPS = float64(rep.Succeeded) / wall.Seconds()
	}

	clientUS := make([]int64, 0, opts.Requests)
	queueUS := make([]int64, 0, opts.Requests)
	coldUS := make([]int64, 0, opts.Requests)
	execUS := make([]int64, 0, opts.Requests)
	runUS := make([]int64, 0, opts.Requests)
	totalUS := make([]int64, 0, opts.Requests)
	for _, s := range rep.Samples {
		clientUS = append(clientUS, int64(s.ClientMS*1000))
		queueUS = append(queueUS, s.QueueUS)
		coldUS = append(coldUS, s.ColdStartUS)
		execUS = append(execUS, s.ExecUS)
		runUS = append(runUS, s.RunUS)
		totalUS = append(totalUS, s.TotalUS)
	}
	rep.ClientRTT = NewSeriesFromUS(clientUS)
	rep.QueueWait = NewSeriesFromUS(queueUS)
	rep.ColdStart = NewSeriesFromUS(coldUS)
	rep.Exec = NewSeriesFromUS(execUS)
	rep.Run = NewSeriesFromUS(runUS)
	rep.ServerTotal = NewSeriesFromUS(totalUS)
	if len(rep.Failures) > 8 {
		rep.Failures = rep.Failures[:8]
	}

	var failures []string
	for _, f := range rep.Failures {
		failures = append(failures, fmt.Sprintf("load request %d (%s, %s): %s", f.Index, f.Language, f.Status, f.Error))
	}
	return rep, failures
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

func collectEnvironment(target string, h *model.HealthResponse, engine string) Environment {
	host, _ := os.Hostname()
	osRel := readTrim("/proc/sys/kernel/osrelease")
	osVer := ""
	if b, err := os.ReadFile("/etc/os-release"); err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(line, "PRETTY_NAME=") {
				osVer = strings.Trim(strings.TrimPrefix(line, "PRETTY_NAME="), `"`)
			}
		}
	}
	procVersion := readTrim("/proc/version")
	wsl := strings.Contains(strings.ToLower(osRel), "microsoft") || strings.Contains(strings.ToLower(procVersion), "microsoft")
	virt := "unknown"
	if wsl {
		virt = "WSL2 (shared-kernel Linux VM on Windows)"
	}
	cpuModel := ""
	if b, err := os.ReadFile("/proc/cpuinfo"); err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(line, "model name") || strings.HasPrefix(line, "Model") {
				if i := strings.IndexByte(line, ':'); i >= 0 {
					cpuModel = strings.TrimSpace(line[i+1:])
					break
				}
			}
		}
	}
	var memBytes uint64
	if v := readTrim("/proc/meminfo"); v != "" {
		for _, line := range strings.Split(v, "\n") {
			if strings.HasPrefix(line, "MemTotal:") {
				f := strings.Fields(line)
				if len(f) >= 2 {
					var kb uint64
					if _, err := fmt.Sscanf(f[1], "%d", &kb); err == nil {
						memBytes = kb * 1024
					}
				}
				break
			}
		}
	}
	if engine == "" {
		engine = h.Engine
	}
	return Environment{
		Hostname: host, OS: runtime.GOOS, OSVersion: osVer, Kernel: osRel, Arch: runtime.GOARCH,
		CPUModel: cpuModel, CPUs: runtime.NumCPU(), MemoryTotalBytes: memBytes, WSL: wsl, Virtualization: virt,
		GoVersion: runtime.Version(), MayflyVersion: h.Version, Engine: h.Engine, Enforcement: h.Enforcement,
		CgroupRoot: h.CgroupRoot, CgroupReason: h.CgroupReason, Target: target, Rootfs: h.Rootfs,
		AlpineVersion: h.AlpineVersion, PythonVersion: h.PythonVersion, BashVersion: h.BashVersion,
		HelperSHA256: h.HelperSHA256, MaxConcurrency: h.MaxConcurrency,
	}
}

func readTrim(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}
