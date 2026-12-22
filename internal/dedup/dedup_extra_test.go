package dedup

import (
	"fmt"
	"strings"
	"testing"
)

func TestBloom(t *testing.T) {
	b := NewBloom(1000, 0.01)
	if b.Test("https://example.com/a") {
		t.Fatal("empty filter must not match")
	}
	if !b.AddIfAbsent("https://example.com/a") {
		t.Fatal("first sighting must report absent")
	}
	if b.AddIfAbsent("https://example.com/a") {
		t.Fatal("second sighting must report present")
	}
	if !b.Test("https://example.com/a") {
		t.Fatal("added item must test present (no false negatives)")
	}
	// Fill to capacity; false-positive rate should stay in single digits.
	for i := 0; i < 1000; i++ {
		b.Add(fmt.Sprintf("https://example.com/item/%d", i))
	}
	fp := 0
	for i := 0; i < 1000; i++ {
		if b.Test(fmt.Sprintf("https://example.com/other/%d", i)) {
			fp++
		}
	}
	if fp > 100 {
		t.Fatalf("false positives %d/1000, filter undersized", fp)
	}
}

func TestSimHashSimilarity(t *testing.T) {
	a := SimHash64("the quick brown fox jumps over the lazy dog near the river bank")
	b := SimHash64("the quick brown fox jumps over the lazy dog near the river side")
	c := SimHash64("quarterly revenue report shows strong growth in subscription sales")
	if d := HammingDistance(a, a); d != 0 {
		t.Fatalf("self distance=%d", d)
	}
	if HammingDistance(a, b) >= HammingDistance(a, c) {
		t.Fatalf("near text should be closer: ab=%d ac=%d",
			HammingDistance(a, b), HammingDistance(a, c))
	}
}

func TestSoft404(t *testing.T) {
	page := "<html><head><title>Not Found</title></head><body>" +
		strings.Repeat("the page you requested could not be found on this server ", 8) +
		"</body></html>"
	base := NewSoft404Baseline(200, []byte(page))

	if !base.IsSoft404(200, []byte(page)) {
		t.Fatal("identical catch-all body must match")
	}
	if base.IsSoft404(404, []byte(page)) {
		t.Fatal("different status must not match")
	}
	real := "<html><body>" + strings.Repeat("welcome to our product catalog with pricing and reviews ", 8) + "</body></html>"
	if base.IsSoft404(200, []byte(real)) {
		t.Fatal("real page of similar length must not match")
	}
	if base.IsSoft404(200, []byte(page+strings.Repeat("x", len(page)/2))) {
		t.Fatal("length beyond 5% tolerance must not match")
	}
	var zero Soft404Baseline
	if zero.IsSoft404(200, []byte(page)) {
		t.Fatal("zero baseline must never match")
	}
}
