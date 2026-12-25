package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"mayfly/internal/model"
)

// Client talks to a mayfly daemon over a Unix socket or TCP.
type Client struct {
	http *http.Client
	base string
}

// NewUnixClient returns a client using a Unix domain socket. The transport is
// tuned for high concurrency (hundreds of simultaneous requests).
func NewUnixClient(socketPath string) *Client {
	tr := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", socketPath)
		},
		MaxIdleConns:        2048,
		MaxIdleConnsPerHost: 2048,
		MaxConnsPerHost:     0,
		IdleConnTimeout:     60 * time.Second,
		DisableCompression:  true,
	}
	return &Client{http: &http.Client{Transport: tr}, base: "http://mayfly"}
}

// NewTCPClient returns a client using a TCP address (e.g. 127.0.0.1:7788).
func NewTCPClient(addr string) *Client {
	if !strings.HasPrefix(addr, "http://") && !strings.HasPrefix(addr, "https://") {
		addr = "http://" + addr
	}
	tr := &http.Transport{
		MaxIdleConns:        2048,
		MaxIdleConnsPerHost: 2048,
		MaxConnsPerHost:     0,
		IdleConnTimeout:     60 * time.Second,
		DisableCompression:  true,
	}
	return &Client{http: &http.Client{Transport: tr}, base: strings.TrimRight(addr, "/")}
}

// NewAutoClient connects over unix when socketPath looks like a path, or TCP
// when target starts with http:// or host:port.
func NewAutoClient(target string) *Client {
	if strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") {
		return NewTCPClient(target)
	}
	if strings.HasPrefix(target, "unix://") {
		return NewUnixClient(strings.TrimPrefix(target, "unix://"))
	}
	if strings.Contains(target, ":") && !strings.ContainsAny(target, `/\`) {
		return NewTCPClient(target)
	}
	return NewUnixClient(target)
}

func (c *Client) Close() {
	if tr, ok := c.http.Transport.(*http.Transport); ok {
		tr.CloseIdleConnections()
	}
}

func (c *Client) do(ctx context.Context, method, path string, body any, out any) (time.Duration, error) {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, rd)
	if err != nil {
		return 0, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	start := time.Now()
	resp, err := c.http.Do(req)
	lat := time.Since(start)
	if err != nil {
		return lat, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return lat, err
	}
	if resp.StatusCode != http.StatusOK {
		var e struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(data, &e) == nil && e.Error != "" {
			return lat, fmt.Errorf("daemon HTTP %d: %s", resp.StatusCode, e.Error)
		}
		return lat, fmt.Errorf("daemon HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(data)))
	}
	if out != nil {
		if err := json.Unmarshal(data, out); err != nil {
			return lat, fmt.Errorf("decode daemon response: %w", err)
		}
	}
	return lat, nil
}

// Run sends POST /v1/run and returns the result plus client-observed latency.
func (c *Client) Run(ctx context.Context, req *model.RunRequest) (*model.Result, time.Duration, error) {
	var res model.Result
	lat, err := c.do(ctx, http.MethodPost, "/v1/run", req, &res)
	if err != nil {
		return nil, lat, err
	}
	return &res, lat, nil
}

func (c *Client) Health(ctx context.Context) (*model.HealthResponse, error) {
	var h model.HealthResponse
	if _, err := c.do(ctx, http.MethodGet, "/v1/health", nil, &h); err != nil {
		return nil, err
	}
	return &h, nil
}

func (c *Client) Stats(ctx context.Context) (map[string]any, error) {
	var out map[string]any
	if _, err := c.do(ctx, http.MethodGet, "/v1/stats", nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}
