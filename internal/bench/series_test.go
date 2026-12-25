package bench

import (
	"math"
	"testing"
)

func TestNearestRank(t *testing.T) {
	data := make([]float64, 100)
	for i := range data {
		data[i] = float64(i + 1)
	}
	cases := []struct {
		p    float64
		want float64
	}{
		{0.50, 50}, {0.90, 90}, {0.95, 95}, {0.99, 99},
	}
	for _, c := range cases {
		if got := nearestRank(data, c.p); got != c.want {
			t.Errorf("nearestRank(p=%v) = %v, want %v", c.p, got, c.want)
		}
	}
	// n=200: nearest-rank p99 = ceil(0.99*200) = 198th value.
	d200 := make([]float64, 200)
	for i := range d200 {
		d200[i] = float64(i + 1)
	}
	if got := nearestRank(d200, 0.99); got != 198 {
		t.Errorf("nearestRank(200, 0.99) = %v, want 198", got)
	}
	if got := nearestRank([]float64{7}, 0.99); got != 7 {
		t.Errorf("single element = %v, want 7", got)
	}
}

func TestNewSeriesFromUS(t *testing.T) {
	// 10 samples: 1..10 ms. nearest rank p95 = ceil(9.5) = 10 -> 10 ms.
	us := []int64{1000, 2000, 3000, 4000, 5000, 6000, 7000, 8000, 9000, 10000}
	s := NewSeriesFromUS(us)
	if s.Count != 10 {
		t.Fatalf("count = %d", s.Count)
	}
	if s.MinMS != 1 || s.MaxMS != 10 || s.MeanMS != 5.5 {
		t.Errorf("min/mean/max = %v/%v/%v", s.MinMS, s.MeanMS, s.MaxMS)
	}
	if s.P50MS != 5 || s.P95MS != 10 || s.P99MS != 10 {
		t.Errorf("p50/p95/p99 = %v/%v/%v, want 5/10/10", s.P50MS, s.P95MS, s.P99MS)
	}
	if len(s.Histo.Counts) != len(BoundsMS)+1 {
		t.Fatalf("histogram bucket count = %d, want %d", len(s.Histo.Counts), len(BoundsMS)+1)
	}
	var total int64
	for _, c := range s.Histo.Counts {
		total += c
	}
	if total != 10 {
		t.Errorf("histogram total = %d, want 10", total)
	}
}

func TestHistogramBuckets(t *testing.T) {
	// A sample exactly equal to a bound goes into the next bucket: [lo, hi).
	// The final bound (1000 ms) is also inclusive of overflow: x >= 1000.
	samples := []float64{0.5, 1, 49.999, 50, 999.999, 1000, 5000}
	s := NewSeries(samples)
	idx := func(v float64) int {
		for i, b := range BoundsMS {
			if v < b {
				return i
			}
		}
		return len(BoundsMS)
	}
	want := map[int]int64{}
	for _, v := range samples {
		want[idx(v)]++
	}
	for i, c := range s.Histo.Counts {
		if c != want[i] {
			t.Errorf("bucket %d count = %d, want %d", i, c, want[i])
		}
	}
	if s.Histo.Counts[idx(999.999)] != 1 || s.Histo.Counts[len(BoundsMS)] != 2 {
		t.Errorf("expected 999.999 in [500,1000) and 1000+5000 in overflow: %v", s.Histo.Counts)
	}
	if s.Histo.Counts[idx(50)] != 1 || s.Histo.Counts[idx(49.999)] != 1 {
		t.Errorf("50 ms boundary should be excluded from the <50 ms bucket")
	}
	if s.Histo.Counts[idx(1)] != 1 || s.Histo.Counts[idx(0.5)] != 1 {
		t.Errorf("1 ms boundary should be excluded from the <1 ms bucket")
	}
}

func TestEmptySeries(t *testing.T) {
	s := NewSeriesFromUS(nil)
	if s.Count != 0 || s.P99MS != 0 || s.MeanMS != 0 || math.IsNaN(s.MeanMS) {
		t.Errorf("empty series unexpected: %+v", s)
	}
	if s.Samples == nil {
		t.Errorf("empty series samples should be an empty slice, not nil (stable JSON)")
	}
}

func TestNormalizeOptions(t *testing.T) {
	o, err := NormalizeOptions(Options{})
	if err != nil {
		t.Fatal(err)
	}
	if o.Requests != DefaultRequests || o.Concurrency != DefaultConcurrency || o.ColdSamples != DefaultColdSamples ||
		o.Mode != DefaultMode || o.TargetMS != DefaultTargetMS {
		t.Errorf("defaults not applied: %+v", o)
	}
	if _, err := NormalizeOptions(Options{Mode: "ruby"}); err == nil {
		t.Error("expected error for invalid mode")
	}
	if _, err := NormalizeOptions(Options{Concurrency: 5000}); err == nil {
		t.Error("expected error for concurrency > 4096")
	}
	if _, err := NormalizeOptions(Options{ColdSamples: 1}); err == nil {
		t.Error("expected error for cold samples < 2")
	}
	// Warmup 0 is a valid explicit choice and must stay 0.
	o, err = NormalizeOptions(Options{Warmup: 0})
	if err != nil || o.Warmup != 0 {
		t.Errorf("warmup 0 should be preserved: %+v, %v", o, err)
	}
}
