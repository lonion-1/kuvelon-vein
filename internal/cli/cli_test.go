package cli

import (
	"strings"
	"testing"
)

func TestParseFlags(t *testing.T) {
	opts, err := ParseFlags([]string{
		"-config", "configs/default.toml",
		"-seeds", "seeds.jsonl",
		"-o", "out.jsonl",
		"-scope", "scope.json",
		"-dry-run",
		"-workers", "8",
		"-max-depth", "5",
	})
	if err != nil {
		t.Fatalf("ParseFlags: %v", err)
	}
	want := Options{
		ConfigPath: "configs/default.toml",
		SeedFile:   "seeds.jsonl",
		OutputPath: "out.jsonl",
		ScopeFile:  "scope.json",
		DryRun:     true,
		Workers:    8,
		MaxDepth:   5,
	}
	if opts != want {
		t.Errorf("ParseFlags = %+v, want %+v", opts, want)
	}
}

func TestParseFlagsDefaults(t *testing.T) {
	opts, err := ParseFlags(nil)
	if err != nil {
		t.Fatalf("ParseFlags(nil): %v", err)
	}
	if opts != (Options{}) {
		t.Errorf("defaults = %+v, want zero Options", opts)
	}
}

func TestParseFlagsUnknownFlag(t *testing.T) {
	if _, err := ParseFlags([]string{"-target", "example.com"}); err == nil {
		t.Fatal("unknown flag must be an error")
	}
}

func TestParseFlagsPositionalRejected(t *testing.T) {
	if _, err := ParseFlags([]string{"https://example.com/"}); err == nil {
		t.Fatal("positional argument must be an error")
	}
}

func TestBanner(t *testing.T) {
	if b := Banner(); !strings.Contains(b, "kuvelon-vein") {
		t.Errorf("Banner() = %q, want it to name the tool", b)
	}
}

func TestSignalContext(t *testing.T) {
	ctx, stop := SignalContext()
	defer stop()
	select {
	case <-ctx.Done():
		t.Fatal("context cancelled before any signal")
	default:
	}
	stop()
	<-ctx.Done()
}
