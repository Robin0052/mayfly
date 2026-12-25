// Package server exposes the sandbox engine over a small HTTP/JSON API on a
// Unix domain socket (default) and/or a loopback TCP address.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"mayfly/internal/model"
	"mayfly/internal/sandbox"
)

const maxRequestBody = 8 << 20

// Options configures the API server.
type Options struct {
	Engine     *sandbox.Engine
	SocketPath string
	TCPAddr    string
	Logger     *log.Logger
}

type Server struct {
	eng        *sandbox.Engine
	logger     *log.Logger
	httpSrv    *http.Server
	listeners  []net.Listener
	socketPath string
	serveOnce  sync.Once
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func writeErr(w http.ResponseWriter, status int, format string, args ...any) {
	writeJSON(w, status, map[string]string{"error": fmt.Sprintf(format, args...)})
}

// New binds the requested listeners. At least one of SocketPath or TCPAddr
// must be set. Call Serve to start handling requests.
func New(opts Options) (*Server, error) {
	if opts.Engine == nil {
		return nil, errors.New("server: engine is required")
	}
	if opts.SocketPath == "" && opts.TCPAddr == "" {
		return nil, errors.New("server: a unix socket or TCP address is required")
	}
	s := &Server{eng: opts.Engine, logger: opts.Logger, socketPath: opts.SocketPath}

	if opts.SocketPath != "" {
		if err := os.MkdirAll(filepath.Dir(opts.SocketPath), 0700); err != nil {
			return nil, fmt.Errorf("create socket directory: %w", err)
		}
		// Refuse to steal a live socket; remove only a stale filesystem entry.
		if _, err := os.Lstat(opts.SocketPath); err == nil {
			if c, derr := net.DialTimeout("unix", opts.SocketPath, 200*time.Millisecond); derr == nil {
				c.Close()
				return nil, fmt.Errorf("socket %s is already in use (is another mayfly daemon running?)", opts.SocketPath)
			}
			_ = os.Remove(opts.SocketPath)
		}
		ln, err := net.Listen("unix", opts.SocketPath)
		if err != nil {
			return nil, fmt.Errorf("listen unix: %w", err)
		}
		_ = os.Chmod(opts.SocketPath, 0600)
		s.listeners = append(s.listeners, ln)
	}
	if opts.TCPAddr != "" {
		ln, err := net.Listen("tcp", opts.TCPAddr)
		if err != nil {
			s.closeListeners()
			return nil, fmt.Errorf("listen tcp: %w", err)
		}
		s.listeners = append(s.listeners, ln)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/v1/run", s.handleRun)
	mux.HandleFunc("/v1/health", s.handleHealth)
	mux.HandleFunc("/v1/stats", s.handleStats)
	mux.HandleFunc("/", s.handleRoot)

	s.httpSrv = &http.Server{
		Handler: mux,
		// Generous header timeout: under hundreds of concurrent sandboxes the
		// daemon's goroutines can be CPU-starved for seconds, and a short
		// timeout would reset legitimate local requests before their headers
		// are read.
		ReadHeaderTimeout: 60 * time.Second,
		IdleTimeout:       90 * time.Second,
		MaxHeaderBytes:    64 << 10,
		ErrorLog:          opts.Logger,
	}
	return s, nil
}

// Listeners returns the bound listeners (useful when TCPAddr used port 0).
func (s *Server) Listeners() []net.Listener { return s.listeners }

// Serve handles requests until ctx is canceled or a listener fails. On return
// all listeners and the unix socket file have been removed.
func (s *Server) Serve(ctx context.Context) error {
	runCtx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s.httpSrv.BaseContext = func(net.Listener) context.Context { return runCtx }

	errCh := make(chan error, len(s.listeners))
	for _, ln := range s.listeners {
		ln := ln
		go func() {
			err := s.httpSrv.Serve(ln)
			if err != nil && !errors.Is(err, http.ErrServerClosed) {
				errCh <- err
			}
		}()
	}
	var serveErr error
	select {
	case <-ctx.Done():
	case err := <-errCh:
		serveErr = err
	}
	// Canceling the base context immediately SIGKILLs in-flight sandboxes via
	// their request contexts, so graceful HTTP shutdown is fast.
	cancel()
	shCtx, shCancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer shCancel()
	if err := s.httpSrv.Shutdown(shCtx); err != nil {
		_ = s.httpSrv.Close()
	}
	s.closeListeners()
	return serveErr
}

func (s *Server) closeListeners() {
	for _, ln := range s.listeners {
		_ = ln.Close()
	}
	if s.socketPath != "" {
		_ = os.Remove(s.socketPath)
	}
}

func (s *Server) handleRoot(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		writeErr(w, http.StatusNotFound, "not found")
		return
	}
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"name": "mayfly", "version": model.Version,
		"endpoints": []string{"POST /v1/run", "GET /v1/health", "GET /v1/stats"},
	})
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	writeJSON(w, http.StatusOK, s.eng.Health())
}

func (s *Server) handleStats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	writeJSON(w, http.StatusOK, s.eng.Stats())
}

func (s *Server) handleRun(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBody)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	var req model.RunRequest
	if err := dec.Decode(&req); err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			writeErr(w, http.StatusRequestEntityTooLarge, "request body exceeds %d bytes", maxRequestBody)
			return
		}
		writeErr(w, http.StatusBadRequest, "invalid JSON request: %v", err)
		return
	}
	// Reject trailing garbage while allowing a final newline.
	if err := dec.Decode(&struct{}{}); err != nil && !errors.Is(err, io.EOF) {
		writeErr(w, http.StatusBadRequest, "request body must contain a single JSON object")
		return
	}
	if _, err := req.ValidateAndNormalize(); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request: %v", err)
		return
	}
	res := s.eng.Run(r.Context(), &req)
	writeJSON(w, http.StatusOK, res)
}

// NormalizeSocketPath expands ~ and returns an absolute path.
func NormalizeSocketPath(p string) string {
	if p == "" {
		return ""
	}
	if strings.HasPrefix(p, "~/") {
		if h, err := os.UserHomeDir(); err == nil {
			p = filepath.Join(h, p[2:])
		}
	}
	if a, err := filepath.Abs(p); err == nil {
		return a
	}
	return p
}
