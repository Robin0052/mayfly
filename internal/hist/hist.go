// Package hist implements a compact fixed-bucket latency histogram used for
// the daemon's /v1/stats endpoint. The benchmark computes exact percentiles
// from raw samples; this type is for lightweight live telemetry.
package hist

import (
	"sort"
	"sync"
	"time"
)

// DefaultBoundsMS are histogram upper bounds in milliseconds. Each bucket is
// [prevBound, bound); the final bucket is [lastBound, +Inf).
var DefaultBoundsMS = []float64{
	1, 2, 3, 4, 5, 7.5, 10, 15, 20, 25, 30, 40, 50, 75, 100, 150, 200, 300, 500, 750, 1000, 2000, 5000, 10000,
}

type Histogram struct {
	mu      sync.Mutex
	Bounds  []float64 `json:"bounds_ms"`
	Counts  []int64   `json:"counts"`
	Count   int64     `json:"count"`
	SumMS   float64   `json:"sum_ms"`
	MinMS   float64   `json:"min_ms"`
	MaxMS   float64   `json:"max_ms"`
	MaxSeen float64   `json:"-"`
}

func New(bounds []float64) *Histogram {
	if len(bounds) == 0 {
		bounds = DefaultBoundsMS
	}
	b := append([]float64(nil), bounds...)
	sort.Float64s(b)
	return &Histogram{Bounds: b, Counts: make([]int64, len(b)+1), MinMS: -1}
}

func (h *Histogram) Observe(d time.Duration) {
	ms := float64(d) / float64(time.Millisecond)
	h.mu.Lock()
	defer h.mu.Unlock()
	idx := len(h.Bounds)
	for i, ub := range h.Bounds {
		if ms < ub {
			idx = i
			break
		}
	}
	h.Counts[idx]++
	h.Count++
	h.SumMS += ms
	if h.MinMS < 0 || ms < h.MinMS {
		h.MinMS = ms
	}
	if ms > h.MaxMS {
		h.MaxMS = ms
	}
}

// Merge folds another histogram with the same bounds into h.
func (h *Histogram) Merge(o Snapshot) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(o.Counts) != len(h.Counts) {
		return
	}
	for i, c := range o.Counts {
		h.Counts[i] += c
	}
	h.Count += o.Count
	h.SumMS += o.SumMS
	if o.Count > 0 {
		if h.MinMS < 0 || o.MinMS < h.MinMS {
			h.MinMS = o.MinMS
		}
		if o.MaxMS > h.MaxMS {
			h.MaxMS = o.MaxMS
		}
	}
}

type Snapshot struct {
	Bounds []float64 `json:"bounds_ms"`
	Counts []int64   `json:"counts"`
	Count  int64     `json:"count"`
	SumMS  float64   `json:"sum_ms"`
	MinMS  float64   `json:"min_ms"`
	MaxMS  float64   `json:"max_ms"`
	MeanMS float64   `json:"mean_ms"`
	P50MS  float64   `json:"p50_ms"`
	P90MS  float64   `json:"p90_ms"`
	P95MS  float64   `json:"p95_ms"`
	P99MS  float64   `json:"p99_ms"`
}

func (h *Histogram) Snapshot() Snapshot {
	h.mu.Lock()
	defer h.mu.Unlock()
	s := Snapshot{
		Bounds: append([]float64(nil), h.Bounds...),
		Counts: append([]int64(nil), h.Counts...),
		Count:  h.Count,
		SumMS:  h.SumMS,
		MinMS:  h.MinMS,
		MaxMS:  h.MaxMS,
	}
	if s.Count == 0 {
		s.MinMS = 0
		return s
	}
	s.MeanMS = s.SumMS / float64(s.Count)
	pct := func(p float64) float64 {
		target := p * float64(s.Count)
		var cum int64
		for i, c := range s.Counts {
			if c == 0 {
				continue
			}
			next := cum + c
			if float64(next) >= target {
				lo := 0.0
				if i > 0 {
					lo = s.Bounds[i-1]
				}
				var hi float64
				if i < len(s.Bounds) {
					hi = s.Bounds[i]
				} else {
					hi = h.MaxMS
					if hi <= lo {
						hi = lo + 1
					}
				}
				frac := (target - float64(cum)) / float64(c)
				if frac < 0 {
					frac = 0
				}
				if frac > 1 {
					frac = 1
				}
				v := lo + (hi-lo)*frac
				if v < h.MinMS {
					v = h.MinMS
				}
				if v > h.MaxMS {
					v = h.MaxMS
				}
				return v
			}
			cum = next
		}
		return h.MaxMS
	}
	s.P50MS = pct(0.50)
	s.P90MS = pct(0.90)
	s.P95MS = pct(0.95)
	s.P99MS = pct(0.99)
	return s
}
