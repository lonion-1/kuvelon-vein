package parser

import (
	"html"
	"net/url"
	"regexp"
	"strings"

	"github.com/lonion-1/kuvelon-vein/internal/engine"
	"github.com/lonion-1/kuvelon-vein/internal/model"
)

// ParseRobots extracts Sitemap: lines from a robots.txt body, resolved
// against base (the robots.txt URL). Allow/Disallow paths are intentionally
// not emitted as crawl tasks.
func ParseRobots(body []byte, base string) []model.Task {
	baseURL, err := url.Parse(base)
	if err != nil || baseURL.Host == "" {
		return nil
	}
	var out []model.Task
	seen := make(map[string]struct{})
	for _, line := range strings.Split(string(body), "\n") {
		line = strings.TrimSpace(line)
		if i := strings.Index(line, "#"); i >= 0 {
			line = strings.TrimSpace(line[:i])
		}
		key, val, ok := strings.Cut(line, ":")
		if !ok || !strings.EqualFold(strings.TrimSpace(key), "sitemap") {
			continue
		}
		resolved, ok := resolve(baseURL, strings.TrimSpace(val))
		if !ok {
			continue
		}
		if _, dup := seen[resolved]; dup {
			continue
		}
		seen[resolved] = struct{}{}
		out = append(out, model.Task{
			URL:      resolved,
			Method:   "GET",
			Source:   model.SourceManifest,
			Kind:     model.KindManifest,
			Priority: priorityFor(model.KindManifest, model.SourceManifest),
		})
	}
	return out
}

var reLoc = regexp.MustCompile(`(?is)<loc>\s*([^<\s]+)\s*</loc>`)

// ParseSitemap extracts <loc> entries from a sitemap (index or urlset).
// Nested sitemaps keep KindManifest; page entries are classified by shape.
func ParseSitemap(body []byte) []model.Task {
	var out []model.Task
	seen := make(map[string]struct{})
	for _, m := range reLoc.FindAllSubmatch(body, -1) {
		raw := strings.TrimSpace(html.UnescapeString(string(m[1])))
		u, err := url.Parse(raw)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			continue
		}
		u.User = nil
		abs := u.String()
		if _, dup := seen[abs]; dup {
			continue
		}
		seen[abs] = struct{}{}
		kind := engine.Classify(abs, "")
		out = append(out, model.Task{
			URL:      abs,
			Method:   "GET",
			Source:   model.SourceManifest,
			Kind:     kind,
			Priority: priorityFor(kind, model.SourceManifest),
		})
	}
	return out
}
