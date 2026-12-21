package ratelimit

import (
	"strconv"
	"testing"
	"time"
)

func TestLimiter_DropsIdleBuckets(t *testing.T) {
	l := New(time.Hour, 2)
	l.Allow("busy")
	l.Allow("busy")
	for i := 0; len(l.buckets) < maxBuckets; i++ {
		l.bucket("idle-" + strconv.Itoa(i))
	}
	l.Allow("new")
	if n := len(l.buckets); n > 3 {
		t.Errorf("%d buckets left, want the idle ones dropped", n)
	}
	if l.Allow("busy") {
		t.Error("a used-up client got a fresh bucket")
	}
}
