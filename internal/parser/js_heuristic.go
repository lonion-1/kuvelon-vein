package parser

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/lonion-1/kuvelon-vein/internal/engine"
	"github.com/lonion-1/kuvelon-vein/internal/model"
)

// String literals in minified JS: double, single, or backtick quoted.
// Escaped quotes inside are tolerated via the \\. alternative.
var reJSLiteral = regexp.MustCompile("`((?:\\\\.|[^`\\\\])*)`|\"((?:\\\\.|[^\"\\\\])*)\"|'((?:\\\\.|[^'\\\\])*)'")

// extractJS scans string literals for route-like values: absolute paths
// (/api/users), absolute http(s) URLs, protocol-relative URLs, and
// relative ./ ../ references. Template literals are cut at the first ${ so
// `/users/${id}` yields the crawlable prefix /users/.
func extractJS(base *url.URL, body []byte) []model.Task {
	var out []model.Task
	seen := make(map[string]struct{})
	for _, m := range reJSLiteral.FindAllSubmatch(body, -1) {
		lit := firstNonEmpty(m[1], m[2], m[3])
		ref, ok := jsCandidate(lit)
		if !ok {
			continue
		}
		resolved, ok := resolve(base, ref)
		if !ok {
			continue
		}
		if _, dup := seen[resolved]; dup {
			continue
		}
		seen[resolved] = struct{}{}
		kind := engine.Classify(resolved, "")
		out = append(out, model.Task{
			URL:      resolved,
			Method:   "GET",
			Source:   model.SourceJS,
			Kind:     kind,
			Priority: priorityFor(kind, model.SourceJS),
		})
	}
	return out
}

// jsCandidate decides whether a string literal looks like a route/URL and
// normalizes it (template cut, unescaping of \/ sequences).
func jsCandidate(lit string) (string, bool) {
	if i := strings.Index(lit, "${"); i >= 0 {
		lit = lit[:i]
	}
	lit = strings.TrimSpace(strings.ReplaceAll(lit, `\/`, "/"))
	if lit == "" || len(lit) > 2048 {
		return "", false
	}
	if strings.ContainsAny(lit, " \t\r\n<>\"'`{}|\\^") {
		return "", false
	}
	switch {
	case strings.HasPrefix(lit, "https://"), strings.HasPrefix(lit, "http://"):
		return lit, true
	case strings.HasPrefix(lit, "//"):
		// Protocol-relative; resolve() needs a scheme, caller base fills it
		// via ResolveReference only when scheme present, so prefix https.
		return "https:" + lit, true
	case strings.HasPrefix(lit, "/"):
		// A lone "/" or a path with at least one segment character.
		if len(lit) > 1 {
			return lit, true
		}
		return "", false
	case strings.HasPrefix(lit, "./"), strings.HasPrefix(lit, "../"):
		return lit, true
	default:
		return "", false
	}
}
