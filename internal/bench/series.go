package bench

import (
	"math"
	"sort"
)

// BoundsMS are the histogram bucket upper bounds in milliseconds. A sample x
// lands in bucket i where BoundsMS[i-1] <= x < BoundsMS[i]; values >= the final
// bound land in the overflow bucket. 50 ms is a boundary so misses of the
// "<50 ms" target are visible directly in the histogram.
var BoundsMS = []float64{
	1, 2, 3, 4, 5, 7.5, 10, 12.5, 15, 17.5, 20, 22.5, 25, 27.5, 30, 32.5,
	35, 37.5, 40, 45, 50, 60, 75, 100, 150, 200, 300, 500, 1000,
}

// Histogram is an exact bucket count over raw samples. Counts has
// len(BoundsMS)+1 entries; the last entry counts samples >= the final bound.
type Histogram struct {
	BoundsMS []float64 `json:"bounds_ms"`
	Counts   []int64   `json:"counts"`
}

// Series is a raw sample set plus exact nearest-rank summary statistics and a
// fixed-bucket histogram. Percentiles are computed from the raw samples, not
// interpolated from buckets.
type Series struct {
	Count   int       `json:"count"`
	MinMS   float64   `json:"min_ms"`
	MeanMS  float64   `json:"mean_ms"`
	P50MS   float64   `json:"p50_ms"`
	P90MS   float64   `json:"p90_ms"`
	P95MS   float64   `json:"p95_ms"`
	P99MS   float64   `json:"p99_ms"`
	MaxMS   float64   `json:"max_ms"`
	Histo   Histogram `json:"histogram"`
	Samples []float64 `json:"samples_ms"`
}

// RoundMS rounds milliseconds to microsecond precision for stable JSON output.
func RoundMS(v float64) float64 { return math.Round(v*1000) / 1000 }

// NewSeries builds a Series from samples already expressed in milliseconds.
func NewSeries(samples []float64) Series {
	hist := Histogram{BoundsMS: append([]float64(nil), BoundsMS...), Counts: make([]int64, len(BoundsMS)+1)}
	for _, v := range samples {
		idx := len(BoundsMS)
		for i, b := range BoundsMS {
			if v < b {
				idx = i
				break
			}
		}
		hist.Counts[idx]++
	}
	s := Series{Count: len(samples), Histo: hist, Samples: make([]float64, len(samples))}
	for i, v := range samples {
		s.Samples[i] = RoundMS(v)
	}
	if len(samples) == 0 {
		s.Samples = []float64{}
		return s
	}
	sorted := append([]float64(nil), samples...)
	sort.Float64s(sorted)
	sum := 0.0
	for _, v := range sorted {
		sum += v
	}
	s.MinMS = RoundMS(sorted[0])
	s.MaxMS = RoundMS(sorted[len(sorted)-1])
	s.MeanMS = RoundMS(sum / float64(len(sorted)))
	s.P50MS = RoundMS(nearestRank(sorted, 0.50))
	s.P90MS = RoundMS(nearestRank(sorted, 0.90))
	s.P95MS = RoundMS(nearestRank(sorted, 0.95))
	s.P99MS = RoundMS(nearestRank(sorted, 0.99))
	return s
}

// NewSeriesFromUS builds a Series from microsecond samples.
func NewSeriesFromUS(us []int64) Series {
	ms := make([]float64, len(us))
	for i, v := range us {
		ms[i] = float64(v) / 1000.0
	}
	return NewSeries(ms)
}

// nearestRank implements the nearest-rank percentile definition on sorted
// ascending data: rank = ceil(p * n), 1-based.
func nearestRank(sorted []float64, p float64) float64 {
	n := len(sorted)
	if n == 0 {
		return 0
	}
	rank := int(math.Ceil(p * float64(n)))
	if rank < 1 {
		rank = 1
	}
	if rank > n {
		rank = n
	}
	return sorted[rank-1]
}
