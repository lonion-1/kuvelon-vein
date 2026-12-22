// Package parser implements engine.Parser: it extracts crawlable URLs from
// HTML, JavaScript, robots.txt, and sitemaps using stdlib-only heuristics.
package parser

import (
	"html"
	"net/url"
	"regexp"
	"strings"

	"github.com/lonion-1/kuvelon-vein/internal/engine"
	"github.com/lonion-1/kuvelon-vein/internal/model"
)

// Parser extracts follow-up tasks from a fetched response. It is stateless
// and safe for concurrent use.
type Parser struct{}

// New returns a Parser.
func New() *Parser { return &Parser{} }

// Extract dispatches on content type / URL shape: robots.txt and sitemaps
// go to the manifest parsers, JavaScript to the JS heuristic, everything
// else that looks like HTML to the HTML extractor. Returned tasks have
// Depth/OriginURL left for the pipeline to stamp.
func (p *Parser) Extract(baseURL string, resp engine.FetchResponse) []model.Task {
	base, err := url.Parse(baseURL)
	if err != nil || base.Host == "" {
		return nil
	}
	ct := strings.ToLower(resp.ContentType)
	path := strings.ToLower(base.Path)

	switch {
	case strings.HasSuffix(path, "/robots.txt") || path == "/robots.txt":
		return ParseRobots(resp.Body, baseURL)
	case strings.Contains(path, "sitemap") && (strings.HasSuffix(path, ".xml") || strings.Contains(ct, "xml")):
		return ParseSitemap(resp.Body)
	case strings.Contains(ct, "javascript") || strings.Contains(ct, "ecmascript") ||
		strings.HasSuffix(path, ".js") || strings.HasSuffix(path, ".mjs"):
		return extractJS(base, resp.Body)
	case strings.Contains(ct, "text/html") || ct == "" || strings.Contains(ct, "xhtml"):
		return extractHTML(base, resp.Body)
	default:
		return nil
	}
}

var (
	// Opening tags that can carry a crawlable reference.
	reTag = regexp.MustCompile(`(?is)<(a|link|img|script|iframe|form|source|video|audio|embed|track)\b[^>]*>`)
	// Attribute name/value inside a tag; value may be double-quoted,
	// single-quoted, or bare.
	reAttr = regexp.MustCompile(`(?is)\b(href|src|action|data-src|poster)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'` + "`" + `>]+))`)
	// Inline <script> bodies for the JS heuristic. RE2 has no lookahead,
	// so the opening-tag attributes are captured and src= is rejected in code.
	reInlineScript = regexp.MustCompile(`(?is)<script\b([^>]*)>(.*?)</script\s*>`)
	reScriptSrc    = regexp.MustCompile(`(?is)\bsrc\s*=`) 
)

// extractHTML pulls href/src/action references out of HTML with a streaming
// regex scan (no DOM). Form actions and script/iframe sources get their
// dedicated Source/Kind; everything else is classified by URL shape.
func extractHTML(base *url.URL, body []byte) []model.Task {
	var out []model.Task
	seen := make(map[string]struct{})
	add := func(ref string, source model.Source, kind model.URLKind) {
		resolved, ok := resolve(base, ref)
		if !ok {
			return
		}
		key := string(source) + "\x00" + resolved
		if _, dup := seen[key]; dup {
			return
		}
		seen[key] = struct{}{}
		if kind == model.KindUnknown {
			kind = engine.Classify(resolved, "")
		}
		out = append(out, model.Task{
			URL:      resolved,
			Method:   "GET",
			Source:   source,
			Kind:     kind,
			Priority: priorityFor(kind, source),
		})
	}

	for _, tag := range reTag.FindAllSubmatch(body, -1) {
		name := strings.ToLower(string(tag[1]))
		for _, attr := range reAttr.FindAllSubmatch(tag[0], -1) {
			attrName := strings.ToLower(string(attr[1]))
			ref := firstNonEmpty(attr[2], attr[3], attr[4])
			switch {
			case name == "form" && attrName == "action":
				add(ref, model.SourceForm, model.KindPage)
			case name == "script" && attrName == "src":
				add(ref, model.SourceHTML, model.KindJS)
			case name == "iframe" && attrName == "src":
				add(ref, model.SourceHTML, model.KindPage)
			case attrName == "href" || attrName == "src" || attrName == "data-src" || attrName == "poster":
				add(ref, model.SourceHTML, model.KindUnknown)
			}
		}
	}

	// Inline scripts often hold API routes the tag scan cannot see.
	for _, m := range reInlineScript.FindAllSubmatch(body, -1) {
		if reScriptSrc.Match(m[1]) {
			continue
		}
		for _, t := range extractJS(base, m[2]) {
			key := string(t.Source) + "\x00" + t.URL
			if _, dup := seen[key]; dup {
				continue
			}
			seen[key] = struct{}{}
			out = append(out, t)
		}
	}
	return out
}

// resolve turns a possibly-relative reference into an absolute http(s) URL.
// Non-http schemes (mailto:, javascript:, data:, tel:), bare anchors, and
// empty refs are rejected. SPA hash routes (#/...) are preserved; ordinary
// fragment anchors are dropped.
func resolve(base *url.URL, ref string) (string, bool) {
	ref = strings.TrimSpace(html.UnescapeString(ref))
	if ref == "" || ref == "#" {
		return "", false
	}
	lower := strings.ToLower(ref)
	for _, bad := range []string{"mailto:", "javascript:", "data:", "tel:", "blob:", "about:"} {
		if strings.HasPrefix(lower, bad) {
			return "", false
		}
	}
	u, err := url.Parse(ref)
	if err != nil {
		return "", false
	}
	abs := base.ResolveReference(u)
	if abs.Scheme != "http" && abs.Scheme != "https" {
		return "", false
	}
	if abs.Host == "" {
		return "", false
	}
	abs.User = nil
	if !strings.HasPrefix(abs.Fragment, "/") && !strings.HasPrefix(abs.Fragment, "!/") {
		abs.Fragment = ""
		abs.RawFragment = ""
	}
	return abs.String(), true
}

// priorityFor ranks discovered tasks: API and JS first (highest signal),
// then forms, manifests, and plain pages last.
func priorityFor(kind model.URLKind, source model.Source) int {
	switch {
	case kind == model.KindAPI:
		return 30
	case kind == model.KindJS:
		return 20
	case source == model.SourceForm:
		return 20
	case kind == model.KindManifest:
		return 10
	case kind == model.KindStatic:
		return -10
	default:
		return 0
	}
}

func firstNonEmpty(vals ...[]byte) string {
	for _, v := range vals {
		if len(v) > 0 {
			return string(v)
		}
	}
	return ""
}
