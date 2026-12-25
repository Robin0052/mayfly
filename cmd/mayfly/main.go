// Command mayfly is a zero-config sandbox runner: a single static binary that
// bootstraps an Alpine rootfs, runs untrusted Python/Bash snippets in hardened
// namespaces and can serve them over a local HTTP API.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"mayfly/internal/model"
	"mayfly/internal/rootfs"
	"mayfly/internal/sandbox"
	"mayfly/internal/server"
)

const (
	exitOK      = 0
	exitError   = 1
	exitSandbox = 2
)

const usageText = `mayfly — ephemeral, network-isolated code sandboxes in one static binary

Usage:
  mayfly setup [--rootfs DIR] [--mirror URL] [--force] [--json]
  mayfly run (-e CODE | --lang LANG -e CODE | -- CMD...) [flags]
  mayfly daemon [--socket PATH] [--tcp ADDR] [flags]
  mayfly bench [--socket PATH | --target URL] [flags]
  mayfly security-test [--local | --socket PATH | --target URL] [flags]
  mayfly doctor [--json] [--strict]
  mayfly version

Run "mayfly <command> --help" for the flags of a command.

Environment:
  MAYFLY_HOME       state directory (default ~/.mayfly)
  MAYFLY_ROOTFS     Alpine rootfs directory (default $MAYFLY_HOME/rootfs)
  MAYFLY_RUN_DIR    ephemeral per-sandbox workspace root (default $TMPDIR/mayfly-<uid>)
  MAYFLY_SOCKET     default daemon Unix socket (default $MAYFLY_RUN_DIR/mayfly.sock)
  MAYFLY_CGROUP=off disable cgroup v2 and use the weaker rlimit fallback

Typical first run (no configuration needed):
  mayfly run -e 'print("hello")' --lang python
  mayfly daemon &
  mayfly bench --json-out benchmarks/results/benchmark.json --md-out benchmarks/results/benchmark.md
`

func main() {
	os.Exit(realMain(os.Args[1:]))
}

func realMain(args []string) int {
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, usageText)
		return exitError
	}
	switch args[0] {
	case "version", "--version", "-v":
		fmt.Printf("mayfly %s (%s, %s/%s)\n", model.Version, "engine mayfly-ns-seccomp", "linux", goArch())
		return exitOK
	case "help", "--help", "-h":
		fmt.Print(usageText)
		return exitOK
	case "setup":
		return cmdSetup(args[1:])
	case "run":
		return cmdRun(args[1:])
	case "daemon":
		return cmdDaemon(args[1:])
	case "bench":
		return cmdBench(args[1:])
	case "security-test":
		return cmdSecurity(args[1:])
	case "doctor":
		return cmdDoctor(args[1:])
	default:
		fmt.Fprintf(os.Stderr, "mayfly: unknown command %q\n\n%s", args[0], usageText)
		return exitError
	}
}

func goArch() string { return runtime.GOARCH }

// ---- flag helpers ---------------------------------------------------------

type stringList []string

func (s *stringList) String() string { return strings.Join(*s, ",") }
func (s *stringList) Set(v string) error {
	*s = append(*s, v)
	return nil
}

// optString is a flag that records whether it was explicitly provided, so an
// empty expected stdout ("") can be distinguished from "not requested".
type optString struct {
	set bool
	val string
}

func (o *optString) String() string {
	if !o.set {
		return ""
	}
	return o.val
}
func (o *optString) Set(v string) error {
	o.set = true
	o.val = v
	return nil
}

func flagSet(name, usage string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: %s\n\nFlags:\n", usage)
		fs.PrintDefaults()
	}
	return fs
}

func wasSet(fs *flag.FlagSet, names ...string) bool {
	found := false
	fs.Visit(func(f *flag.Flag) {
		for _, n := range names {
			if f.Name == n {
				found = true
			}
		}
	})
	return found
}

func parseKV(items []string, what string) (map[string]string, error) {
	if len(items) == 0 {
		return nil, nil
	}
	m := make(map[string]string, len(items))
	for _, it := range items {
		i := strings.IndexByte(it, '=')
		if i <= 0 {
			return nil, fmt.Errorf("%s %q must have the form NAME=VALUE", what, it)
		}
		m[it[:i]] = it[i+1:]
	}
	return m, nil
}

// ---- paths and engine selection -------------------------------------------

func homeDir() string       { return sandbox.DefaultHome() }
func defaultRootfs() string { return sandbox.DefaultRootfs(homeDir()) }
func defaultRunDir() string { return sandbox.DefaultRunDir() }

func defaultSocketPath() string {
	if v := os.Getenv("MAYFLY_SOCKET"); v != "" {
		v = strings.TrimPrefix(v, "unix://")
		return server.NormalizeSocketPath(v)
	}
	return filepath.Join(defaultRunDir(), "mayfly.sock")
}

func cgroupDisabledByEnv() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("MAYFLY_CGROUP"))) {
	case "off", "0", "false", "no", "disabled":
		return true
	}
	return false
}

// localConfig collects flags shared by commands that can run the engine
// in-process.
type localConfig struct {
	Rootfs         string
	RunDir         string
	CgroupRoot     string
	MaxConcurrency int
	NoCgroup       bool
	NoSetup        bool
}

func addLocalEngineFlags(fs *flag.FlagSet, c *localConfig) {
	fs.StringVar(&c.Rootfs, "rootfs", defaultRootfs(), "Alpine rootfs directory")
	fs.StringVar(&c.RunDir, "run-dir", defaultRunDir(), "ephemeral sandbox workspace parent directory")
	fs.IntVar(&c.MaxConcurrency, "max-concurrency", 512, "maximum simultaneously running sandboxes (1..4096)")
	fs.BoolVar(&c.NoCgroup, "no-cgroup", cgroupDisabledByEnv(), "disable cgroup v2 enforcement and use rlimits only")
	fs.StringVar(&c.CgroupRoot, "cgroup-root", "", "cgroup v2 parent directory (default auto: /sys/fs/cgroup as root, delegated user slice otherwise)")
	fs.BoolVar(&c.NoSetup, "no-setup", false, "never bootstrap the rootfs automatically; fail if it is missing")
}

func ensureRootfs(ctx context.Context, dir string, progress io.Writer) error {
	if chk := rootfs.Check(dir); chk.Ready {
		return nil
	}
	_, err := rootfs.Setup(ctx, rootfs.Options{RootfsDir: dir, Progress: progress})
	return err
}

func newLocalEngine(ctx context.Context, c localConfig, logger *log.Logger) (*sandbox.Engine, error) {
	if !c.NoSetup {
		if err := ensureRootfs(ctx, c.Rootfs, os.Stderr); err != nil {
			return nil, fmt.Errorf("rootfs setup: %w", err)
		}
	}
	return sandbox.NewEngine(sandbox.Config{
		HomeDir: homeDir(), RootfsDir: c.Rootfs, RunDir: c.RunDir,
		MaxConcurrency: c.MaxConcurrency, CgroupRoot: c.CgroupRoot,
		DisableCgroup: c.NoCgroup || cgroupDisabledByEnv(), Logger: logger,
	})
}

func explicitDaemonTarget(socket, target string) (string, error) {
	if socket != "" && target != "" {
		return "", errors.New("--socket and --target are mutually exclusive")
	}
	if target != "" {
		return target, nil
	}
	if socket != "" {
		socket = strings.TrimPrefix(socket, "unix://")
		return server.NormalizeSocketPath(socket), nil
	}
	return "", nil
}

func displayTarget(t string) string {
	if strings.HasPrefix(t, "/") {
		return "unix://" + t
	}
	return t
}

func pingDaemon(ctx context.Context, target string) (*model.HealthResponse, error) {
	c := server.NewAutoClient(target)
	defer c.Close()
	cctx, cancel := context.WithTimeout(ctx, 750*time.Millisecond)
	defer cancel()
	return c.Health(cctx)
}

type engineRunner struct{ eng *sandbox.Engine }

func (r engineRunner) Run(ctx context.Context, req *model.RunRequest) (*model.Result, error) {
	return r.eng.Run(ctx, req), nil
}

type clientRunner struct{ c *server.Client }

func (r clientRunner) Run(ctx context.Context, req *model.RunRequest) (*model.Result, error) {
	res, _, err := r.c.Run(ctx, req)
	return res, err
}

func printJSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

func fullCommand() string {
	parts := make([]string, 0, len(os.Args))
	for _, a := range os.Args {
		if a == "" || strings.ContainsAny(a, " \t\n\"'") {
			parts = append(parts, fmt.Sprintf("%q", a))
		} else {
			parts = append(parts, a)
		}
	}
	return strings.Join(parts, " ")
}
