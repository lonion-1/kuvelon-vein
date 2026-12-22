package dedup

import (
	"reflect"
	"strings"
	"testing"
)

func testGate(maxSamples int) *Gate {
	return NewGate(Config{
		MaxSamplesPerSig: maxSamples,
		TrackingParams:   []string{"fbclid", "gclid", "_ga"},
		TrackingPrefixes: []string{"utm_"},
	})
}

func TestUsersPatternSameAndSampleCap(t *testing.T) {
	g := testGate(3)
	urls := []string{
		"https://example.com/users/123",
		"https://example.com/users/456",
		"https://example.com/users/789",
		"https://example.com/users/101112",
	}
	wantDecisions := []Decision{
		DecisionAllow,
		DecisionAllow,
		DecisionAllow,
		DecisionDropSignature,
	}
	var firstPattern, firstSignature string
	for i, raw := range urls {
		res := g.Evaluate("GET", raw)
		if res.Decision != wantDecisions[i] {
			t.Fatalf("Evaluate(%q) decision = %q, want %q (err=%v)", raw, res.Decision, wantDecisions[i], res.Err)
		}
		if res.Pattern != "/users/{int}" {
			t.Fatalf("Evaluate(%q) pattern = %q, want /users/{int}", raw, res.Pattern)
		}
		if i == 0 {
			firstPattern, firstSignature = res.Pattern, res.Signature
		} else if res.Pattern != firstPattern || res.Signature != firstSignature {
			t.Fatalf("Evaluate(%q) pattern/signature = %q/%q, want same as first %q/%q",
				raw, res.Pattern, res.Signature, firstPattern, firstSignature)
		}
		if i < 3 && res.SampleIndex != i+1 {
			t.Fatalf("Evaluate(%q) SampleIndex = %d, want %d", raw, res.SampleIndex, i+1)
		}
	}
	stats := g.Stats()
	if stats.Allowed != 3 || stats.DroppedSignature != 1 || stats.UniqueSignatures != 1 {
		t.Fatalf("Stats = %+v, want Allowed=3 DroppedSignature=1 UniqueSignatures=1", stats)
	}
}

func TestExactDuplicateDropped(t *testing.T) {
	g := testGate(3)
	first := g.Evaluate("GET", "https://example.com/users/123")
	if first.Decision != DecisionAllow {
		t.Fatalf("first decision = %q, want %q", first.Decision, DecisionAllow)
	}
	second := g.Evaluate("GET", "https://example.com/users/123")
	if second.Decision != DecisionDropExact {
		t.Fatalf("second decision = %q, want %q", second.Decision, DecisionDropExact)
	}
	// A different method is a different exact key and signature.
	third := g.Evaluate("POST", "https://example.com/users/123")
	if third.Decision != DecisionAllow {
		t.Fatalf("POST decision = %q, want %q", third.Decision, DecisionAllow)
	}
}

func TestSPAHashRoutePreservedAndPatterned(t *testing.T) {
	g := testGate(3)
	canon, err := g.Canonicalize("https://example.com/app#/users/123?tab=info&utm_source=newsletter")
	if err != nil {
		t.Fatalf("Canonicalize error: %v", err)
	}
	wantCanon := "https://example.com/app#/users/123?tab=info"
	if canon != wantCanon {
		t.Fatalf("canonical = %q, want %q", canon, wantCanon)
	}

	res := g.Evaluate("GET", "https://example.com/app#/users/456?tab=settings")
	if res.Decision != DecisionAllow {
		t.Fatalf("decision = %q, want %q (err=%v)", res.Decision, DecisionAllow, res.Err)
	}
	if res.Pattern != "/app#/users/{int}" {
		t.Fatalf("pattern = %q, want /app#/users/{int}", res.Pattern)
	}
	if !reflect.DeepEqual(res.ParamKeys, []string{"#tab"}) {
		t.Fatalf("ParamKeys = %v, want [#tab]", res.ParamKeys)
	}

	// The #!/ form is preserved too; a plain HTML anchor is dropped.
	bang, err := g.Canonicalize("https://example.com/app#!/orders/9")
	if err != nil {
		t.Fatalf("Canonicalize bang error: %v", err)
	}
	if bang != "https://example.com/app#!/orders/9" {
		t.Fatalf("bang canonical = %q, want https://example.com/app#!/orders/9", bang)
	}
	anchor, err := g.Canonicalize("https://example.com/docs/page#section-2")
	if err != nil {
		t.Fatalf("Canonicalize anchor error: %v", err)
	}
	if anchor != "https://example.com/docs/page" {
		t.Fatalf("anchor canonical = %q, want https://example.com/docs/page", anchor)
	}
}

func TestTrackingParamsStripped(t *testing.T) {
	g := testGate(3)
	canon, err := g.Canonicalize(
		"https://example.com/search?q=kopi&utm_source=google&utm_medium=cpc&utm_campaign=promo&fbclid=abc123&gclid=xyz&_ga=1.2.3&page=2")
	if err != nil {
		t.Fatalf("Canonicalize error: %v", err)
	}
	want := "https://example.com/search?page=2&q=kopi"
	if canon != want {
		t.Fatalf("canonical = %q, want %q", canon, want)
	}
	// Prefix matching is case-insensitive.
	canon, err = g.Canonicalize("https://example.com/search?UTM_Source=google&q=teh")
	if err != nil {
		t.Fatalf("Canonicalize error: %v", err)
	}
	if canon != "https://example.com/search?q=teh" {
		t.Fatalf("canonical = %q, want https://example.com/search?q=teh", canon)
	}
}

func TestJSChunksNotCollapsed(t *testing.T) {
	// Even with a sample cap of 1, distinct chunk files must both pass:
	// preserved extensions keep the full file name in the pattern.
	g := testGate(1)
	a := g.Evaluate("GET", "https://example.com/static/chunk-abc123.js")
	b := g.Evaluate("GET", "https://example.com/static/chunk-def456.js")
	if a.Decision != DecisionAllow || b.Decision != DecisionAllow {
		t.Fatalf("decisions = %q, %q; want both %q", a.Decision, b.Decision, DecisionAllow)
	}
	if a.Pattern == b.Pattern {
		t.Fatalf("chunk patterns collapsed to %q, want distinct patterns", a.Pattern)
	}
	if a.Pattern != "/static/chunk-abc123.js" || b.Pattern != "/static/chunk-def456.js" {
		t.Fatalf("patterns = %q, %q; want file names preserved", a.Pattern, b.Pattern)
	}
	if a.Signature == b.Signature {
		t.Fatalf("chunk signatures collapsed, want distinct signatures")
	}
}

func TestLongHyphenatedSlugNotMerged(t *testing.T) {
	g := testGate(1)
	a := g.Evaluate("GET", "https://example.com/artikel/cara-membuat-kopi-susu-gula-aren-di-rumah-2026")
	b := g.Evaluate("GET", "https://example.com/artikel/panduan-wisata-kuliner-malam-di-kota-tua-2026")
	if a.Decision != DecisionAllow || b.Decision != DecisionAllow {
		t.Fatalf("decisions = %q, %q; want both %q", a.Decision, b.Decision, DecisionAllow)
	}
	if a.Pattern != "/artikel/cara-membuat-kopi-susu-gula-aren-di-rumah-2026" {
		t.Fatalf("pattern = %q, want slug preserved verbatim", a.Pattern)
	}
	if a.Pattern == b.Pattern || a.Signature == b.Signature {
		t.Fatalf("distinct slugs merged: patterns %q vs %q", a.Pattern, b.Pattern)
	}
}

func TestUUIDDateHashAndTokenSegments(t *testing.T) {
	cases := []struct {
		raw  string
		want string
	}{
		{"https://example.com/items/550e8400-e29b-41d4-a716-446655440000", "/items/{uuid}"},
		{"https://example.com/items/6ba7b810-9dad-11d1-80b4-00c04fd430c8", "/items/{uuid}"},
		{"https://example.com/archive/2026-12-22", "/archive/{date}"},
		{"https://example.com/archive/2025-01-31", "/archive/{date}"},
		{"https://example.com/blobs/9f86d081884c7d659a2feaa0c55ad015", "/blobs/{hash}"},
		{"https://example.com/blobs/e3b0c44298fc1c149afbf4c8996fb924", "/blobs/{hash}"},
		{"https://example.com/sessions/Ab3Cd5Ef7Gh9Jk2Mn4Pq6St8", "/sessions/{token}"},
		{"https://example.com/sessions/Zx9Yw8Vu7Ts6Rq5Po4Nm3Lk2", "/sessions/{token}"},
	}
	for _, tc := range cases {
		_, pattern, _, err := Patternize(tc.raw)
		if err != nil {
			t.Fatalf("Patternize(%q) error: %v", tc.raw, err)
		}
		if pattern != tc.want {
			t.Errorf("Patternize(%q) = %q, want %q", tc.raw, pattern, tc.want)
		}
	}

	// Two different UUIDs share one signature.
	g := testGate(3)
	a := g.Evaluate("GET", "https://example.com/items/550e8400-e29b-41d4-a716-446655440000")
	b := g.Evaluate("GET", "https://example.com/items/6ba7b810-9dad-11d1-80b4-00c04fd430c8")
	if a.Signature != b.Signature {
		t.Fatalf("uuid signatures differ: %q vs %q", a.Signature, b.Signature)
	}
}

func TestCredentialsStripped(t *testing.T) {
	g := testGate(3)
	canon, err := g.Canonicalize("https://user:secretpass@example.com/account/settings")
	if err != nil {
		t.Fatalf("Canonicalize error: %v", err)
	}
	if canon != "https://example.com/account/settings" {
		t.Fatalf("canonical = %q, want https://example.com/account/settings", canon)
	}
	if strings.Contains(canon, "user") || strings.Contains(canon, "secretpass") || strings.Contains(canon, "@") {
		t.Fatalf("canonical %q still leaks credentials", canon)
	}
}

func TestCanonicalBasics(t *testing.T) {
	g := testGate(3)
	cases := []struct {
		raw  string
		want string
	}{
		{"HTTPS://EXAMPLE.COM:443/Users/123", "https://example.com/Users/123"},
		{"http://example.com:80/a/../b", "http://example.com/b"},
		{"https://example.com", "https://example.com/"},
		{"https://example.com/search?b=2&a=1", "https://example.com/search?a=1&b=2"},
	}
	for _, tc := range cases {
		canon, err := g.Canonicalize(tc.raw)
		if err != nil {
			t.Fatalf("Canonicalize(%q) error: %v", tc.raw, err)
		}
		if canon != tc.want {
			t.Errorf("Canonicalize(%q) = %q, want %q", tc.raw, canon, tc.want)
		}
	}
	if _, err := g.Canonicalize("ftp://example.com/file"); err == nil {
		t.Errorf("Canonicalize(ftp) error = nil, want unsupported scheme error")
	}
	res := g.Evaluate("GET", "not a url")
	if res.Decision != DecisionDropInvalid {
		t.Errorf("Evaluate(invalid) decision = %q, want %q", res.Decision, DecisionDropInvalid)
	}
}
