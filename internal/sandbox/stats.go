package sandbox

import (
	"sync"
	"time"

	"mayfly/internal/hist"
	"mayfly/internal/model"
)

// StatsSnapshot is the JSON body of GET /v1/stats.
type StatsSnapshot struct {
	StartedAt      string           `json:"started_at"`
	UptimeSeconds  int64            `json:"uptime_seconds"`
	MaxConcurrency int              `json:"max_concurrency"`
	Active         int64            `json:"active"`
	Queued         int64            `json:"queued"`
	Total          int64            `json:"total"`
	ByStatus       map[string]int64 `json:"by_status"`
	ColdStartMS    hist.Snapshot    `json:"cold_start_ms"`
	TotalLatencyMS hist.Snapshot    `json:"total_latency_ms"`
	RunMS          hist.Snapshot    `json:"run_ms"`
	Timings        map[string]int64 `json:"-"`
}

type stats struct {
	mu       sync.Mutex
	started  time.Time
	maxConc  int
	active   int64
	queued   int64
	total    int64
	byStatus map[model.Status]int64
	cold     *hist.Histogram
	totalLat *hist.Histogram
	run      *hist.Histogram
}

func newStats(maxConc int) *stats {
	return &stats{
		started: time.Now(), maxConc: maxConc, byStatus: map[model.Status]int64{},
		cold: hist.New(nil), totalLat: hist.New(nil), run: hist.New(nil),
	}
}

func (s *stats) queuedIn() {
	s.mu.Lock()
	s.queued++
	s.mu.Unlock()
}

func (s *stats) queuedOut(acquired bool) {
	s.mu.Lock()
	s.queued--
	if acquired {
		s.active++
	}
	s.mu.Unlock()
}

func (s *stats) finish(res *model.Result, wall time.Duration) {
	s.mu.Lock()
	if s.active > 0 {
		s.active--
	}
	s.total++
	s.byStatus[res.Status]++
	s.mu.Unlock()
	s.totalLat.Observe(wall)
	if res.Timings.RunUS > 0 && res.Status != model.StatusInternalError {
		s.run.Observe(time.Duration(res.Timings.RunUS) * time.Microsecond)
	}
	if res.Timings.ColdStartUS > 0 && res.Status != model.StatusInternalError && res.Status != model.StatusCancelled {
		s.cold.Observe(time.Duration(res.Timings.ColdStartUS) * time.Microsecond)
	}
}

func (s *stats) snapshot() StatsSnapshot {
	s.mu.Lock()
	snap := StatsSnapshot{
		StartedAt:      s.started.UTC().Format(time.RFC3339),
		UptimeSeconds:  int64(time.Since(s.started).Seconds()),
		MaxConcurrency: s.maxConc,
		Active:         s.active,
		Queued:         s.queued,
		Total:          s.total,
		ByStatus:       map[string]int64{},
	}
	for k, v := range s.byStatus {
		snap.ByStatus[string(k)] = v
	}
	s.mu.Unlock()
	snap.ColdStartMS = s.cold.Snapshot()
	snap.TotalLatencyMS = s.totalLat.Snapshot()
	snap.RunMS = s.run.Snapshot()
	return snap
}
