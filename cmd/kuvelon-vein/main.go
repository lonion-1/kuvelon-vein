// Command kuvelon-vein is the crawl entrypoint: flags, config, seeds,
// scope verification, and pipeline wiring. Logs are aggregate counts only.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/lonion-1/kuvelon-vein/internal/cli"
	"github.com/lonion-1/kuvelon-vein/internal/config"
	"github.com/lonion-1/kuvelon-vein/internal/dedup"
	"github.com/lonion-1/kuvelon-vein/internal/engine"
	"github.com/lonion-1/kuvelon-vein/internal/fetcher"
	"github.com/lonion-1/kuvelon-vein/internal/frontier"
	"github.com/lonion-1/kuvelon-vein/internal/guard/scope"
	"github.com/lonion-1/kuvelon-vein/internal/model"
	"github.com/lonion-1/kuvelon-vein/internal/parser"
	"github.com/lonion-1/kuvelon-vein/internal/store"
	"github.com/lonion-1/kuvelon-vein/internal/telemetry"
)

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string, stdout, stderr io.Writer) error {
	opts, err := cli.ParseFlags(args)
	if err != nil {
		return err
	}
	fmt.Fprint(stderr, cli.Banner())
	return execute(opts, stdout, stderr)
}

// execute is the flag-free core, split out so tests can drive dry-run
// without a network or a specific flag spelling.
func execute(opts cli.Options, stdout, stderr io.Writer) error {
	cfg := config.Default()
	if opts.ConfigPath != "" {
		loaded, err := config.LoadFiles(opts.ConfigPath)
		if err != nil {
			return fmt.Errorf("load config: %w", err)
		}
		cfg = loaded
	}
	if opts.Workers > 0 {
		cfg.Workers = opts.Workers
	}
	if opts.MaxDepth > 0 {
		cfg.MaxDepth = opts.MaxDepth
	}
	if err := cfg.Validate(); err != nil {
		return fmt.Errorf("invalid config: %w", err)
	}

	if opts.SeedFile == "" {
		return errors.New("seed file is required")
	}
	seeds, err := readSeeds(opts.SeedFile)
	if err != nil {
		return fmt.Errorf("read seeds: %w", err)
	}
	if len(seeds) == 0 {
		return errors.New("no seeds found")
	}

	bundle, err := loadScope(opts, cfg, seeds)
	if err != nil {
		return err
	}

	// Aggregate counts only on stderr: never URLs or hostnames.
	fmt.Fprintf(stderr, "seeds=%d hosts=%d dry_run=%t\n", len(seeds), len(bundle.Hosts), opts.DryRun)
	if opts.DryRun {
		fmt.Fprintf(stdout, "seeds=%d hosts=%d dry_run=true\n", len(seeds), len(bundle.Hosts))
		return nil
	}

	out := stdout
	var outFile *os.File
	if opts.OutputPath != "" {
		f, err := os.Create(opts.OutputPath)
		if err != nil {
			return fmt.Errorf("create output: %w", err)
		}
		outFile = f
		out = f
		defer outFile.Close()
	}

	stats := &telemetry.Stats{}
	writer := store.NewWriter(out)
	counting := &countingStore{next: writer, stats: stats}

	gate := dedup.NewGate(dedup.Config{
		MaxSamplesPerSig: cfg.MaxSamplesPerSig,
		TrackingParams:   cfg.TrackingParams,
		TrackingPrefixes: cfg.TrackingPrefixes,
	})
	trap := frontier.NewTrapGuard(frontier.TrapConfig{
		MaxURLLength:   cfg.MaxURLLength,
		MaxPathDepth:   cfg.MaxPathDepth,
		MaxQueryParams: cfg.MaxQueryParams,
		MaxRepeatWord:  cfg.MaxRepeatWord,
	})
	pipeline := engine.NewPipeline(
		engine.Config{
			RunID:          fmt.Sprintf("run-%d", time.Now().UTC().Unix()),
			Workers:        cfg.Workers,
			MaxDepth:       cfg.MaxDepth,
			MaxTasks:       cfg.MaxTasks,
			DangerousPaths: cfg.DangerousPaths,
		},
		scope.NewGuard(bundle),
		trap,
		gate,
		fetcher.New(cfg, bundle),
		parser.New(),
		counting,
		func(reason, canonicalURL string) { stats.IncDropped() },
	)

	ctx, cancel := cli.SignalContext()
	defer cancel()
	runErr := pipeline.Run(ctx, seeds)
	if err := writer.Flush(); err != nil && runErr == nil {
		runErr = err
	}
	snap := stats.Snapshot()
	fmt.Fprintf(stderr, "events=%d dropped=%d\n", snap["events"], snap["dropped"])
	if errors.Is(runErr, context.Canceled) {
		return nil // operator interrupt: partial output is still valid JSONL
	}
	return runErr
}

// loadScope resolves the effective scope bundle. With a scope file the
// signed bundle is verified fail-closed against the configured public key.
// Without one, scope is exactly the set of seed hosts (plus config
// out-of-scope patterns); the crawler cannot wander off-seed.
func loadScope(opts cli.Options, cfg config.Config, seeds []model.Task) (scope.Bundle, error) {
	if opts.ScopeFile != "" {
		raw, err := os.ReadFile(opts.ScopeFile)
		if err != nil {
			return scope.Bundle{}, fmt.Errorf("read scope: %w", err)
		}
		var bundle scope.Bundle
		if err := json.Unmarshal(raw, &bundle); err != nil {
			return scope.Bundle{}, fmt.Errorf("parse scope: %w", err)
		}
		if cfg.ScopePubKey == "" {
			return scope.Bundle{}, errors.New("scope file given but no scope public key configured")
		}
		if err := scope.Verify(bundle, cfg.ScopePubKey, time.Now().UTC()); err != nil {
			return scope.Bundle{}, fmt.Errorf("verify scope: %w", err)
		}
		return bundle, nil
	}

	hostSet := make(map[string]struct{})
	for _, s := range seeds {
		if u, err := url.Parse(s.URL); err == nil && u.Hostname() != "" {
			hostSet[strings.ToLower(u.Hostname())] = struct{}{}
		}
	}
	hosts := make([]string, 0, len(hostSet))
	for h := range hostSet {
		hosts = append(hosts, h)
	}
	sort.Strings(hosts)
	return scope.Bundle{Hosts: hosts, Out: cfg.ScopeOut}, nil
}

// readSeeds reads seed URLs from a file: one URL per line, or JSONL lines
// carrying a "url" / "canonical_url" field (scout-event style). Blank lines
// and #-comments are skipped; non-http(s) entries are dropped.
func readSeeds(path string) ([]model.Task, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var seeds []model.Task
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		raw := line
		if strings.HasPrefix(line, "{") {
			var rec struct {
				URL          string `json:"url"`
				CanonicalURL string `json:"canonical_url"`
			}
			if err := json.Unmarshal([]byte(line), &rec); err != nil {
				continue
			}
			raw = rec.URL
			if raw == "" {
				raw = rec.CanonicalURL
			}
		}
		u, err := url.Parse(strings.TrimSpace(raw))
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			continue
		}
		seeds = append(seeds, model.Task{
			URL:    u.String(),
			Method: "GET",
			Source: model.SourceSeed,
			Kind:   engine.Classify(u.String(), ""),
		})
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return seeds, nil
}

// countingStore tallies written events for the aggregate log line.
type countingStore struct {
	next  *store.Writer
	stats *telemetry.Stats
}

func (c *countingStore) Write(ctx context.Context, ev model.Event) error {
	if err := c.next.Write(ctx, ev); err != nil {
		return err
	}
	c.stats.IncEvents()
	return nil
}
