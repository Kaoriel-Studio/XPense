package handlers

import (
	"fmt"
	"testing"
	"time"
)

func TestLimiterForgetsOldClients(t *testing.T) {
	l := limiter{fails: map[string][]time.Time{}}
	start := time.Now()
	for i := 0; i < 1500; i++ {
		l.fail(fmt.Sprintf("10.0.%d.%d", i/250, i%250), start)
	}
	l.fail("10.9.9.9", start.Add(failWindow+time.Second))
	if len(l.fails) > 3 {
		t.Fatalf("stale clients kept: %d keys", len(l.fails))
	}
	if l.blocked("10.0.0.1", start.Add(failWindow+time.Second)) {
		t.Fatal("old failures still count")
	}
}
