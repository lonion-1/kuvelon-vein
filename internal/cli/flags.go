package cli

import (
	"flag"
	"fmt"
	"io"
)

// Options are the parsed command-line flags. Workers and MaxDepth
// default to 0, meaning "take the value from the config file".
type Options struct {
	ConfigPath string
	SeedFile   string
	OutputPath string
	ScopeFile  string
	DryRun     bool
	Workers    int
	MaxDepth   int
}

// ParseFlags parses args (without the program name). Unknown flags
// and stray positional arguments are errors (fail-closed).
func ParseFlags(args []string) (Options, error) {
	var opts Options
	fs := flag.NewFlagSet("kuvelon-vein", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&opts.ConfigPath, "config", "", "path to TOML config file")
	fs.StringVar(&opts.SeedFile, "seeds", "", "path to seed file (URL list or scout-event JSONL)")
	fs.StringVar(&opts.OutputPath, "o", "", "path to output JSONL file (default stdout)")
	fs.StringVar(&opts.ScopeFile, "scope", "", "path to signed scope bundle JSON")
	fs.BoolVar(&opts.DryRun, "dry-run", false, "validate config and scope, print plan, do not crawl")
	fs.IntVar(&opts.Workers, "workers", 0, "worker count override (0 = from config)")
	fs.IntVar(&opts.MaxDepth, "max-depth", 0, "max crawl depth override (0 = from config)")
	if err := fs.Parse(args); err != nil {
		return Options{}, err
	}
	if fs.NArg() > 0 {
		return Options{}, fmt.Errorf("unexpected positional arguments: %v", fs.Args())
	}
	return opts, nil
}
