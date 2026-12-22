package dedup

import (
	"hash/fnv"
	"math"
	"sync"
)

// Bloom is a classic Bloom filter fast-path for "have we seen this URL /
// signature before" checks. False positives are possible (caller falls back
// to the exact gate); false negatives are not. Safe for concurrent use.
type Bloom struct {
	mu   sync.RWMutex
	bits []uint64
	m    uint // number of bits
	k    int  // number of hash functions
}

// NewBloom sizes a filter for expected insertions at the given
// false-positive rate (e.g. NewBloom(100000, 0.01)).
func NewBloom(expected int, fpRate float64) *Bloom {
	if expected <= 0 {
		expected = 1024
	}
	if fpRate <= 0 || fpRate >= 1 {
		fpRate = 0.01
	}
	m := uint(math.Ceil(-float64(expected) * math.Log(fpRate) / (math.Ln2 * math.Ln2)))
	k := int(math.Round(float64(m) / float64(expected) * math.Ln2))
	if k < 1 {
		k = 1
	}
	if k > 32 {
		k = 32
	}
	return NewBloomSized(m, k)
}

// NewBloomSized builds a filter with an explicit bit count and hash count.
func NewBloomSized(m uint, k int) *Bloom {
	if m == 0 {
		m = 1024
	}
	if k <= 0 {
		k = 1
	}
	return &Bloom{
		bits: make([]uint64, (m+63)/64),
		m:    m,
		k:    k,
	}
}

// Add records s in the filter.
func (b *Bloom) Add(s string) {
	h1, h2 := bloomHashes(s)
	b.mu.Lock()
	defer b.mu.Unlock()
	for i := 0; i < b.k; i++ {
		pos := (h1 + uint64(i)*h2) % uint64(b.m)
		b.bits[pos/64] |= 1 << (pos % 64)
	}
}

// Test reports whether s was probably added before.
func (b *Bloom) Test(s string) bool {
	h1, h2 := bloomHashes(s)
	b.mu.RLock()
	defer b.mu.RUnlock()
	for i := 0; i < b.k; i++ {
		pos := (h1 + uint64(i)*h2) % uint64(b.m)
		if b.bits[pos/64]&(1<<(pos%64)) == 0 {
			return false
		}
	}
	return true
}

// AddIfAbsent adds s and reports whether it was probably absent before
// (true = first sighting, false = likely duplicate).
func (b *Bloom) AddIfAbsent(s string) bool {
	if b.Test(s) {
		return false
	}
	b.Add(s)
	return true
}

// bloomHashes derives two independent FNV-1a hashes for double hashing.
func bloomHashes(s string) (uint64, uint64) {
	h1 := fnv.New64a()
	_, _ = h1.Write([]byte(s))
	h2 := fnv.New64a()
	_, _ = h2.Write([]byte{0x9e})
	_, _ = h2.Write([]byte(s))
	second := h2.Sum64()
	if second == 0 {
		second = 1 // keep double-hash steps non-degenerate
	}
	return h1.Sum64(), second
}
