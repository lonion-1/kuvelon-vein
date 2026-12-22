package dedup

import (
	"hash/fnv"
	"math/bits"
	"strings"
	"unicode"
)

// SimHash64 computes a 64-bit SimHash fingerprint of text over lowercase
// alphanumeric word tokens. Near-identical documents (same template, small
// content changes) produce fingerprints with a small Hamming distance,
// which is what soft-404 / catch-all detection relies on.
func SimHash64(text string) uint64 {
	var weights [64]int
	for _, token := range tokenizeWords(text) {
		h := fnv.New64a()
		_, _ = h.Write([]byte(token))
		sum := h.Sum64()
		for i := 0; i < 64; i++ {
			if sum&(1<<uint(i)) != 0 {
				weights[i]++
			} else {
				weights[i]--
			}
		}
	}
	var out uint64
	for i := 0; i < 64; i++ {
		if weights[i] > 0 {
			out |= 1 << uint(i)
		}
	}
	return out
}

// HammingDistance returns the number of differing bits between two
// fingerprints.
func HammingDistance(a, b uint64) int {
	return bits.OnesCount64(a ^ b)
}

func tokenizeWords(text string) []string {
	return strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}
