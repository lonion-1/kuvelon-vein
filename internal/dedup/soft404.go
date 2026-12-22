package dedup

import "math"

// Soft404Baseline is the calibrated fingerprint of a host's catch-all /
// soft-404 response, captured by requesting a random nonexistent path.
// BodyHash is a SimHash64 of the baseline body so near-identical error
// pages (timestamps, request IDs) still compare close.
type Soft404Baseline struct {
	Status   int
	BodyHash uint64
	Length   int
}

// NewSoft404Baseline builds a baseline from a calibration response.
func NewSoft404Baseline(status int, body []byte) Soft404Baseline {
	return Soft404Baseline{
		Status:   status,
		BodyHash: SimHash64(string(body)),
		Length:   len(body),
	}
}

// soft404MaxHamming is the fingerprint distance still considered "the same
// template". Deliberately tight so real pages sharing chrome do not match.
const soft404MaxHamming = 3

// IsSoft404 reports whether a response matches the catch-all baseline:
// same status, body length within 5%, and SimHash within a few bits.
// A zero baseline never matches.
func (b Soft404Baseline) IsSoft404(status int, body []byte) bool {
	if b.Length == 0 || status != b.Status {
		return false
	}
	diff := math.Abs(float64(len(body)-b.Length)) / float64(b.Length)
	if diff > 0.05 {
		return false
	}
	return HammingDistance(b.BodyHash, SimHash64(string(body))) <= soft404MaxHamming
}
