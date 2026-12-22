package scope

import (
	"net/url"
	"strings"
)

// Guard adapts a verified scope Bundle to the engine.ScopeGuard
// interface ({ Allow(canonicalURL string) bool }) without importing
// the engine package, so no import cycle is created.
//
// The Bundle is expected to have passed Verify before use; Guard
// itself only enforces scheme and host membership, fail-closed.
type Guard struct {
	Bundle Bundle
}

// NewGuard returns a Guard enforcing bundle b.
func NewGuard(b Bundle) Guard {
	return Guard{Bundle: b}
}

// Allow reports whether canonicalURL is an http/https URL whose
// hostname is in scope (Bundle.Allows, where Out wins over Hosts).
// Unparseable URLs, non-http(s) schemes, and missing hosts are denied.
func (g Guard) Allow(canonicalURL string) bool {
	u, err := url.Parse(strings.TrimSpace(canonicalURL))
	if err != nil {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return false
	}
	host := u.Hostname()
	if host == "" {
		return false
	}
	return g.Bundle.Allows(host)
}
