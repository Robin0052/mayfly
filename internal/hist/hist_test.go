package hist

import (
	"testing"
	"time"
)

func TestObserveAndSnapshot(t *testing.T) {
	h := New(nil)
	if s := h.Snapshot(); s.Count != 0 || s.MinMS != 0 || s.P99MS != 0 {
		t.Fatalf("empty snapshot unexpected: %+v", s)
	}
	// 100 samples 1..100 ms (bounds are 1,2,3,...,10,15,...).
	for i := 1; i <= 100; i++ {
		h.Observe(time.Duration(i) * time.Millisecond)
	}
	s := h.Snapshot()
	if s.Count != 100 {
		t.Fatalf("count = %d, want 100", s.Count)
	}
	if s.MinMS != 1 || s.MaxMS != 100 {
		t.Errorf("min/max = %v/%v, want 1/100", s.MinMS, s.MaxMS)
	}
	if s.MeanMS != 50.5 {
		t.Errorf("mean = %v, want 50.5", s.MeanMS)
	}
	// 50 ms is itself a bucket bound, so the 50th sample lives in [50,75).
	// Within that bucket the target rank is 50: cum=49 before the bucket,
	// frac=(50-49)/25=0.04, giving 50 + 25*0.04 = 51 ms.
	if s.P50MS != 51 {
		t.Errorf("p50 = %v, want 51 (interpolated within the [50,75) bucket)", s.P50MS)
	}
	// Rank 99 lands at the end of [75,100): frac=1 and the value is 100 ms.
	if s.P99MS != 100 {
		t.Errorf("p99 = %v, want 100", s.P99MS)
	}
	var total int64
	for _, c := range s.Counts {
		total += c
	}
	if total != 100 {
		t.Errorf("bucket total = %d, want 100", total)
	}
	if len(s.Bounds)+1 != len(s.Counts) {
		t.Errorf("len(bounds)=%d len(counts)=%d", len(s.Bounds), len(s.Counts))
	}
}

func TestMerge(t *testing.T) {
	a, b := New(nil), New(nil)
	a.Observe(5 * time.Millisecond)
	b.Observe(50 * time.Millisecond)
	a.Merge(b.Snapshot())
	s := a.Snapshot()
	if s.Count != 2 || s.MinMS != 5 || s.MaxMS != 50 {
		t.Fatalf("merged snapshot = %+v", s)
	}
}
