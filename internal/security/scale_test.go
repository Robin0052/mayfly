package security

import (
	"context"
	"strings"
	"testing"

	"mayfly/internal/model"
)

func findCase(t *testing.T, cases []caseSpec, id string) caseSpec {
	t.Helper()
	for _, c := range cases {
		if c.ID == id {
			return c
		}
	}
	t.Fatalf("case %q not found", id)
	return caseSpec{}
}

func TestScaleRequestLimits(t *testing.T) {
	var nilReq *model.RunRequest
	scaleRequestLimits(nilReq, 15) // must not panic

	req := &model.RunRequest{Language: "python", Code: "print(1)"}
	scaleRequestLimits(req, 1)
	if req.Limits != nil {
		t.Fatalf("scale 1 changed limits: %+v", req.Limits)
	}

	scaleRequestLimits(req, 15)
	if req.Limits == nil {
		t.Fatal("scale 15 did not set limits")
	}
	if req.Limits.TimeoutMS != model.DefaultTimeoutMS*15 || req.Limits.CPUMs != model.DefaultCPUMs*15 {
		t.Fatalf("default limits scaled to timeout=%d cpu=%d", req.Limits.TimeoutMS, req.Limits.CPUMs)
	}
	if req.Limits.MemoryMB != 0 || req.Limits.Pids != 0 || req.Limits.FileBytes != 0 {
		t.Fatalf("non-time limits changed: %+v", req.Limits)
	}

	req2 := &model.RunRequest{
		Language: "python", Code: "print(1)",
		Limits: &model.Limits{Pids: 16, FileBytes: 4096, OutputBytes: 1024, TimeoutMS: 3000},
	}
	scaleRequestLimits(req2, 15)
	l := req2.Limits
	if l.TimeoutMS != 45000 || l.CPUMs != model.DefaultCPUMs*15 {
		t.Fatalf("timeout=%d cpu=%d, want 45000/%d", l.TimeoutMS, l.CPUMs, model.DefaultCPUMs*15)
	}
	if l.Pids != 16 || l.FileBytes != 4096 || l.OutputBytes != 1024 {
		t.Fatalf("non-time limits changed: %+v", l)
	}
}

func TestStandardSuiteMetadataUnchanged(t *testing.T) {
	env := &testEnv{scale: 1}
	cases := builtinCases(env)
	if len(cases) != 43 {
		t.Fatalf("got %d cases, want 43", len(cases))
	}
	cpu := findCase(t, cases, "cpu_budget_enforced")
	if cpu.Attack != "Infinite Python busy loop with cpu_ms=250, cpu_cores=1.0, timeout_ms=5000" {
		t.Fatalf("standard cpu attack changed: %q", cpu.Attack)
	}
	if cpu.Expected != "status=cpu_limit, error mentions CPU budget, CPU time near 250 ms, wall time far below 5000 ms" {
		t.Fatalf("standard cpu expected changed: %q", cpu.Expected)
	}
	wall := findCase(t, cases, "wall_timeout_enforced")
	if wall.Attack != "Python time.sleep(5) with timeout_ms=300" {
		t.Fatalf("standard wall attack changed: %q", wall.Attack)
	}
	bg := findCase(t, cases, "background_daemon_killed")
	if bg.Attack != "setsid + double fork a grandchild that sleeps 600 ms and writes /work/daemon.txt; parent prints and exits after 50 ms" {
		t.Fatalf("standard background attack changed: %q", bg.Attack)
	}
	if bg.Expected != "status=ok, stdout=\"PARENT_DONE\\n\", run time far below 600 ms, no daemon.txt artifact" {
		t.Fatalf("standard background expected changed: %q", bg.Expected)
	}
	req, _, _ := bg.build(env)
	if !strings.Contains(req.Code, "time.sleep(0.6)") || !strings.Contains(req.Code, "time.sleep(0.05)") {
		t.Fatalf("standard background payload changed: %q", req.Code)
	}
}

func TestEmulationScaleAdaptsTimingOnly(t *testing.T) {
	const scale = 15
	env := &testEnv{scale: scale}
	cases := builtinCases(env)
	if len(cases) != 43 {
		t.Fatalf("got %d cases, want 43", len(cases))
	}
	byID := map[string]caseSpec{}
	for _, c := range cases {
		byID[c.ID] = c
	}

	checks := []struct {
		id           string
		attackPart   string
		expectedPart string
		timeoutMS    int
		cpuMS        int
		codeParts    []string
	}{
		{"cpu_budget_enforced", "cpu_ms=3750", "CPU time near 3750 ms", 75000, 3750, nil},
		{"wall_timeout_enforced", "time.sleep(75) with timeout_ms=4500", "wall time near 4500 ms", 4500, 75000, []string{"time.sleep(75)"}},
		{"background_daemon_killed", "sleeps 9000 ms", "far below 9000 ms", 45000, 30000, []string{"time.sleep(9)", "time.sleep(0.75)"}},
		{"pids_limit_blocks_runaway_forks", "pids.max=16", "8..15 children", 75000, 45000, []string{"time.sleep(75)"}},
		{"memory_limit_multiprocess_oom", "memory.max=64 MiB", "64 MiB cap", 120000, 60000, []string{"time.sleep(150)"}},
		{"file_size_limit", "file_bytes=4096", "exactly 4096 bytes", 45000, 30000, nil},
		{"output_capture_bounded", "output_bytes=1024", "1024 A's", 45000, 30000, nil},
	}
	for _, want := range checks {
		c := byID[want.id]
		if !strings.Contains(c.Attack, want.attackPart) {
			t.Errorf("%s attack %q missing %q", want.id, c.Attack, want.attackPart)
		}
		if !strings.Contains(c.Expected, want.expectedPart) {
			t.Errorf("%s expected %q missing %q", want.id, c.Expected, want.expectedPart)
		}
		req, check, skip := c.build(env)
		if skip != "" || req == nil || check == nil {
			t.Fatalf("%s build failed: req=%v check=%v skip=%q", want.id, req != nil, check != nil, skip)
		}
		scaleRequestLimits(req, scale)
		if req.Limits.TimeoutMS != want.timeoutMS || req.Limits.CPUMs != want.cpuMS {
			t.Errorf("%s limits timeout=%d cpu=%d, want %d/%d", want.id, req.Limits.TimeoutMS, req.Limits.CPUMs, want.timeoutMS, want.cpuMS)
		}
		for _, part := range want.codeParts {
			if !strings.Contains(req.Code, part) {
				t.Errorf("%s payload missing %q: %q", want.id, part, req.Code)
			}
		}
	}

	// Every case must keep non-time caps untouched while scaling only time.
	for _, c := range cases {
		req, _, skip := c.build(env)
		if skip != "" || req == nil {
			continue
		}
		var base model.Limits
		if req.Limits != nil {
			base = *req.Limits
		}
		scaleRequestLimits(req, scale)
		if req.Limits.MemoryMB != base.MemoryMB || req.Limits.Pids != base.Pids ||
			req.Limits.OutputBytes != base.OutputBytes || req.Limits.FileBytes != base.FileBytes ||
			req.Limits.CPUCores != base.CPUCores || req.Limits.TmpfsMB != base.TmpfsMB {
			t.Errorf("%s non-time limits changed: base=%+v scaled=%+v", c.ID, base, *req.Limits)
		}
	}
}

func TestRunRejectsInvalidEmulationScale(t *testing.T) {
	called := false
	runner := RunnerFunc(func(ctx context.Context, req *model.RunRequest) (*model.Result, error) {
		called = true
		return nil, nil
	})
	for _, scale := range []int{-1, MaxEmulationScale + 1} {
		_, err := Run(context.Background(), runner, Options{
			Health:         &model.HealthResponse{},
			EmulationScale: scale,
		})
		if err == nil || !strings.Contains(err.Error(), "emulation scale") {
			t.Fatalf("scale %d: err=%v, want emulation scale error", scale, err)
		}
	}
	if called {
		t.Fatal("runner was called for an invalid scale")
	}
}

func TestMarkdownDisclosesEmulationAdaptation(t *testing.T) {
	base := Report{
		SchemaVersion: SchemaVersion, MayflyVersion: model.Version, GeneratedAt: "2026-01-01T00:00:00Z",
		Result: "pass", Target: "local", Environment: Environment{OS: "linux", Arch: "arm64", MayflyVersion: model.Version, Engine: "mayfly-ns-seccomp", Enforcement: "cgroupv2"},
		Summary: Summary{Total: 43, Passed: 43}, Notes: []string{"note"},
	}
	if md := base.Markdown(); strings.Contains(md, "Emulation timing adaptation") {
		t.Fatal("standard report unexpectedly renders an emulation section")
	}
	base.Emulation = &Emulation{TimingScale: 15, Adaptations: []string{"sleeps scaled"}}
	md := base.Markdown()
	for _, want := range []string{"EMULATION-ADAPTED, NOT THE STANDARD SUITE", "--emulation-scale=15", "sleeps scaled"} {
		if !strings.Contains(md, want) {
			t.Errorf("adapted markdown missing %q", want)
		}
	}
}
