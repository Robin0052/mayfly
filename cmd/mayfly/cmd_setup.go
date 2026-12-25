package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"

	"mayfly/internal/model"
	"mayfly/internal/rootfs"
	"mayfly/internal/server"
)

func cmdSetup(args []string) int {
	fs := flagSet("setup", "mayfly setup [--rootfs DIR] [--mirror URL] [--force] [--json]")
	rootfsDir := fs.String("rootfs", defaultRootfs(), "Alpine rootfs directory to create")
	mirror := fs.String("mirror", "", "Alpine mirror base URL (default "+rootfs.DefaultMirror+")")
	force := fs.Bool("force", false, "rebuild even if a valid rootfs already exists")
	asJSON := fs.Bool("json", false, "print only the rootfs metadata as JSON (progress goes to stderr)")
	if err := fs.Parse(args); err != nil {
		return exitError
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(os.Stderr, "mayfly setup: unexpected positional arguments")
		return exitError
	}
	var progress io.Writer = os.Stdout
	if *asJSON {
		progress = os.Stderr
	}
	meta, err := rootfs.Setup(context.Background(), rootfs.Options{
		RootfsDir: *rootfsDir, Mirror: *mirror, Force: *force, Progress: progress,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "mayfly setup: %v\n", err)
		return exitError
	}
	abs, aerr := filepath.Abs(*rootfsDir)
	if aerr != nil {
		abs = *rootfsDir
	}
	if *asJSON {
		if err := printJSON(meta); err != nil {
			fmt.Fprintf(os.Stderr, "mayfly setup: %v\n", err)
			return exitError
		}
		return exitOK
	}
	fmt.Printf("rootfs: %s\nAlpine: %s (%s)\nmirror: %s\npackages:\n", abs, meta.AlpineVersion, meta.AlpineArch, meta.Mirror)
	for _, name := range meta.PackageNames() {
		fmt.Printf("  %s %s\n", name, meta.Packages[name])
	}
	return exitOK
}

func cmdRun(args []string) int {
	fs := flagSet("run", "mayfly run (-e CODE | --lang LANG -e CODE | [--] CMD...) [flags]")
	var code, lang, stdin string
	fs.StringVar(&code, "e", "", "snippet code to evaluate")
	fs.StringVar(&code, "code", "", "alias for -e")
	fs.StringVar(&lang, "lang", "", "language for -e: python or bash (default bash or shebang)")
	fs.StringVar(&stdin, "stdin", "", "data fed to the payload on stdin")
	var envFlags, fileFlags stringList
	fs.Var(&envFlags, "env", "set an environment variable (KEY=VALUE); repeatable; dangerous loader/interpreter variables are dropped")
	fs.Var(&fileFlags, "file", "seed a file under /work (NAME=CONTENT); repeatable")
	var expOut, expErr optString
	fs.Var(&expOut, "expect-stdout", "expected stdout; mismatches produce a unified diff in the result")
	fs.Var(&expErr, "expect-stderr", "expected stderr; mismatches produce a unified diff in the result")
	var lim model.Limits
	fs.IntVar(&lim.TimeoutMS, "timeout-ms", 0, "wall-clock budget in ms (default 5000)")
	fs.IntVar(&lim.CPUMs, "cpu-ms", 0, "aggregate CPU-time budget in ms (default 2000)")
	fs.Float64Var(&lim.CPUCores, "cpu-cores", 0, "CPU bandwidth via cgroup cpu.max (default 1.0)")
	fs.IntVar(&lim.MemoryMB, "memory-mb", 0, "memory budget in MB (default 128)")
	fs.IntVar(&lim.Pids, "pids", 0, "maximum tasks/threads (default 32)")
	fs.IntVar(&lim.OutputBytes, "output-bytes", 0, "per-stream capture cap in bytes (default 1048576)")
	fs.Int64Var(&lim.FileBytes, "file-bytes", 0, "per-file write size limit in bytes (default 16777216)")
	fs.IntVar(&lim.TmpfsMB, "tmpfs-mb", 0, "/tmp tmpfs size in MB (default 32)")
	raw := fs.Bool("raw", false, "print raw stdout/stderr instead of the JSON result")
	local := fs.Bool("local", false, "run in-process instead of using a daemon")
	socket := fs.String("socket", "", "daemon Unix socket path")
	target := fs.String("target", "", "daemon target: http://host:port, host:port or unix:///path")
	var localCfg localConfig
	addLocalEngineFlags(fs, &localCfg)
	if err := fs.Parse(args); err != nil {
		return exitError
	}
	pos := fs.Args()
	codeSet := wasSet(fs, "e", "code")
	req := &model.RunRequest{Stdin: stdin}
	if codeSet {
		if len(pos) > 0 {
			fmt.Fprintln(os.Stderr, "mayfly run: -e/--code and a command are mutually exclusive")
			return exitError
		}
		req.Code = code
		req.Language = lang
	} else {
		if len(pos) == 0 {
			fmt.Fprintln(os.Stderr, "mayfly run: provide -e/--code or a command after --")
			fs.Usage()
			return exitError
		}
		if wasSet(fs, "lang") {
			fmt.Fprintln(os.Stderr, "mayfly run: --lang only applies with -e/--code")
			return exitError
		}
		req.Command = append([]string(nil), pos...)
	}
	env, err := parseKV(envFlags, "--env")
	if err != nil {
		fmt.Fprintf(os.Stderr, "mayfly run: %v\n", err)
		return exitError
	}
	req.Env = env
	files, err := parseKV(fileFlags, "--file")
	if err != nil {
		fmt.Fprintf(os.Stderr, "mayfly run: %v\n", err)
		return exitError
	}
	req.Files = files
	if expOut.set {
		v := expOut.val
		req.ExpectedStdout = &v
	}
	if expErr.set {
		v := expErr.val
		req.ExpectedStderr = &v
	}
	if wasSet(fs, "timeout-ms", "cpu-ms", "cpu-cores", "memory-mb", "pids", "output-bytes", "file-bytes", "tmpfs-mb") {
		l := lim
		req.Limits = &l
	}
	if _, err := req.ValidateAndNormalize(); err != nil {
		fmt.Fprintf(os.Stderr, "mayfly run: invalid request: %v\n", err)
		return exitError
	}

	ctx := context.Background()
	explicit, err := explicitDaemonTarget(*socket, *target)
	if err != nil {
		fmt.Fprintf(os.Stderr, "mayfly run: %v\n", err)
		return exitError
	}
	if *local && explicit != "" {
		fmt.Fprintln(os.Stderr, "mayfly run: --local cannot be combined with --socket/--target")
		return exitError
	}

	useDaemon := false
	targetStr := ""
	switch {
	case !*local && explicit != "":
		useDaemon, targetStr = true, explicit
	case !*local:
		// Zero-config convenience: use the default daemon if it is already
		// running, otherwise run this snippet in-process.
		if def := defaultSocketPath(); def != "" {
			if _, err := pingDaemon(ctx, def); err == nil {
				useDaemon, targetStr = true, def
			}
		}
	}

	var res *model.Result
	if useDaemon {
		client := server.NewAutoClient(targetStr)
		defer client.Close()
		res, _, err = client.Run(ctx, req)
		if err != nil {
			fmt.Fprintf(os.Stderr, "mayfly run: daemon request to %s failed: %v\n", displayTarget(targetStr), err)
			return exitError
		}
	} else {
		eng, err := newLocalEngine(ctx, localCfg, log.New(os.Stderr, "mayfly: ", 0))
		if err != nil {
			fmt.Fprintf(os.Stderr, "mayfly run: %v\n", err)
			return exitError
		}
		defer eng.Close()
		res = eng.Run(ctx, req)
	}

	ok := res.Status == model.StatusOK
	if req.ExpectedStdout != nil && !res.Diffs.Stdout.Match {
		ok = false
	}
	if req.ExpectedStderr != nil && !res.Diffs.Stderr.Match {
		ok = false
	}

	if *raw {
		if res.Stdout != "" {
			_, _ = os.Stdout.WriteString(res.Stdout)
		}
		if res.Stderr != "" {
			_, _ = os.Stderr.WriteString(res.Stderr)
		}
		if !ok {
			switch {
			case res.Status == model.StatusInternalError:
				fmt.Fprintf(os.Stderr, "mayfly: internal error: %s\n", res.Error)
				return exitError
			case res.Status == model.StatusOK:
				fmt.Fprintln(os.Stderr, "mayfly: expected output did not match")
				return exitSandbox
			default:
				msg := fmt.Sprintf("mayfly: status=%s exit_code=%d", res.Status, res.ExitCode)
				if res.Error != "" {
					msg += ": " + res.Error
				}
				fmt.Fprintln(os.Stderr, msg)
				return exitSandbox
			}
		}
		return exitOK
	}

	if err := printJSON(res); err != nil {
		fmt.Fprintf(os.Stderr, "mayfly run: %v\n", err)
		return exitError
	}
	if res.Status == model.StatusInternalError {
		return exitError
	}
	if !ok {
		return exitSandbox
	}
	return exitOK
}
