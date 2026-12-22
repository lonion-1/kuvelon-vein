package parser

import (
	"bytes"
	"encoding/json"
	"net/url"
	"regexp"
	"sort"
	"strings"
)

// reJSObjectKey matches `key:` / `"key":` shapes in JS object literals.
var reJSObjectKey = regexp.MustCompile(`(?:^|[{,]\s*)"?([A-Za-z_$][A-Za-z0-9_$]*)"?\s*:`)

// ExtractParamKeys collects parameter names (never values) from a URL query
// string and, when present, a response body: JSON object keys (top level and
// one nesting level, including objects inside arrays), form-encoded keys,
// or JS object-literal keys. The result is sorted and deduplicated.
func ExtractParamKeys(rawURL string, body []byte) []string {
	set := make(map[string]struct{})
	if u, err := url.Parse(rawURL); err == nil {
		if q, qErr := url.ParseQuery(u.RawQuery); qErr == nil {
			for k := range q {
				set[k] = struct{}{}
			}
		}
		// SPA hash-route query: #/route?a=1&b=2
		if i := strings.Index(u.Fragment, "?"); i >= 0 {
			if q, qErr := url.ParseQuery(u.Fragment[i+1:]); qErr == nil {
				for k := range q {
					set["#"+k] = struct{}{}
				}
			}
		}
	}

	trimmed := bytes.TrimSpace(body)
	if len(trimmed) > 0 {
		switch {
		case trimmed[0] == '{' || trimmed[0] == '[':
			var v any
			if err := json.Unmarshal(trimmed, &v); err == nil {
				collectJSONKeys(v, 0, set)
			} else {
				// Not valid JSON: probably a JS object literal in a chunk.
				for _, m := range reJSObjectKey.FindAllSubmatch(trimmed, -1) {
					set[string(m[1])] = struct{}{}
				}
			}
		case bytes.Contains(trimmed, []byte("=")):
			if vals, err := url.ParseQuery(string(trimmed)); err == nil {
				for k := range vals {
					set[k] = struct{}{}
				}
			}
		}
	}

	if len(set) == 0 {
		return nil
	}
	keys := make([]string, 0, len(set))
	for k := range set {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// collectJSONKeys walks decoded JSON collecting object keys up to depth 2
// (root object plus one nested level / array elements).
func collectJSONKeys(v any, depth int, set map[string]struct{}) {
	if depth > 2 {
		return
	}
	switch t := v.(type) {
	case map[string]any:
		for k, child := range t {
			set[k] = struct{}{}
			collectJSONKeys(child, depth+1, set)
		}
	case []any:
		for _, child := range t {
			collectJSONKeys(child, depth+1, set)
		}
	}
}
