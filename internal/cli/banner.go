// Package cli holds the command-line surface of kuvelon-vein:
// banner, flag parsing, and signal handling. It stays thin; wiring
// lives in cmd/kuvelon-vein.
package cli

// Banner returns the startup banner printed to stderr by main.
func Banner() string {
	return "kuvelon-vein — scope-guarded URL crawler (vein-event.v1)"
}
