// Package telemetry provides aggregate-only observability: atomic counters
// and a JSON slog logger. Nothing here ever sees a URL or host.
package telemetry

import "sync/atomic"

// Stats holds the run-level aggregate counters. Fields are plain int64 so
// they can be read with atomic loads; always mutate via the Inc methods.
type Stats struct {
	Fetched int64
	Dropped int64
	Events  int64
}

func (s *Stats) IncFetched() { atomic.AddInt64(&s.Fetched, 1) }
func (s *Stats) IncDropped() { atomic.AddInt64(&s.Dropped, 1) }
func (s *Stats) IncEvents()  { atomic.AddInt64(&s.Events, 1) }

// AddFetched/AddDropped/AddEvents add n (may be negative) atomically.
func (s *Stats) AddFetched(n int64) { atomic.AddInt64(&s.Fetched, n) }
func (s *Stats) AddDropped(n int64) { atomic.AddInt64(&s.Dropped, n) }
func (s *Stats) AddEvents(n int64)  { atomic.AddInt64(&s.Events, n) }

// Snapshot returns a consistent-enough copy of the counters for aggregate
// logging (counts only, safe for public logs).
func (s *Stats) Snapshot() map[string]int64 {
	return map[string]int64{
		"fetched": atomic.LoadInt64(&s.Fetched),
		"dropped": atomic.LoadInt64(&s.Dropped),
		"events":  atomic.LoadInt64(&s.Events),
	}
}
