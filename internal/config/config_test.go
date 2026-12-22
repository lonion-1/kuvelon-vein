package config

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func writeTOML(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestDefaultValid(t *testing.T) {
	cfg := Default()
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Default().Validate() = %v, want nil", err)
	}
	if cfg.Workers != 4 || cfg.MaxDepth != 3 || cfg.MaxTasks != 10000 ||
		cfg.MaxSamplesPerSig != 3 || cfg.RatePerHost != 0.5 ||
		cfg.TimeoutSeconds != 15 || cfg.BodyCapBytes != 2097152 ||
		cfg.UserAgent != "Kuvelon-Vein/1.0" {
		t.Errorf("unexpected defaults: %+v", cfg)
	}
	if cfg.MaxURLLength != 2048 || cfg.MaxPathDepth != 10 ||
		cfg.MaxQueryParams != 20 || cfg.MaxRepeatWord != 4 {
		t.Errorf("unexpected trap defaults: %+v", cfg)
	}
}

func TestLoadParsesExample(t *testing.T) {
	path := writeTOML(t, "vein.toml", `
# contoh preset
[crawl]
workers = 8
crawl.max_depth = 5
rate_per_host = 2
timeout_seconds = 30
body_cap_bytes = 4_194_304
user_agent = "Kuvelon-Vein/1.0 # bukan komentar"
tracking_params = ["fbclid", "gclid", "_ga", "mc_cid"]
tracking_prefixes = ['utm_', 'pk_']
dangerous_paths = ["logout", "delete"]
scope_hosts = ["example.com", "*.example.org"]
scope_out = ["admin.example.com"]
scope_pubkey = "dGVzdA=="
max_url_length = 1024
`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Workers != 8 || cfg.MaxDepth != 5 || cfg.RatePerHost != 2 ||
		cfg.TimeoutSeconds != 30 || cfg.BodyCapBytes != 4194304 {
		t.Errorf("scalar override wrong: %+v", cfg)
	}
	if cfg.UserAgent != "Kuvelon-Vein/1.0 # bukan komentar" {
		t.Errorf("user_agent = %q", cfg.UserAgent)
	}
	if !reflect.DeepEqual(cfg.TrackingPrefixes, []string{"utm_", "pk_"}) {
		t.Errorf("tracking_prefixes = %v", cfg.TrackingPrefixes)
	}
	if !reflect.DeepEqual(cfg.ScopeHosts, []string{"example.com", "*.example.org"}) {
		t.Errorf("scope_hosts = %v", cfg.ScopeHosts)
	}
	if !reflect.DeepEqual(cfg.ScopeOut, []string{"admin.example.com"}) {
		t.Errorf("scope_out = %v", cfg.ScopeOut)
	}
	if cfg.ScopePubKey != "dGVzdA==" || cfg.MaxURLLength != 1024 {
		t.Errorf("scope_pubkey/max_url_length wrong: %+v", cfg)
	}
	// Untouched keys keep their defaults.
	if cfg.MaxTasks != 10000 || cfg.MaxSamplesPerSig != 3 {
		t.Errorf("defaults lost: %+v", cfg)
	}
}

func TestLoadFilesMergeOrder(t *testing.T) {
	base := writeTOML(t, "base.toml", "workers = 2\nmax_depth = 2\n")
	over := writeTOML(t, "over.toml", "workers = 6\n")
	cfg, err := LoadFiles(base, over)
	if err != nil {
		t.Fatalf("LoadFiles: %v", err)
	}
	if cfg.Workers != 6 || cfg.MaxDepth != 2 {
		t.Errorf("merge wrong: workers=%d max_depth=%d", cfg.Workers, cfg.MaxDepth)
	}
}

func TestLoadUnknownKeyFails(t *testing.T) {
	path := writeTOML(t, "bad.toml", "workers = 4\ntarget_asli = \"x\"\n")
	if _, err := Load(path); err == nil {
		t.Fatal("unknown key must be an error (fail-closed)")
	}
}

func TestLoadTypeMismatchFails(t *testing.T) {
	path := writeTOML(t, "bad.toml", "workers = \"banyak\"\n")
	if _, err := Load(path); err == nil {
		t.Fatal("string value for workers must be an error")
	}
}

func TestValidateRejectsUnsafe(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Config)
	}{
		{"rate zero", func(c *Config) { c.RatePerHost = 0 }},
		{"rate too high", func(c *Config) { c.RatePerHost = 21 }},
		{"workers 999", func(c *Config) { c.Workers = 999 }},
		{"workers zero", func(c *Config) { c.Workers = 0 }},
		{"depth too deep", func(c *Config) { c.MaxDepth = 11 }},
		{"timeout zero", func(c *Config) { c.TimeoutSeconds = 0 }},
		{"body cap tiny", func(c *Config) { c.BodyCapBytes = 10 }},
		{"samples zero", func(c *Config) { c.MaxSamplesPerSig = 0 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := Default()
			tc.mutate(&cfg)
			if err := cfg.Validate(); err == nil {
				t.Errorf("Validate() = nil, want error")
			}
		})
	}
}

func TestLoadRejectsUnsafeValue(t *testing.T) {
	path := writeTOML(t, "bad.toml", "rate_per_host = 0\n")
	if _, err := Load(path); err == nil {
		t.Fatal("rate_per_host = 0 must fail validation on load")
	}
}
