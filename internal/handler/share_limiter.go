package handler

import (
	"sync"
	"time"
)

const (
	sharePasswordWindow      = 15 * time.Minute
	maxSharePasswordFailures = 10
	maxShareLimiterEntries   = 10000
)

type sharePasswordLimiter struct {
	mu       sync.Mutex
	windowAt time.Time
	failures map[string]int
}

func newSharePasswordLimiter() *sharePasswordLimiter {
	return &sharePasswordLimiter{windowAt: time.Now(), failures: make(map[string]int)}
}

func (l *sharePasswordLimiter) allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.rotateIfNeeded()
	count, exists := l.failures[key]
	if !exists && len(l.failures) >= maxShareLimiterEntries {
		return false
	}
	return count < maxSharePasswordFailures
}

func (l *sharePasswordLimiter) recordFailure(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.rotateIfNeeded()
	if _, exists := l.failures[key]; !exists && len(l.failures) >= maxShareLimiterEntries {
		return
	}
	l.failures[key]++
}

func (l *sharePasswordLimiter) reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.failures, key)
}

func (l *sharePasswordLimiter) rotateIfNeeded() {
	if time.Since(l.windowAt) < sharePasswordWindow {
		return
	}
	l.windowAt = time.Now()
	l.failures = make(map[string]int)
}
