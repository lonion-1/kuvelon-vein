package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// Load reads one TOML file on top of Default and validates the result.
func Load(path string) (Config, error) {
	return LoadFiles(path)
}

// LoadFiles merges TOML files in order on top of Default: later files
// override earlier ones key by key. The merged config is validated
// before it is returned. Unknown keys are an error (fail-closed).
func LoadFiles(paths ...string) (Config, error) {
	cfg := Default()
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			return Config{}, fmt.Errorf("config: read %s: %w", path, err)
		}
		if err := applyTOML(&cfg, string(data)); err != nil {
			return Config{}, fmt.Errorf("config: %s: %w", path, err)
		}
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// applyTOML parses the supported TOML subset into cfg:
//
//   - comments (# ...) and blank lines
//   - [section] headers (ignored; keys stay flat)
//   - key = value, where value is a "string", 'string', integer,
//     float, bool, or a one-line array of strings ["a", "b"]
//   - section.key = value is also accepted; the part after the last
//     dot is the key
func applyTOML(cfg *Config, text string) error {
	for i, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(stripComment(raw))
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "[") {
			if !strings.HasSuffix(line, "]") {
				return fmt.Errorf("line %d: malformed section header %q", i+1, line)
			}
			continue // section headers carry no state; keys are flat
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			return fmt.Errorf("line %d: expected key = value, got %q", i+1, line)
		}
		key = strings.TrimSpace(key)
		if idx := strings.LastIndex(key, "."); idx >= 0 {
			key = strings.TrimSpace(key[idx+1:])
		}
		value = strings.TrimSpace(value)
		if key == "" || value == "" {
			return fmt.Errorf("line %d: expected key = value, got %q", i+1, line)
		}
		if err := applyKey(cfg, key, value); err != nil {
			return fmt.Errorf("line %d: %w", i+1, err)
		}
	}
	return nil
}

// stripComment removes a trailing # comment, respecting quoted strings.
func stripComment(line string) string {
	inDouble, inSingle := false, false
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '\\':
			if inDouble {
				i++ // skip escaped char inside a basic string
			}
		case '"':
			if !inSingle {
				inDouble = !inDouble
			}
		case '\'':
			if !inDouble {
				inSingle = !inSingle
			}
		case '#':
			if !inDouble && !inSingle {
				return line[:i]
			}
		}
	}
	return line
}

func applyKey(cfg *Config, key, value string) error {
	switch key {
	case "workers":
		return setInt(value, &cfg.Workers)
	case "max_depth":
		return setInt(value, &cfg.MaxDepth)
	case "max_tasks":
		return setInt(value, &cfg.MaxTasks)
	case "max_samples_per_sig":
		return setInt(value, &cfg.MaxSamplesPerSig)
	case "rate_per_host":
		f, err := parseNumber(value)
		if err != nil {
			return fmt.Errorf("key %q: %w", key, err)
		}
		cfg.RatePerHost = f
		return nil
	case "timeout_seconds":
		return setInt(value, &cfg.TimeoutSeconds)
	case "body_cap_bytes":
		n, err := parseInt(value)
		if err != nil {
			return fmt.Errorf("key %q: %w", key, err)
		}
		cfg.BodyCapBytes = n
		return nil
	case "user_agent":
		return setString(value, &cfg.UserAgent)
	case "tracking_params":
		return setStringSlice(value, &cfg.TrackingParams)
	case "tracking_prefixes":
		return setStringSlice(value, &cfg.TrackingPrefixes)
	case "dangerous_paths":
		return setStringSlice(value, &cfg.DangerousPaths)
	case "scope_hosts":
		return setStringSlice(value, &cfg.ScopeHosts)
	case "scope_out":
		return setStringSlice(value, &cfg.ScopeOut)
	case "scope_pubkey":
		return setString(value, &cfg.ScopePubKey)
	case "max_url_length":
		return setInt(value, &cfg.MaxURLLength)
	case "max_path_depth":
		return setInt(value, &cfg.MaxPathDepth)
	case "max_query_params":
		return setInt(value, &cfg.MaxQueryParams)
	case "max_repeat_word":
		return setInt(value, &cfg.MaxRepeatWord)
	default:
		return fmt.Errorf("unknown key %q", key)
	}
}

func setInt(value string, dst *int) error {
	n, err := parseInt(value)
	if err != nil {
		return err
	}
	*dst = int(n)
	return nil
}

func setString(value string, dst *string) error {
	s, err := parseString(value)
	if err != nil {
		return err
	}
	*dst = s
	return nil
}

func setStringSlice(value string, dst *[]string) error {
	items, err := parseStringArray(value)
	if err != nil {
		return err
	}
	*dst = items
	return nil
}

// parseInt accepts a TOML integer, including underscore separators.
func parseInt(value string) (int64, error) {
	clean := strings.ReplaceAll(strings.TrimSpace(value), "_", "")
	n, err := strconv.ParseInt(clean, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid integer %q", value)
	}
	return n, nil
}

// parseNumber accepts an integer or float (for rate_per_host).
func parseNumber(value string) (float64, error) {
	clean := strings.ReplaceAll(strings.TrimSpace(value), "_", "")
	f, err := strconv.ParseFloat(clean, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid number %q", value)
	}
	return f, nil
}

// parseString accepts a TOML basic ("...") or literal ('...') string.
// Booleans are recognized by the parser but no known key takes one,
// so they surface here as a type error.
func parseString(value string) (string, error) {
	value = strings.TrimSpace(value)
	if len(value) >= 2 && value[0] == '"' && value[len(value)-1] == '"' {
		s, err := strconv.Unquote(value)
		if err != nil {
			return "", fmt.Errorf("invalid string %q", value)
		}
		return s, nil
	}
	if len(value) >= 2 && value[0] == '\'' && value[len(value)-1] == '\'' {
		return value[1 : len(value)-1], nil
	}
	if value == "true" || value == "false" {
		return "", fmt.Errorf("expected string, got bool %q", value)
	}
	return "", fmt.Errorf("invalid string %q", value)
}

// parseStringArray parses a one-line TOML array of strings: ["a", 'b'].
func parseStringArray(value string) ([]string, error) {
	value = strings.TrimSpace(value)
	if !strings.HasPrefix(value, "[") || !strings.HasSuffix(value, "]") {
		return nil, fmt.Errorf("expected array of strings, got %q", value)
	}
	inner := strings.TrimSpace(value[1 : len(value)-1])
	if inner == "" {
		return []string{}, nil
	}
	parts, err := splitArrayItems(inner)
	if err != nil {
		return nil, err
	}
	items := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue // trailing comma
		}
		s, err := parseString(part)
		if err != nil {
			return nil, err
		}
		items = append(items, s)
	}
	return items, nil
}

// splitArrayItems splits on commas that are outside quoted strings.
func splitArrayItems(inner string) ([]string, error) {
	var parts []string
	inDouble, inSingle := false, false
	start := 0
	for i := 0; i < len(inner); i++ {
		switch inner[i] {
		case '\\':
			if inDouble {
				i++
			}
		case '"':
			if !inSingle {
				inDouble = !inDouble
			}
		case '\'':
			if !inDouble {
				inSingle = !inSingle
			}
		case ',':
			if !inDouble && !inSingle {
				parts = append(parts, inner[start:i])
				start = i + 1
			}
		}
	}
	if inDouble || inSingle {
		return nil, fmt.Errorf("unterminated string in array %q", inner)
	}
	parts = append(parts, inner[start:])
	return parts, nil
}
