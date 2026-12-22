package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lonion-1/kuvelon-vein/internal/cli"
	"github.com/lonion-1/kuvelon-vein/internal/model"
)

func writeTemp(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestReadSeedsPlainAndJSONL(t *testing.T) {
	path := writeTemp(t, "seeds.txt", strings.Join([]string{
		"# comment",
		"",
		"https://example.com/",
		`{"url":"https://example.com/api/v1","status_code":200}`,
		`{"canonical_url":"https://other.example.com/page"}`,
		`{"unrelated":true}`,
		"ftp://example.com/nope",
		"not a url",
	}, "\n"))
	seeds, err := readSeeds(path)
	if err != nil {
		t.Fatalf("readSeeds: %v", err)
	}
	if len(seeds) != 3 {
		t.Fatalf("seeds=%d: %+v", len(seeds), seeds)
	}
	for _, s := range seeds {
		if s.Method != "GET" || s.Source != model.SourceSeed {
			t.Errorf("seed %+v", s)
		}
	}
	if seeds[1].Kind != model.KindAPI {
		t.Errorf("api seed kind=%s", seeds[1].Kind)
	}
}

func TestDryRunNoNetwork(t *testing.T) {
	path := writeTemp(t, "seeds.txt",
		"https://example.com/\nhttps://example.com/about\nhttps://other.example.com/\n")
	var stdout, stderr bytes.Buffer
	err := execute(cli.Options{SeedFile: path, DryRun: true}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("dry-run execute: %v (stderr=%q)", err, stderr.String())
	}
	if !strings.Contains(stdout.String(), "seeds=3") ||
		!strings.Contains(stdout.String(), "hosts=2") ||
		!strings.Contains(stdout.String(), "dry_run=true") {
		t.Fatalf("dry-run stdout=%q", stdout.String())
	}
	// Aggregate-only logging: no hostnames may leak to stderr.
	if strings.Contains(stderr.String(), "example.com") {
		t.Fatalf("stderr leaks host: %q", stderr.String())
	}
}

func TestExecuteRequiresSeeds(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if err := execute(cli.Options{DryRun: true}, &stdout, &stderr); err == nil {
		t.Fatal("missing seed file must error")
	}
	empty := writeTemp(t, "empty.txt", "# nothing\n")
	if err := execute(cli.Options{SeedFile: empty, DryRun: true}, &stdout, &stderr); err == nil {
		t.Fatal("empty seed file must error")
	}
}

func TestScopeFileWithoutPubKeyFailsClosed(t *testing.T) {
	seeds := writeTemp(t, "seeds.txt", "https://example.com/\n")
	scopeFile := writeTemp(t, "scope.json", `{"hosts":["example.com"]}`)
	var stdout, stderr bytes.Buffer
	err := execute(cli.Options{SeedFile: seeds, ScopeFile: scopeFile, DryRun: true}, &stdout, &stderr)
	if err == nil {
		t.Fatal("scope file without configured public key must fail closed")
	}
}
