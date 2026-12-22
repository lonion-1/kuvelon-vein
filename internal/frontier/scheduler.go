package frontier

import (
	"context"
	"sync"
)

// HostLimiter caps concurrent in-flight requests per host with a semaphore
// channel per host. Safe for concurrent use.
type HostLimiter struct {
	mu      sync.Mutex
	perHost int
	sems    map[string]chan struct{}
}

// NewHostLimiter returns a limiter allowing perHost concurrent requests
// per host (minimum 1).
func NewHostLimiter(perHost int) *HostLimiter {
	if perHost <= 0 {
		perHost = 1
	}
	return &HostLimiter{
		perHost: perHost,
		sems:    make(map[string]chan struct{}),
	}
}

func (h *HostLimiter) sem(host string) chan struct{} {
	h.mu.Lock()
	defer h.mu.Unlock()
	ch, ok := h.sems[host]
	if !ok {
		ch = make(chan struct{}, h.perHost)
		h.sems[host] = ch
	}
	return ch
}

// Acquire blocks until a slot for host is free or ctx is done.
// Every successful Acquire must be paired with Release.
func (h *HostLimiter) Acquire(ctx context.Context, host string) error {
	select {
	case h.sem(host) <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// TryAcquire takes a slot without blocking; false means the host is full.
func (h *HostLimiter) TryAcquire(host string) bool {
	select {
	case h.sem(host) <- struct{}{}:
		return true
	default:
		return false
	}
}

// Release returns a slot previously taken with Acquire/TryAcquire.
// Releasing more than was acquired is a no-op rather than a panic.
func (h *HostLimiter) Release(host string) {
	select {
	case <-h.sem(host):
	default:
	}
}

// InFlight reports how many slots host currently holds.
func (h *HostLimiter) InFlight(host string) int {
	return len(h.sem(host))
}
