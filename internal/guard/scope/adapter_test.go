package scope

import "testing"

func TestGuardAllow(t *testing.T) {
	g := NewGuard(Bundle{
		Hosts: []string{"example.com", "*.example.org"},
		Out:   []string{"admin.example.com"},
	})

	cases := []struct {
		name string
		url  string
		want bool
	}{
		{"in-scope apex", "https://example.com/path", true},
		{"in-scope subdomain", "https://www.example.com/path", true},
		{"in-scope wildcard", "http://api.example.org/v1", true},
		{"in-scope with port", "https://example.com:8443/path", true},
		{"out wins over hosts", "https://admin.example.com/path", false},
		{"out of scope host", "https://evil.test/path", false},
		{"lookalike suffix", "https://notexample.com/path", false},
		{"ftp scheme rejected", "ftp://example.com/file", false},
		{"file scheme rejected", "file:///etc/passwd", false},
		{"broken url rejected", "http://[::1", false},
		{"relative url rejected", "/just/a/path", false},
		{"empty rejected", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := g.Allow(tc.url); got != tc.want {
				t.Errorf("Allow(%q) = %v, want %v", tc.url, got, tc.want)
			}
		})
	}
}

func TestGuardEmptyBundleDeniesAll(t *testing.T) {
	g := NewGuard(Bundle{})
	if g.Allow("https://example.com/") {
		t.Error("empty bundle must deny everything (fail-closed)")
	}
}
