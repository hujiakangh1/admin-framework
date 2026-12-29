package blog

import (
	"sync"
	"time"
)

// VisitLimiter allows each address a number of reports per window. It keeps
// counts in memory only, for the single API process of a deployment.
type VisitLimiter struct {
	limit  int
	window time.Duration

	mu     sync.Mutex
	start  time.Time
	counts map[string]int
}

func NewVisitLimiter(limit int, window time.Duration) *VisitLimiter {
	return &VisitLimiter{limit: limit, window: window, counts: map[string]int{}}
}

func (l *VisitLimiter) Allow(address string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if now.Sub(l.start) >= l.window {
		l.start, l.counts = now, map[string]int{}
	}
	if l.counts[address] >= l.limit {
		return false
	}
	l.counts[address]++
	return true
}
