// Package config holds the crawler configuration and its TOML loader.
//
// The format mirrors the Vault / Config Center TOML presets
// (configs/default.toml). Validation is fail-closed: any value
// outside the safe bounds is an error, never silently clamped.
package config

import "fmt"

// Config is the full runtime configuration for kuvelon-vein.
type Config struct {
	Workers          int
	MaxDepth         int
	MaxTasks         int
	MaxSamplesPerSig int
	RatePerHost      float64
	TimeoutSeconds   int
	BodyCapBytes     int64
	UserAgent        string
	TrackingParams   []string
	TrackingPrefixes []string
	DangerousPaths   []string
	ScopeHosts       []string
	ScopeOut         []string
	ScopePubKey      string
	MaxURLLength     int
	MaxPathDepth     int
	MaxQueryParams   int
	MaxRepeatWord    int
}

// Default returns the public preset values (configs/default.toml):
// no real targets, conservative rate, tracking noise stripped,
// dangerous paths guarded.
func Default() Config {
	return Config{
		Workers:          4,
		MaxDepth:         3,
		MaxTasks:         10000,
		MaxSamplesPerSig: 3,
		RatePerHost:      0.5,
		TimeoutSeconds:   15,
		BodyCapBytes:     2097152, // 2 MiB
		UserAgent:        "Kuvelon-Vein/1.0",
		TrackingParams:   []string{"fbclid", "gclid", "_ga"},
		TrackingPrefixes: []string{"utm_"},
		DangerousPaths: []string{
			"logout", "delete", "reset",
			"signout", "destroy", "remove-account",
		},
		MaxURLLength:   2048,
		MaxPathDepth:   10,
		MaxQueryParams: 20,
		MaxRepeatWord:  4,
	}
}

// Validate checks the safe bounds, fail-closed. It returns the first
// violation found; a nil error means every bounded field is in range.
func (c Config) Validate() error {
	switch {
	case c.Workers < 1 || c.Workers > 64:
		return fmt.Errorf("config: workers %d out of range 1..64", c.Workers)
	case c.MaxDepth < 0 || c.MaxDepth > 10:
		return fmt.Errorf("config: max_depth %d out of range 0..10", c.MaxDepth)
	case c.RatePerHost <= 0 || c.RatePerHost > 20:
		return fmt.Errorf("config: rate_per_host %v out of range (0, 20]", c.RatePerHost)
	case c.TimeoutSeconds < 1 || c.TimeoutSeconds > 120:
		return fmt.Errorf("config: timeout_seconds %d out of range 1..120", c.TimeoutSeconds)
	case c.BodyCapBytes < 1024 || c.BodyCapBytes > 64<<20:
		return fmt.Errorf("config: body_cap_bytes %d out of range 1024..%d", c.BodyCapBytes, 64<<20)
	case c.MaxSamplesPerSig < 1 || c.MaxSamplesPerSig > 100:
		return fmt.Errorf("config: max_samples_per_sig %d out of range 1..100", c.MaxSamplesPerSig)
	}
	return nil
}
