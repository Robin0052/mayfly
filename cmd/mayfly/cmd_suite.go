package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"mayfly/internal/bench"
	"mayfly/internal/model"
	"mayfly/internal/security"
	"mayfly/internal/server"
)

func daemonHint(target string) string {
	if strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") || (strings.Contains(target, ":") && !strings.HasPrefix(target, "/")) {
		return fmt.Sprintf("start the daemon first: mayfly daemon --tcp %s", target)
	}
	return fmt.Sprintf("start the daemon first: mayfly daemon --socket %q", strings.TrimPrefix(target, "unix://"))
}

func cmdBench(args []string) int {
	fs := flagSet("bench", "mayfly bench [--socket PATH | --target URL] [flags]")
	socket := fs.String("socket", "", "daemon Unix socket path (default $MAYFLY_SOCKET or <run-dir>/mayfly.sock)")
	target := fs.String("target", "", "daemon target: http://host:port, host:port or unix:///path")
	requests := fs.Int("requests", bench.DefaultRequests, "total live code evaluations in the concurrent load phase")
	concurrency := fs.Int("concurrency", bench.DefaultConcurrency, "simultaneous in-flight requests in the load phase")
	warmup := fs.Int("warmup", bench.DefaultWarmup, "untimed warmup requests before measurement")
	coldSamples := fs.Int("cold-samples", bench.DefaultColdSamples, "sequential isolated cold-start samples (alternating Bash/Python)")
	mode := fs.String("mode", bench.DefaultMode, "load mix: mixed (even split), bash or python")
	targetMS := fs.Float64("target-ms", bench.DefaultTargetMS, "cold-start p99 target in milliseconds")
	loadTimeoutMS := fs.Int("load-timeout-ms", bench.DefaultLoadTimeoutMS, "per-request wall-clock budget for the concurrent load phase in milliseconds")
	jsonOut := fs.String("json-out", "", "write the full JSON report to this path")
	mdOut := fs.String("md-out", "", "write the Markdown report to this path")
	var notes stringList
	fs.Var(&notes, "note", "extra note recorded in the report; repeatable")
	quiet := fs.Bool("quiet", false, "do not print the Markdown report to stdout")
	if err := fs.Parse(args); err != nil {
		return exitError
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(os.Stderr, "mayfly bench: unexpected positional arguments")
		return exitError
	}
	explicit, err := explicitDaemonTarget(*socket, *target)
	if err != nil {
		fmt.Fprintf(os.Stderr, "mayfly bench: %v\n", err)
		return exitError
	}
	targetStr := explicit
	if targetStr == "" {
		targetStr = defaultSocketPath()
	}
	opts := bench.Options{
		Requests: *requests, Concurrency: *concurrency, Warmup: *warmup, ColdSamples: *coldSamples,
		Mode: *mode, TargetMS: *targetMS, LoadTimeoutMS: *loadTimeoutMS, Command: fullCommand(), Notes: notes,
	}
	if _, err := bench.NormalizeOptions(opts); err != nil {
		fmt.Fprintf(os.Stderr, "mayfly bench: %v\n", err)
		return exitError
	}

	client := server.NewAutoClient(targetStr)
	defer client.Close()
	ctx := context.Background()
	showTarget := displayTarget(targetStr)
	rep, err := bench.Run(ctx, client, showTarget, opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "mayfly bench: %v\n", err)
		if strings.Contains(err.Error(), "health check failed") || strings.Contains(err.Error(), "rootfs") {
			fmt.Fprintf(os.Stderr, "hint: %s\n", daemonHint(targetStr))
		}
		return exitError
	}
	if *jsonOut != "" {
		if err := rep.WriteJSON(*jsonOut); err != nil {
			fmt.Fprintf(os.Stderr, "mayfly bench: write JSON report: %v\n", err)
			return exitError
		}
	}
	if *mdOut != "" {
		if err := rep.WriteMarkdown(*mdOut); err != nil {
			fmt.Fprintf(os.Stderr, "mayfly bench: write Markdown report: %v\n", err)
			return exitError
		}
	}
	if !*quiet {
		fmt.Print(rep.Markdown())
	}
	if rep.Result != "pass" {
		return exitSandbox
	}
	return exitOK
}

func cmdSecurity(args []string) int {
	fs := flagSet("security-test", "mayfly security-test [--local | --socket PATH | --target URL] [flags]")
	local := fs.Bool("local", false, "always run against an in-process engine (auto-bootstraps the rootfs)")
	socket := fs.String("socket", "", "daemon Unix socket path")
	target := fs.String("target", "", "daemon target: http://host:port, host:port or unix:///path")
	jsonOut := fs.String("json-out", "", "write the full JSON report to this path")
	mdOut := fs.String("md-out", "", "write the Markdown report to this path")
	emulationScale := fs.Int("emulation-scale", 1, "scale wall/CPU budgets, timing checks and timing-dependent payload sleeps by N (1 = standard suite; >1 is an explicitly labeled emulation adaptation for slow emulators such as QEMU TCG, not a standard-suite result)")
	var notes stringList
	fs.Var(&notes, "note", "extra note recorded in the report; repeatable")
	quiet := fs.Bool("quiet", false, "do not print the Markdown report to stdout")
	var localCfg localConfig
	addLocalEngineFlags(fs, &localCfg)
	if err := fs.Parse(args); err != nil {
		return exitError
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(os.Stderr, "mayfly security-test: unexpected positional arguments")
		return exitError
	}
	if *emulationScale < 1 || *emulationScale > security.MaxEmulationScale {
		fmt.Fprintf(os.Stderr, "mayfly security-test: --emulation-scale must be in [1, %d]\n", security.MaxEmulationScale)
		return exitError
	}
	if *emulationScale > 1 {
		fmt.Fprintf(os.Stderr, "mayfly security-test: WARNING: --emulation-scale=%d is active; timing budgets, checks and timing-dependent payload sleeps are adapted; this run is NOT the standard security suite\n", *emulationScale)
	}
	explicit, err := explicitDaemonTarget(*socket, *target)
	if err != nil {
		fmt.Fprintf(os.Stderr, "mayfly security-test: %v\n", err)
		return exitError
	}
	if *local && explicit != "" {
		fmt.Fprintln(os.Stderr, "mayfly security-test: --local cannot be combined with --socket/--target")
		return exitError
	}

	ctx := context.Background()
	useDaemon := false
	targetStr := ""
	switch {
	case !*local && explicit != "":
		useDaemon, targetStr = true, explicit
	case !*local:
		if def := defaultSocketPath(); def != "" {
			if _, err := pingDaemon(ctx, def); err == nil {
				useDaemon, targetStr = true, def
			}
		}
	}

	var (
		runner     security.Runner
		health     *model.HealthResponse
		targetName string
	)
	if useDaemon {
		client := server.NewAutoClient(targetStr)
		defer client.Close()
		hctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		h, herr := client.Health(hctx)
		cancel()
		if herr != nil {
			fmt.Fprintf(os.Stderr, "mayfly security-test: daemon health check at %s failed: %v\n", displayTarget(targetStr), herr)
			fmt.Fprintf(os.Stderr, "hint: %s\n", daemonHint(targetStr))
			return exitError
		}
		health = h
		runner = clientRunner{client}
		targetName = displayTarget(targetStr)
	} else {
		eng, eerr := newLocalEngine(ctx, localCfg, log.New(os.Stderr, "mayfly: ", 0))
		if eerr != nil {
			fmt.Fprintf(os.Stderr, "mayfly security-test: %v\n", eerr)
			return exitError
		}
		defer eng.Close()
		h := eng.Health()
		health = &h
		runner = engineRunner{eng}
		targetName = "local (in-process engine)"
	}

	rep, err := security.Run(ctx, runner, security.Options{
		Target: targetName, Command: fullCommand(), Health: health, Notes: notes,
		EmulationScale: *emulationScale,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "mayfly security-test: %v\n", err)
		return exitError
	}
	if *jsonOut != "" {
		if err := rep.WriteJSON(*jsonOut); err != nil {
			fmt.Fprintf(os.Stderr, "mayfly security-test: write JSON report: %v\n", err)
			return exitError
		}
	}
	if *mdOut != "" {
		if err := rep.WriteMarkdown(*mdOut); err != nil {
			fmt.Fprintf(os.Stderr, "mayfly security-test: write Markdown report: %v\n", err)
			return exitError
		}
	}
	if !*quiet {
		fmt.Print(rep.Markdown())
	}
	switch rep.Result {
	case "pass":
		return exitOK
	case "pass_with_skips":
		fmt.Fprintf(os.Stderr, "mayfly security-test: warning: %d case(s) skipped; see the report for reasons\n", rep.Summary.Skipped)
		return exitOK
	default:
		return exitSandbox
	}
}
