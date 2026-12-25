package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"mayfly/internal/model"
	"mayfly/internal/server"
)

func cmdDaemon(args []string) int {
	fs := flagSet("daemon", "mayfly daemon [--socket PATH] [--tcp ADDR] [flags]")
	socket := fs.String("socket", defaultSocketPath(), "Unix socket path to listen on")
	tcp := fs.String("tcp", "", "optional TCP listen address (e.g. 127.0.0.1:7788)")
	noUnix := fs.Bool("no-unix", false, "do not listen on a Unix socket (requires --tcp)")
	noWarmup := fs.Bool("no-warmup", false, "skip the Bash/Python warmup requests before serving")
	var localCfg localConfig
	addLocalEngineFlags(fs, &localCfg)
	if err := fs.Parse(args); err != nil {
		return exitError
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(os.Stderr, "mayfly daemon: unexpected positional arguments")
		return exitError
	}
	sock := strings.TrimPrefix(*socket, "unix://")
	if *noUnix {
		if *tcp == "" {
			fmt.Fprintln(os.Stderr, "mayfly daemon: --no-unix requires --tcp")
			return exitError
		}
		sock = ""
	}
	if sock == "" && *tcp == "" {
		fmt.Fprintln(os.Stderr, "mayfly daemon: at least one of --socket or --tcp is required")
		return exitError
	}

	logger := log.New(os.Stderr, "mayfly: ", log.LstdFlags|log.Lmicroseconds)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if !localCfg.NoSetup {
		if err := ensureRootfs(ctx, localCfg.Rootfs, logger.Writer()); err != nil {
			logger.Printf("rootfs setup failed: %v", err)
			return exitError
		}
	}
	eng, err := newLocalEngine(ctx, localCfg, logger)
	if err != nil {
		logger.Printf("%v", err)
		return exitError
	}
	defer eng.Close()
	h := eng.Health()
	logger.Printf("engine=%s version=%s rootfs=%s alpine=%s python3=%s bash=%s enforcement=%s max_concurrency=%d helper_sha256=%s",
		h.Engine, h.Version, h.Rootfs, h.AlpineVersion, h.PythonVersion, h.BashVersion, h.Enforcement, h.MaxConcurrency, h.HelperSHA256)
	if h.Enforcement != "cgroupv2" {
		logger.Printf("cgroup v2 unavailable, using rlimit fallback: %s", h.CgroupReason)
	}

	if !*noWarmup {
		warm := []*model.RunRequest{
			{Language: "bash", Code: "printf warm"},
			{Language: "python", Code: "print('warm')"},
		}
		for _, req := range warm {
			res := eng.Run(ctx, req)
			if res.Status != model.StatusOK {
				logger.Printf("warmup %s failed: status=%s error=%s", res.Language, res.Status, res.Error)
			} else {
				logger.Printf("warmup %s ok: cold_start=%.2fms total=%.2fms", res.Language, float64(res.Timings.ColdStartUS)/1000, float64(res.Timings.TotalUS)/1000)
			}
		}
		if ctx.Err() != nil {
			return exitOK
		}
	}

	srv, err := server.New(server.Options{Engine: eng, SocketPath: sock, TCPAddr: *tcp, Logger: logger})
	if err != nil {
		logger.Printf("%v", err)
		return exitError
	}
	if sock != "" {
		logger.Printf("listening on unix://%s", sock)
	}
	for _, ln := range srv.Listeners() {
		if ln.Addr().Network() != "tcp" {
			continue // the Unix socket was already logged above
		}
		addr := ln.Addr().String()
		logger.Printf("listening on http://%s", addr)
		if !isLoopbackAddr(addr) {
			logger.Printf("warning: TCP API on %s is unauthenticated; bind to loopback or firewall it", addr)
		}
	}
	logger.Printf("ready")
	if err := srv.Serve(ctx); err != nil {
		logger.Printf("server error: %v", err)
		return exitError
	}
	logger.Printf("shutdown complete")
	return exitOK
}

func isLoopbackAddr(hostport string) bool {
	host, _, err := net.SplitHostPort(hostport)
	if err != nil {
		return false
	}
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
