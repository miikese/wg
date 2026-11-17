package realtime

import (
	"testing"
	"time"
)

func TestFrameLimiterBoundsBurstsAndSustainedTraffic(t *testing.T) {
	now := time.Now()
	limiter := newFrameLimiter(now)
	for i := 0; i < 120; i++ {
		if !limiter.allow(now) {
			t.Fatalf("bounded burst rejected at %d", i)
		}
	}
	if limiter.allow(now) {
		t.Fatal("unbounded burst accepted")
	}
	for i := 0; i < 60; i++ {
		if !limiter.allow(now.Add(time.Second)) {
			t.Fatalf("60 Hz allowance rejected at %d", i)
		}
	}
	if limiter.allow(now.Add(time.Second)) {
		t.Fatal("sustained limit exceeded")
	}
	for i := 0; i < 120; i++ {
		if !limiter.allow(now.Add(10 * time.Second)) {
			t.Fatal("idle burst allowance not restored")
		}
	}
	if limiter.allow(now.Add(10 * time.Second)) {
		t.Fatal("idle allowance exceeded burst cap")
	}
}

func TestFrameLimiterAcceptsNormalInputsAndBufferedDelivery(t *testing.T) {
	now := time.Now()
	limiter := newFrameLimiter(now)
	for i := 0; i < 1200; i++ {
		if !limiter.allow(now.Add(time.Duration(i) * 50 * time.Millisecond)) {
			t.Fatalf("20 Hz input rejected at %d", i)
		}
	}
	// A three-second reader pause delivers sixty normal inputs together.
	for i := 0; i < 60; i++ {
		if !limiter.allow(now.Add(63 * time.Second)) {
			t.Fatal("buffered 20 Hz inputs rejected")
		}
	}
}
